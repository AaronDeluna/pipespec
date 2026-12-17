package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/flow"
)

func TestApplySettings(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, flow.DirName)
	if _, err := Init(dir, Options{Lang: "en", Runtime: "codex", Model: "gpt-6-luna"}); err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string { b, _ := os.ReadFile(filepath.Join(dir, rel)); return string(b) }
	os.WriteFile(filepath.Join(dir, "agents/developer/AGENT.md"), []byte("# my own rules\n"), 0o644)

	p, _ := flow.Load(root)
	cur, mixed := Current(p)
	if cur != (Settings{Lang: "en", Runtime: "codex", Model: "gpt-6-luna"}) || mixed {
		t.Fatalf("current = %+v mixed=%v", cur, mixed)
	}

	// Another model on the same CLI.
	if _, err := Apply(p, cur, Settings{Lang: "en", Runtime: "codex", Model: "gpt-6.2-sol"}); err != nil {
		t.Fatal(err)
	}
	if got := read("agents/analyst/config.toml"); !strings.Contains(got, "\nmodel = \"gpt-6.2-sol\"") || strings.Count(got, "model =") != 1 {
		t.Errorf("config.toml:\n%s", got)
	}

	// Another language and CLI.
	p, _ = flow.Load(root)
	cur, _ = Current(p)
	done, err := Apply(p, cur, Settings{Lang: "ru", Runtime: "claude", Model: "opus"})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(strings.Join(done, "\n"))
	cfg := read("pipespec.yaml")
	for _, want := range []string{"runtime: claude\nlang: ru\n", "description: Разбирает задачу и пишет план", "# Конфиг PipeSpec"} {
		if !strings.Contains(cfg, want) {
			t.Errorf("pipespec.yaml should contain %q:\n%s", want, cfg)
		}
	}
	if !strings.Contains(read("agents/analyst/AGENT.md"), "# Аналитик") {
		t.Error("untouched AGENT.md should be translated")
	}
	if read("agents/developer/AGENT.md") != "# my own rules\n" {
		t.Error("an edited AGENT.md must be kept")
	}
	if !strings.Contains(read("agents/reviewer/settings.json"), `"model": "opus"`) {
		t.Errorf("settings.json:\n%s", read("agents/reviewer/settings.json"))
	}

	p, err = flow.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if issues := flow.Validate(p, adapter.Has); flow.HasErrors(issues) {
		t.Fatalf("after settings the flow is invalid: %v", issues)
	}
	if cur, _ := Current(p); cur != (Settings{Lang: "ru", Runtime: "claude", Model: "opus"}) {
		t.Errorf("current after apply = %+v", cur)
	}
}

func TestOpenSpecLine(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, flow.DirName)
	os.MkdirAll(filepath.Join(root, "openspec", "changes"), 0o755)
	if _, err := Init(dir, Options{Lang: "ru", Runtime: "codex", OpenSpec: "openspec"}); err != nil {
		t.Fatal(err)
	}
	p, err := flow.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if p.Config.OpenSpec != "openspec" || p.OpenSpecDir() != filepath.Join(root, "openspec") {
		t.Fatalf("openspec = %q", p.Config.OpenSpec)
	}
	cur, _ := Current(p)
	if cur.OpenSpec != "openspec" {
		t.Fatalf("current = %+v", cur)
	}

	// Language change translates the comment and keeps the line.
	en := cur
	en.Lang = "en"
	if _, err := Apply(p, cur, en); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, flow.ConfigFile))
	if !strings.Contains(string(cfg), OpenSpecLine("en", "openspec")) || strings.Count(string(cfg), "openspec:") != 1 {
		t.Fatalf("after lang change:\n%s", cfg)
	}

	// Disconnect, then connect another folder.
	p, _ = flow.Load(root)
	off := en
	off.OpenSpec = ""
	if _, err := Apply(p, en, off); err != nil {
		t.Fatal(err)
	}
	p, _ = flow.Load(root)
	if p.Config.OpenSpec != "" {
		t.Fatal("openspec still connected")
	}
	on := off
	on.OpenSpec = "docs/openspec"
	if _, err := Apply(p, off, on); err != nil {
		t.Fatal(err)
	}
	p, _ = flow.Load(root)
	if p.Config.OpenSpec != "docs/openspec" {
		t.Fatalf("openspec = %q", p.Config.OpenSpec)
	}
	issues := flow.Validate(p, adapter.Has)
	if !flow.HasErrors(issues) {
		t.Fatal("a missing OpenSpec folder must be an error")
	}
}
