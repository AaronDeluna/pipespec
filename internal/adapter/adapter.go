// Package adapter starts agent CLIs (Claude Code, Codex, …) in headless mode.
//
// The runner does not know anything about a particular CLI. It builds a
// Request and hands it to the adapter registered for the agent's runtime.
// An adapter knows how to find the binary, pass the prompt and the agent's
// folder, attach the PipeSpec bus, and read the final answer and token usage
// from the CLI output.
package adapter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/AaronDeluna/pipespec/internal/agent"
)

// Request is one agent run.
type Request struct {
	Agent   agent.Agent
	Prompt  string
	WorkDir string   // working directory of the CLI process
	LogPath string   // raw CLI output (stdout and stderr) is written here
	Env     []string // extra environment, "KEY=value"
	Bus     *Bus     // the PipeSpec bus to attach as an MCP server; nil: none

	// Progress, when set, gets what the agent does while it works.
	// Called from one goroutine, in order.
	Progress func(Activity)
}

// Bus describes how to start the bus MCP server over stdio.
type Bus struct {
	Command string
	Args    []string

	// Permissions: the bus offers a tool that forwards the agent's permission
	// requests to the person running pipespec. Adapters whose CLI supports it
	// route permission prompts there.
	Permissions bool
}

// BusServerName is the MCP server name of the bus inside agent CLIs.
const BusServerName = "pipespec"

// Usage is token usage reported by the CLI. Zero when the CLI reports nothing.
type Usage struct {
	InputTokens  int
	OutputTokens int
}

// Result of an agent run.
type Result struct {
	ExitCode int
	Output   string // the agent's final answer
	Usage    Usage
}

// Adapter runs one kind of CLI agent.
type Adapter interface {
	Run(ctx context.Context, req Request) (Result, error)
}

var (
	mu       sync.RWMutex
	registry = map[string]Adapter{}
)

// Register makes an adapter available for a runtime name. A later call with
// the same name replaces the adapter (tests use this to plug in fakes).
func Register(runtime string, a Adapter) {
	mu.Lock()
	defer mu.Unlock()
	registry[runtime] = a
}

// Lookup returns the adapter for a runtime.
func Lookup(runtime string) (Adapter, bool) {
	mu.RLock()
	defer mu.RUnlock()
	a, ok := registry[runtime]
	return a, ok
}

// Has reports whether a runtime has an adapter.
func Has(runtime string) bool {
	_, ok := Lookup(runtime)
	return ok
}

// Names returns registered runtimes, sorted.
func Names() []string {
	mu.RLock()
	defer mu.RUnlock()
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func init() {
	Register("claude", Claude{})
	Register("codex", Codex{})
	Register("qwen", Qwen{Bin: "qwen"})
	Register("gigacode", Qwen{Bin: "gigacode"})
	Register("script", Script{})
	Register("api", API{})
}

// binary finds the CLI: the env variable first, then PATH, then
// ~/.local/bin, where npm-style installers often put agent CLIs that are not
// on the PATH of a non-login shell.
func binary(name, envVar string) string {
	if v := os.Getenv(envVar); v != "" {
		return v
	}
	if _, err := exec.LookPath(name); err == nil {
		return name
	}
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".local", "bin", name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return name
}

// execute runs a CLI process, writes everything it prints to req.LogPath and
// returns its stdout. A non-zero exit code is not an error; a timeout or a
// cancelled context is.
func execute(ctx context.Context, req Request, stdin string, parse func(line []byte) []Activity, name string, args ...string) (int, []byte, error) {
	if err := os.MkdirAll(filepath.Dir(req.LogPath), 0o755); err != nil {
		return 0, nil, err
	}
	logFile, err := os.Create(req.LogPath)
	if err != nil {
		return 0, nil, err
	}
	defer logFile.Close()

	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = req.WorkDir
	cmd.Env = append(os.Environ(), req.Env...)
	cmd.Stdin = bytes.NewBufferString(stdin)
	var w io.Writer = io.MultiWriter(&stdout, logFile)
	if req.Progress != nil && parse != nil {
		lines := &lineWriter{fn: func(l []byte) {
			for _, a := range parse(l) {
				req.Progress(a)
			}
		}}
		w = io.MultiWriter(w, lines)
	}
	cmd.Stdout = w
	cmd.Stderr = logFile
	cmd.WaitDelay = 5 * time.Second

	err = cmd.Run()
	if ctx.Err() != nil {
		return -1, stdout.Bytes(), ctx.Err()
	}
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0, stdout.Bytes(), nil
	case errors.As(err, &exitErr):
		return exitErr.ExitCode(), stdout.Bytes(), nil
	case errors.Is(err, exec.ErrNotFound):
		return -1, nil, fmt.Errorf("binary %s not found: install the CLI or set its path in env", name)
	default:
		return -1, stdout.Bytes(), err
	}
}

// lineWriter calls fn for every complete line written to it.
type lineWriter struct {
	buf []byte
	fn  func([]byte)
}

func (l *lineWriter) Write(p []byte) (int, error) {
	l.buf = append(l.buf, p...)
	for {
		i := bytes.IndexByte(l.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		l.fn(l.buf[:i])
		l.buf = l.buf[i+1:]
	}
}

// fileIfExists returns path when the file exists, otherwise "".
func fileIfExists(path string) string {
	if path == "" {
		return ""
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}
