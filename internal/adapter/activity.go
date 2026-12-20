package adapter

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// Activity is one visible thing an agent did while working: ran a command,
// read or changed a file, said something. The runner prints these live.
type Activity struct {
	Kind   string // say, run, read, edit, search, tool, fail
	Text   string // the message, the command, the path; may have several lines
	Output string // for fail: what the command printed, when known
}

// Activity kinds.
const (
	Say    = "say"    // the agent wrote a message
	Run    = "run"    // ran a shell command
	Read   = "read"   // read a file
	Edit   = "edit"   // created, changed or deleted a file
	Search = "search" // searched files or the web
	Tool   = "tool"   // any other tool, MCP included
	Fail   = "fail"   // the last action failed
	Think  = "think"  // a summary of the agent's reasoning
)

// codexActivity turns one line of `codex exec --json` into activities.
func codexActivity(line []byte, workDir string) []Activity {
	var ev struct {
		Type string `json:"type"`
		Item struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Command  string `json:"command"`
			ExitCode *int   `json:"exit_code"`
			Output   string `json:"aggregated_output"`
			Changes  []struct {
				Path string `json:"path"`
				Kind string `json:"kind"`
			} `json:"changes"`
			Server string `json:"server"`
			Tool   string `json:"tool"`
			Query  string `json:"query"`
		} `json:"item"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return nil
	}
	it := ev.Item
	switch {
	case ev.Type == "item.started" && it.Type == "command_execution":
		return []Activity{{Kind: Run, Text: unwrapShell(it.Command)}}
	case ev.Type == "item.completed" && it.Type == "command_execution":
		if it.ExitCode != nil && *it.ExitCode != 0 {
			return []Activity{{Kind: Fail, Text: "exit " + itoa(*it.ExitCode), Output: it.Output}}
		}
	case ev.Type == "item.completed" && it.Type == "file_change":
		var out []Activity
		for _, c := range it.Changes {
			out = append(out, Activity{Kind: Edit, Text: c.Kind + " " + relPath(c.Path, workDir)})
		}
		return out
	case ev.Type == "item.completed" && it.Type == "reasoning":
		return []Activity{{Kind: Think, Text: it.Text}}
	case ev.Type == "item.completed" && it.Type == "agent_message":
		return []Activity{{Kind: Say, Text: it.Text}}
	case ev.Type == "item.started" && it.Type == "mcp_tool_call":
		return []Activity{{Kind: Tool, Text: it.Server + "." + it.Tool}}
	case ev.Type == "item.started" && it.Type == "web_search":
		return []Activity{{Kind: Search, Text: it.Query}}
	}
	return nil
}

// claudeActivity turns one line of `claude -p --output-format stream-json`
// into activities.
func claudeActivity(line []byte, workDir string) []Activity {
	var ev struct {
		Type    string `json:"type"`
		Message struct {
			Content []struct {
				Type    string          `json:"type"`
				Text    string          `json:"text"`
				Name    string          `json:"name"`
				Input   json.RawMessage `json:"input"`
				IsError bool            `json:"is_error"`
				Content json.RawMessage `json:"content"`
			} `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &ev) != nil || (ev.Type != "assistant" && ev.Type != "user") {
		return nil
	}
	var out []Activity
	for _, c := range ev.Message.Content {
		switch {
		case c.Type == "text" && ev.Type == "assistant":
			out = append(out, Activity{Kind: Say, Text: c.Text})
		case c.Type == "tool_use":
			out = append(out, claudeTool(c.Name, c.Input, workDir))
		case c.Type == "tool_result" && c.IsError:
			out = append(out, claudeFailure(c.Content))
		}
	}
	return out
}

