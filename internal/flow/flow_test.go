package flow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParsePipeline(t *testing.T) {
	cfg, err := Parse([]byte(`
runtime: claude
agents:
  analyst: {description: a}
  developer: {description: d}
  reviewer: {description: r, runtime: codex}
flows:
  pipeline:
    - analyst
    - developer:
        gate: ./gradlew test
        retry: 3
        timeout: 30m
    - reviewer:
        gate: { judge: checklists/mr.md, runtime: claude }
        on_fail: developer
`))
	if err != nil {
		t.Fatal(err)
	}
	steps := cfg.Flows.Pipeline
	if len(steps) != 3 {
		t.Fatalf("want 3 steps, got %d", len(steps))
	}
	if steps[0].Agent != "analyst" || steps[0].Gate != nil {
		t.Errorf("short form: %+v", steps[0])
	}
	dev := steps[1]
	if dev.Gate.Kind != GateShell || dev.Gate.Command != "./gradlew test" || dev.Retry != 3 || dev.Timeout != 30*time.Minute {
		t.Errorf("developer: %+v %+v", dev, dev.Gate)
	}
	rev := steps[2]
	if rev.Gate.Kind != GateJudge || rev.Gate.Checklist != "checklists/mr.md" || rev.Gate.Runtime != "claude" || rev.OnFail != "developer" {
		t.Errorf("reviewer: %+v %+v", rev, rev.Gate)
	}
	if cfg.RuntimeOf("reviewer") != "codex" || cfg.RuntimeOf("analyst") != "claude" {
		t.Error("runtime override is not applied")
	}
}

func TestParseHumanGate(t *testing.T) {
	cfg, err := Parse([]byte("flows:\n  pipeline:\n    - a: {gate: human}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Flows.Pipeline[0].Gate.Kind != GateHuman {
		t.Error("gate: human must be a human gate")
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"unknown step key": "flows:\n  pipeline:\n    - a: {retries: 2}\n",
		"bad timeout":      "flows:\n  pipeline:\n    - a: {timeout: soon}\n",
		"two agents":       "flows:\n  pipeline:\n    - {a: null, b: null}\n",
		"unknown flow key": "flows:\n  steps: []\n",
		"bad gate block":   "flows:\n  pipeline:\n    - a: {gate: {shell: ls}}\n",
		"unknown top key":  "runtme: claude\n",
		"orchestrated key": "flows:\n  orchestrated: {lead: x}\n",
	}
	for name, src := range cases {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name   string
		config string
		dirs   []string
		want   []string // substrings of expected issues
	}{
		{
			name:   "ok",
			config: "runtime: fake\nagents: {a: {}, b: {}}\nflows:\n  pipeline:\n    - a: {gate: human}\n    - b: {gate: 'true', on_fail: a}\n",
			dirs:   []string{"a", "b"},
		},
		{
			name:   "both modes",
			config: "runtime: fake\nagents: {a: {}}\nflows:\n  pipeline: [a]\n  orchestrated: {orchestrator: a}\n",
			dirs:   []string{"a"},
			want:   []string{"both pipeline and orchestrated"},
		},
		{
			name:   "no flows",
			config: "runtime: fake\nagents: {a: {}}\n",
			dirs:   []string{"a"},
			want:   []string{"no flow defined"},
		},
		{
			name:   "empty flows",
			config: "runtime: fake\nagents: {a: {}}\nflows: {}\n",
			dirs:   []string{"a"},
			want:   []string{"neither pipeline nor orchestrated"},
		},
		{
			name:   "folder without config",
			config: "runtime: fake\nagents: {a: {}}\nflows:\n  pipeline: [{a: {gate: human}}]\n",
			dirs:   []string{"a", "tester"},
			want:   []string{"folder agents/tester exists"},
		},
		{
			name:   "config without folder",
			config: "runtime: fake\nagents: {a: {}, b: {}}\nflows:\n  pipeline: [{a: {gate: human}}]\n",
			dirs:   []string{"a"},
			want:   []string{"no agents/b folder"},
		},
		{
			name:   "unknown runtime and agent",
			config: "runtime: gigacode\nagents: {a: {}}\nflows:\n  pipeline: [{x: {gate: human}}]\n",
			dirs:   []string{"a"},
			want:   []string{`no adapter`, "agent x is not in agents"},
		},
		{
			name:   "bad on_fail",
			config: "runtime: fake\nagents: {a: {}, b: {}}\nflows:\n  pipeline:\n    - a: {gate: human, on_fail: z}\n    - b: {gate: human, on_fail: b}\n",
			dirs:   []string{"a", "b"},
			want:   []string{"points to z, but there is no such step", "points to itself"},
		},
		{
			name:   "warnings",
			config: "runtime: fake\nagents: {a: {}, b: {}}\nflows:\n  orchestrated: {orchestrator: a, delegates: [b]}\n",
			dirs:   []string{"a", "b"},
			want:   []string{"max_steps"},
		},
		{
			name:   "missing checklist",
			config: "runtime: fake\nagents: {a: {}}\nflows:\n  pipeline: [{a: {gate: {judge: checklists/none.md}}}]\n",
			dirs:   []string{"a"},
			want:   []string{"checklist checklists/none.md not found"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := project(t, c.config, c.dirs...)
			issues := Validate(p, func(rt string) bool { return rt == "fake" })
			var all []string
			for _, i := range issues {
				all = append(all, i.String())
			}
			text := strings.Join(all, "\n")
			if len(c.want) == 0 && HasErrors(issues) {
				t.Fatalf("want no errors, got:\n%s", text)
			}
			for _, w := range c.want {
				if !strings.Contains(text, w) {
					t.Errorf("want issue containing %q, got:\n%s", w, text)
				}
			}
		})
	}
}

func TestStepWithoutGateIsWarning(t *testing.T) {
	p := project(t, "runtime: fake\nagents: {a: {}}\nflows:\n  pipeline: [a]\n", "a")
	issues := Validate(p, func(string) bool { return true })
	if HasErrors(issues) || len(issues) != 1 || !strings.Contains(issues[0].Msg, "has no gate") {
		t.Fatalf("want one warning about the gate, got %v", issues)
	}
}

func TestFind(t *testing.T) {
	p := project(t, "runtime: fake\n")
	deep := filepath.Join(p.Root, "src", "main")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := Find(deep)
	if err != nil || root != p.Root {
		t.Fatalf("Find = %q, %v; want %q", root, err, p.Root)
	}
	if _, err := Find(t.TempDir()); err != ErrNoProject {
		t.Fatalf("want ErrNoProject, got %v", err)
	}
}

// project creates pipespec/ with the config and agent folders (each with AGENT.md).
func project(t *testing.T, config string, agents ...string) *Project {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	dir := filepath.Join(root, DirName)
	for _, a := range agents {
		if err := os.MkdirAll(filepath.Join(dir, AgentsDir, a), 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, AgentsDir, a, "AGENT.md"), []byte("role"), 0o644)
	}
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
