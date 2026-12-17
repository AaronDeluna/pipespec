package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/flow"
	"github.com/AaronDeluna/pipespec/internal/task"
)

// TestAPIRuntimeEndToEnd: init on the api runtime, a new agent, a task run
// against a fake OpenAI-compatible server, with a judge on the same API.
func TestAPIRuntimeEndToEnd(t *testing.T) {
	var mu sync.Mutex
	calls := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var req struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
			Tools []any `json:"tools"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(401)
			return
		}
		calls[req.Model]++
		last := req.Messages[len(req.Messages)-1]
		var msg string
		switch {
		case len(req.Tools) == 0: // the judge: no tools
			msg = `{"role":"assistant","content":"All items are met.\nPASS"}`
		case last.Role == "user":
			args, _ := json.Marshal(`{"path":"src/hello.txt","content":"hello"}`)
			msg = `{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"write_file","arguments":` + string(args) + `}}]}`
		default:
			msg = `{"role":"assistant","content":"## Summary\nWrote src/hello.txt"}`
		}
		w.Write([]byte(`{"choices":[{"message":` + msg + `}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`))
	}))
	defer srv.Close()

	root := t.TempDir()
	t.Setenv("CORP_KEY", "k")
	t.Setenv("PIPESPEC_API_KEY", "k")
	t.Setenv("PIPESPEC_API_BASE_URL", srv.URL+"/v1")
	t.Setenv("PIPESPEC_API_MODEL", "judge-model")

	out, err := runCLI(root, "init", "--runtime", "api", "--api-url", srv.URL+"/v1", "--api-key-env", "CORP_KEY",
		"--model", "corp-pro", "--empty", "--no-input")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "export CORP_KEY=") {
		t.Fatalf("no key hint:\n%s", out)
	}
	if out, err = runCLI(root, "agent", "new", "writer", "--description", "Writes files", "--model", "corp-pro", "--no-input"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	cfgPath := filepath.Join(root, flow.DirName, flow.ConfigFile)
	cfg, _ := os.ReadFile(cfgPath)
	cfg = append(cfg, []byte("  pipeline:\n    - writer:\n        gate: { judge: checklists/c.md }\n")...)
	os.WriteFile(cfgPath, cfg, 0o644)
	os.MkdirAll(filepath.Join(root, flow.DirName, "checklists"), 0o755)
	os.WriteFile(filepath.Join(root, flow.DirName, "checklists/c.md"), []byte("- [ ] a file is written\n"), 0o644)

	out, err = runCLI(root, "run", "T-1", "-m", "write hello", "--no-input", "--no-bus")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "src/hello.txt")); string(b) != "hello" {
		t.Fatalf("the agent did not write the file\n%s", out)
	}
	tk, err := task.Open(filepath.Join(root, flow.DirName, flow.TasksDir), "T-1")
	if err != nil || tk.Status.State != task.Done {
		t.Fatalf("task: %+v %v\n%s", tk, err, out)
	}
	h, _ := os.ReadFile(filepath.Join(tk.Dir, "01-writer", "handoff.md"))
	if !strings.Contains(string(h), "Wrote src/hello.txt") {
		t.Fatalf("handoff = %q", h)
	}
	if calls["corp-pro"] != 3 { // two agent turns and the judge: api.model of pipespec.yaml wins over env
		t.Fatalf("calls = %v", calls)
	}
}
