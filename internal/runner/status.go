package runner

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// status is the live line at the bottom of the run output: a spinner while an
// agent or a gate works, replaced by ✓ or ✗ when it ends. Everything else the
// runner prints goes through it, so lines land above the spinner.
//
// Without a terminal (Live off) nothing is redrawn: only the final ✓ or ✗
// line is printed.
type status struct {
	mu     sync.Mutex
	w      io.Writer
	live   bool
	color  bool
	label  string
	start  time.Time
	frame  int
	active bool
	held   int
	later  []byte    // printed while held: shown after the question
	last   time.Time // when something was last printed
	quiet  string    // format of the note "nothing happened for %s"
	agent  bool      // an agent works, not a gate: only then the quiet note helps
	stop   chan struct{}
	done   chan struct{}
}

// quietAfter is how long without output before the spinner says so.
const quietAfter = 20 * time.Second

var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func newStatus(w io.Writer, live bool) *status {
	return &status{w: w, live: live, color: live && os.Getenv("NO_COLOR") == ""}
}

func (s *status) paint(code, text string) string {
	if !s.color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// Write prints text above the spinner.
func (s *status) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.w == nil {
		return len(p), nil
	}
	if s.held > 0 { // a question is on screen: do not print into it
		s.later = append(s.later, p...)
		return len(p), nil
	}
	if s.shown() {
		io.WriteString(s.w, "\r\x1b[2K")
	}
	s.last = time.Now()
	n, err := s.w.Write(p)
	if s.shown() && (len(p) == 0 || p[len(p)-1] == '\n') {
		s.draw()
	}
	return n, err
}

func (s *status) shown() bool { return s.live && s.active && s.held == 0 }

// draw writes the spinner line; the caller holds mu.
func (s *status) draw() {
	el := "· " + formatElapsed(time.Since(s.start))
	// An agent that thinks or writes a long file sends nothing for minutes:
	// say so, so that it does not look stuck.
	if q := time.Since(s.last); s.agent && s.quiet != "" && q >= quietAfter && !s.last.IsZero() {
		el += " · " + fmt.Sprintf(s.quiet, formatElapsed(q))
	}
	fmt.Fprintf(s.w, "\r\x1b[2K%s %s %s", s.paint("36", spinFrames[s.frame%len(spinFrames)]), s.label, s.paint("2", el))
}

// begin shows the spinner with label until end is called.
func (s *status) begin(label string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.label, s.start, s.frame, s.active, s.agent = label, time.Now(), 0, true, false
	s.last = s.start
	if !s.live || s.w == nil {
		return
	}
	s.stop, s.done = make(chan struct{}), make(chan struct{})
	if s.held == 0 {
		s.draw()
	}
	go func(stop, done chan struct{}) {
		defer close(done)
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				s.mu.Lock()
				s.frame++
				if s.shown() {
					s.draw()
				}
				s.mu.Unlock()
			}
		}
	}(s.stop, s.done)
}

// beginAgent is begin for an agent: when it goes quiet for long, the
// spinner says so, as it may think or write a long file.
func (s *status) beginAgent(label string) {
	s.begin(label)
	s.mu.Lock()
	s.agent = true
	s.mu.Unlock()
}

// end stops the spinner. With text it prints "✓ text" or "✗ text" with the
// time it took; with an empty text it only clears the line.
func (s *status) end(ok bool, text string) {
	s.mu.Lock()
	if !s.active {
		s.mu.Unlock()
		return
	}
	stop, done := s.stop, s.done
	s.active = false
	el := formatElapsed(time.Since(s.start))
	s.mu.Unlock()
	if stop != nil {
		close(stop)
		<-done
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.w == nil {
		return
	}
	if s.live && s.held == 0 {
		io.WriteString(s.w, "\r\x1b[2K")
	}
	if text == "" {
		return
	}
	mark := s.paint("32", "✓")
	if !ok {
		mark = s.paint("31", "✗")
	}
	line := fmt.Sprintf("%s %s %s\n", mark, text, s.paint("2", "· "+el))
	if s.held > 0 {
		s.later = append(s.later, line...)
		return
	}
	io.WriteString(s.w, line)
}

// hold hides the spinner while someone else uses the terminal, for example
// a permission question, and keeps what the runner prints until then. The
// returned function prints it and brings the spinner back.
func (s *status) hold() func() {
	s.mu.Lock()
	if s.shown() {
		io.WriteString(s.w, "\r\x1b[2K")
	}
	s.held++
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.held--
			if s.held == 0 && len(s.later) > 0 {
				s.w.Write(s.later)
				s.later = nil
			}
			if s.shown() {
				s.draw()
			}
		})
	}
}

func formatElapsed(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	m := int(d.Minutes())
	return fmt.Sprintf("%dm%02ds", m, int(d.Seconds())-60*m)
}

// trimLabel keeps the spinner line on one terminal line.
func trimLabel(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
