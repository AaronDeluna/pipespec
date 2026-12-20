package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/i18n"
	"github.com/AaronDeluna/pipespec/internal/openspec"
	"github.com/AaronDeluna/pipespec/internal/permit"
	"github.com/AaronDeluna/pipespec/internal/runner"
	"github.com/AaronDeluna/pipespec/internal/scaffold"
	"github.com/AaronDeluna/pipespec/internal/slash"
	"github.com/AaronDeluna/pipespec/internal/task"
	"github.com/AaronDeluna/pipespec/internal/trace"
)

func newInitCmd(opts *options) *cobra.Command {
	var o scaffold.Options
	var noInput bool
	var openspecDir, apiTools, commandsFor string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create pipespec/: pick a language, agent CLI, model and setup",
		Long: "Creates pipespec/ in the project. In a terminal it asks a few questions:\n" +
			"the language of agent instructions, the agent CLI, its default model, and\n" +
			"whether to start from an example flow or an empty config.\n" +
			"If the project has an openspec/ folder, it asks whether to connect OpenSpec:\n" +
			"then its changes run as tasks with `pipespec change`.\n" +
			"Flags answer the questions up front; --no-input takes defaults for the rest\n" +
			"(a found openspec/ is connected).",
		Example: "  pipespec init\n" +
			"  pipespec init --lang ru --runtime codex --model gpt-6-luna\n" +
			"  pipespec init --runtime claude --empty --no-input\n" +
			"  pipespec init --openspec specs/openspec    # OpenSpec in another folder\n" +
			"  pipespec init --openspec none              # do not connect OpenSpec",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			ask := map[string]bool{}
			for _, f := range []string{"lang", "runtime", "model", "empty", "openspec", "api-url", "api-tools"} {
				ask[f] = !cmd.Flags().Changed(f)
			}
			root, err := filepath.Abs(opts.dir)
			if err != nil {
				return err
			}
			switch {
			case ask["openspec"]:
				o.OpenSpec = openspec.Detect(root)
			case openspecDir == "none" || openspecDir == "":
			default:
				d := filepath.ToSlash(filepath.Clean(openspecDir))
				if err := checkOpenSpec(root, d); err != nil {
					return fmt.Errorf("--openspec: %w", err)
				}
				o.OpenSpec = d
			}
			color := false
			if !noInput && isTerminal(os.Stdin) && (ask["lang"] || ask["runtime"] || ask["model"] || ask["empty"] || (ask["openspec"] && o.OpenSpec != "")) {
				t := newTUI(os.Stdin, out)
				color = t.s.on
				if err := askInit(t, &o, ask); err != nil {
					if errors.Is(err, errCancelled) {
						fmt.Fprintln(out, "Cancelled, nothing created.")
						return nil
					}
					return err
				}
			}
			if cmd.Flags().Changed("api-tools") || !ask["api-url"] {
				o.API.Tools = splitList(apiTools)
			}
			dir := filepath.Join(opts.dir, flow.DirName)
			created, err := scaffold.Init(dir, o)
			if err != nil {
				return err
			}
			hint := ""
			root, _ = filepath.Abs(opts.dir)
			if tools := initTools(root, o.Runtime, commandsFor); len(tools) > 0 {
				res, err := slash.Install(root, tools)
				if err != nil {
					return err
				}
				for _, f := range append(res.Written, res.Kept...) {
					created = append(created, filepath.ToSlash(f))
				}
				hint = typedHint(tools, o.Lang)
			}
			printInitDone(out, style{on: color}, o, created, hint)
			return nil
		},
	}
	cmd.Flags().StringVar(&o.Lang, "lang", "en", "language of agent instructions and comments: "+strings.Join(scaffold.Languages, ", "))
	cmd.Flags().StringVar(&o.Runtime, "runtime", "claude", "agent CLI: "+strings.Join(scaffold.Runtimes, ", "))
	cmd.Flags().StringVar(&o.Model, "model", "", "default model of the agents (empty: the CLI's own default)")
	cmd.Flags().BoolVar(&o.Empty, "empty", false, "only a commented pipespec.yaml, no example agents")
	cmd.Flags().StringVar(&o.API.BaseURL, "api-url", "", "runtime api: base URL of an OpenAI-compatible API, e.g. https://llm.corp/v1")
	cmd.Flags().StringVar(&o.API.KeyEnv, "api-key-env", "", "runtime api: environment variable with the key (default PIPESPEC_API_KEY)")
	cmd.Flags().StringVar(&apiTools, "api-tools", "read,write", "runtime api: what agents may do: read, write, shell")
	cmd.Flags().StringVar(&openspecDir, "openspec", "", "OpenSpec folder to connect, relative to the project (none: do not connect)")
	cmd.Flags().StringVar(&commandsFor, "commands", "", "tools to get /pipe: slash commands: "+toolList()+" (default: the agent CLI and the tool folders found; none: skip)")
	cmd.Flags().BoolVar(&noInput, "no-input", false, "do not ask, use flags and defaults")
	return cmd
}

