// Package runner moves a task through the pipeline.
//
// One call to Run executes steps one after another until the task is done,
// stops at a human gate, or is escalated. Run can be called again at any
// time: it continues from status.yaml. Every state change goes through
// task.Apply and therefore ends up in trace.jsonl.
package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/agent"
	"github.com/AaronDeluna/pipespec/internal/bus"
	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/gate"
	"github.com/AaronDeluna/pipespec/internal/i18n"
	"github.com/AaronDeluna/pipespec/internal/task"
	"github.com/AaronDeluna/pipespec/internal/trace"
)

// MaxReturns is how many times a step may send the task back through on_fail
// before the runner escalates. It protects against reviewer ↔ developer loops.
const MaxReturns = 3

// Files the runner writes into a stage folder.
const (
	promptFile  = "prompt.md"
	agentLog    = "agent.log"
	gateLog     = "gate.log"
	judgeLog    = "judge.log"
	failureFile = "failure.md"
)

// Runner runs tasks of one project.
type Runner struct {
	Project *flow.Project
	Out     io.Writer // progress for the person at the console

	// BusCommand is the pipespec binary that agents start as the bus MCP
	// server. Empty: agents run without the bus.
	BusCommand string

	// PermitAddr is the address of a permission broker. When set, agents
	// forward permission requests to it through the bus.
	PermitAddr string

	// Live: Out is a terminal, so a spinner shows while an agent or a gate
	// works. Off: plain lines only, for logs and CI.
	Live bool

	// Again is the command that continues a task after a human fixed it,
	// "%s" being the task id. Empty: pipespec run <id>.
	Again string

	// Width is the terminal width now, to wrap agent messages; nil or 0:
	// a default width.
	Width func() int

	st *status

	saysMu sync.Mutex
	says   map[string]said // the last thing each agent said while working
}

// said is an agent's last message and how many actions it took since.
type said struct {
	text  string
	after int
}

// out is where the runner prints: through the status line, so that output
// lands above the spinner.
func (r *Runner) out() *status {
	if r.st == nil {
		r.st = newStatus(r.Out, r.Live)
		r.st.quiet = r.tr("no new actions for %s")
	}
	return r.st
}

// HoldStatus hides the spinner while something else asks in the terminal.
// Call the returned function when done.
func (r *Runner) HoldStatus() func() { return r.out().hold() }

// lang is the language of the project, for what the runner prints.
func (r *Runner) lang() string { return r.Project.Config.Lang }

func (r *Runner) again(id string) string {
	if strings.Contains(r.Again, "%s") {
		return fmt.Sprintf(r.Again, id)
	}
	if r.Again != "" {
		return r.Again
	}
	return "pipespec run " + id
}

// look is how agent activity is printed now.
func (r *Runner) look() look {
	l := look{color: r.out().color, lang: r.lang()}
	if r.Width != nil {
		l.width = r.Width()
	}
	return l
}

func (r *Runner) tr(en string) string { return i18n.T(r.lang(), en) }

// note remembers what an agent says, so a permission question can show why
// the agent wants to act.
func (r *Runner) note(agentName string, a adapter.Activity) {
	r.saysMu.Lock()
	defer r.saysMu.Unlock()
	if r.says == nil {
		r.says = map[string]said{}
	}
	s := r.says[agentName]
	if a.Kind == adapter.Say {
		s = said{text: strings.Join(strings.Fields(a.Text), " ")}
	} else {
		s.after++
	}
	r.says[agentName] = s
}

// LastSaid is what the agent said right before its latest actions, or "" if
// it said nothing or has done several things since.
func (r *Runner) LastSaid(agentName string) string {
	r.saysMu.Lock()
	defer r.saysMu.Unlock()
	if s := r.says[agentName]; s.after <= 3 {
		return s.text
	}
	return ""
}

// New returns a runner that prints progress to out.
func New(p *flow.Project, out io.Writer) *Runner {
	return &Runner{Project: p, Out: out}
}

