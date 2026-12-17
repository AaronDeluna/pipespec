package hub

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/scaffold"
)

func TestCreate(t *testing.T) {
	p := initProject(t, scaffold.Options{Lang: "en", Runtime: "claude", Model: "sonnet"})

	// Empty layout on the project's runtime, at the end of the pipeline.
	done, err := Create(p, NewAgent{Name: "test-writer", Description: "Writes unit tests.", AddToFlow: true})
	if err != nil {
		t.Fatal(err)
	}
	md, _ := os.ReadFile(filepath.Join(p.Dir, "agents/test-writer/AGENT.md"))
	if !strings.HasPrefix(string(md), "# Test writer\n\nWrites unit tests. You do not") || !strings.Contains(string(md), "## Done when") {
		t.Fatalf("AGENT.md:\n%s", md)
	}
	if m := Model(p, "test-writer"); m != "" {
		t.Fatalf("model = %q, want the CLI default", m)
	}
	steps := p.Config.Flows.Pipeline
	if steps[len(steps)-1].Agent != "test-writer" || p.Config.Agents["test-writer"].Runtime != "" || p.Config.Agents["test-writer"].Source != "" {
		t.Fatalf("config: %+v, steps %d, done %v", p.Config.Agents["test-writer"], len(steps), done)
	}
	if issues := flow.Validate(p, adapter.Has); flow.HasErrors(issues) {
		t.Fatalf("invalid: %v", issues)
	}

	// From a default agent, on the api runtime.
	_, err = Create(p, NewAgent{Name: "checker", Description: "Checks", Runtime: "api", Model: "corp-pro", From: "verifier",
		API: scaffold.API{BaseURL: "https://llm.corp/v1", KeyEnv: "CORP_KEY", Tools: []string{"read"}}})
	if err != nil {
		t.Fatal(err)
	}
	md, _ = os.ReadFile(filepath.Join(p.Dir, "agents/checker/AGENT.md"))
	if !strings.HasPrefix(string(md), "# Verifier") {
		t.Fatal("not copied from verifier")
	}
	var c adapter.APIConfig
	data, _ := os.ReadFile(filepath.Join(p.Dir, "agents/checker/api.json"))
	json.Unmarshal(data, &c)
	if c.BaseURL != "https://llm.corp/v1" || c.Model != "corp-pro" || c.APIKeyEnv != "CORP_KEY" || strings.Join(c.Tools, ",") != "read" {
		t.Fatalf("api.json = %s", data)
	}
	if strings.Contains(string(data), "secret") || p.Config.Agents["checker"].Runtime != "api" {
		t.Fatalf("config: %+v", p.Config.Agents["checker"])
	}

	// A second api agent reuses the endpoint; the model can be changed.
	if _, err := Create(p, NewAgent{Name: "second", Runtime: "api"}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(p.Dir, "agents/second/api.json"))
	if !strings.Contains(string(data), "https://llm.corp/v1") || !strings.Contains(string(data), "CORP_KEY") {
		t.Fatalf("endpoint not reused: %s", data)
	}
	if err := SetModel(p, "second", "corp-lite"); err != nil || Model(p, "second") != "corp-lite" {
		t.Fatalf("set model: %v, %q", err, Model(p, "second"))
	}

	if _, err := Create(p, NewAgent{Name: "checker"}); err == nil {
		t.Fatal("created over an existing agent")
	}
	if _, err := Create(p, NewAgent{Name: "x", From: "nope"}); err == nil {
		t.Fatal("unknown default agent")
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "agents/x")); !os.IsNotExist(err) {
		t.Fatal("a failed create left a folder")
	}
}

func TestAppendStep(t *testing.T) {
	cfg := "flows:\n  pipeline:\n    - a:\n        gate: human\n    - b\n\n# end\n"
	out, err := appendStep([]byte(cfg), "c")
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "flows:\n  pipeline:\n    - a:\n        gate: human\n    - b\n    - c\n\n# end\n" {
		t.Fatalf("got %q", out)
	}
	if _, err := appendStep([]byte("flows:\n  orchestrated:\n    orchestrator: a\n"), "c"); err == nil {
		t.Fatal("appended to an orchestrated flow")
	}
}
