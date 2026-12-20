package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/i18n"
	"github.com/AaronDeluna/pipespec/internal/runner"
	"github.com/AaronDeluna/pipespec/internal/task"
)

// previewLines is how much of a handoff is shown before asking.
const previewLines = 40

// runInteractive runs the task and, whenever a step waits for a human,
// shows its result and asks right in the terminal. It returns when the task
// is done, escalated, or the person chooses to decide later.
func runInteractive(ctx context.Context, p *flow.Project, r *runner.Runner, id, desc string, reader *bufio.Reader, out io.Writer) (task.State, error) {
	for {
		state, err := r.Run(ctx, id, desc)
		desc = "" // only the first run may create the task
		if err != nil || state != task.WaitingApproval {
			return state, err
		}
		again, err := review(p, id, reader, out)
		if err != nil || !again {
			return state, err
		}
	}
}

// review shows the result of the waiting step and asks for a decision.
// It returns true when the task should continue right away.
func review(p *flow.Project, id string, in *bufio.Reader, out io.Writer) (bool, error) {
	lang := p.Config.Lang
	t, err := task.Open(p.TasksDir(), id)
	if err != nil {
		return false, err
	}
	s := t.Status
	handoff := filepath.Join(t.StageDir(s.Step, s.Agent), task.HandoffFile)

	fmt.Fprintln(out, strings.Repeat("─", 60))
	say(out, lang, "Step %d (%s) is done and waits for your review.\n", s.Step, s.Agent)
	say(out, lang, "Result: %s\n\n", relTo(p.Root, handoff))
	printPreview(out, lang, handoff)
	fmt.Fprintln(out, strings.Repeat("─", 60))

	// The runner prints its own "Next: pipespec run" hints; here we continue by ourselves.
	quiet := runner.New(p, io.Discard)
	for {
		answer, ok := ask(in, out, i18n.T(lang, "Accept? [y] accept  [n] send back with a note  [l] decide later: "))
		switch strings.ToLower(answer) {
		case "y", "yes":
			if err := quiet.Approve(id); err != nil {
				return false, err
			}
			sayln(out, lang, "✓ accepted")
			return true, nil
		case "n", "no":
			note, ok := ask(in, out, i18n.T(lang, "What should be fixed? (the agent gets this): "))
			for note == "" && ok {
				sayln(out, lang, "  a note is required, the agent needs to know what to fix")
				note, ok = ask(in, out, i18n.T(lang, "What should be fixed? "))
			}
			if note == "" {
				say(out, lang, "⏸ left waiting. Later: pipespec run %s\n", id)
				return false, nil
			}
			if err := quiet.Reject(id, note); err != nil {
				return false, err
			}
			sayln(out, lang, "↩ sent back with your note")
			return true, nil
		case "l", "later", "":
			if answer == "" && ok {
				continue // just Enter: ask again
			}
			say(out, lang, "⏸ left waiting. Later: pipespec run %s\n", id)
			return false, nil
		default:
			sayln(out, lang, "  type y, n or l")
		}
	}
}

// ask prints a question and reads one line. ok is false when input ended.
func ask(in *bufio.Reader, out io.Writer, question string) (string, bool) {
	fmt.Fprint(out, question)
	return readAnswer(in, out)
}

// readAnswer reads one line of the answer.
func readAnswer(in *bufio.Reader, out io.Writer) (string, bool) {
	line, err := in.ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(out)
		return "", false
	}
	return strings.TrimSpace(line), true
}

// drain drops input that is already buffered: lines typed or pasted before a
// question was asked, or the rest of a paste after its first line.
func drain(in *bufio.Reader) {
	if n := in.Buffered(); n > 0 {
		in.Discard(n)
	}
}

func printPreview(out io.Writer, lang, path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		say(out, lang, "(cannot read the result: %v)\n", err)
		return
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	shown := lines
	if len(lines) > previewLines {
		shown = lines[:previewLines]
	}
	for _, l := range shown {
		fmt.Fprintln(out, "  "+l)
	}
	if rest := len(lines) - len(shown); rest > 0 {
		say(out, lang, "  … %d more lines in the file\n", rest)
	}
}

// isTerminal reports whether f is an interactive terminal. /dev/null is a
// character device too, so it is ruled out explicitly.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	if null, err := os.Stat(os.DevNull); err == nil && os.SameFile(info, null) {
		return false
	}
	return true
}

func relTo(base, path string) string {
	if rel, err := filepath.Rel(base, path); err == nil {
		return rel
	}
	return path
}

// say prints a message in the project language.
func say(out io.Writer, lang, format string, args ...any) {
	fmt.Fprintf(out, i18n.T(lang, format), args...)
}

func sayln(out io.Writer, lang, text string) {
	fmt.Fprintln(out, i18n.T(lang, text))
}
