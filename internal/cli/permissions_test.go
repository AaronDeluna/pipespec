package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/permit"
)

func TestTerminalDecider(t *testing.T) {
	mvn := permit.Request{Agent: "dev", Tool: "Bash", Input: json.RawMessage(`{"command":"mvn test"}`)}
	rm := permit.Request{Agent: "dev", Tool: "Bash", Input: json.RawMessage(`{"command":"rm -rf build"}`)}

	var out bytes.Buffer
	d := newTerminalDecider(bufio.NewReader(strings.NewReader("?\na\nn\nnot here\n")), &out)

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
