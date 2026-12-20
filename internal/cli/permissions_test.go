package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/permit"
)

func TestTerminalDecider(t *testing.T) {
	mvn := permit.Request{Agent: "dev", Tool: "Bash", Input: json.RawMessage(`{"command":"mvn test"}`)}
	rm := permit.Request{Agent: "dev", Tool: "Bash", Input: json.RawMessage(`{"command":"rm -rf build"}`)}

	var out bytes.Buffer
	d := newTerminalDecider(bufio.NewReader(&typist{lines: []string{"?\n", "a\n", "n\n", "not here\n"}}), &out)

	if got := d.Decide(mvn); !got.Allow {
		t.Fatal("a should allow")
	}
	if got := d.Decide(mvn); !got.Allow {
		t.Fatal("the same action should be allowed again without asking")
	}
	if got := d.Decide(rm); got.Allow || got.Message != "not here" {
		t.Fatalf("n should deny with the reason, got %+v", got)
	}
	if got := d.Decide(rm); got.Allow {
		t.Fatal("end of input must deny")
	}
	text := out.String()
	for _, want := range []string{"dev wants to use Bash", "mvn test", "type y, a or n", "allowed again"} {
		if !strings.Contains(text, want) {
			t.Errorf("output should contain %q:\n%s", want, text)
		}
	}
}

// typist answers one line per read, like a person typing after each question.
type typist struct{ lines []string }

func (t *typist) Read(p []byte) (int, error) {
	if len(t.lines) == 0 {
		return 0, io.EOF
	}
	n := copy(p, t.lines[0])
	t.lines = t.lines[1:]
	return n, nil
}

func TestPastedTextIsNotAnAnswer(t *testing.T) {
	req := permit.Request{Agent: "analyst", Tool: "Bash", Input: json.RawMessage(`{"command":"ls"}`)}
	paste := strings.Repeat("create mode 100644 some/file.md\n", 200) + "n\nbecause\n" // an answer inside the paste must not count
	var out bytes.Buffer
	d := newTerminalDecider(bufio.NewReader(&typist{lines: []string{paste, "junk\n", "y\n"}}), &out)

	if got := d.Decide(req); !got.Allow {
		t.Fatalf("the typed y should allow, got %+v", got)
	}
	if n := strings.Count(out.String(), "type y, a or n"); n != 1 {
		t.Fatalf("the hint should come once per burst, got %d times:\n%s", n, out.String())
	}
}

func TestDeciderShowsWhyInRussian(t *testing.T) {
	req := permit.Request{Agent: "dev", Tool: "Bash", Input: json.RawMessage(`{"command":"java -version","description":"Узнать версию JDK"}`)}
	var out bytes.Buffer
	d := newTerminalDecider(bufio.NewReader(&typist{lines: []string{"y\n"}}), &out)
	d.lang = "ru"
	d.Decide(req)
	for _, want := range []string{"dev просит разрешение на Bash", "зачем: Узнать версию JDK", "$ java -version", "[y] разрешить один раз"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("want %q in:\n%s", want, out.String())
		}
	}

	out.Reset()
	d = newTerminalDecider(bufio.NewReader(&typist{lines: []string{"y\n"}}), &out)
	d.said = func(string) string { return "Check the cached Maven versions." }
	d.Decide(permit.Request{Agent: "dev", Tool: "Bash", Input: json.RawMessage(`{"command":"ls ~/.m2"}`)})
	if !strings.Contains(out.String(), "the agent says: Check the cached Maven versions.") {
		t.Errorf("without a description the agent's words explain the action:\n%s", out.String())
	}
}

func TestInterrupted(t *testing.T) {
	var out bytes.Buffer
	err := interrupted(&out, "ru", "pipespec change")
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 130 || !strings.Contains(out.String(), "остановлено. Продолжить с того же шага: pipespec change") {
		t.Fatalf("err %v, out %q", err, out.String())
	}
}
