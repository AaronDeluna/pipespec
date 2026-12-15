package permit

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestBrokerRoundTrip(t *testing.T) {
	var got Request
	b, err := Listen(func(r Request) Decision {
		got = r
		return Decision{Allow: r.Tool == "Bash", Message: "only Bash"}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	d, err := Ask(ctx, b.Addr(), Request{Agent: "dev", Tool: "Bash", Input: json.RawMessage(`{"command":"ls"}`)})
	if err != nil || !d.Allow {
		t.Fatalf("Ask = %+v, %v", d, err)
	}
	if got.Agent != "dev" || Summary(got) != "ls" {
		t.Errorf("broker got %+v", got)
	}
	d, _ = Ask(ctx, b.Addr(), Request{Tool: "WebFetch", Input: json.RawMessage(`{"url":"x"}`)})
	if d.Allow || d.Message != "only Bash" {
		t.Errorf("deny = %+v", d)
	}
}

func TestAskWithoutBroker(t *testing.T) {
	if _, err := Ask(context.Background(), "/nonexistent/permit.sock", Request{}); err == nil {
		t.Fatal("want an error when pipespec run is not listening")
	}
}

func TestSummary(t *testing.T) {
	cases := map[string]Request{
		"mvn test\n# run tests": {Tool: "Bash", Input: json.RawMessage(`{"command":"mvn test","description":"run tests"}`)},
		"/a/B.java":             {Tool: "Edit", Input: json.RawMessage(`{"file_path":"/a/B.java","old_string":"x"}`)},
		`{"k":1}`:               {Tool: "mcp__x__y", Input: json.RawMessage(`{"k":1}`)},
	}
	for want, r := range cases {
		if got := Summary(r); got != want {
			t.Errorf("Summary(%s) = %q, want %q", r.Tool, got, want)
		}
	}
}
