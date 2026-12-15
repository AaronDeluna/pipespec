package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// A tiny terminal UI for init, without dependencies: colors through ANSI
// codes, arrow keys through `stty` raw mode (macOS, Linux). Where stty is
// missing (Windows), choices are picked by number.

var errCancelled = errors.New("cancelled")

type style struct{ on bool }

func (s style) wrap(code, text string) string {
	if !s.on {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}
func (s style) bold(t string) string   { return s.wrap("1", t) }
func (s style) dim(t string) string    { return s.wrap("2", t) }
func (s style) cyan(t string) string   { return s.wrap("36", t) }
func (s style) green(t string) string  { return s.wrap("32", t) }
func (s style) yellow(t string) string { return s.wrap("33", t) }

type choice struct {
	Label string
	Hint  string // shown dimmed after the label
	Value string
}

type tui struct {
	in  *os.File
	out io.Writer
	s   style
}

func newTUI(in *os.File, out io.Writer) *tui {
	return &tui{in: in, out: out, s: style{on: os.Getenv("NO_COLOR") == ""}}
}

// rawMode switches the terminal to read single keys. restore puts it back.
func (t *tui) rawMode() (restore func(), err error) {
	stty := func(args ...string) (string, error) {
		cmd := exec.Command("stty", args...)
		cmd.Stdin = t.in
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	saved, err := stty("-g")
	if err != nil {
		return nil, err
	}
	if _, err := stty("-icanon", "-echo", "-isig", "min", "1"); err != nil {
		return nil, err
	}
	fmt.Fprint(t.out, "\x1b[?25l") // hide the cursor
	return func() {
		stty(saved)
		fmt.Fprint(t.out, "\x1b[?25h")
	}, nil
}

// selectOne asks to pick one choice with the arrow keys and returns its index.
func (t *tui) selectOne(question string, choices []choice, def int) (int, error) {
	restore, err := t.rawMode()
	if err != nil {
		return t.selectByNumber(question, choices, def)
	}
	defer restore()

	cur := def
	lines := 0
	draw := func() {
		if lines > 0 {
			fmt.Fprintf(t.out, "\x1b[%dA\x1b[J", lines)
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s %s\n", t.s.green("?"), t.s.bold(question))
		for i, c := range choices {
			arrow, mark, label := " ", t.s.dim("○"), c.Label
			if i == cur {
				arrow, mark, label = t.s.cyan(">"), t.s.green("●"), t.s.cyan(c.Label)
			}
			fmt.Fprintf(&b, " %s %s %s", arrow, mark, label)
			if c.Hint != "" {
				b.WriteString(t.s.dim("  " + c.Hint))
			}
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, " %s navigate • %s confirm\n", t.s.cyan("↑↓"), t.s.cyan("Enter"))
		fmt.Fprint(t.out, b.String())
		lines = len(choices) + 2
	}
	draw()

	key := make([]byte, 8)
	for {
		n, err := t.in.Read(key)
		if err != nil {
			return 0, err
		}
		k := string(key[:n])
		switch {
		case k == "\x1b[A" || k == "k":
			cur = (cur - 1 + len(choices)) % len(choices)
		case k == "\x1b[B" || k == "j":
			cur = (cur + 1) % len(choices)
		case k == "\r" || k == "\n":
			fmt.Fprintf(t.out, "\x1b[%dA\x1b[J", lines)
			t.answered(question, choices[cur].Label)
			return cur, nil
		case k == "\x03" || k == "\x1b" || k == "q":
			fmt.Fprintf(t.out, "\x1b[%dA\x1b[J", lines)
			return 0, errCancelled
		case len(k) == 1 && k[0] >= '1' && k[0] <= '9' && int(k[0]-'1') < len(choices):
			cur = int(k[0] - '1')
		default:
			continue
		}
		draw()
	}
}

// selectByNumber is the fallback without raw mode.
func (t *tui) selectByNumber(question string, choices []choice, def int) (int, error) {
	fmt.Fprintf(t.out, "%s %s\n", t.s.green("?"), t.s.bold(question))
	for i, c := range choices {
		line := fmt.Sprintf("  %d) %s", i+1, c.Label)
		if c.Hint != "" {
			line += t.s.dim("  " + c.Hint)
		}
		fmt.Fprintln(t.out, line)
	}
	r := bufio.NewReader(t.in)
	for {
		fmt.Fprintf(t.out, "  number [%d]: ", def+1)
		line, err := r.ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "" {
			if err != nil {
				return 0, errCancelled
			}
			return def, nil
		}
		if n, convErr := strconv.Atoi(line); convErr == nil && n >= 1 && n <= len(choices) {
			return n - 1, nil
		}
	}
}

// input asks for a line of text.
func (t *tui) input(question string) (string, error) {
	fmt.Fprintf(t.out, "%s %s ", t.s.green("?"), t.s.bold(question))
	line, err := bufio.NewReader(t.in).ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" && err != nil {
		return "", errCancelled
	}
	fmt.Fprint(t.out, "\x1b[1A\x1b[2K")
	t.answered(question, line)
	return line, nil
}

// answered prints a question collapsed to one line with its answer.
func (t *tui) answered(question, answer string) {
	fmt.Fprintf(t.out, "%s %s %s\n", t.s.green("✔"), t.s.bold(question), t.s.cyan(answer))
}