func newFlowCmd(opts *options) *cobra.Command {
	cmd := &cobra.Command{Use: "flow", Short: "Work with the flow"}
	cmd.AddCommand(&cobra.Command{
		Use:   "validate",
		Short: "Check pipespec.yaml and agent folders",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			issues := flow.Validate(p, adapter.Has)
			out := cmd.OutOrStdout()
			for _, i := range issues {
				fmt.Fprintln(out, i)
			}
			if flow.HasErrors(issues) {
				return &ExitError{Code: 1, Msg: "the flow has errors"}
			}
			fmt.Fprintln(out, "✓ flow is valid")
			return nil
		},
	})
	return cmd
}

func newRunCmd(opts *options) *cobra.Command {
	var from, text string
	var noBus, noInput bool
	cmd := &cobra.Command{
		Use:   "run [task-id]",
		Short: "Run one task, or every task in pipespec/tasks",
		Long: "With a task id: starts that task or continues it from where it stopped.\n" +
			"A new task's description comes from --from, -m or an existing pipespec/tasks/<id>/task.md.\n\n" +
			"Without an id: runs every task in pipespec/tasks one after another. That is\n" +
			"new folders with only a task.md, tasks in progress and tasks waiting for approval.\n" +
			"Escalated tasks are skipped: fix the cause and run them by id.\n\n" +
			"When a step waits for a human, run shows its result and asks you to accept it,\n" +
			"send it back with a note, or decide later. When an agent wants to do something\n" +
			"its settings do not allow (Claude Code), run asks you to allow or deny it.\n" +
			"Use --no-input to never ask: human gates stop and wait, other actions are denied.",
		Example: "  pipespec run                              # every task in pipespec/tasks\n" +
			"  pipespec run TEST-111 --from ticket.md    # a new task\n" +
			"  pipespec run TEST-111                     # continue one task",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.validProject()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			lang := p.Config.Lang
			desc := text
			if from != "" {
				data, err := os.ReadFile(from)
				if err != nil {
					return err
				}
				desc = string(data)
			}

			ids := args
			if len(args) == 0 {
				if desc != "" {
					return errors.New("--from and -m create a new task, give it an id: pipespec run <task-id> --from ...")
				}
				var escalated []string
				if ids, escalated, err = task.Queue(p.TasksDir()); err != nil {
					return err
				}
				for _, id := range escalated {
					say(out, lang, "skip %s: escalated, fix it and run: pipespec run %s\n", id, id)
				}
				if len(ids) == 0 {
					sayln(out, lang, "Nothing to run. Start a task: pipespec run <task-id> --from ticket.md")
					sayln(out, lang, "or put a task.md into pipespec/tasks/<task-id>/ and run again.")
					return nil
				}
				say(out, lang, "Tasks to run: %s\n", strings.Join(ids, ", "))
			}

			s, err := newSession(cmd, p, noBus, noInput)
			if err != nil {
				return err
			}
			defer s.close()

			escalated := 0
			for _, id := range ids {
				if len(ids) > 1 {
					printHeader(out, id)
				}
				state, err := s.run(cmd.Context(), id, desc)
				if err != nil && cmd.Context().Err() != nil {
					return interrupted(out, lang, "pipespec run "+id)
				}
				if err != nil {
					if len(ids) == 1 {
						return err
					}
					fmt.Fprintf(out, "✗ %s: %v\n", id, err)
					escalated++
					continue
				}
				if state == task.Escalated {
					escalated++
				}
			}
			if escalated > 0 {
				return &ExitError{Code: 2, Msg: "some tasks need a human"}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "file with the new task's description")
	cmd.Flags().StringVarP(&text, "message", "m", "", "new task's description as text")
	cmd.Flags().BoolVar(&noBus, "no-bus", false, "do not attach the bus (ask tool) to agents")
	cmd.Flags().BoolVar(&noInput, "no-input", false, "never ask in the terminal: stop at human gates, deny agent actions (for CI)")
	cmd.MarkFlagsMutuallyExclusive("from", "message")
	return cmd
}

// session is a runner set up for the terminal: the bus, the permission broker
// and, when there is a person at the keyboard, review of human gates.
type session struct {
	p           *flow.Project
	r           *runner.Runner
	in          *bufio.Reader // nil when nobody can be asked
	out         io.Writer
	interactive bool
	closers     []func()
}

func newSession(cmd *cobra.Command, p *flow.Project, noBus, noInput bool) (*session, error) {
	out := cmd.OutOrStdout()
	s := &session{p: p, r: runner.New(p, out), out: out, interactive: !noInput && isTerminal(os.Stdin)}
	s.r.Live = out == io.Writer(os.Stdout) && isTerminal(os.Stdout)
	if s.r.Live {
		s.r.Width = func() int { return runner.TermWidth(os.Stdout) }
	}
	if !noBus {
		var err error
		if s.r.BusCommand, err = os.Executable(); err != nil {
			return nil, err
		}
	}
	if s.interactive {
		s.in = bufio.NewReader(cmd.InOrStdin())
		if s.r.BusCommand != "" { // permission requests travel through the bus
			dec := newTerminalDecider(s.in, out)
			dec.lang, dec.said = p.Config.Lang, s.r.LastSaid
			broker, err := permit.Listen(func(req permit.Request) permit.Decision {
				defer s.r.HoldStatus()() // no spinner over the question
				return dec.Decide(req)
			})
			if err != nil {
				return nil, err
			}
			s.closers = append(s.closers, func() { broker.Close() })
			s.r.PermitAddr = broker.Addr()
		}
	}
	return s, nil
}

func (s *session) run(ctx context.Context, id, desc string) (task.State, error) {
	if s.interactive {
		return runInteractive(ctx, s.p, s.r, id, desc, s.in, s.out)
	}
	return s.r.Run(ctx, id, desc)
}

func (s *session) close() {
	for _, c := range s.closers {
		c()
	}
}

// printHeader separates tasks when several run one after another.
func printHeader(out io.Writer, id string) {
	fmt.Fprintf(out, "\n━━ %s %s\n", id, strings.Repeat("━", max(0, 56-len(id))))
}

func newStatusCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "status [task-id]",
		Short: "Show where a task is now, or list active tasks",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			if len(args) == 0 {
				return listTasks(cmd, p)
			}
			t, err := task.Open(p.TasksDir(), args[0])
			if err != nil {
				return err
			}
			s := t.Status
			out := cmd.OutOrStdout()
			lang := p.Config.Lang
			say(out, lang, "Task:     %s\n", s.Task)
			say(out, lang, "State:    %s\n", stateText(lang, s.State))
			say(out, lang, "Step:     %d (%s), attempt %d\n", s.Step, s.Agent, s.Attempt)
			if s.Reason != "" {
				say(out, lang, "Reason:   %s\n", s.Reason)
			}
			if s.Feedback != "" {
				say(out, lang, "Feedback: %s\n", s.Feedback)
			}
			say(out, lang, "Folder:   %s\n", t.Dir)
			say(out, lang, "Updated:  %s\n", s.Updated.Local().Format("2006-01-02 15:04:05"))
			return nil
		},
	}
}

func newApproveCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "approve <task-id>",
		Short: "Accept a step that waits for a human",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.validProject()
			if err != nil {
				return err
			}
			return runner.New(p, cmd.OutOrStdout()).Approve(args[0])
		},
	}
}

func newRejectCmd(opts *options) *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:     "reject <task-id> -m <reason>",
		Short:   "Reject a step that waits for a human",
		Example: `  pipespec reject TEST-111 -m "the plan has no migration rollback"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(reason) == "" {
				return errors.New("give a reason: -m \"...\" (the agent gets it as feedback)")
			}
			p, err := opts.validProject()
			if err != nil {
				return err
			}
			return runner.New(p, cmd.OutOrStdout()).Reject(args[0], reason)
		},
	}
	cmd.Flags().StringVarP(&reason, "message", "m", "", "what is wrong (sent to the agent)")
	return cmd
}

func newTraceCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "trace <task-id>",
		Short: "Show a task's history: steps, gates, tokens",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			t, err := task.Open(p.TasksDir(), args[0])
			if err != nil {
				return err
			}
			events, err := trace.Read(t.TracePath())
			if err != nil {
				return err
			}
			printTrace(cmd, events)
			return nil
		},
	}
}

func newArchiveCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "archive <task-id>",
		Short: "Move a task to tasks/archive/<yyyy-mm>/",
		Long:  "Done tasks are archived automatically. Use this for abandoned or escalated tasks.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.project()
			if err != nil {
				return err
			}
			t, err := task.Open(p.TasksDir(), args[0])
			if err != nil {
				return err
			}
			if err := t.Archive(p.TasksDir(), time.Now()); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "✓ %s → %s\n", t.ID, t.Dir)
			return nil
		},
	}
}

func listTasks(cmd *cobra.Command, p *flow.Project) error {
	tasks, err := task.List(p.TasksDir())
	if err != nil {
		return err
	}
	ready, _, err := task.Queue(p.TasksDir())
	if err != nil {
		return err
	}
	var fresh []string // only task.md, not started yet
	for _, id := range ready {
		if !task.Exists(p.TasksDir(), id) {
			fresh = append(fresh, id)
		}
	}
	out := cmd.OutOrStdout()
	lang := p.Config.Lang
	if len(tasks) == 0 && len(fresh) == 0 {
		sayln(out, lang, "No active tasks. Start one: pipespec run <task-id> --from ticket.md")
		return nil
	}
	for _, t := range tasks {
		s := t.Status
		say(out, lang, "%-14s step %d %-12s %s\n", t.ID, s.Step, s.Agent, stateText(lang, s.State))
	}
	for _, id := range fresh {
		say(out, lang, "%-14s %-19s new, starts with: pipespec run\n", id, "")
	}
	return nil
}

func printTrace(cmd *cobra.Command, events []trace.Event) {
	out := cmd.OutOrStdout()
	var in, outTok int
	for _, e := range events {
		line := e.Time.Local().Format("01-02 15:04:05") + "  " + fmt.Sprintf("%-17s", e.Event)
		if e.Step > 0 {
			line += fmt.Sprintf(" %d", e.Step)
		}
		if e.Agent != "" {
			line += " " + e.Agent
		}
		if e.Attempt > 0 {
			line += fmt.Sprintf(" #%d", e.Attempt)
		}
		if e.Detail != "" {
			line += "  " + e.Detail
		}
		if e.DurationMs > 0 {
			line += fmt.Sprintf("  %s", (time.Duration(e.DurationMs) * time.Millisecond).Round(time.Second))
		}
		if e.InputTokens+e.OutputTokens > 0 {
			line += fmt.Sprintf("  tokens %d/%d", e.InputTokens, e.OutputTokens)
		}
		in += e.InputTokens
		outTok += e.OutputTokens
		fmt.Fprintln(out, line)
	}
	if in+outTok > 0 {
		fmt.Fprintf(out, "\nTotal tokens: input %d, output %d\n", in, outTok)
	}
}

func stateText(lang string, s task.State) string {
	switch s {
	case task.Running:
		return i18n.T(lang, "running")
	case task.WaitingApproval:
		return i18n.T(lang, "waiting for approval (pipespec approve / reject)")
	case task.Escalated:
		return i18n.T(lang, "escalated, needs a human")
	case task.Done:
		return i18n.T(lang, "done")
	}
	return string(s)
}
