// Package scaffold creates the pipespec/ folder for `pipespec init`.
// Templates are embedded into the binary, so init works without network.
package scaffold

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/template"
)

//go:embed all:templates
var templates embed.FS

// Runtimes init can generate agent folders for.
var Runtimes = []string{"claude", "codex", "script"}

// exampleAgents are the agents of the example flow.
var exampleAgents = []string{"analyst", "developer", "reviewer"}

// Init creates dir (usually <project>/pipespec) with an example flow for the
// given runtime. It refuses to touch an existing pipespec.yaml.
func Init(dir, runtime string) ([]string, error) {
	if !known(runtime) {
		return nil, fmt.Errorf("неизвестный runtime %q, доступны: %s", runtime, strings.Join(Runtimes, ", "))
	}
	if _, err := os.Stat(filepath.Join(dir, "pipespec.yaml")); err == nil {
		return nil, fmt.Errorf("%s уже существует", filepath.Join(dir, "pipespec.yaml"))
	}

	var created []string
	write := func(rel string, data []byte, mode os.FileMode) error {
		dest := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dest, data, mode); err != nil {
			return err
		}
		created = append(created, filepath.ToSlash(filepath.Join(filepath.Base(dir), rel)))
		return nil
	}

	// pipespec.yaml
	tmpl, err := template.ParseFS(templates, "templates/pipespec.yaml.tmpl")
	if err != nil {
		return nil, err
	}
	var cfg bytes.Buffer
	if err := tmpl.Execute(&cfg, map[string]string{"Runtime": runtime}); err != nil {
		return nil, err
	}
	if err := write("pipespec.yaml", cfg.Bytes(), 0o644); err != nil {
		return nil, err
	}

	// Shared files: AGENT.md of each agent and checklists.
	err = fs.WalkDir(templates, "templates", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(p, "templates/")
		if strings.HasPrefix(rel, "runtime/") || strings.HasSuffix(rel, ".tmpl") {
			return nil
		}
		data, err := templates.ReadFile(p)
		if err != nil {
			return err
		}
		return write(rel, data, 0o644)
	})
	if err != nil {
		return nil, err
	}

	// Runtime files and empty skill folders in every agent.
	runtimeDir := path.Join("templates/runtime", runtime)
	entries, err := templates.ReadDir(runtimeDir)
	if err != nil {
		return nil, err
	}
	for _, a := range exampleAgents {
		for _, e := range entries {
			data, err := templates.ReadFile(path.Join(runtimeDir, e.Name()))
			if err != nil {
				return nil, err
			}
			mode := os.FileMode(0o644)
			if e.Name() == "run" {
				mode = 0o755
			}
			if err := write(path.Join("agents", a, e.Name()), data, mode); err != nil {
				return nil, err
			}
		}
		if runtime != "script" {
			for _, sub := range []string{"skills", "subagents"} {
				if err := write(path.Join("agents", a, sub, ".gitkeep"), nil, 0o644); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := write("tasks/.gitkeep", nil, 0o644); err != nil {
		return nil, err
	}
	return created, nil
}

func known(runtime string) bool {
	for _, r := range Runtimes {
		if r == runtime {
			return true
		}
	}
	return false
}