// Run starts a new task or continues an existing one. description is used
// only for a new task; it may be empty if tasks/<id>/task.md already exists.
// The returned state tells why Run stopped.
func (r *Runner) Run(ctx context.Context, id, description string) (task.State, error) {
	steps, err := r.pipeline()
	if err != nil {
		return "", err
	}
	t, err := r.openOrCreate(id, description, steps)
	if err != nil {
		return "", err
	}
	if t.Status.State == task.Escalated {
		r.printf("↻ resuming after escalation: %s\n", t.Status.Reason)
		err := t.Apply(trace.Event{Event: trace.Resumed, Step: t.Status.Step, Agent: t.Status.Agent}, func(s *task.Status) {
			s.State, s.Attempt, s.Reason = task.Running, 0, ""
		})
		if err != nil {
			return "", err
		}
	}

	for {
		switch t.Status.State {
		case task.Done:
			r.printf("✓ task %s done\n", t.ID)
			return task.Done, nil
		case task.WaitingApproval:
			r.printf("⏸ step %d (%s) waits for approval: pipespec approve %s\n", t.Status.Step, t.Status.Agent, t.ID)
			return task.WaitingApproval, nil
		case task.Escalated:
			r.printf("✗ escalated: %s\n  fix it and run again: %s\n", t.Status.Reason, r.again(t.ID))
			return task.Escalated, nil
		}
		if err := r.runStep(ctx, t, steps); err != nil {
			return t.Status.State, err
		}
	}
}

// Approve passes a human gate.
func (r *Runner) Approve(id string) error {
	steps, t, err := r.waitingTask(id)
	if err != nil {
		return err
	}
	idx := t.Status.Step - 1
	ev := trace.Event{Event: trace.Approved, Step: t.Status.Step, Agent: t.Status.Agent}
	if err := r.advance(t, steps, idx, ev); err != nil {
		return err
	}
	if t.Status.State == task.Done {
		r.printf("✓ approved, task %s done\n", t.ID)
	} else {
		r.printf("✓ approved. Next: pipespec run %s\n", t.ID)
	}
	return nil
}

// Reject fails a human gate with a reason. The task then follows the same
// rules as after any failed gate: retry, on_fail or escalation.
func (r *Runner) Reject(id, reason string) error {
	steps, t, err := r.waitingTask(id)
	if err != nil {
		return err
	}
	idx := t.Status.Step - 1
	err = t.Apply(trace.Event{Event: trace.Rejected, Step: t.Status.Step, Agent: t.Status.Agent, Detail: reason}, func(s *task.Status) {
		s.State = task.Running
	})
	if err != nil {
		return err
	}
	if err := r.fail(t, steps, idx, "rejected by a human", "A human rejected the result of the stage:\n\n"+reason); err != nil {
		return err
	}
	r.printf("✓ rejected. Next: pipespec run %s\n", t.ID)
	return nil
}

func (r *Runner) waitingTask(id string) ([]flow.Step, *task.Task, error) {
	steps, err := r.pipeline()
	if err != nil {
		return nil, nil, err
	}
	t, err := task.Open(r.Project.TasksDir(), id)
	if err != nil {
		return nil, nil, err
	}
	if t.Status.State != task.WaitingApproval {
		return nil, nil, fmt.Errorf("task %s is not waiting for approval (state: %s)", id, t.Status.State)
	}
	return steps, t, nil
}

func (r *Runner) pipeline() ([]flow.Step, error) {
	f := r.Project.Config.Flows
	switch {
	case f == nil:
		return nil, errors.New("no flow defined, run `pipespec init`")
	case f.Orchestrated != nil && len(f.Pipeline) == 0:
		return nil, errors.New("orchestrated mode is not executed yet, only pipeline works in the MVP")
	case len(f.Pipeline) == 0:
		return nil, errors.New("the pipeline has no steps")
	}
	return f.Pipeline, nil
}

