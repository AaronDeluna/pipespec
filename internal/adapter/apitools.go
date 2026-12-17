package adapter

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

// toolbox runs the tools of an api agent. Every path is resolved against
// root and must stay inside it.
type toolbox struct {
	root    string
	enabled map[string]bool // read, write, shell
	env     []string
}

func newToolbox(root string, groups []string, env []string) *toolbox {
	t := &toolbox{root: root, enabled: map[string]bool{}, env: env}
	for _, g := range groups {
		t.enabled[strings.TrimSpace(g)] = true
	}
	return t
}

type toolDef struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

func def(name, desc string, props map[string]any, required ...string) toolDef {
	var d toolDef
	d.Type = "function"
	d.Function.Name = name
	d.Function.Description = desc
	if required == nil {
		required = []string{}
	}
	d.Function.Parameters = map[string]any{"type": "object", "properties": props, "required": required}
	return d
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }

func (t *toolbox) definitions() []toolDef {
	var defs []toolDef
	if t.enabled["read"] {
		defs = append(defs,
			def("read_file", "Read a text file of the project. Returns numbered lines.",
				map[string]any{"path": str("path relative to the project root"), "offset": num("first line, from 1"), "limit": num("how many lines, default 400")}, "path"),
			def("list_files", "List files in a folder of the project.",
				map[string]any{"path": str("folder relative to the project root, default ."), "recursive": map[string]any{"type": "boolean"}}),
			def("search", "Search the project's text files for a regular expression. Returns path:line: text.",
				map[string]any{"pattern": str("Go regular expression"), "path": str("folder to search, default .")}, "pattern"),
		)
	}
	if t.enabled["write"] {
		defs = append(defs,
			def("write_file", "Create or overwrite a file of the project with the given content.",
				map[string]any{"path": str("path relative to the project root"), "content": str("the whole new content")}, "path", "content"),
			def("edit_file", "Replace one exact, unique piece of text in a file.",
				map[string]any{"path": str("path relative to the project root"), "old": str("exact text to replace, must occur once"), "new": str("replacement")}, "path", "old", "new"),
		)
	}
	if t.enabled["shell"] {
		defs = append(defs, def("run_command", "Run a shell command in the project root. Returns exit code and output.",
			map[string]any{"command": str("the command"), "timeout_seconds": num("default 120, at most 600")}, "command"))
	}
	return defs
}

// note tells the model what it can do; appended to the system prompt.
func (t *toolbox) note() string {
	var b strings.Builder
	b.WriteString("## How you work here\n\n")
	if len(t.definitions()) == 0 {
		b.WriteString("You have no tools: you cannot read or change files. Work only from the text you are given.\n")
	} else {
		var can []string
		if t.enabled["read"] {
			can = append(can, "read files")
		}
		if t.enabled["write"] {
			can = append(can, "write files")
		}
		if t.enabled["shell"] {
			can = append(can, "run shell commands")
		}
		fmt.Fprintf(&b, "You can %s with the tools you are given. Paths are relative to the project root %s.\n", strings.Join(can, ", "), t.root)
	}
	b.WriteString("When you are done, answer without calling a tool. That last message is your result: if you did not write handoff.md yourself, it is saved as handoff.md, so write it in the handoff format your instructions ask for.\n")
	return b.String()
}

// call runs one tool and returns its result for the model, plus an activity.
func (t *toolbox) call(ctx context.Context, name, rawArgs string) (string, Activity) {
	var args map[string]any
	if err := json.Unmarshal([]byte(rawArgs), &args); err != nil && strings.TrimSpace(rawArgs) != "" {
		return "error: arguments are not valid JSON: " + err.Error(), Activity{Kind: Fail, Text: name}
	}
	s := func(k string) string { v, _ := args[k].(string); return v }
	n := func(k string) int { v, _ := args[k].(float64); return int(v) }
	group := map[string]string{"read_file": "read", "list_files": "read", "search": "read",
		"write_file": "write", "edit_file": "write", "run_command": "shell"}[name]
	if group == "" || !t.enabled[group] {
		return "error: no such tool: " + name, Activity{Kind: Fail, Text: name}
	}
	var out string
	var err error
	act := Activity{Kind: Tool, Text: name}
	switch name {
	case "read_file":
		act = Activity{Kind: Read, Text: s("path")}
		out, err = t.readFile(s("path"), n("offset"), n("limit"))
	case "list_files":
		act = Activity{Kind: Read, Text: orDot(s("path"))}
		recursive, _ := args["recursive"].(bool)
		out, err = t.listFiles(s("path"), recursive)
	case "search":
		act = Activity{Kind: Search, Text: s("pattern")}
		out, err = t.search(s("pattern"), s("path"))
	case "write_file":
		act = Activity{Kind: Edit, Text: s("path")}
		out, err = t.writeFile(s("path"), s("content"))
	case "edit_file":
		act = Activity{Kind: Edit, Text: s("path")}
		out, err = t.editFile(s("path"), s("old"), s("new"))
	case "run_command":
		act = Activity{Kind: Run, Text: s("command")}
		out, err = t.runCommand(ctx, s("command"), n("timeout_seconds"))
	}
	if err != nil {
		return "error: " + err.Error(), Activity{Kind: Fail, Text: act.Text + ": " + err.Error()}
	}
	return out, act
}

