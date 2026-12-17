package flow

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/AaronDeluna/pipespec/internal/agent"
)

// Folder and file names inside the user's project.
const (
	DirName    = "pipespec"
	ConfigFile = "pipespec.yaml"
	AgentsDir  = "agents"
	TasksDir   = "tasks"
)

// ErrNoProject means there is no pipespec/pipespec.yaml in the folder or above.
var ErrNoProject = errors.New("pipespec/pipespec.yaml not found: run `pipespec init`")

// Project is a user project with a pipespec/ folder.
type Project struct {
	Root   string // the project root, the folder that contains pipespec/
	Dir    string // Root/pipespec
	Config *Config
}

// Find walks up from start and returns the first folder that has
// pipespec/pipespec.yaml.
func Find(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, DirName, ConfigFile)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNoProject
		}
		dir = parent
	}
}

// Load reads pipespec.yaml of the project at root.
func Load(root string) (*Project, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	p := &Project{Root: root, Dir: filepath.Join(root, DirName)}
	data, err := os.ReadFile(filepath.Join(p.Dir, ConfigFile))
	if err != nil {
		return nil, err
	}
	p.Config, err = Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	return p, nil
}

// Agent returns an agent of the project with its folder and runtime resolved.
func (p *Project) Agent(name string) agent.Agent {
	return agent.Agent{
		Name:        name,
		Dir:         filepath.Join(p.Dir, AgentsDir, name),
		Runtime:     p.Config.RuntimeOf(name),
		Description: p.Config.Agents[name].Description,
	}
}

// TasksDir returns pipespec/tasks.
func (p *Project) TasksDir() string { return filepath.Join(p.Dir, TasksDir) }

// OpenSpecDir returns the connected OpenSpec folder, or "" when OpenSpec is
// not connected in pipespec.yaml.
func (p *Project) OpenSpecDir() string {
	if p.Config.OpenSpec == "" {
		return ""
	}
	if filepath.IsAbs(p.Config.OpenSpec) {
		return p.Config.OpenSpec
	}
	return filepath.Join(p.Root, filepath.FromSlash(p.Config.OpenSpec))
}