func (r *Runner) openOrCreate(id, description string, steps []flow.Step) (*task.Task, error) {
	if task.Exists(r.Project.TasksDir(), id) {
		if description != "" {
			return nil, fmt.Errorf("task %s already exists: a description can be given only to a new task", id)
		}
		return task.Open(r.Project.TasksDir(), id)
	}
	if _, err := task.Open(r.Project.TasksDir(), id); err == nil {
		return nil, fmt.Errorf("task %s is already archived", id)
	}
	t, err := task.Create(r.Project.TasksDir(), id, description, steps[0].Agent)
	if err == nil {
		r.printf("● task %s created: %s\n", id, t.Dir)
	}
	return t, err
}

// runStep runs the current step once: agent, then gate, then the transition.
func (r *Runner) runStep(ctx context.Context, t *task.Task, steps []flow.Step) error {
	idx := t.Status.Step - 1
	step := steps[idx]
	ag := r.Project.Agent(step.Agent)
	stageDir := t.StageDir(idx+1, ag.Name)
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return err
	}

	handoff := filepath.Join(stageDir, task.HandoffFile)

	// A run that stopped (Ctrl+C, a crash, a power cut) goes on where it was:
	// the gate again if the agent had finished, else the same attempt of the
	// agent, which is told to continue its work rather than start over.
	if t.Status.Phase == task.PhaseGate && exists(handoff) {
		r.printf("→ step %d/%d %s: the agent had finished, checking its result again\n", idx+1, len(steps), ag.Name)
		return r.checkGate(ctx, t, steps, idx, stageDir)
	}
	interrupted := t.Status.Phase == task.PhaseAgent
	attempt := t.Status.Attempt
	if !interrupted || attempt == 0 {
		attempt++
	}
	ev := trace.Event{Event: trace.StepStarted, Step: idx + 1, Agent: ag.Name, Attempt: attempt}
	if interrupted {
		ev.Event = trace.StepContinued
	}
	if err := t.Apply(ev, func(s *task.Status) { s.Attempt, s.Phase = attempt, task.PhaseAgent }); err != nil {
		return err
	}
	if interrupted {
		r.printf("→ step %d/%d %s (attempt %d, continues after a stop)\n", idx+1, len(steps), ag.Name, attempt)
	} else {
		r.printf("→ step %d/%d %s (attempt %d)\n", idx+1, len(steps), ag.Name, attempt)
	}
	st := r.out()

	// Keep the previous attempt's handoff aside, so that a missing new one is noticed.
	if _, err := os.Stat(handoff); err == nil {
		if err := os.Rename(handoff, filepath.Join(stageDir, "handoff.prev.md")); err != nil {
			return err
		}
	}

	prompt, err := r.buildPrompt(t, steps, idx, stageDir, interrupted)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stageDir, promptFile), []byte(prompt), 0o644); err != nil {
		return err
	}

	runCtx, cancel := withTimeout(ctx, step.Timeout)
	defer cancel()
	label := func(en string) string { return fmt.Sprintf(r.tr(en), ag.Name) }
	st.beginAgent(trimLabel(label("%s is working"), 70))
	res, runErr := r.runAgent(runCtx, ag, prompt, t, idx, stageDir, filepath.Join(stageDir, agentLog), 0)
	if ctx.Err() != nil {
		st.end(false, label("%s interrupted"))
		return ctx.Err() // interrupted by the user: the step will start again next time
	}
	if errors.Is(runErr, context.DeadlineExceeded) {
		st.end(false, label("%s timed out"))
		return r.escalate(t, fmt.Sprintf(r.tr("step %s exceeded timeout %s"), ag.Name, step.Timeout))
	}
	if runErr != nil {
		st.end(false, label("%s did not start"))
		return r.escalate(t, fmt.Sprintf(r.tr("agent %s failed to start: %v"), ag.Name, runErr))
	}
	_, statErr := os.Stat(handoff)
	switch {
	case res.ExitCode != 0:
		st.end(false, label("%s failed"))
	case statErr != nil:
		st.end(false, label("%s finished without handoff.md"))
	default:
		st.end(true, label("%s finished"))
	}

	if res.ExitCode != 0 {
		summary := "agent exited with code " + strconv.Itoa(res.ExitCode)
		if line := firstLine(strings.TrimSpace(res.Output)); line != "" {
			summary += ": " + line
		}
		return r.failWith(t, steps, idx, trace.Event{Event: trace.GateFailed, Detail: summary}, summary,
			"The previous agent run failed. Log: "+filepath.Join(stageDir, agentLog))
	}
	if _, err := os.Stat(handoff); err != nil {
		return r.failWith(t, steps, idx, trace.Event{Event: trace.GateFailed, Detail: "no handoff.md"},
			"the agent left no handoff.md",
			"Last time you did not write "+handoff+". Without it the stage does not count.")
	}

	return r.checkGate(ctx, t, steps, idx, stageDir)
}

