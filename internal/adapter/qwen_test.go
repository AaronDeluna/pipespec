package adapter

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/agent"
)

// A fake Qwen Code: records its arguments and prints stream-json events.
const fakeQwen = `#!/bin/sh
for a in "$@"; do printf '%s\n' "$a"; done > "$ARGS_FILE"
cat <<'EOF'
{"type":"system","subtype":"init","tools":["read_file","run_shell_command"]}
{"type":"assistant","message":{"content":[{"type":"text","text":"Смотрю код"},{"type":"tool_use","name":"run_shell_command","input":{"command":"mvn -o test"}}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"write_file","input":{"file_path":"WORK/a/B.java"}}]}}
{"type":"result","subtype":"success","result":"готово","usage":{"input_tokens":120,"output_tokens":7}}
EOF
`

func TestQwenAdapter(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "gigacode")
	os.WriteFile(bin, []byte(strings.ReplaceAll(fakeQwen, "WORK", dir)), 0o755)
	argsFile := filepath.Join(dir, "args")
	t.Setenv("PIPESPEC_GIGACODE_BIN", bin)

	agentDir := filepath.Join(dir, "dev")
	os.MkdirAll(agentDir, 0o755)
	os.WriteFile(filepath.Join(agentDir, "AGENT.md"), []byte("You are the developer."), 0o644)
	os.WriteFile(filepath.Join(agentDir, "settings.json"), []byte(`{"model":{"name":"giga-max"}}`), 0o644)

	var acts []Activity
	res, err := Qwen{Bin: "gigacode"}.Run(context.Background(), Request{
		Agent:    agent.Agent{Name: "dev", Dir: agentDir},
		Prompt:   "do the task",
		WorkDir:  dir,
		LogPath:  filepath.Join(dir, "agent.log"),
		Env:      []string{"ARGS_FILE=" + argsFile},
		Bus:      &Bus{Command: "/bin/pipespec", Args: []string{"bus", "serve"}},
		Progress: func(a Activity) { acts = append(acts, a) },
	})
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("run: %+v %v", res, err)
	}
	if res.Output != "готово" || res.Usage.InputTokens != 120 || res.Usage.OutputTokens != 7 {
		t.Errorf("result = %+v", res)
	}
	data, _ := os.ReadFile(argsFile)
	args := strings.Split(strings.TrimSpace(string(data)), "\n")
	got := strings.Join(args, " ")
	for _, want := range []string{"--output-format stream-json", "--approval-mode yolo", "--append-system-prompt You are the developer.", "-m giga-max", "--allowed-mcp-server-names pipespec"} {
		if !strings.Contains(got, want) {
			t.Errorf("args should contain %q: %s", want, got)
		}
	}
	if args[len(args)-1] != "do the task" {
		t.Errorf("the prompt goes last, got %q", args[len(args)-1])
	}
	want := []Activity{{Kind: Say, Text: "Смотрю код"}, {Kind: Run, Text: "mvn -o test"}, {Kind: Edit, Text: "write a/B.java"}}
	if len(acts) != len(want) {
		t.Fatalf("activities = %v", acts)
	}
	for i := range want {
		if acts[i] != want[i] {
			t.Errorf("activity %d = %v, want %v", i, acts[i], want[i])
		}
	}
}
