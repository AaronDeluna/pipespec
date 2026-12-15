package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/flow"
)

func TestInitProducesValidFlow(t *testing.T) {
	for _, lang := range Languages {
		for _, rt := range Runtimes {
			t.Run(lang+"/"+rt, func(t *testing.T) {
				root := t.TempDir()
				dir := filepath.Join(root, flow.DirName)
				if _, err := Init(dir, Options{Lang: lang, Runtime: rt, Model: "m-1"}); err != nil {
					t.Fatal(err)
				}
				p, err := flow.Load(root)
				if err != nil {
					t.Fatal(err)
				}
				if issues := flow.Validate(p, adapter.Has); flow.HasErrors(issues) {
					t.Fatalf("init made an invalid flow: %v", issues)
				}
				if _, err := Init(dir, Options{Lang: lang, Runtime: rt}); err == nil {
					t.Error("second init must refuse to overwrite")
				}
			})
		}
	}
}

func TestInitWritesModelAndLanguage(t *testing.T) {
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }

	dir := filepath.Join(t.TempDir(), flow.DirName)
	Init(dir, Options{Lang: "ru", Runtime: "codex", Model: "gpt-6-luna"})
	if got := read(filepath.Join(dir, "agents/developer/config.toml")); !strings.Contains(got, "\nmodel = \"gpt-6-luna\"") {
		t.Errorf("codex config.toml:\n%s", got)
	}
	if got := read(filepath.Join(dir, "agents/analyst/AGENT.md")); !strings.Contains(got, "# Аналитик") {
		t.Errorf("AGENT.md must be in Russian:\n%s", got)
	}

	dir = filepath.Join(t.TempDir(), flow.DirName)
	Init(dir, Options{Runtime: "claude"})
	if got := read(filepath.Join(dir, "agents/analyst/settings.json")); strings.Contains(got, "model") {
		t.Errorf("no model chosen: keep the CLI default\n%s", got)
	}
}

func TestInitEmpty(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, flow.DirName)
	created, err := Init(dir, Options{Lang: "en", Runtime: "claude", Model: "opus", Empty: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 1 {
		t.Errorf("empty init should create only pipespec.yaml, got %v", created)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, "pipespec.yaml"))
	if !strings.Contains(string(cfg), `"model": "opus"`) {
		t.Errorf("the model hint is missing:\n%s", cfg)
	}
	p, err := flow.Load(root)
	if err != nil {
		t.Fatalf("an empty config must load: %v", err)
	}
	if issues := flow.Validate(p, adapter.Has); !flow.HasErrors(issues) {
		t.Error("an empty flow is not runnable, validate should say so")
	}
}
