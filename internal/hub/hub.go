// Package hub connects ready-made agents to a project: the default agents
// built into the binary, and agents from git repositories.
//
// Connecting an agent copies its folder into pipespec/agents/, adds it to
// `agents:` in pipespec.yaml with a `source:` line, and writes the native
// config of the project's agent CLI with the project's model. The flow is
// never changed: where the agent goes in the pipeline is the person's call.
package hub

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	defaults "github.com/AaronDeluna/pipespec/agents"
	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/scaffold"
)

// SourceDefault marks an agent that came from the built-in catalog.
const SourceDefault = "default"

// Entry is one agent as the hub shows it.
type Entry struct {
	Name        string
	Description string
	Default     bool   // from the built-in catalog
	Connected   bool   // this very agent is in the project
	Taken       bool   // the name is used by another agent of the project
	Source      string // source: of the connected agent
}

// List returns the default agents first, then the project's other agents.
func List(p *flow.Project) []Entry {
	var out []Entry
	seen := map[string]bool{}
	for _, a := range defaults.Catalog {
		e := Entry{Name: a.Name, Description: a.Description, Default: true}
		if def, ok := p.Config.Agents[a.Name]; ok {
			e.Source = def.Source
			e.Connected = def.Source == SourceDefault
			e.Taken = !e.Connected
		} else if dirExists(agentDir(p, a.Name)) {
			e.Taken = true
		}
		seen[a.Name] = true
		out = append(out, e)
	}
	for _, name := range p.Config.AgentNames() {
		if seen[name] {
			continue
		}
		def := p.Config.Agents[name]
		out = append(out, Entry{Name: name, Description: def.Description, Connected: true, Source: def.Source})
	}
	return out
}

// ErrTaken means the project already has an agent with this name.
var ErrTaken = errors.New("the project already has an agent with this name")

// ConnectDefault connects a default agent. With replace, an agent of the same
// name is removed first; without it, ErrTaken is returned.
func ConnectDefault(p *flow.Project, name string, replace bool) error {
	var desc string
	for _, a := range defaults.Catalog {
		if a.Name == name {
			desc = a.Description
		}
	}
	if desc == "" {
		return fmt.Errorf("no default agent %q, available: %s", name, strings.Join(DefaultNames(), ", "))
	}
	sub, err := fs.Sub(defaults.FS, name)
	if err != nil {
		return err
	}
	return connect(p, name, desc, SourceDefault, sub, replace)
}

// DefaultNames lists the default agents.
func DefaultNames() []string {
	var names []string
	for _, a := range defaults.Catalog {
		names = append(names, a.Name)
	}
	return names
}

func connect(p *flow.Project, name, desc, source string, files fs.FS, replace bool) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("invalid agent name %q", name)
	}
	dir := agentDir(p, name)
	_, inConfig := p.Config.Agents[name]
	if inConfig || dirExists(dir) {
		if !replace {
			return fmt.Errorf("%w: %s", ErrTaken, name)
		}
		if err := remove(p, name); err != nil { // the name stays, so the flow stays valid
			return err
		}
	}
	if err := copyFS(files, dir); err != nil {
		os.RemoveAll(dir)
		return err
	}
	cur, _ := scaffold.Current(p)
	if _, err := scaffold.WriteAgentConfig(dir, p.Config.RuntimeOf(name), cur.Lang, cur.Model); err != nil {
		os.RemoveAll(dir)
		return err
	}
	fields := [][2]string{{"description", desc}, {"source", source}}
	if err := editConfig(p, func(cfg []byte) ([]byte, error) { return addAgent(cfg, name, fields) }); err != nil {
		os.RemoveAll(dir)
		return err
	}
	return nil
}

// Disconnect removes an agent: its entry in `agents:` and its folder. It
// refuses while the flow still uses the agent. force allows removing an
// agent of your own (one without source:).
func Disconnect(p *flow.Project, name string, force bool) error {
	def, inConfig := p.Config.Agents[name]
	if inConfig && def.Source == "" && !force {
		return fmt.Errorf("%s is your own agent, not one from the hub: remove it by hand", name)
	}
	if inConfig && usedInFlow(p.Config, name) {
		return fmt.Errorf("the flow uses %s: remove it from flows in pipespec.yaml first", name)
	}
	return remove(p, name)
}

// remove deletes the agent's entry and folder without any checks.
func remove(p *flow.Project, name string) error {
	if _, inConfig := p.Config.Agents[name]; inConfig {
		if err := editConfig(p, func(cfg []byte) ([]byte, error) { return removeAgent(cfg, name) }); err != nil {
			return err
		}
	}
	return os.RemoveAll(agentDir(p, name))
}

// SetModel changes the model of one agent in its native config.
func SetModel(p *flow.Project, name, model string) error {
	cur, _ := scaffold.Current(p)
	_, err := scaffold.WriteAgentConfig(agentDir(p, name), p.Config.RuntimeOf(name), cur.Lang, model)
	return err
}

// Model returns the model of one agent, "" for the CLI default.
func Model(p *flow.Project, name string) string {
	return scaffold.ReadModel(agentDir(p, name), p.Config.RuntimeOf(name))
}

