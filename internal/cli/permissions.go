package cli

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/AaronDeluna/pipespec/internal/i18n"
	"github.com/AaronDeluna/pipespec/internal/permit"
)

// terminalDecider asks the person at the terminal about agent actions.
type terminalDecider struct {
	in     *bufio.Reader
	out    io.Writer
	always map[string]bool // exact actions allowed for the rest of this run
	lang   string
	said   func(agent string) string // what the agent said right before, may be nil
}

func newTerminalDecider(in *bufio.Reader, out io.Writer) *terminalDecider {
	return &terminalDecider{in: in, out: out, always: map[string]bool{}}
}

// maxSaid keeps the agent's words in the question short.
const maxSaid = 240

func (d *terminalDecider) Decide(r permit.Request) permit.Decision {
	lang := d.lang
	key := permit.Key(r)
	if d.always[key] {
		say(d.out, lang, "  ✓ %s allowed again: %s\n", r.Tool, firstLine(permit.Action(r)))
		return permit.Decision{Allow: true}
	}

	say(d.out, lang, "\n⚠ %s wants to use %s:\n", r.Agent, r.Tool)
	// In words first: the person decides by what the agent wants, the
	// command is the detail.
	if why := permit.Reason(r); why != "" {
		say(d.out, lang, "    why: %s\n", why)
	} else if d.said != nil {
		if s := d.said(r.Agent); s != "" {
			if rs := []rune(s); len(rs) > maxSaid {
				s = string(rs[:maxSaid]) + "…"
			}
			say(d.out, lang, "    the agent says: %s\n", s)
		}
	}
	for _, l := range strings.Split(permit.Action(r), "\n") {
		fmt.Fprintln(d.out, "    $ "+l)
	}
	drain(d.in) // whatever was typed or pasted before the question is not an answer
	fmt.Fprint(d.out, i18n.T(lang, "  [y] allow once  [a] allow this exact action for the run  [n] deny: "))
	var junk time.Time // when the last line that is not an answer came
	for {
		answer, ok := readAnswer(d.in, d.out)
		switch strings.ToLower(answer) {
		case "y", "yes":
			return permit.Decision{Allow: true}
		case "a", "always":
			d.always[key] = true
			return permit.Decision{Allow: true}
		case "n", "no":
			why, _ := ask(d.in, d.out, i18n.T(lang, "  Why? (optional, the agent gets this): "))
			if why == "" {
				why = "denied by the user"
			}
			return permit.Decision{Message: why}
		default:
			if !ok {
				return permit.Decision{Message: "no one answered the permission request"}
			}
			// A paste arrives as many lines at once: drop the rest of it and
			// repeat the question once, not once per line.
			drain(d.in)
			burst := time.Since(junk) < 300*time.Millisecond
			junk = time.Now()
			if !burst {
				fmt.Fprint(d.out, i18n.T(lang, "  type y, a or n: "))
			}
		}
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