func (r *Runner) checkGate(ctx context.Context, t *task.Task, steps []flow.Step, idx int, stageDir string) error {
	step := steps[idx]
	g := step.Gate
	passed := trace.Event{Event: trace.GatePassed, Step: idx + 1, Agent: step.Agent}
	if g == nil {
		passed.Detail = "no gate"
		return r.advance(t, steps, idx, passed)
	}

	var out gate.Outcome
	var err error
	switch g.Kind {
	case flow.GateHuman:
		r.printf("  gate: waiting for a human\n")
		return t.Apply(trace.Event{Event: trace.WaitingApproval, Step: idx + 1, Agent: step.Agent}, func(s *task.Status) {
			s.State, s.Phase = task.WaitingApproval, ""
		})
	}
	// From here the agent's work is done: a stop now only repeats the gate.
	if err := t.Apply(trace.Event{Event: trace.GateStarted, Step: idx + 1, Agent: step.Agent}, func(s *task.Status) { s.Phase = task.PhaseGate }); err != nil {
		return err
	}
	switch g.Kind {
	case flow.GateShell:
		r.printf("  gate: %s\n", g.Command)
		r.out().begin(trimLabel(fmt.Sprintf(r.tr("checking: %s"), g.Command), 70))
		out, err = gate.Shell(ctx, g.Command, r.Project.Root, r.env(t, step.Agent, stageDir), filepath.Join(stageDir, gateLog))
		r.out().end(out.Passed, "")
	case flow.GateJudge:
		r.printf("  gate: judge by %s\n", g.Checklist)
		r.out().begin(fmt.Sprintf(r.tr("the judge is reading %s"), g.Checklist))
		out, err = r.judge(ctx, t, step, stageDir)
		r.out().end(out.Passed, "")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return r.escalate(t, fmt.Sprintf(r.tr("the gate of step %s could not run: %v"), step.Agent, err))
	}
	if out.Passed {
		passed.Detail = out.Summary
		return r.advance(t, steps, idx, passed)
	}
	logPath := ""
	if g.Kind == flow.GateShell {
		logPath = filepath.Join(stageDir, gateLog)
	}
	return r.failShowing(t, steps, idx, trace.Event{Event: trace.GateFailed, Detail: out.Summary}, out.Summary, out.Details, out.Output, logPath)
}

func (r *Runner) judge(ctx context.Context, t *task.Task, step flow.Step, stageDir string) (gate.Outcome, error) {
	g := step.Gate
	rt := g.Runtime
	if rt == "" {
		rt = r.Project.Config.Runtime
	}
	ad, ok := adapter.Lookup(rt)
	if !ok {
		return gate.Outcome{}, fmt.Errorf("no adapter for runtime %q", rt)
	}
	checklist, err := os.ReadFile(filepath.Join(r.Project.Dir, g.Checklist))
	if err != nil {
		return gate.Outcome{}, err
	}
	handoff, err := os.ReadFile(filepath.Join(stageDir, task.HandoffFile))
	if err != nil {
		return gate.Outcome{}, err
	}
	return gate.Judge(ctx, gate.JudgeRequest{
		Adapter: ad,
		Request: adapter.Request{
			Agent:   agent.Agent{Name: "judge", Runtime: rt}, // no folder: the judge gets no skills or settings
			WorkDir: r.Project.Root,
			LogPath: filepath.Join(stageDir, judgeLog),
			Env:     r.env(t, "judge", stageDir),
		},
		Checklist: string(checklist),
		Handoff:   string(handoff),
		StageDir:  stageDir,
	})
}

