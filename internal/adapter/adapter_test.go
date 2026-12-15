package adapter

import "testing"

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
