package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/i18n"
	"github.com/AaronDeluna/pipespec/internal/openspec"
	"github.com/AaronDeluna/pipespec/internal/task"
)

func newChangeCmd(opts *options) *cobra.Command {
	var noBus, noInput, yes, keepGoing bool
	cmd := &cobra.Command{
		Use:   "change [name]",
		Short: "Run OpenSpec changes through the flow",
		Long: "Runs an OpenSpec change as a task: the task id is the change name, the task\n" +
			"description is the change's proposal, design, tasks and spec deltas.\n" +
			"OpenSpec has to be connected: `openspec:` in pipespec.yaml (init and settings do it).\n\n" +
			"With a name: starts that change or continues its task from where it stopped.\n\n" +
			"Without a name: runs every active change one after another, in name order.\n" +
			"It shows the list and asks first. It stops at the first change that is not done,\n" +
			"since the next ones may build on it; --keep-going runs the rest anyway.\n" +
			"Done changes and escalated tasks are skipped.\n\n" +
			"When a change is done, archive it in OpenSpec: openspec archive <name>.",
		Example: "  pipespec change add-login          # one change\n" +
			"  pipespec change                    # every active change\n" +
			"  pipespec change --yes --no-input   # every change, without questions (CI)",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := opts.validProject()
			if err != nil {
				return err
			}
			dir := p.OpenSpecDir()
			if dir == "" {
				return openSpecMissing(p)
			}
			out := cmd.OutOrStdout()
			lang := p.Config.Lang

			var names []string
			if len(args) == 1 {
				if err := task.CheckID(args[0]); err != nil {
					return err
				}
				name := args[0]
				if !task.Exists(p.TasksDir(), name) {
					if _, err := task.Open(p.TasksDir(), name); err == nil {
						say(out, lang, "%s is already done (the task is archived). Archive the change: openspec archive %s\n", name, name)
						return nil
					}
					if !openspec.Exists(dir, name) {
						return fmt.Errorf("no OpenSpec change %q in %s, see: ls %s", name, filepath.Join(dir, "changes"), filepath.Join(dir, "changes"))
					}
				}
				names = args
			} else {
				if names, err = pickChanges(p, dir, out); err != nil || len(names) == 0 {
					return err
				}
			}

			s, err := newSession(cmd, p, noBus, noInput)
			if err != nil {
				return err
			}
			defer s.close()
			s.r.Again = "pipespec change %s"
			if len(args) == 0 {
				s.r.Again = "pipespec change"
			}
			if len(args) == 0 && !yes && s.interactive {
				question := i18n.T(lang, "Run this change?")
				if len(names) > 1 {
					question = fmt.Sprintf(i18n.T(lang, "Run %d changes one after another?"), len(names))
				}
				ok, err := confirm(s, question)
				if err != nil || !ok {
					if err == nil {
						sayln(out, lang, "Cancelled, nothing started.")
					}
					return err
				}
			}

			var results []changeResult
			for i, name := range names {
				if len(names) > 1 {
					printHeader(out, name)
				}
				desc := ""
				if !task.Exists(p.TasksDir(), name) {
					rel, _ := filepath.Rel(p.Root, openspec.ChangeDir(dir, name))
					if desc, err = openspec.Describe(dir, name, rel); err != nil {
						return err
					}
				}
				state, err := s.run(cmd.Context(), name, desc)
				if err != nil && cmd.Context().Err() != nil {
					again := "pipespec change"
					if len(args) == 1 {
						again += " " + name
					}
					return interrupted(out, lang, again)
				}
				if err != nil {
					if len(names) == 1 {
						return err
					}
					fmt.Fprintf(out, "✗ %s: %v\n", name, err)
				}
				results = append(results, changeResult{name, state, err})
				if state == task.Done {
					say(out, lang, "✓ change %s is done. Archive it in OpenSpec: openspec archive %s\n", name, name)
					continue
				}
				if !keepGoing && i < len(names)-1 {
					rest := names[i+1:]
					say(out, lang, "\nStopped: %s is not done, the next changes may build on it.\n", name)
					say(out, lang, "Not started: %s. Run them anyway: pipespec change --keep-going\n", strings.Join(rest, ", "))
					break
				}
			}
			if len(names) > 1 {
				printSummary(out, lang, results)
			}
			for _, r := range results {
				if r.err != nil || r.state == task.Escalated {
					return &ExitError{Code: 2, Msg: "some changes need a human"}
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask before running every change")
	cmd.Flags().BoolVar(&keepGoing, "keep-going", false, "go on with the next change when one is not done")
	cmd.Flags().BoolVar(&noBus, "no-bus", false, "do not attach the bus (ask tool) to agents")
	cmd.Flags().BoolVar(&noInput, "no-input", false, "never ask in the terminal: stop at human gates, deny agent actions (for CI)")
	return cmd
}

// openSpecMissing explains how to connect OpenSpec.
func openSpecMissing(p *flow.Project) error {
	if found := openspec.Detect(p.Root); found != "" {
		return fmt.Errorf("OpenSpec is not connected, but %s/ is here. Connect it: pipespec settings --openspec %s", found, found)
	}
	return errors.New("OpenSpec is not connected. Point to its folder: pipespec settings --openspec <folder>")
}

type changeCheck struct {
	skip string // why the change is not run; "" means run it
}

// classify says whether a change should run when all changes are run.
func classify(p *flow.Project, dir, name string) changeCheck {
	lang := p.Config.Lang
	if err := task.CheckID(name); err != nil {
		return changeCheck{i18n.T(lang, "the name cannot be a task id, skipped")}
	}
	if task.Exists(p.TasksDir(), name) {
		t, err := task.Open(p.TasksDir(), name)
		switch {
		case err != nil:
			return changeCheck{err.Error()}
		case t.Status.State == task.Escalated:
			return changeCheck{fmt.Sprintf(i18n.T(lang, "escalated, fix it and run: pipespec change %s"), name)}
		case t.Status.State == task.Done:
			return changeCheck{i18n.T(lang, "done")}
		}
		return changeCheck{}
	}
	if _, err := task.Open(p.TasksDir(), name); err == nil {
		return changeCheck{fmt.Sprintf(i18n.T(lang, "already done (the task is archived). Archive the change: openspec archive %s"), name)}
	}
	if !openspec.Exists(dir, name) {
		return changeCheck{fmt.Sprintf(i18n.T(lang, "no such change in %s"), filepath.Join(dir, "changes"))}
	}
	return changeCheck{}
}

// pickChanges lists the active changes and says which of them will run.
func pickChanges(p *flow.Project, dir string, out io.Writer) ([]string, error) {
	lang := p.Config.Lang
	all, err := openspec.Changes(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, name := range all {
		if c := classify(p, dir, name); c.skip != "" {
			say(out, lang, "skip %s: %s\n", name, c.skip)
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		sayln(out, lang, "No OpenSpec changes to run. Create one with OpenSpec, then: pipespec change <name>")
		return nil, nil
	}
	sayln(out, lang, "OpenSpec changes to run, in this order:")
	for i, n := range names {
		state := i18n.T(lang, "new")
		if task.Exists(p.TasksDir(), n) {
			if t, err := task.Open(p.TasksDir(), n); err == nil {
				state = fmt.Sprintf(i18n.T(lang, "step %d (%s), %s"), t.Status.Step, t.Status.Agent, stateText(lang, t.Status.State))
			}
		}
		fmt.Fprintf(out, "  %d. %-28s %s\n", i+1, n, state)
	}
	return names, nil
}

// confirm asks a yes/no question; the default is no.
func confirm(s *session, question string) (bool, error) {
	fmt.Fprintf(s.out, "%s [y/N] ", question)
	line, err := s.in.ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(s.out)
		return false, nil
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes", "д", "да":
		return true, nil
	}
	return false, nil
}

type changeResult struct {
	name  string
	state task.State
	err   error
}

func printSummary(out io.Writer, lang string, results []changeResult) {
	sayln(out, lang, "\nSummary:")
	for _, r := range results {
		mark, text := "•", stateText(lang, r.state)
		switch {
		case r.err != nil:
			mark, text = "✗", r.err.Error()
		case r.state == task.Done:
			mark = "✓"
		case r.state == task.Escalated:
			mark = "✗"
		}
		fmt.Fprintf(out, "  %s %-28s %s\n", mark, r.name, text)
	}
}
