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
	"slices"
	"strings"
	"text/template"
)

//go:embed all:templates
var templates embed.FS

// Runtimes init can generate agent folders for.
var Runtimes = []string{"claude", "codex", "qwen", "gigacode", "script"}

// Languages of the generated texts: agent instructions, checklists, comments.
var Languages = []string{"en", "ru"}

// exampleAgents are the agents of the example flow.
var exampleAgents = []string{"analyst", "developer", "reviewer"}

// Options say what init generates.
type Options struct {
	Lang    string // en or ru
	Runtime string // claude, codex or script
	Model   string // written into each agent's native config; "" keeps the CLI default
	Empty   bool   // no example agents and flow, only a commented pipespec.yaml

	OpenSpec string // OpenSpec folder relative to the project root; "": not connected
}

// Init creates dir (usually <project>/pipespec). It refuses to touch an
// existing pipespec.yaml.
func Init(dir string, o Options) ([]string, error) {
	if o.Lang == "" {
		o.Lang = "en"
	}
	if !slices.Contains(Runtimes, o.Runtime) {
		return nil, fmt.Errorf("unknown runtime %q, available: %s", o.Runtime, strings.Join(Runtimes, ", "))
	}
	if !slices.Contains(Languages, o.Lang) {
		return nil, fmt.Errorf("unknown language %q, available: %s", o.Lang, strings.Join(Languages, ", "))
	}
	if o.Runtime == "script" {
		o.Model = "" // no LLM, no model
	}
	if _, err := os.Stat(filepath.Join(dir, "pipespec.yaml")); err == nil {
		return nil, fmt.Errorf("%s already exists", filepath.Join(dir, "pipespec.yaml"))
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
	data := map[string]any{
		"Runtime":   o.Runtime,
		"Lang":      o.Lang,
		"Model":     o.Model,
		"Ru":        o.Lang == "ru",
		"ModelHint": modelHint(o),
		"OpenSpec":  o.OpenSpec,
	}
	render := func(name string) ([]byte, error) {
		t, err := template.ParseFS(templates, name)
		if err != nil {
			return nil, err
		}
		var b bytes.Buffer
		err = t.Execute(&b, data)
		return b.Bytes(), err
	}

	langDir := path.Join("templates", o.Lang)
	if o.Empty {
		cfg, err := render(path.Join(langDir, "empty.yaml.tmpl"))
		if err != nil {
			return nil, err
		}
		if err := write("pipespec.yaml", cfg, 0o644); err != nil {
			return nil, err
		}
		for _, d := range []string{"agents", "tasks"} {
			if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
				return nil, err
			}
		}
		return created, nil
	}

	cfg, err := render(path.Join(langDir, "pipespec.yaml.tmpl"))
	if err != nil {
		return nil, err
	}
	if err := write("pipespec.yaml", cfg, 0o644); err != nil {
		return nil, err
	}

	// Texts in the chosen language: AGENT.md of each agent and checklists.
	err = fs.WalkDir(templates, langDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".tmpl") {
			return err
		}
		b, err := templates.ReadFile(p)
		if err != nil {
			return err
		}
		return write(strings.TrimPrefix(p, langDir+"/"), b, 0o644)
	})
	if err != nil {
		return nil, err
	}

	// The runtime's native config in every agent, with the chosen model.
	runtimeDir := path.Join("templates/runtime", o.Runtime)
	entries, err := templates.ReadDir(runtimeDir)
	if err != nil {
		return nil, err
	}
	for _, a := range exampleAgents {
		for _, e := range entries {
			name := e.Name()
			var b []byte
			if strings.HasSuffix(name, ".tmpl") {
				name = strings.TrimSuffix(name, ".tmpl")
				b, err = render(path.Join(runtimeDir, e.Name()))
			} else {
				b, err = templates.ReadFile(path.Join(runtimeDir, name))
			}
			if err != nil {
				return nil, err
			}
			mode := os.FileMode(0o644)
			if name == "run" {
				mode = 0o755
			}
			if err := write(path.Join("agents", a, name), b, mode); err != nil {
				return nil, err
			}
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "tasks"), 0o755); err != nil {
		return nil, err
	}
	return created, nil
}

// modelHint says where the model goes in an agent folder, for the empty config.
func modelHint(o Options) string {
	ru := o.Lang == "ru"
	switch o.Runtime {
	case "claude":
		if ru {
			return `Укажи её в agents/<имя>/settings.json: "model": "` + o.Model + `"`
		}
		return `Set it in agents/<name>/settings.json: "model": "` + o.Model + `"`
	case "codex":
		if ru {
			return `Укажи её в agents/<имя>/config.toml: model = "` + o.Model + `"`
		}
		return `Set it in agents/<name>/config.toml: model = "` + o.Model + `"`
	case "qwen", "gigacode":
		if ru {
			return `Укажи её в agents/<имя>/settings.json: {"model": {"name": "` + o.Model + `"}}`
		}
		return `Set it in agents/<name>/settings.json: {"model": {"name": "` + o.Model + `"}}`
	}
	return ""
}
