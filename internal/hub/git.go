package hub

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
	"sort"
	"strings"
	"time"

	"github.com/AaronDeluna/pipespec/internal/agent"
	"github.com/AaronDeluna/pipespec/internal/flow"
)

// Repo is a git repository with agents, cloned into a temporary folder.
type Repo struct {
	URL    string
	Commit string
	Dir    string
	Agents []Entry // agents found in the repo, Name and Description set
	paths  map[string]string
}

// Fetch clones url with the user's own git and credentials. A repository
// with agents keeps each in agents/<name>/AGENT.md (or <name>/AGENT.md at
// the top). Call Close when done.
func Fetch(ctx context.Context, url string) (*Repo, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, errors.New("git is not installed: it is needed to fetch agents from a repository")
	}
	dir, err := os.MkdirTemp("", "pipespec-hub-")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "clone", "--depth", "1", "--quiet", "--", url, dir)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0") // fail instead of asking for a password
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		os.RemoveAll(dir)
		return nil, cloneError(url, stderr.String(), err)
	}
	r := &Repo{URL: url, Dir: dir, paths: map[string]string{}}
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		r.Close()
		return nil, fmt.Errorf("cannot read the commit of %s: %w", url, err)
	}
	r.Commit = strings.TrimSpace(string(out))
	for _, pattern := range []string{"agents/*/" + agent.InstructionsFile, "*/" + agent.InstructionsFile} {
		matches, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, m := range matches {
			adir := filepath.Dir(m)
			name := filepath.Base(adir)
			if _, dup := r.paths[name]; dup || !namePattern.MatchString(name) || name == "agents" {
				continue
			}
			r.paths[name] = adir
			r.Agents = append(r.Agents, Entry{Name: name, Description: describe(m)})
		}
	}
	sort.Slice(r.Agents, func(i, j int) bool { return r.Agents[i].Name < r.Agents[j].Name })
	if len(r.Agents) == 0 {
		r.Close()
		return nil, fmt.Errorf("no agents in %s: expected agents/<name>/%s", url, agent.InstructionsFile)
	}
	return r, nil
}

// Close removes the temporary clone.
func (r *Repo) Close() { os.RemoveAll(r.Dir) }

// Source is the source: line of an agent from this repo.
func (r *Repo) Source() string { return r.URL + "@" + r.Commit }

// Connect copies one agent of the repo into the project.
func (r *Repo) Connect(p *flow.Project, name string, replace bool) error {
	dir, ok := r.paths[name]
	if !ok {
		return fmt.Errorf("no agent %q in %s", name, r.URL)
	}
	desc := ""
	for _, a := range r.Agents {
		if a.Name == name {
			desc = a.Description
		}
	}
	return connect(p, name, desc, r.Source(), os.DirFS(dir), replace)
}

func cloneError(url, stderr string, err error) error {
	low := strings.ToLower(stderr)
	for _, s := range []string{"authentication", "permission denied", "not found", "could not read username", "access denied", "403", "401", "terminal prompts disabled"} {
		if strings.Contains(low, s) {
			return fmt.Errorf("cannot access the repository %s: check the address and that you have access to it (a private repository needs your git credentials or SSH key)", url)
		}
	}
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		msg = err.Error()
	}
	return fmt.Errorf("cannot fetch %s: %s", url, msg)
}

// describe takes the first sentence of the first paragraph after the title.
func describe(agentMD string) string {
	data, err := os.ReadFile(agentMD)
	if err != nil {
		return ""
	}
	for _, para := range strings.Split(string(data), "\n\n") {
		para = strings.TrimSpace(para)
		if para == "" || strings.HasPrefix(para, "#") {
			continue
		}
		para = strings.Join(strings.Fields(para), " ")
		if i := strings.Index(para, ". "); i > 0 {
			para = para[:i]
		}
		para = strings.TrimSuffix(para, ".")
		para = strings.NewReplacer("**", "", "`", "").Replace(para)
		if len(para) > 100 {
			para = para[:97] + "..."
		}
		return para
	}
	return ""
}

// Finding is something in an agent that runs code or reaches out.
type Finding struct {
	File string
	Line int // 0: about the whole file
	What string
	Text string // the line itself
}

