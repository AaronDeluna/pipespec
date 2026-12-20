package runner

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/bus"
	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/task"
	"github.com/AaronDeluna/pipespec/internal/trace"
)

// fake is an agent CLI without an LLM. Each call is handled by the behavior
// set for the agent; by default it writes a handoff and exits 0.
type fake struct {
	mu       sync.Mutex
	behavior map[string]func(call int, req adapter.Request) (adapter.Result, error)
	calls    map[string]int
	prompts  map[string][]string
}

func newFake(t *testing.T) *fake {
	f := &fake{
		behavior: map[string]func(int, adapter.Request) (adapter.Result, error){},
		calls:    map[string]int{},
		prompts:  map[string][]string{},
	}
	adapter.Register("fake", f)
	return f
}

func (f *fake) Run(ctx context.Context, req adapter.Request) (adapter.Result, error) {
	f.mu.Lock()
	f.calls[req.Agent.Name]++
	call := f.calls[req.Agent.Name]
	f.prompts[req.Agent.Name] = append(f.prompts[req.Agent.Name], req.Prompt)
	b := f.behavior[req.Agent.Name]
	f.mu.Unlock()
	if b != nil {
		return b(call, req)
	}
	return writeHandoff(req, "готово")
}

func writeHandoff(req adapter.Request, text string) (adapter.Result, error) {
	return adapter.Result{Output: text}, os.WriteFile(envOf(req, "PIPESPEC_HANDOFF"), []byte(text), 0o644)
}