// advance moves the task past step idx, recording ev with the change.
func (r *Runner) advance(t *task.Task, steps []flow.Step, idx int, ev trace.Event) error {
	from := steps[idx].Agent
	handoff := filepath.Join(t.StageDir(idx+1, from), task.HandoffFile)
	if ev.Detail != "" {
		r.printf("  ✓ %s\n", ev.Detail)
	}

	if idx == len(steps)-1 {
		err := t.Apply(ev, func(s *task.Status) {
			s.State, s.Feedback = task.Done, ""
		})
		if err != nil {
			return err
		}
		if err := t.Apply(trace.Event{Event: trace.TaskDone}, nil); err != nil {
			return err
		}
		return t.Archive(r.Project.TasksDir(), time.Now())
	}

	next := steps[idx+1].Agent
	store := bus.Store{Dir: filepath.Join(t.Dir, task.MessagesDir)}
	if _, err := store.Append(bus.Message{
		Type: bus.Handoff, From: from, To: next, Stage: task.StageName(idx+1, from),
		Body: "Stage result: " + t.Rel(handoff),
	}); err != nil {
		return err
	}
	return t.Apply(ev, func(s *task.Status) {
		s.State = task.Running
		s.Step, s.Agent, s.Attempt, s.Phase = idx+2, next, 0, ""
		s.Input, s.Feedback = t.Rel(handoff), ""
	})
}

// failWith records the failure event and decides what happens next.
func (r *Runner) failWith(t *task.Task, steps []flow.Step, idx int, ev trace.Event, summary, details string) error {
	return r.failShowing(t, steps, idx, ev, summary, details, "", "")
}

// failShowing is failWith that also shows the person why: the lines of
// output that name the error and the log with the rest.
func (r *Runner) failShowing(t *task.Task, steps []flow.Step, idx int, ev trace.Event, summary, details, output, logPath string) error {
	ev.Step, ev.Agent, ev.Attempt = idx+1, steps[idx].Agent, t.Status.Attempt
	r.printf("  ✗ %s\n", summary)
	r.showCause(output, logPath)
	if err := t.Apply(ev, nil); err != nil {
		return err
	}
	return r.fail(t, steps, idx, summary, details)
}

// fail applies the transition rules after a failed step:
//  1. retries left → run the same step again;
//  2. on_fail set → return the task to that step (at most MaxReturns times);
//  3. otherwise → escalate to a human.
func (r *Runner) fail(t *task.Task, steps []flow.Step, idx int, summary, details string) error {
	step := steps[idx]
	stageDir := t.StageDir(idx+1, step.Agent)
	failure := filepath.Join(stageDir, failureFile)
	text := fmt.Sprintf("# Stage %s not accepted\n\n%s\n\n%s\n", step.Agent, summary, details)
	if err := os.WriteFile(failure, []byte(text), 0o644); err != nil {
		return err
	}

	attempts := t.Status.Attempt
	if attempts <= step.Retry {
		r.printf("  ↻ retry (%d of %d)\n", attempts, step.Retry)
		return t.Apply(trace.Event{
			Event: trace.StepRetried, Step: idx + 1, Agent: step.Agent, Attempt: attempts,
			Detail: fmt.Sprintf("retry %d of %d", attempts, step.Retry),
		}, func(s *task.Status) { s.Feedback, s.Phase = t.Rel(failure), "" })
	}

	if step.OnFail == "" {
		return r.escalate(t, fmt.Sprintf(r.tr("step %s failed: %s"), step.Agent, summary))
	}
	if t.Status.Returns[step.Agent] >= MaxReturns {
		return r.escalate(t, fmt.Sprintf(r.tr("step %s already returned the task to %s %d times"), step.Agent, step.OnFail, MaxReturns))
	}

	target := returnTarget(steps, idx, step.OnFail)
	input := ""
	if h := filepath.Join(stageDir, task.HandoffFile); exists(h) {
		input = t.Rel(h)
	}
	store := bus.Store{Dir: filepath.Join(t.Dir, task.MessagesDir)}
	if _, err := store.Append(bus.Message{
		Type: bus.Reject, From: step.Agent, To: step.OnFail, Stage: task.StageName(idx+1, step.Agent),
		Body: "Reason: " + summary + "\nDetails: " + t.Rel(failure),
	}); err != nil {
		return err
	}
	r.printf("  ← returned to step %d %s\n", target+1, step.OnFail)
	return t.Apply(trace.Event{
		Event: trace.StepReturned, Step: idx + 1, Agent: step.Agent,
		Detail: fmt.Sprintf("→ %s: %s", step.OnFail, summary),
	}, func(s *task.Status) {
		if s.Returns == nil {
			s.Returns = map[string]int{}
		}
		s.Returns[step.Agent]++
		s.Phase = ""
		s.State = task.Running
		s.Step, s.Agent, s.Attempt = target+1, step.OnFail, 0
		s.Input, s.Feedback = input, t.Rel(failure)
	})
}

