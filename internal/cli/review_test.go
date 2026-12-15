package cli

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/runner"
	"github.com/AaronDeluna/pipespec/internal/task"
)

// recorder is an agent CLI without an LLM that remembers its prompts.
type recorder struct {
	mu      sync.Mutex
	prompts map[string][]string
}

func (f *recorder) Run(_ context.Context, req adapter.Request) (adapter.Result, error) {
	f.mu.Lock()
	f.prompts[req.Agent.Name] = append(f.prompts[req.Agent.Name], req.Prompt)
	f.mu.Unlock()
	for _, kv := range req.Env {
		if p, ok := strings.CutPrefix(kv, "PIPESPEC_HANDOFF="); ok {
			return adapter.Result{}, os.WriteFile(p, []byte("the plan of "+req.Agent.Name), 0o644)
		}
	}
	return adapter.Result{}, nil
}

func setupProject(t *testing.T) (*flow.Project, *recorder) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, flow.DirName)
	for _, a := range []string{"plan", "dev"} {
		os.MkdirAll(filepath.Join(dir, flow.AgentsDir, a), 0o755)
	}
	cfg := "runtime: rec\nagents: {plan: {}, dev: {}}\nflows:\n  pipeline:\n    - plan: {gate: human, retry: 1}\n    - dev\n"
	os.WriteFile(filepath.Join(dir, flow.ConfigFile), []byte(cfg), 0o644)
	p, err := flow.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{prompts: map[string][]string{}}
	adapter.Register("rec", rec)
	return p, rec
}

func TestInteractiveRejectThenAccept(t *testing.T) {
	p, rec := setupProject(t)
	var out bytes.Buffer
	in := strings.NewReader("\nx\nn\n\nadd a rollback\ny\n")
	state, err := runInteractive(context.Background(), p, runner.New(p, io.Discard), "T-1", "do it", bufio.NewReader(in), &out)
	if err != nil {
		t.Fatal(err)
	}
	if state != task.Done {
		t.Fatalf("state = %s\n%s", state, out.String())
	}
	if len(rec.prompts["plan"]) != 2 || !strings.Contains(rec.prompts["plan"][1], "add a rollback") {
		t.Errorf("the rejected agent should get the note, prompts: %q", rec.prompts["plan"])
	}
	text := out.String()
	for _, want := range []string{"the plan of plan", "type y, n or l", "a note is required", "sent back", "accepted"} {
		if !strings.Contains(text, want) {
			t.Errorf("output should contain %q:\n%s", want, text)
		}
	}
}

func TestInteractiveDecideLater(t *testing.T) {
	for name, input := range map[string]string{"later": "l\n", "end of input": ""} {
		t.Run(name, func(t *testing.T) {
			p, _ := setupProject(t)
			var out bytes.Buffer
			state, err := runInteractive(context.Background(), p, runner.New(p, io.Discard), "T-2", "do it", bufio.NewReader(strings.NewReader(input)), &out)
			if err != nil {
				t.Fatal(err)
			}
			if state != task.WaitingApproval {
				t.Fatalf("state = %s", state)
			}
			if !strings.Contains(out.String(), "left waiting") {
				t.Errorf("should tell how to continue:\n%s", out.String())
			}
		})
	}
}

func TestRunWithoutIDRunsAllTasks(t *testing.T) {
	p, rec := setupProject(t)
	for _, id := range []string{"A-1", "B-2"} {
		dir := filepath.Join(p.TasksDir(), id)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, task.DescriptionFile), []byte("task "+id), 0o644)
	}
	root := NewRoot()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"-C", p.Root, "run", "--no-input", "--no-bus"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "Tasks to run: A-1, B-2") || len(rec.prompts["plan"]) != 2 {
		t.Fatalf("both tasks should start:\n%s", text)
	}
	for _, id := range []string{"A-1", "B-2"} {
		tk, err := task.Open(p.TasksDir(), id)
		if err != nil || tk.Status.State != task.WaitingApproval {
			t.Errorf("%s: %v %v", id, tk, err)
		}
	}

	root = NewRoot()
	root.SetOut(&out)
	root.SetArgs([]string{"-C", p.Root, "run", "-m", "text"})
	if err := root.Execute(); err == nil {
		t.Error("-m without an id must fail")
	}
}

func TestInitWithFlags(t *testing.T) {
	root := t.TempDir()
	cmd := NewRoot()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"-C", root, "init", "--lang", "ru", "--runtime", "codex", "--model", "gpt-6-luna", "--no-input"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(filepath.Join(root, "pipespec/agents/reviewer/config.toml"))
	if !strings.Contains(string(cfg), `model = "gpt-6-luna"`) || !strings.Contains(out.String(), "PipeSpec настроен") {
		t.Errorf("config:\n%s\noutput:\n%s", cfg, out.String())
	}
}

func TestSettingsWithFlags(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) string {
		cmd := NewRoot()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetIn(strings.NewReader(""))
		cmd.SetArgs(append([]string{"-C", root}, args...))
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	run("init", "--runtime", "codex", "--model", "gpt-6-luna", "--no-input")
	out := run("settings", "--lang", "ru", "--model", "gpt-6.2-sol")
	if !strings.Contains(out, "Настройки сохранены") {
		t.Errorf("output:\n%s", out)
	}
	cfg, _ := os.ReadFile(filepath.Join(root, "pipespec/agents/developer/config.toml"))
	if !strings.Contains(string(cfg), `model = "gpt-6.2-sol"`) {
		t.Errorf("config.toml:\n%s", cfg)
	}
}