func envOf(req adapter.Request, key string) string {
	for _, kv := range req.Env {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}

func setup(t *testing.T, pipeline string, agents ...string) (*Runner, *fake) {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	dir := filepath.Join(root, flow.DirName)
	var defs []string
	for _, a := range agents {
		if err := os.MkdirAll(filepath.Join(dir, flow.AgentsDir, a), 0o755); err != nil {
			t.Fatal(err)
		}
		defs = append(defs, "  "+a+": {description: "+a+"}")
	}
	cfg := "runtime: fake\nagents:\n" + strings.Join(defs, "\n") + "\nflows:\n  pipeline:\n" + pipeline
	if err := os.WriteFile(filepath.Join(dir, flow.ConfigFile), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := flow.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	f := newFake(t)
	if issues := flow.Validate(p, adapter.Has); flow.HasErrors(issues) {
		t.Fatalf("invalid test config: %v", issues)
	}
	return New(p, io.Discard), f
}

func run(t *testing.T, r *Runner, id string) task.State {
	t.Helper()
	state, err := r.Run(context.Background(), id, "описание "+id)
	if err != nil && !strings.Contains(err.Error(), "already exists") {
		t.Fatal(err)
	}
	if err != nil { // continuing an existing task
		state, err = r.Run(context.Background(), id, "")
		if err != nil {
			t.Fatal(err)
		}
	}
	return state
}

func open(t *testing.T, r *Runner, id string) *task.Task {
	t.Helper()
	tk, err := task.Open(r.Project.TasksDir(), id)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func events(t *testing.T, tk *task.Task) []string {
	t.Helper()
	evs, err := trace.Read(tk.TracePath())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range evs {
		names = append(names, e.Event)
	}
	return names
}

func TestHappyPathArchivesTask(t *testing.T) {
	r, f := setup(t, "    - a\n    - b: {gate: 'true'}\n", "a", "b")
	if st := run(t, r, "T-1"); st != task.Done {
		t.Fatalf("state = %s", st)
	}
	tk := open(t, r, "T-1")
	if !strings.Contains(filepath.ToSlash(tk.Dir), "/tasks/archive/") {
		t.Errorf("done task should be archived, dir = %s", tk.Dir)
	}
	if !strings.Contains(f.prompts["b"][0], "готово") {
		t.Error("step b should get the handoff of step a in its prompt")
	}
	msgs, _ := bus.Store{Dir: filepath.Join(tk.Dir, task.MessagesDir)}.List()
	if len(msgs) != 1 || msgs[0].Type != bus.Handoff || msgs[0].From != "a" || msgs[0].To != "b" {
		t.Errorf("want one handoff message a→b, got %+v", msgs)
	}
}

func TestShellGateRetryThenPass(t *testing.T) {
	// The gate passes only when the agent has created the file "ok".
	r, f := setup(t, "    - dev: {gate: 'test -f \"$PIPESPEC_STAGE_DIR/ok\"', retry: 2}\n", "dev")
	f.behavior["dev"] = func(call int, req adapter.Request) (adapter.Result, error) {
		if call == 2 {
			os.WriteFile(filepath.Join(envOf(req, "PIPESPEC_STAGE_DIR"), "ok"), nil, 0o644)
		}
		return writeHandoff(req, "попытка")
	}
	if st := run(t, r, "T-2"); st != task.Done {
		t.Fatalf("state = %s", st)
	}
	if f.calls["dev"] != 2 {
		t.Errorf("calls = %d, want 2", f.calls["dev"])
	}
	if !strings.Contains(f.prompts["dev"][1], "another attempt") {
		t.Error("the retry prompt should explain why the step is redone")
	}
}

func TestRetriesExhaustedEscalateAndResume(t *testing.T) {
	r, f := setup(t, "    - dev: {gate: 'false', retry: 1}\n", "dev")
	if st := run(t, r, "T-3"); st != task.Escalated {
		t.Fatalf("state = %s", st)
	}
	if f.calls["dev"] != 2 {
		t.Errorf("calls = %d, want 2 (first run + 1 retry)", f.calls["dev"])
	}
	tk := open(t, r, "T-3")
	if tk.Status.Reason == "" {
		t.Error("escalation should have a reason")
	}

	// Running again resumes the step with fresh retries.
	run(t, r, "T-3")
	if f.calls["dev"] != 4 {
		t.Errorf("after resume calls = %d, want 4", f.calls["dev"])
	}
	if !contains(events(t, open(t, r, "T-3")), trace.Resumed) {
		t.Error("trace should record the resume")
	}
}

func TestOnFailReturnsToEarlierStep(t *testing.T) {
	r, f := setup(t, "    - dev\n    - rev: {gate: 'test -f \"$PIPESPEC_TASK_DIR/fixed\"', on_fail: dev}\n", "dev", "rev")
	f.behavior["dev"] = func(call int, req adapter.Request) (adapter.Result, error) {
		if call == 2 {
			os.WriteFile(filepath.Join(envOf(req, "PIPESPEC_TASK_DIR"), "fixed"), nil, 0o644)
		}
		return writeHandoff(req, "код")
	}
	f.behavior["rev"] = func(call int, req adapter.Request) (adapter.Result, error) {
		return writeHandoff(req, "замечание ревьюера")
	}
	if st := run(t, r, "T-4"); st != task.Done {
		t.Fatalf("state = %s", st)
	}
	if f.calls["dev"] != 2 || f.calls["rev"] != 2 {
		t.Errorf("calls = %v, want dev 2, rev 2", f.calls)
	}
	second := f.prompts["dev"][1]
	if !strings.Contains(second, "замечание ревьюера") || !strings.Contains(second, "not accepted") {
		t.Errorf("returned developer should see the reviewer handoff and the failure:\n%s", second)
	}
	tk := open(t, r, "T-4")
	if tk.Status.Returns["rev"] != 1 {
		t.Errorf("returns = %v", tk.Status.Returns)
	}
}

func TestOnFailLoopIsLimited(t *testing.T) {
	r, f := setup(t, "    - dev\n    - rev: {gate: 'false', on_fail: dev}\n", "dev", "rev")
	if st := run(t, r, "T-5"); st != task.Escalated {
		t.Fatalf("state = %s", st)
	}
	if f.calls["rev"] != MaxReturns+1 {
		t.Errorf("rev calls = %d, want %d", f.calls["rev"], MaxReturns+1)
	}
}

func TestHumanGateApproveAndReject(t *testing.T) {
	r, f := setup(t, "    - plan: {gate: human, retry: 1}\n    - dev\n", "plan", "dev")
	if st := run(t, r, "T-6"); st != task.WaitingApproval {
		t.Fatalf("state = %s", st)
	}
	if err := r.Reject("T-6", "нет плана отката"); err != nil {
		t.Fatal(err)
	}
	if st := run(t, r, "T-6"); st != task.WaitingApproval {
		t.Fatalf("after reject: state = %s", st)
	}
	if !strings.Contains(f.prompts["plan"][1], "нет плана отката") {
		t.Error("the rejected agent should see the human's reason")
	}
	if err := r.Approve("T-6"); err != nil {
		t.Fatal(err)
	}
	if st := run(t, r, "T-6"); st != task.Done {
		t.Fatalf("after approve: state = %s", st)
	}
	if err := r.Approve("T-6"); err == nil {
		t.Error("approving a task that does not wait should fail")
	}
}

func TestMissingHandoffFailsStep(t *testing.T) {
	r, f := setup(t, "    - dev: {retry: 1}\n", "dev")
	f.behavior["dev"] = func(call int, req adapter.Request) (adapter.Result, error) {
		return adapter.Result{}, nil // forgets handoff.md
	}
	if st := run(t, r, "T-7"); st != task.Escalated {
		t.Fatalf("state = %s", st)
	}
	if !strings.Contains(open(t, r, "T-7").Status.Reason, "handoff.md") {
		t.Error("reason should mention handoff.md")
	}
}

func TestAgentExitCodeFailsStep(t *testing.T) {
	r, f := setup(t, "    - dev\n", "dev")
	f.behavior["dev"] = func(int, adapter.Request) (adapter.Result, error) {
		return adapter.Result{ExitCode: 1}, nil
	}
	if st := run(t, r, "T-8"); st != task.Escalated {
		t.Fatalf("state = %s", st)
	}
}

func TestTimeoutEscalates(t *testing.T) {
	r, f := setup(t, "    - dev: {timeout: 50ms, retry: 5}\n", "dev")
	f.behavior["dev"] = func(_ int, req adapter.Request) (adapter.Result, error) {
		time.Sleep(200 * time.Millisecond)
		return adapter.Result{}, context.DeadlineExceeded
	}
	if st := run(t, r, "T-9"); st != task.Escalated {
		t.Fatalf("state = %s", st)
	}
	if f.calls["dev"] != 1 {
		t.Errorf("a timeout must escalate at once, calls = %d", f.calls["dev"])
	}
}

func TestAnswerUsesOwnHandoff(t *testing.T) {
	r, f := setup(t, "    - an: {gate: human}\n    - dev\n", "an", "dev")
	f.behavior["an"] = func(call int, req adapter.Request) (adapter.Result, error) {
		if call == 1 {
			return writeHandoff(req, "план: мигрировать 3 теста")
		}
		return adapter.Result{Output: "три теста"}, nil
	}
	run(t, r, "T-10")
	r.Approve("T-10")

	answer, err := r.Answer(context.Background(), "T-10", "an", "сколько тестов?", bus.Asker{Agent: "dev", Step: 2})
	if err != nil {
		t.Fatal(err)
	}
	if answer != "три теста" {
		t.Errorf("answer = %q", answer)
	}
	if !strings.Contains(f.prompts["an"][1], "план: мигрировать 3 теста") {
		t.Error("the answering agent should get its own handoff")
	}
}

func TestOrchestratedIsNotRunYet(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, flow.DirName), 0o755)
	os.WriteFile(filepath.Join(root, flow.DirName, flow.ConfigFile),
		[]byte("runtime: fake\nflows:\n  orchestrated: {orchestrator: lead}\n"), 0o644)
	p, err := flow.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(p, io.Discard).Run(context.Background(), "T-11", "x"); err == nil {
		t.Fatal("orchestrated mode should be refused")
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func TestLastSaid(t *testing.T) {
	r := &Runner{}
	r.note("dev", adapter.Activity{Kind: adapter.Say, Text: "Check  the\nJDK"})
	r.note("dev", adapter.Activity{Kind: adapter.Run, Text: "java -version"})
	if got := r.LastSaid("dev"); got != "Check the JDK" {
		t.Fatalf("LastSaid = %q", got)
	}
	for range 3 {
		r.note("dev", adapter.Activity{Kind: adapter.Run, Text: "ls"})
	}
	if got := r.LastSaid("dev"); got != "" {
		t.Fatalf("old words must not explain new actions, got %q", got)
	}
	if r.LastSaid("other") != "" {
		t.Fatal("another agent said nothing")
	}
}

func TestPromptAsksForRussian(t *testing.T) {
	in := stepInput{Agent: "dev", Step: 1, Total: 1, TaskID: "T-1", Lang: "ru"}
	if p := stepPrompt(in); !strings.Contains(p, "in Russian") || !strings.Contains(p, "short description") {
		t.Fatalf("prompt:\n%s", p)
	}
	in.Lang = ""
	if strings.Contains(stepPrompt(in), "Russian") {
		t.Fatal("no Russian rule without lang ru")
	}
}

func TestCtrlCContinuesTheSameAttempt(t *testing.T) {
	r, f := setup(t, "    - dev: {gate: 'true', retry: 1}\n", "dev")
	ctx, cancel := context.WithCancel(context.Background())
	f.behavior["dev"] = func(call int, req adapter.Request) (adapter.Result, error) {
		if call == 1 { // the person presses Ctrl+C while the agent works
			cancel()
			return adapter.Result{}, ctx.Err()
		}
		return writeHandoff(req, "готово")
	}
	if _, err := r.Run(ctx, "T-INT", "описание"); err == nil {
		t.Fatal("an interrupted run returns an error")
	}
	tk := open(t, r, "T-INT")
	if tk.Status.Phase != task.PhaseAgent || tk.Status.Attempt != 1 {
		t.Fatalf("status after the stop: %+v", tk.Status)
	}

	if st := run(t, r, "T-INT"); st != task.Done {
		t.Fatalf("state = %s", st)
	}
	if !strings.Contains(f.prompts["dev"][1], "cut off") || !strings.Contains(f.prompts["dev"][1], "do not start over") {
		t.Fatalf("the agent must be told to continue:\n%s", f.prompts["dev"][1])
	}
	evs := events(t, open(t, r, "T-INT"))
	if !contains(evs, trace.StepContinued) || contains(evs, trace.StepRetried) {
		t.Fatalf("a stop is not a retry: %v", evs)
	}
}

func TestStopDuringGateDoesNotRerunTheAgent(t *testing.T) {
	r, f := setup(t, "    - dev: {gate: 'test -f \"$PIPESPEC_TASK_DIR/go\" || sleep 2'}\n", "dev")
	ctx, cancel := context.WithCancel(context.Background())
	f.behavior["dev"] = func(call int, req adapter.Request) (adapter.Result, error) {
		go func() { time.Sleep(300 * time.Millisecond); cancel() }() // Ctrl+C while the gate runs
		return writeHandoff(req, "готово")
	}
	if _, err := r.Run(ctx, "T-GATE", "описание"); err == nil {
		t.Fatal("an interrupted run returns an error")
	}
	tk := open(t, r, "T-GATE")
	if tk.Status.Phase != task.PhaseGate {
		t.Fatalf("status after the stop: %+v", tk.Status)
	}
	os.WriteFile(filepath.Join(tk.Dir, "go"), nil, 0o644)
	if st := run(t, r, "T-GATE"); st != task.Done {
		t.Fatalf("state = %s", st)
	}
	if f.calls["dev"] != 1 {
		t.Fatalf("the agent had finished, it must not run again: %d calls", f.calls["dev"])
	}
}

func TestResumeAfterGateEscalationChecksTheGateFirst(t *testing.T) {
	r, f := setup(t, "    - dev: {gate: 'test -f \"$PIPESPEC_TASK_DIR/fixed\"'}\n", "dev")
	if st := run(t, r, "T-ENV"); st != task.Escalated {
		t.Fatalf("state = %s", st)
	}
	// A human fixes the environment (say, the JDK) and runs again.
	os.WriteFile(filepath.Join(open(t, r, "T-ENV").Dir, "fixed"), nil, 0o644)
	if st := run(t, r, "T-ENV"); st != task.Done {
		t.Fatalf("state = %s", st)
	}
	if f.calls["dev"] != 1 {
		t.Fatalf("the agent's result passes now, no new attempt needed: %d calls", f.calls["dev"])
	}
}