func (r *Runner) escalate(t *task.Task, reason string) error {
	return t.Apply(trace.Event{Event: trace.Escalated, Step: t.Status.Step, Agent: t.Status.Agent, Detail: reason}, func(s *task.Status) {
		s.State, s.Reason = task.Escalated, reason
	})
}

// returnTarget finds the step on_fail points to: the nearest earlier step
// with that agent, or else the first one in the pipeline.
func returnTarget(steps []flow.Step, from int, agentName string) int {
	for i := from - 1; i >= 0; i-- {
		if steps[i].Agent == agentName {
			return i
		}
	}
	for i, s := range steps {
		if s.Agent == agentName {
			return i
		}
	}
	return from
}

func (r *Runner) buildPrompt(t *task.Task, steps []flow.Step, idx int, stageDir string, interrupted bool) (string, error) {
	desc, err := os.ReadFile(filepath.Join(t.Dir, task.DescriptionFile))
	if err != nil {
		return "", err
	}
	in := stepInput{
		TaskID: t.ID, Agent: steps[idx].Agent, Step: idx + 1, Total: len(steps),
		Description: string(desc),
		TaskDir:     t.Dir, StageDir: stageDir,
		HandoffPath: filepath.Join(stageDir, task.HandoffFile),
	}
	if p := t.Abs(t.Status.Input); p != "" {
		data, err := os.ReadFile(p)
		if err != nil {
			return "", fmt.Errorf("cannot read the step input: %w", err)
		}
		in.Input, in.InputFrom = string(data), t.Status.Input
	}
	if p := t.Abs(t.Status.Feedback); p != "" {
		data, err := os.ReadFile(p)
		if err != nil {
			return "", fmt.Errorf("cannot read the feedback: %w", err)
		}
		in.Feedback = string(data)
	}
	if r.BusCommand != "" {
		seen := map[string]bool{}
		for _, s := range steps[:idx] {
			if !seen[s.Agent] && s.Agent != steps[idx].Agent {
				seen[s.Agent] = true
				in.AskTargets = append(in.AskTargets, s.Agent)
			}
		}
	}
	in.Lang, in.Interrupted = r.lang(), interrupted
	return stepPrompt(in), nil
}