func usedInFlow(c *flow.Config, name string) bool {
	if c.Flows == nil {
		return false
	}
	for _, s := range c.Flows.Pipeline {
		if s.Agent == name || s.OnFail == name {
			return true
		}
	}
	if o := c.Flows.Orchestrated; o != nil {
		if o.Orchestrator == name {
			return true
		}
		for _, d := range o.Delegates {
			if d == name {
				return true
			}
		}
	}
	return false
}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func agentDir(p *flow.Project, name string) string {
	return filepath.Join(p.Dir, flow.AgentsDir, name)
}

func dirExists(dir string) bool {
	fi, err := os.Stat(dir)
	return err == nil && fi.IsDir()
}

// copyFS copies every file of src into dir, keeping the executable bit.
func copyFS(src fs.FS, dir string) error {
	return fs.WalkDir(src, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dest := filepath.Join(dir, filepath.FromSlash(path))
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return os.MkdirAll(dest, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil // no symlinks: they could point outside the agent
		}
		data, err := fs.ReadFile(src, path)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if info, err := d.Info(); err == nil && info.Mode()&0o111 != 0 {
			mode = 0o755
		}
		return os.WriteFile(dest, data, mode)
	})
}

// editConfig changes pipespec.yaml, checks that it still parses, and reloads
// the project config.
func editConfig(p *flow.Project, change func([]byte) ([]byte, error)) error {
	file := filepath.Join(p.Dir, flow.ConfigFile)
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	next, err := change(data)
	if err != nil {
		return err
	}
	cfg, err := flow.Parse(next)
	if err != nil {
		return fmt.Errorf("pipespec.yaml would not parse after the change, nothing changed: %w", err)
	}
	if err := os.WriteFile(file, next, 0o644); err != nil {
		return err
	}
	p.Config = cfg
	return nil
}

var agentsKey = regexp.MustCompile(`^agents:\s*(\{\s*\})?\s*(#.*)?$`)

// addAgent puts an entry at the end of the `agents:` block, keeping the
// rest of the file (comments, order) as it is. Empty fields are left out.
func addAgent(cfg []byte, name string, fields [][2]string) ([]byte, error) {
	entry := "  " + name + ":\n"
	for _, f := range fields {
		if f[1] != "" {
			entry += fmt.Sprintf("    %s: %s\n", f[0], scalar(f[1]))
		}
	}
	if !strings.Contains(entry, "\n    ") {
		entry = "  " + name + ": {}\n"
	}
	lines := strings.SplitAfter(string(cfg), "\n")
	start := -1
	for i, l := range lines {
		if agentsKey.MatchString(strings.TrimRight(l, "\r\n")) {
			start = i
			break
		}
	}
	if start < 0 {
		if strings.Contains(string(cfg), "\nagents:") || strings.HasPrefix(string(cfg), "agents:") {
			return nil, errors.New("cannot add the agent: write `agents:` as a block in pipespec.yaml")
		}
		out := bytes.TrimRight(cfg, "\n")
		return append(out, []byte("\n\nagents:\n"+entry)...), nil
	}
	lines[start] = "agents:\n"
	end := start + 1 // after the last line that belongs to the block
	for i := start + 1; i < len(lines); i++ {
		l := strings.TrimRight(lines[i], "\r\n")
		if strings.TrimSpace(l) == "" {
			continue
		}
		if l[0] != ' ' && l[0] != '\t' {
			break // the next top-level key or comment
		}
		end = i + 1
	}
	if end > 0 && !strings.HasSuffix(lines[end-1], "\n") {
		lines[end-1] += "\n"
	}
	out := strings.Join(lines[:end], "") + entry + strings.Join(lines[end:], "")
	return []byte(out), nil
}

// removeAgent deletes the entry of one agent from the `agents:` block.
func removeAgent(cfg []byte, name string) ([]byte, error) {
	lines := strings.SplitAfter(string(cfg), "\n")
	inAgents := false
	for i := 0; i < len(lines); i++ {
		l := strings.TrimRight(lines[i], "\r\n")
		if agentsKey.MatchString(l) {
			inAgents = true
			continue
		}
		if !inAgents || l == "" {
			continue
		}
		if l[0] != ' ' && l[0] != '\t' && !strings.HasPrefix(l, "#") {
			break
		}
		trimmed := strings.TrimLeft(l, " ")
		indent := len(l) - len(trimmed)
		if !strings.HasPrefix(trimmed, name+":") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(trimmed, name+":"))
		if rest != "" && !strings.HasPrefix(rest, "{") && !strings.HasPrefix(rest, "#") {
			continue
		}
		j := i + 1
		for ; j < len(lines); j++ {
			n := strings.TrimRight(lines[j], "\r\n")
			if strings.TrimSpace(n) == "" {
				break
			}
			if len(n)-len(strings.TrimLeft(n, " ")) <= indent {
				break
			}
		}
		return []byte(strings.Join(lines[:i], "") + strings.Join(lines[j:], "")), nil
	}
	return nil, fmt.Errorf("cannot find %s under agents: in pipespec.yaml, remove it by hand", name)
}

// scalar writes a YAML-safe one-line string.
func scalar(s string) string {
	b, _ := yaml.Marshal(strings.ReplaceAll(s, "\n", " "))
	return strings.TrimRight(string(b), "\n")
}
