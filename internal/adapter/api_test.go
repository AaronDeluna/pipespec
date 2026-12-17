package adapter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/agent"
)

// fakeLLM answers with scripted messages and records the requests.
type fakeLLM struct {
	mu       sync.Mutex
	replies  []string // JSON of choices[0].message
	requests []chatRequest
	auth     []string
}

func (f *fakeLLM) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var req chatRequest
	json.NewDecoder(r.Body).Decode(&req)
	f.requests = append(f.requests, req)
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	msg := f.replies[0]
	f.replies = f.replies[1:]
	w.Write([]byte(`{"choices":[{"message":` + msg + `}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`))
}

func call(id, name, args string) string {
	a, _ := json.Marshal(args)
	return `{"id":"` + id + `","type":"function","function":{"name":"` + name + `","arguments":` + string(a) + `}}`
}

func TestAPIAdapter(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "README.md"), []byte("hello\nworld\n"), 0o644)
	adir := filepath.Join(root, "pipespec", "agents", "dev")
	os.MkdirAll(adir, 0o755)
	os.WriteFile(filepath.Join(adir, "AGENT.md"), []byte("# Dev\n\nYou fix things."), 0o644)
	stage := filepath.Join(root, "pipespec", "tasks", "T-1", "01-dev")

	llm := &fakeLLM{replies: []string{
		`{"role":"assistant","content":"","tool_calls":[` + call("1", "read_file", `{"path":"README.md"}`) + `,` +
			call("2", "write_file", `{"path":"src/a.txt","content":"x"}`) + `,` +
			call("3", "read_file", `{"path":"../outside.txt"}`) + `,` +
			call("4", "run_command", `{"command":"echo hi"}`) + `]}`,
		`{"role":"assistant","content":"## Done\nwrote src/a.txt"}`,
	}}
	srv := httptest.NewServer(llm)
	defer srv.Close()
	cfg, _ := json.Marshal(APIConfig{BaseURL: srv.URL + "/v1", Model: "corp-llm", APIKeyEnv: "TEST_LLM_KEY", Tools: []string{"read", "write"}})
	os.WriteFile(filepath.Join(adir, APIConfigFile), cfg, 0o644)
	t.Setenv("TEST_LLM_KEY", "k-123")

	var acts []Activity
	res, err := API{}.Run(context.Background(), Request{
		Agent:    agent.Agent{Name: "dev", Dir: adir, Runtime: "api"},
		Prompt:   "do it",
		WorkDir:  root,
		LogPath:  filepath.Join(stage, "agent.log"),
		Env:      []string{"PIPESPEC_HANDOFF=" + filepath.Join(stage, "handoff.md")},
		Progress: func(a Activity) { acts = append(acts, a) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage.InputTokens != 20 || res.Usage.OutputTokens != 10 || !strings.Contains(res.Output, "wrote src/a.txt") {
		t.Fatalf("result = %+v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "src/a.txt")); string(b) != "x" {
		t.Fatal("write_file did not write")
	}
	if b, _ := os.ReadFile(filepath.Join(stage, "handoff.md")); !strings.Contains(string(b), "## Done") {
		t.Fatal("the final answer was not saved as handoff.md")
	}
	if llm.auth[0] != "Bearer k-123" {
		t.Fatalf("auth = %q", llm.auth[0])
	}
	first := llm.requests[0]
	if first.Model != "corp-llm" || !strings.Contains(first.Messages[0].Content, "You fix things.") || len(first.Tools) != 5 {
		t.Fatalf("first request: model %s, %d tools, system %q", first.Model, len(first.Tools), first.Messages[0].Content)
	}
	results := map[string]string{}
	for _, m := range llm.requests[1].Messages {
		if m.Role == "tool" {
			results[m.ToolCallID] = m.Content
		}
	}
	if !strings.Contains(results["1"], "hello") || !strings.Contains(results["3"], "outside the project") || !strings.Contains(results["4"], "no such tool") {
		t.Fatalf("tool results = %v", results)
	}
	if len(acts) == 0 {
		t.Fatal("no activity reported")
	}
}

func TestAPIConfigFromEnv(t *testing.T) {
	t.Setenv("PIPESPEC_API_BASE_URL", "http://x/v1")
	t.Setenv("PIPESPEC_API_MODEL", "m")
	c, err := ReadAPIConfig("", nil)
	if err != nil || c.BaseURL != "http://x/v1" || c.Model != "m" || c.APIKeyEnv != "PIPESPEC_API_KEY" || len(c.Tools) != 0 {
		t.Fatalf("config = %+v, %v", c, err)
	}
	t.Setenv("PIPESPEC_API_BASE_URL", "")
	if _, err := (API{}).Run(context.Background(), Request{LogPath: filepath.Join(t.TempDir(), "l")}); err == nil {
		t.Fatal("ran without a base URL")
	}
}