// resolve turns a path from the model into an absolute path inside root.
func (t *toolbox) resolve(p string) (string, error) {
	if p == "" {
		p = "."
	}
	abs := p
	if !filepath.IsAbs(p) {
		abs = filepath.Join(t.root, p)
	}
	abs = filepath.Clean(abs)
	root := filepath.Clean(t.root)
	// Resolve symlinks of the deepest existing parent, so a link cannot lead out.
	real := abs
	for dir := abs; ; dir = filepath.Dir(dir) {
		if r, err := filepath.EvalSymlinks(dir); err == nil {
			rest, _ := filepath.Rel(dir, abs)
			real = filepath.Join(r, rest)
			break
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		realRoot = root
	}
	rel, err := filepath.Rel(realRoot, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is outside the project", p)
	}
	return abs, nil
}

const maxToolOutput = 48 * 1024

func (t *toolbox) readFile(p string, offset, limit int) (string, error) {
	abs, err := t.resolve(p)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", fmt.Errorf("%s is a binary file", p)
	}
	if offset < 1 {
		offset = 1
	}
	if limit <= 0 {
		limit = 400
	}
	lines := strings.Split(string(data), "\n")
	var b strings.Builder
	for i := offset - 1; i < len(lines) && i < offset-1+limit; i++ {
		fmt.Fprintf(&b, "%6d\t%s\n", i+1, lines[i])
	}
	if end := offset - 1 + limit; end < len(lines) {
		fmt.Fprintf(&b, "… %d more lines, read on with offset %d\n", len(lines)-end, end+1)
	}
	return clipText(b.String(), maxToolOutput), nil
}

func skipDir(name string) bool {
	switch name {
	case ".git", "node_modules", "target", "build", "dist", ".gradle", ".idea", "vendor":
		return true
	}
	return false
}

func (t *toolbox) listFiles(p string, recursive bool) (string, error) {
	abs, err := t.resolve(p)
	if err != nil {
		return "", err
	}
	var out []string
	if !recursive {
		entries, err := os.ReadDir(abs)
		if err != nil {
			return "", err
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() {
				name += "/"
			}
			out = append(out, name)
		}
	} else {
		err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() && path != abs && skipDir(d.Name()) {
				return fs.SkipDir
			}
			if !d.IsDir() {
				rel, _ := filepath.Rel(abs, path)
				out = append(out, filepath.ToSlash(rel))
			}
			if len(out) > 2000 {
				return fs.SkipAll
			}
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	sort.Strings(out)
	return clipText(strings.Join(out, "\n"), maxToolOutput), nil
}

func (t *toolbox) search(pattern, p string) (string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return "", err
	}
	abs, err := t.resolve(p)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	hits := 0
	err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != abs && skipDir(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()
		rel, _ := filepath.Rel(t.root, path)
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for n := 1; sc.Scan(); n++ {
			line := sc.Text()
			if strings.IndexByte(line, 0) >= 0 {
				return nil // binary
			}
			if re.MatchString(line) {
				fmt.Fprintf(&b, "%s:%d: %s\n", filepath.ToSlash(rel), n, clipText(strings.TrimSpace(line), 200))
				if hits++; hits >= 200 {
					return fs.SkipAll
				}
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if hits == 0 {
		return "no matches", nil
	}
	return b.String(), nil
}

func (t *toolbox) writeFile(p, content string) (string, error) {
	abs, err := t.resolve(p)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("wrote %s (%d bytes)", p, len(content)), nil
}

func (t *toolbox) editFile(p, old, new string) (string, error) {
	abs, err := t.resolve(p)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	switch c := strings.Count(string(data), old); {
	case old == "":
		return "", fmt.Errorf("old is empty")
	case c == 0:
		return "", fmt.Errorf("old text not found in %s", p)
	case c > 1:
		return "", fmt.Errorf("old text occurs %d times in %s, include more context", c, p)
	}
	if err := os.WriteFile(abs, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		return "", err
	}
	return "edited " + p, nil
}

func (t *toolbox) runCommand(ctx context.Context, command string, timeout int) (string, error) {
	if strings.TrimSpace(command) == "" {
		return "", fmt.Errorf("empty command")
	}
	if timeout <= 0 {
		timeout = 120
	}
	timeout = min(timeout, 600)
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	cmd.Dir = t.root
	cmd.Env = append(os.Environ(), t.env...)
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		switch {
		case ctx.Err() != nil:
			return fmt.Sprintf("timed out after %ds\n%s", timeout, clipTail(string(out))), nil
		case errorsAs(err, &ee):
			code = ee.ExitCode()
		default:
			return "", err
		}
	}
	return fmt.Sprintf("exit code %d\n%s", code, clipTail(string(out))), nil
}

// clipTail keeps the end of long output: errors are usually there.
func clipTail(s string) string {
	if len(s) <= maxToolOutput {
		return s
	}
	return "…" + s[len(s)-maxToolOutput:]
}

func orDot(p string) string {
	if p == "" {
		return "."
	}
	return p
}

func errorsAs(err error, target **exec.ExitError) bool { return errors.As(err, target) }
