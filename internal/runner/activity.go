package runner

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/i18n"
)

var activityMark = map[string]string{
	adapter.Say:    "›",
	adapter.Run:    "$",
	adapter.Read:   "◦ read",
	adapter.Edit:   "✎",
	adapter.Search: "⌕",
	adapter.Tool:   "⚙",
}

const (
	defaultWidth  = 120 // when the terminal width is unknown, as in a log file
	maxSayLines   = 30  // a longer message is cut, the full text is in agent.log
	maxCmdLines   = 3   // the first line of a command, wrapped
	maxFailLines  = 4   // the end of a failed command's output
	maxThinkLines = 6   // a reasoning summary is a hint, not the main text
)

// look is how activity is printed: the width to wrap at, colors, language.
type look struct {
	width int
	color bool
	lang  string
}

func (l look) paint(code, s string) string {
	if !l.color || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// printActivity prints one agent action so that a person can follow it:
// messages in full, wrapped to the terminal; commands with the comment that
// explains them; failures with the end of what the command printed.
func printActivity(w io.Writer, indent string, a adapter.Activity, l look) {
	width := l.width
	if width <= 0 {
		width = defaultWidth
	}
	width -= runeLen(indent)
	if width < 40 {
		width = 40
	}
	put := func(prefix, text string) { fmt.Fprintf(w, "%s%s%s\n", indent, prefix, text) }

	switch a.Kind {
	case adapter.Say:
		lines := wrapText(strings.TrimSpace(a.Text), width-2)
		if len(lines) > maxSayLines {
			lines = append(lines[:maxSayLines], "…")
		}
		for i, s := range lines {
			if i == 0 {
				put(l.paint("36", "›")+" ", s)
			} else {
				put("  ", s)
			}
		}

	case adapter.Run:
		comment, code, more := splitCommand(a.Text)
		if comment != "" {
			put("", l.paint("2", "# "+clipLine(comment, width-2)))
		}
		if code == "" {
			return
		}
		lines := wrapText(code, width-2)
		if len(lines) > maxCmdLines {
			lines = lines[:maxCmdLines]
			lines[maxCmdLines-1] = clipLine(lines[maxCmdLines-1]+" …", width-2)
		}
		if more > 0 {
			lines[len(lines)-1] += l.paint("2", fmt.Sprintf(i18n.T(l.lang, "  (+%d lines)"), more))
		}
		for i, s := range lines {
			if i == 0 {
				put(l.paint("33", "$")+" ", s)
			} else {
				put("  ", s)
			}
		}

	case adapter.Think:
		text := strings.Trim(strings.TrimSpace(a.Text), "*") // summaries come as **Title**
		lines := wrapText(text, width-2)
		if len(lines) > maxThinkLines {
			lines = append(lines[:maxThinkLines], "…")
		}
		for i, s := range lines {
			if i == 0 {
				put(l.paint("2", "∴ "+s), "")
			} else {
				put(l.paint("2", "  "+s), "")
			}
		}

	case adapter.Fail:
		put("  ", l.paint("31", "✗ "+clipLine(firstLine(strings.TrimSpace(a.Text)), width-4)))
		for _, s := range wrapCause(failLines(a.Output, maxFailLines), width-4) {
			put("    ", l.paint("2", s))
		}

	default:
		mark := i18n.T(l.lang, activityMark[a.Kind])
		if mark == "" {
			mark = "·"
		}
		text := strings.Join(strings.Fields(a.Text), " ")
		if text == "" {
			return
		}
		put(mark+" ", clipLine(text, width-runeLen(mark)-1))
	}
}

// splitCommand takes the leading comment lines of a command apart from the
// code: agents often start a command with "# what this does". more is the
// number of code lines after the first one.
func splitCommand(cmd string) (comment, code string, more int) {
	var notes, rest []string
	for _, line := range strings.Split(strings.TrimSpace(cmd), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case len(rest) == 0 && strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "#!"):
			notes = append(notes, strings.TrimSpace(strings.TrimLeft(line, "#")))
		default:
			rest = append(rest, line)
		}
	}
	comment = strings.Join(notes, " ")
	if len(rest) > 0 {
		code, more = rest[0], len(rest)-1
	}
	return comment, code, more
}

// wrapText breaks text into lines of at most width runes, at spaces where it
// can. Line breaks in the text are kept.
func wrapText(text string, width int) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		para = strings.TrimRight(para, " \t")
		if para == "" {
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
			continue
		}
		line := ""
		for _, word := range strings.Fields(para) {
			for runeLen(word) > width { // a word longer than the line: cut it
				if line != "" {
					out, line = append(out, line), ""
				}
				r := []rune(word)
				out, word = append(out, string(r[:width])), string(r[width:])
			}
			switch {
			case line == "":
				line = word
			case runeLen(line)+1+runeLen(word) <= width:
				line += " " + word
			default:
				out, line = append(out, line), word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// failLines picks what explains a failure from a command's output: the
// first lines that name an error, or else its last lines. Tools like Maven
// print the cause first and boilerplate at the end.
func failLines(s string, n int) []string {
	var all, errs []string
	seen := map[string]bool{}
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimRight(l, " \t\r")
		t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "[ERROR]"))
		low := strings.ToLower(t)
		if t == "" || strings.HasPrefix(low, "[help") || containsAny(low, buildNoise...) {
			continue
		}
		all = append(all, l)
		if !seen[t] && containsAny(low, "error", "denied", "not found", "no such", "failed", "failure", "exception", "fatal", "cannot", "could not", "unable") {
			seen[t] = true
			errs = append(errs, l)
		}
	}
	if len(errs) > 0 {
		if len(errs) > n {
			errs = errs[:n]
		}
		return errs
	}
	if len(all) > n {
		all = all[len(all)-n:]
	}
	return all
}

// buildNoise are lines build tools print after every failure: they never
// say what failed.
var buildNoise = []string{
	"re-run maven", "for more information about the errors", "full debug logging",
	"to see the full stack trace", "after correcting the problems", "build failure",
	"total time:", "finished at:",
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func clipLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); n > 1 && len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

// showCause prints the lines of a failed gate's output that explain it.
func (r *Runner) showCause(output, logPath string) {
	if r.Out == nil {
		return
	}
	l := r.look()
	width := l.width
	if width <= 0 {
		width = defaultWidth
	}
	for _, s := range wrapCause(failLines(output, maxFailLines), width-4) {
		fmt.Fprintf(r.out(), "    %s\n", l.paint("2", s))
	}
	if logPath != "" {
		if rel, err := filepath.Rel(r.Project.Root, logPath); err == nil {
			logPath = rel
		}
		fmt.Fprintf(r.out(), "    %s\n", l.paint("2", fmt.Sprintf(r.tr("log: %s"), logPath)))
	}
}

// wrapCause wraps each error line to the width, at most 3 lines each: the
// reason is often at the end of a long line.
func wrapCause(lines []string, width int) []string {
	var out []string
	for _, line := range lines {
		w := wrapText(line, width)
		if len(w) > 3 {
			w = append(w[:2], "… "+string([]rune(line)[max(0, runeLen(line)-width+2):]))
		}
		out = append(out, w...)
	}
	return out
}
