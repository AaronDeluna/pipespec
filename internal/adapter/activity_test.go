package adapter

import (
	"reflect"
	"testing"
)

func TestCodexActivity(t *testing.T) {
	cases := map[string][]Activity{
		`{"type":"item.started","item":{"type":"command_execution","command":"/bin/zsh -lc \"rg -n \\\"x\\\" src\"","exit_code":null}}`:          {{Kind: Run, Text: `rg -n "x" src`}},
		`{"type":"item.completed","item":{"type":"command_execution","command":"ls","exit_code":0}}`:                                             nil,
		`{"type":"item.completed","item":{"type":"command_execution","command":"ls","exit_code":2,"aggregated_output":"ls: x: No such file\n"}}`: {{Kind: Fail, Text: "exit 2", Output: "ls: x: No such file\n"}},
		`{"type":"item.completed","item":{"type":"file_change","changes":[{"path":"/p/a/B.java","kind":"add"}]}}`:                                {{Kind: Edit, Text: "add a/B.java"}},
		`{"type":"item.completed","item":{"type":"agent_message","text":"Готово"}}`:                                                              {{Kind: Say, Text: "Готово"}},
		`{"type":"item.completed","item":{"type":"reasoning","text":"hmm"}}`:                                                                     {{Kind: Think, Text: "hmm"}},
		`not json`: nil,
	}
	for line, want := range cases {
		if got := codexActivity([]byte(line), "/p"); !reflect.DeepEqual(got, want) {
			t.Errorf("%s\n got %v\nwant %v", line, got, want)
		}
	}
}

func TestUnwrapShell(t *testing.T) {
	cases := map[string]string{
		`/bin/zsh -lc 'rg -n '"'"'^##|^###'"'"' spec.md'`: `rg -n '^##|^###' spec.md`,
		"/bin/zsh -lc \"# check\nls -la\"":                "# check\nls -la",
		`/bin/bash -lc "echo \"hi\" \$HOME"`:              `echo "hi" $HOME`,
		`/bin/zsh -lc ls -la`:                             `ls -la`, // not one word: left as is
		`mvn test`:                                        `mvn test`,
	}
	for in, want := range cases {
		if got := unwrapShell(in); got != want {
			t.Errorf("unwrapShell(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClaudeActivity(t *testing.T) {
	line := `{"type":"assistant","message":{"content":[{"type":"text","text":"Смотрю код"},{"type":"tool_use","name":"Read","input":{"file_path":"/p/x.go"}},{"type":"tool_use","name":"Bash","input":{"command":"go test"}},{"type":"tool_use","name":"Edit","input":{"file_path":"/p/x.go"}},{"type":"tool_use","name":"mcp__pipespec__ask","input":{}}]}}`
	want := []Activity{{Kind: Say, Text: "Смотрю код"}, {Kind: Read, Text: "x.go"}, {Kind: Run, Text: "go test"}, {Kind: Edit, Text: "update x.go"}, {Kind: Tool, Text: "mcp__pipespec__ask"}}
	if got := claudeActivity([]byte(line), "/p"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	fail := `{"type":"user","message":{"content":[{"type":"tool_result","content":"denied","is_error":true}]}}`
	if got := claudeActivity([]byte(fail), "/p"); !reflect.DeepEqual(got, []Activity{{Kind: Fail, Text: "denied"}}) {
		t.Errorf("got %v", got)
	}
	exit := `{"type":"user","message":{"content":[{"type":"tool_result","content":[{"type":"text","text":"Exit code 1\nerror: boom"}],"is_error":true}]}}`
	if got := claudeActivity([]byte(exit), "/p"); !reflect.DeepEqual(got, []Activity{{Kind: Fail, Text: "Exit code 1", Output: "error: boom"}}) {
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