// runAgent runs one agent through its adapter and records the result in the trace.
func (r *Runner) runAgent(ctx context.Context, ag agent.Agent, prompt string, t *task.Task, idx int, stageDir, logPath string, depth int) (adapter.Result, error) {
	ad, ok := adapter.Lookup(ag.Runtime)
	if !ok {
		return adapter.Result{}, fmt.Errorf("no adapter for runtime %q", ag.Runtime)
	}
	req := adapter.Request{
		Agent:   ag,
		Prompt:  prompt,
		WorkDir: r.Project.Root,
		LogPath: logPath,
		Env:     r.env(t, ag.Name, stageDir),
	}
	if r.Out != nil && r.Out != io.Discard {
		indent := "    "
		if depth > 0 { // answering a question from another agent
			indent = "    " + ag.Name + " │ "
		}
		req.Progress = func(a adapter.Activity) {
			r.note(ag.Name, a)
			printActivity(r.out(), indent, a, r.look())
		}
	}
	if r.BusCommand != "" {
		req.Bus = &adapter.Bus{Command: r.BusCommand, Args: []string{
			"bus", "serve",
			"--project", r.Project.Root,
			"--task", t.ID,
			"--agent", ag.Name,
			"--step", strconv.Itoa(idx + 1),
			"--depth", strconv.Itoa(depth),
		}}
		if r.PermitAddr != "" {
			req.Bus.Args = append(req.Bus.Args, "--permit", r.PermitAddr)
			req.Bus.Permissions = true
		}
	}

	start := time.Now()
	res, err := ad.Run(ctx, req)
	ev := trace.Event{
		Event: trace.AgentFinished, Step: idx + 1, Agent: ag.Name, Attempt: t.Status.Attempt,
		DurationMs:  time.Since(start).Milliseconds(),
		InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens,
		Detail: "exit " + strconv.Itoa(res.ExitCode),
	}
	if err != nil {
		ev.Detail = err.Error()
	}
	if depth > 0 {
		ev.Detail = "answer to a question, " + ev.Detail
	}
	if recErr := t.Apply(ev, nil); recErr != nil && err == nil {
		err = recErr
	}
	return res, err
}

// Answer wakes up an agent of an earlier step to answer a question from the
// bus. The agent gets its own handoff back, so it answers from what it did
// and does not contradict itself.
func (r *Runner) Answer(ctx context.Context, taskID, to, question string, asker bus.Asker) (string, error) {
	steps, err := r.pipeline()
	if err != nil {
		return "", err
	}
	t, err := task.Open(r.Project.TasksDir(), taskID)
	if err != nil {
		return "", err
	}
	idx := returnTarget(steps, asker.Step-1, to)
	stageDir := t.StageDir(idx+1, to)
	handoff, err := os.ReadFile(filepath.Join(stageDir, task.HandoffFile))
	if err != nil {
		return "", fmt.Errorf("agent %s has no handoff.md to answer from", to)
	}
	desc, err := os.ReadFile(filepath.Join(t.Dir, task.DescriptionFile))
	if err != nil {
		return "", err
	}

	prompt := answerPrompt(to, t.ID, question, asker.Agent, string(handoff), string(desc))
	logPath := filepath.Join(t.Dir, task.MessagesDir, "logs",
		fmt.Sprintf("%s-answers-%s-%d.log", to, asker.Agent, time.Now().UnixNano()))
	ctx, cancel := withTimeout(ctx, steps[idx].Timeout)
	defer cancel()
	res, err := r.runAgent(ctx, r.Project.Agent(to), prompt, t, idx, stageDir, logPath, asker.Depth+1)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("agent exited with code %d, log: %s", res.ExitCode, logPath)
	}
	if strings.TrimSpace(res.Output) == "" {
		return "", errors.New("empty answer")
	}
	return res.Output, nil
}

// env is passed to agents and gates. Gates can use it, for example
// `gate: ./check.sh $PIPESPEC_STAGE_DIR`.
func (r *Runner) env(t *task.Task, agentName, stageDir string) []string {
	env := []string{
		"PIPESPEC_PROJECT_DIR=" + r.Project.Root,
		"PIPESPEC_TASK_ID=" + t.ID,
		"PIPESPEC_TASK_DIR=" + t.Dir,
		"PIPESPEC_STAGE_DIR=" + stageDir,
		"PIPESPEC_HANDOFF=" + filepath.Join(stageDir, task.HandoffFile),
		"PIPESPEC_AGENT=" + agentName,
	}
	if a := r.Project.Config.API; a != nil { // the api block of pipespec.yaml, for the api runtime
		for k, v := range map[string]string{"PIPESPEC_API_BASE_URL": a.BaseURL, "PIPESPEC_API_KEY_ENV": a.APIKeyEnv, "PIPESPEC_API_MODEL": a.Model} {
			if v != "" {
				env = append(env, k+"="+v)
			}
		}
	}
	return env
}

func (r *Runner) printf(format string, args ...any) {
	if r.Out != nil {
		fmt.Fprintf(r.out(), r.tr(format), args...)
	}
}

func withTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, d)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
