// Package agent describes an agent package: a folder under pipespec/agents/
// with AGENT.md and the native config of its CLI.
//
// PipeSpec interprets only AGENT.md and skills/<name>/SKILL.md. Everything
// else belongs to the agent's CLI, and the runtime adapter decides how to
// mount it.
package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// InstructionsFile holds the role and instructions of an agent.
const InstructionsFile = "AGENT.md"

// Agent is one agent of a project, resolved from pipespec.yaml and its folder.
type Agent struct {
	Name        string
	Dir         string // absolute path to pipespec/agents/<name>; empty for ad-hoc runs such as a judge
	Runtime     string
	Description string
}

// InstructionsPath returns the path to AGENT.md, or "" if the agent has no folder.
func (a Agent) InstructionsPath() string {
	if a.Dir == "" {
		return ""
	}
	return filepath.Join(a.Dir, InstructionsFile)
}

// Instructions returns the content of AGENT.md followed by the index of the
// agent's skills. A missing AGENT.md is not an error: the agent then runs
// with the runner prompt and its skills only.
func (a Agent) Instructions() (string, error) {
	p := a.InstructionsPath()
	if p == "" {
		return "", nil
	}
	data, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	skills, err := a.Skills()
	if err != nil {
		return "", err
	}
	return string(data) + SkillsIndex(skills), nil
}

// SkillsDir holds the agent's skills, one folder with a SKILL.md each.
const SkillsDir = "skills"

// Skill is one skill of an agent: skills/<name>/SKILL.md with a name and a
// description in its front matter.
type Skill struct {
	Name        string
	Description string
	Path        string // absolute path to SKILL.md
}

// Skills lists the agent's skills, sorted by name. A folder without SKILL.md
// is skipped; a SKILL.md without a description is an error, because the
// agent could not tell when to use it.
func (a Agent) Skills() ([]Skill, error) {
	if a.Dir == "" {
		return nil, nil
	}
	dirs, err := ListDirs(filepath.Join(a.Dir, SkillsDir))
	if err != nil {
		return nil, err
	}
	var out []Skill
	for _, d := range dirs {
		p := filepath.Join(a.Dir, SkillsDir, d, "SKILL.md")
		data, err := os.ReadFile(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		meta := frontMatter(string(data))
		s := Skill{Name: meta["name"], Description: meta["description"], Path: p}
		if s.Name == "" {
			s.Name = d
		}
		if s.Description == "" {
			return nil, fmt.Errorf("agent %s: %s has no description in its front matter", a.Name, filepath.Join(SkillsDir, d, "SKILL.md"))
		}
		out = append(out, s)
	}
	return out, nil
}

// SkillsIndex is the section appended to the instructions: what skills the
// agent has, when to use each, and where to read it. The agent reads a skill
// only when it needs it, so a long skill costs nothing until then.
func SkillsIndex(skills []Skill) string {
	if len(skills) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n## Skills\n\n")
	b.WriteString("You have these skills. Before a step that a skill's description matches, read its SKILL.md in full and follow it; read the files it links to when it says so. Your instructions above win over a skill when they conflict. Nobody answers questions during your stage: where a skill says to ask your human partner, decide yourself and note it in handoff.md.\n\n")
	for _, s := range skills {
		fmt.Fprintf(&b, "- **%s** (%s): %s\n", s.Name, s.Path, strings.Join(strings.Fields(s.Description), " "))
	}
	return b.String()
}

// frontMatter reads the "key: value" lines between the leading --- lines.
func frontMatter(s string) map[string]string {
	meta := map[string]string{}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return meta
	}
	end := strings.Index(s[4:], "\n---")
	if end < 0 {
		return meta
	}
	for _, line := range strings.Split(s[4:4+end], "\n") {
		k, v, ok := strings.Cut(line, ":")
		if ok && !strings.HasPrefix(line, " ") {
			meta[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return meta
}

// ListDirs returns the names of agent folders in agentsDir, sorted.
// Hidden folders are skipped.
func ListDirs(agentsDir string) ([]string, error) {
	entries, err := os.ReadDir(agentsDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && e.Name()[0] != '.' {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}
