package runner

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestStatusPlain(t *testing.T) {
	var b bytes.Buffer
	s := newStatus(&b, false)
	s.begin("dev is working")
	fmt.Fprintf(s, "    › hello\n")
	s.end(true, "dev finished")
	s.begin("checking")
	s.end(false, "")
	got := b.String()
	if strings.Contains(got, "\x1b") || strings.Contains(got, "⠋") {
		t.Fatalf("plain output has terminal codes: %q", got)
	}
	if !strings.HasPrefix(got, "    › hello\n✓ dev finished · 0s\n") || strings.Count(got, "\n") != 2 {
		t.Fatalf("got %q", got)
	}
}

func TestStatusLive(t *testing.T) {
	var b syncBuf
	s := newStatus(&b, true)
	s.begin("dev is working")
	time.Sleep(250 * time.Millisecond)
	fmt.Fprintf(s, "    › hello\n")
	release := s.hold()
	fmt.Fprintf(&b, "question?\n") // someone else writes while held
	release()
	s.end(false, "dev failed")
	got := b.String()
	for _, want := range []string{"⠋\x1b[0m dev is working", "⠙", "\r\x1b[2K    › hello\n", "question?\n", "✗\x1b[0m dev failed"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	// After end nothing is redrawn.
	n := len(b.String())
	time.Sleep(200 * time.Millisecond)
	if len(b.String()) != n {
		t.Fatal("the spinner kept drawing after end")
	}
}

func TestFormatElapsed(t *testing.T) {
	if formatElapsed(42*time.Second) != "42s" || formatElapsed(125*time.Second) != "2m05s" {
		t.Fatal(formatElapsed(125 * time.Second))
	}
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func TestStatusKeepsLinesWhileHeld(t *testing.T) {
	var b bytes.Buffer
	s := newStatus(&b, false)
	release := s.hold()
	b.WriteString("allow? ")
	fmt.Fprintf(s, "    $ docker version\n") // the agent goes on while the question waits
	b.WriteString("y\n")
	release()
	if got := b.String(); got != "allow? y\n    $ docker version\n" {
		t.Fatalf("lines must wait for the answer, got %q", got)
	}
}

func TestStatusSaysWhenQuiet(t *testing.T) {
	var b bytes.Buffer
	s := newStatus(&b, false)
	s.quiet = "quiet %s"
	s.label, s.start, s.active, s.agent = "dev is working", time.Now().Add(-3*time.Minute), true, true
	s.last = time.Now().Add(-2 * time.Minute)
	s.draw()
	if !strings.Contains(b.String(), "· 3m00s · quiet 2m00s") {
		t.Fatalf("got %q", b.String())
	}
	b.Reset()
	s.last = time.Now()
	s.draw()
	if strings.Contains(b.String(), "quiet") {
		t.Fatalf("not quiet yet: %q", b.String())
	}
}

func TestNoQuietNoteForGates(t *testing.T) {
	var b bytes.Buffer
	s := newStatus(&b, false)
	s.quiet = "quiet %s"
	s.begin("checking: mvn verify")
	s.mu.Lock()
	s.start, s.last = time.Now().Add(-5*time.Minute), time.Now().Add(-5*time.Minute)
	s.draw()
	s.mu.Unlock()
	if strings.Contains(b.String(), "quiet") {
		t.Fatalf("a gate is just working: %q", b.String())
	}
}