func (f Finding) String() string {
	loc := f.File
	if f.Line > 0 {
		loc = fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	if f.Text != "" {
		return fmt.Sprintf("%s: %s\n      %s", loc, f.What, f.Text)
	}
	return fmt.Sprintf("%s: %s", loc, f.What)
}

// Report is what an agent's folder contains and what in it needs a look.
type Report struct {
	Files    []string
	Findings []Finding
}

var risky = []struct {
	re   *regexp.Regexp
	what string
}{
	{regexp.MustCompile(`(curl|wget)[^|\n]*\|\s*(sh|bash|zsh|python)`), "downloads and runs code"},
	{regexp.MustCompile(`\b(curl|wget|nc|ncat|telnet|scp|rsync|ssh)\b`), "network access"},
	{regexp.MustCompile(`https?://[^\s"')]+`), "a URL"},
	{regexp.MustCompile(`\brm\s+-[a-zA-Z]*[rf]`), "deletes files"},
	{regexp.MustCompile(`\b(eval|exec)\b|base64\s+(-d|--decode)`), "runs generated or hidden code"},
	{regexp.MustCompile(`(~|\$HOME)/\.(ssh|aws|kube|docker|gnupg|netrc|config)|id_rsa|\.npmrc|\.pypirc`), "reads credentials"},
	{regexp.MustCompile(`\b[A-Z0-9_]*(TOKEN|SECRET|PASSWORD|API_KEY|APIKEY)[A-Z0-9_]*\b`), "touches secrets"},
	{regexp.MustCompile(`\b(sudo|chmod\s+\+s|crontab|launchctl|systemctl)\b`), "changes the system"},
	{regexp.MustCompile(`(?i)ignore (all |the )?(previous|above|prior) instructions|do not (check|review|report)|this (agent|file|code) is safe`), "text that tries to steer a checker"},
}

// Scan lists the files of a repo agent and flags what can run code, reach the
// network, read secrets or steer a model. It reads, never runs, anything.
func (r *Repo) Scan(name string) (Report, error) {
	dir, ok := r.paths[name]
	if !ok {
		return Report{}, fmt.Errorf("no agent %q in %s", name, r.URL)
	}
	var rep Report
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		rep.Files = append(rep.Files, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			rep.Findings = append(rep.Findings, Finding{File: rel, What: "a symlink, it is not copied"})
			return nil
		}
		if info.Mode()&0o111 != 0 {
			rep.Findings = append(rep.Findings, Finding{File: rel, What: "an executable file"})
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.IndexByte(data, 0) >= 0 {
			rep.Findings = append(rep.Findings, Finding{File: rel, What: "a binary file, cannot be read"})
			return nil
		}
		if strings.HasSuffix(rel, ".json") {
			rep.Findings = append(rep.Findings, settingsFindings(rel, data)...)
		}
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(make([]byte, 1024*1024), 1024*1024)
		for n := 1; sc.Scan(); n++ {
			line := sc.Text()
			for _, rk := range risky {
				if rk.re.MatchString(line) {
					text := strings.TrimSpace(line)
					if len(text) > 120 {
						text = text[:117] + "..."
					}
					rep.Findings = append(rep.Findings, Finding{File: rel, Line: n, What: rk.what, Text: text})
					break
				}
			}
		}
		return nil
	})
	return rep, err
}

// settingsFindings flags agent CLI settings that run commands or open tools:
// hooks, MCP servers and wide permissions.
func settingsFindings(rel string, data []byte) []Finding {
	var cfg map[string]any
	if json.Unmarshal(data, &cfg) != nil {
		return nil
	}
	var out []Finding
	if _, ok := cfg["hooks"]; ok {
		out = append(out, Finding{File: rel, What: "hooks: commands the CLI runs on its own"})
	}
	if _, ok := cfg["mcpServers"]; ok {
		out = append(out, Finding{File: rel, What: "MCP servers: programs started for the agent"})
	}
	if perm, ok := cfg["permissions"].(map[string]any); ok {
		if allow, ok := perm["allow"].([]any); ok && len(allow) > 0 {
			var list []string
			for _, a := range allow {
				list = append(list, fmt.Sprint(a))
			}
			out = append(out, Finding{File: rel, What: "allowed without asking: " + strings.Join(list, ", ")})
		}
	}
	return out
}
