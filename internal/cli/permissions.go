package cli

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/AaronDeluna/pipespec/internal/permit"
)

// terminalDecider asks the person at the terminal about agent actions.
type terminalDecider struct {
	in     *bufio.Reader
	out    io.Writer
	always map[string]bool // exact actions allowed for the rest of this run
}

func newTerminalDecider(in *bufio.Reader, out io.Writer) *terminalDecider {
	return &terminalDecider{in: in, out: out, always: map[string]bool{}}
}

func (d *terminalDecider) Decide(r permit.Request) permit.Decision {
	key := permit.Key(r)
	if d.always[key] {
		fmt.Fprintf(d.out, "  ✓ %s allowed again: %s\n", r.Tool, firstLine(permit.Summary(r)))
		return permit.Decision{Allow: true}
	}

	fmt.Fprintf(d.out, "\n⚠ %s wants to use %s:\n", r.Agent, r.Tool)
	for _, l := range strings.Split(permit.Summary(r), "\n") {
		fmt.Fprintln(d.out, "    "+l)
	}
	drain(d.in) // whatever was typed or pasted before the question is not an answer
	const question = "  [y] allow once  [a] allow this exact action for the run  [n] deny: "
	fmt.Fprint(d.out, question)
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
			why, _ := ask(d.in, d.out, "  Why? (optional, the agent gets this): ")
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
				fmt.Fprint(d.out, "  type y, a or n: ")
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
