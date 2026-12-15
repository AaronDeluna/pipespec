package adapter

import (
	"reflect"
	"testing"
)

func TestCodexActivity(t *testing.T) {
	cases := map[string][]Activity{
		`{"type":"item.started","item":{"type":"command_execution","command":"/bin/zsh -lc \"rg -n \\\"x\\\" src\"","exit_code":null}}`: {{Run, `rg -n "x" src`}},
		`{"type":"item.completed","item":{"type":"command_execution","command":"ls","exit_code":0}}`:                                    nil,
		`{"type":"item.completed","item":{"type":"command_execution","command":"ls","exit_code":2}}`:                                    {{Fail, "exit 2"}},
		`{"type":"item.completed","item":{"type":"file_change","changes":[{"path":"/p/a/B.java","kind":"add"}]}}`:                       {{Edit, "add a/B.java"}},
		`{"type":"item.completed","item":{"type":"agent_message","text":"Готово"}}`:                                                     {{Say, "Готово"}},
		`{"type":"item.completed","item":{"type":"reasoning","text":"hmm"}}`:                                                            nil,
		`not json`: nil,
	}
	for line, want := range cases {
		if got := codexActivity([]byte(line), "/p"); !reflect.DeepEqual(got, want) {
			t.Errorf("%s\n got %v\nwant %v", line, got, want)
		}
	}
}

func TestClaudeActivity(t *testing.T) {
	line := `{"type":"assistant","message":{"content":[{"type":"text","text":"Смотрю код"},{"type":"tool_use","name":"Read","input":{"file_path":"/p/x.go"}},{"type":"tool_use","name":"Bash","input":{"command":"go test"}},{"type":"tool_use","name":"Edit","input":{"file_path":"/p/x.go"}},{"type":"tool_use","name":"mcp__pipespec__ask","input":{}}]}}`
	want := []Activity{{Say, "Смотрю код"}, {Read, "x.go"}, {Run, "go test"}, {Edit, "update x.go"}, {Tool, "mcp__pipespec__ask"}}
	if got := claudeActivity([]byte(line), "/p"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	fail := `{"type":"user","message":{"content":[{"type":"tool_result","content":"denied","is_error":true}]}}`
	if got := claudeActivity([]byte(fail), "/p"); !reflect.DeepEqual(got, []Activity{{Fail, "denied"}}) {
		t.Errorf("got %v", got)
	}
}

func TestLineWriter(t *testing.T) {
	var got []string
	w := &lineWriter{fn: func(l []byte) { got = append(got, string(l)) }}
	w.Write([]byte("a\nb"))
	w.Write([]byte("c\n"))
	if !reflect.DeepEqual(got, []string{"a", "bc"}) {
		t.Errorf("got %q", got)
	}
}