func claudeTool(name string, raw json.RawMessage, workDir string) Activity {
	var in map[string]any
	_ = json.Unmarshal(raw, &in)
	str := func(k string) string { s, _ := in[k].(string); return s }
	file := func() string {
		for _, k := range []string{"file_path", "absolute_path", "path"} {
			if v := str(k); v != "" {
				return relPath(v, workDir)
			}
		}
		return ""
	}
	// Claude Code names first, then Qwen Code (and its forks) names.
	switch name {
	case "Bash", "run_shell_command":
		return Activity{Kind: Run, Text: str("command")}
	case "Read", "read_file", "read_many_files":
		return Activity{Kind: Read, Text: file()}
	case "Write", "write_file":
		return Activity{Kind: Edit, Text: "write " + file()}
	case "Edit", "MultiEdit", "edit", "replace", "notebook_edit":
		return Activity{Kind: Edit, Text: "update " + file()}
	case "Glob", "glob":
		return Activity{Kind: Search, Text: str("pattern")}
	case "Grep", "grep_search", "search_file_content":
		return Activity{Kind: Search, Text: "grep " + str("pattern")}
	case "list_directory":
		return Activity{Kind: Read, Text: file() + "/"}
	case "WebSearch", "web_search":
		return Activity{Kind: Search, Text: str("query")}
	case "WebFetch", "web_fetch":
		return Activity{Kind: Read, Text: str("url")}
	}
	return Activity{Kind: Tool, Text: name}
}

// claudeFailure reads the text of a failed tool result: a string or a list
// of text blocks. A failed command's text starts with "Exit code N".
func claudeFailure(raw json.RawMessage) Activity {
	var msg string
	if json.Unmarshal(raw, &msg) != nil {
		var blocks []struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal(raw, &blocks)
		var parts []string
		for _, b := range blocks {
			parts = append(parts, b.Text)
		}
		msg = strings.Join(parts, "\n")
	}
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return Activity{Kind: Fail, Text: "error"}
	}
	head, rest, _ := strings.Cut(msg, "\n")
	return Activity{Kind: Fail, Text: head, Output: rest}
}

// unwrapShell shows `/bin/zsh -lc "mvn test"` as `mvn test`.
func unwrapShell(cmd string) string {
	for _, sh := range []string{"/bin/zsh -lc ", "/bin/bash -lc ", "/bin/zsh -c ", "/bin/bash -c ", "bash -lc ", "zsh -lc ", "/bin/sh -c ", "sh -c "} {
		if rest, ok := strings.CutPrefix(cmd, sh); ok {
			rest = strings.TrimSpace(rest)
			if word, ok := shellWord(rest, false); ok {
				return word
			}
			if strings.HasPrefix(rest, `"`) || strings.HasPrefix(rest, "'") {
				word, _ := shellWord(rest, true) // quoting the log mangled, say by redacting a secret
				return word
			}
			return rest
		}
	}
	return cmd
}

// shellWord undoes shell quoting of a single word, for example
// 'it'"'"'s' → it's. ok is false when s is not exactly one word. loose reads
// on past broken quoting instead of giving up: for display only.
func shellWord(s string, loose bool) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == '\'':
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				if !loose {
					return "", false
				}
				j = len(s) - i - 1
			}
			b.WriteString(s[i+1 : i+1+j])
			i += j + 2
		case c == '"':
			i++
			for i < len(s) && s[i] != '"' {
				if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("\"\\$`\n", s[i+1]) >= 0 {
					b.WriteByte(s[i+1])
					i += 2
					continue
				}
				b.WriteByte(s[i])
				i++
			}
			if i >= len(s) {
				return b.String(), loose
			}
			i++
		case c == '\\' && i+1 < len(s):
			b.WriteByte(s[i+1])
			i += 2
		case !loose && (c == ' ' || c == '\t' || c == '\n'):
			return "", false
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), true
}

func relPath(p, base string) string {
	if base == "" || p == "" {
		return p
	}
	if r, err := filepath.Rel(base, p); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return p
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// ParseCodexLine is codexActivity for tools and tests outside the package.
func ParseCodexLine(line []byte, workDir string) []Activity { return codexActivity(line, workDir) }
