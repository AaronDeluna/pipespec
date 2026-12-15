package adapter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseClaudeStream(t *testing.T) {
	out := []byte(`{"type":"system","subtype":"init"}
{"type":"assistant","message":{}}
not json
{"type":"result","result":"готово","usage":{"input_tokens":10,"cache_read_input_tokens":90,"output_tokens":5}}
`)
	res := parseClaudeStream(out)
	if res.Output != "готово" || res.Usage.InputTokens != 100 || res.Usage.OutputTokens != 5 {
		t.Fatalf("got %+v", res)
	}
}

func TestParseCodexStream(t *testing.T) {
	out := []byte(`{"type":"thread.started"}
{"type":"item.completed","item":{"type":"reasoning","text":"думаю"}}
{"type":"item.completed","item":{"type":"agent_message","text":"первый"}}
{"type":"turn.completed","usage":{"input_tokens":7,"output_tokens":3}}
{"type":"item.completed","item":{"type":"agent_message","text":"итог"}}
{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}
`)
	res := parseCodexStream(out)
	if res.Output != "итог" || res.Usage.InputTokens != 8 || res.Usage.OutputTokens != 4 {
		t.Fatalf("got %+v", res)
	}
}

func TestCodexOverrides(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	os.WriteFile(p, []byte("# cheap\nmodel = \"gpt-6-luna\"\n\nmodel_reasoning_effort=\"low\"\n"), 0o644)
	got, err := codexOverrides(p)
	if err != nil || len(got) != 2 || got[0] != `model="gpt-6-luna"` || got[1] != `model_reasoning_effort="low"` {
		t.Fatalf("got %q, %v", got, err)
	}
	os.WriteFile(p, []byte("[mcp_servers.x]\n"), 0o644)
	if _, err := codexOverrides(p); err == nil {
		t.Error("tables must be rejected")
	}
	if got, err := codexOverrides(filepath.Join(dir, "none.toml")); err != nil || got != nil {
		t.Errorf("missing file: %q, %v", got, err)
	}
}
