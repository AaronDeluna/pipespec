// Package agent describes an agent package: a folder under pipespec/agents/
// with AGENT.md, the native config of its CLI, skills and subagents.
//
// PipeSpec does not interpret the folder beyond AGENT.md. Everything else
// belongs to the agent's CLI, and the runtime adapter decides how to mount it.
package agent

import (
	"os"
	"path/filepath"
	"sort"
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

// Instructions returns the content of AGENT.md. A missing file is not an
// error: the agent then runs with the runner prompt only.
func (a Agent) Instructions() (string, error) {
	p := a.InstructionsPath()
	if p == "" {
		return "", nil
	}
	data, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return "", nil
	}
	return string(data), err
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
