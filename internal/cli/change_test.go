package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/task"
)

// changeProject has two OpenSpec changes; the gate fails change a-one.
func changeProject(t *testing.T) (string, *recorder) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, flow.DirName)
	os.MkdirAll(filepath.Join(dir, flow.AgentsDir, "dev"), 0o755)
	cfg := "runtime: rec\nopenspec: openspec\nagents: {dev: {}}\nflows:\n  pipeline:\n" +
		"    - dev: {gate: 'test \"$PIPESPEC_TASK_ID\" != a-one'}\n"
	os.WriteFile(filepath.Join(dir, flow.ConfigFile), []byte(cfg), 0o644)
	for _, c := range []string{"a-one", "b-two"} {
		d := filepath.Join(root, "openspec", "changes", c)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "proposal.md"), []byte("# Change: "+c+"\nWhy: because.\n"), 0o644)
	}
	rec := &recorder{prompts: map[string][]string{}}
	adapter.Register("rec", rec)
	return root, rec
}

func runCLI(root string, args ...string) (string, error) {
	cmd := NewRoot()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(append([]string{"-C", root}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func TestChangeStopsAtFirstFailure(t *testing.T) {
	root, rec := changeProject(t)
	tasks := filepath.Join(root, flow.DirName, flow.TasksDir)

	out, err := runCLI(root, "change", "--no-input")
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 2 {
		t.Fatalf("want exit 2, got %v\n%s", err, out)
	}
	if !strings.Contains(out, "Stopped: a-one") || !strings.Contains(out, "Not started: b-two") {
		t.Fatalf("no stop message:\n%s", out)
	}
	if task.Exists(tasks, "b-two") {
		t.Fatal("b-two must not start after a-one failed")
	}
	if p := rec.prompts["dev"]; len(p) != 1 || !strings.Contains(p[0], "Change: a-one") {
		t.Fatalf("the agent did not get the proposal: %v", p)
	}

	// Running again means a human fixed a-one: it resumes first, and b-two
	// still waits for it, since later changes build on earlier ones.
	out, _ = runCLI(root, "change", "--no-input")
	if !strings.Contains(out, "resuming after escalation") || task.Exists(tasks, "b-two") {
		t.Fatalf("a-one must resume before b-two:\n%s", out)
	}

	// --keep-going runs b-two anyway.
	out, _ = runCLI(root, "change", "--no-input", "--keep-going")
	if !strings.Contains(out, "openspec archive b-two") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	if _, err := task.Open(tasks, "b-two"); err != nil || task.Exists(tasks, "b-two") {
		t.Fatal("b-two must be done and archived")
	}

	// A done change by name is reported, not rerun.
	out, err = runCLI(root, "change", "b-two", "--no-input")
	if err != nil || !strings.Contains(out, "already done") {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := runCLI(root, "change", "nope", "--no-input"); err == nil {
		t.Fatal("an unknown change must fail")
	}
}

func TestChangeKeepGoing(t *testing.T) {
	root, _ := changeProject(t)
	out, err := runCLI(root, "change", "--no-input", "--keep-going")
	if err == nil {
		t.Fatalf("a-one escalates, want an error\n%s", out)
	}
	if !strings.Contains(out, "✗ a-one") || !strings.Contains(out, "✓ b-two") {
		t.Fatalf("no summary:\n%s", out)
	}
}

func TestChangeNeedsOpenSpec(t *testing.T) {
	root, _ := changeProject(t)
	cfg := filepath.Join(root, flow.DirName, flow.ConfigFile)
	b, _ := os.ReadFile(cfg)
	os.WriteFile(cfg, bytes.Replace(b, []byte("openspec: openspec\n"), nil, 1), 0o644)
	_, err := runCLI(root, "change")
	if err == nil || !strings.Contains(err.Error(), "pipespec settings --openspec openspec") {
		t.Fatalf("want a hint to connect, got %v", err)
	}
}
