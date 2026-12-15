package adapter

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// Activity is one visible thing an agent did while working: ran a command,
// read or changed a file, said something. The runner prints these live.
type Activity struct {
	Kind string // say, run, read, edit, search, tool, fail
	Text string // one line: the command, the path, the message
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
		return []Activity{{Run, unwrapShell(it.Command)}}
	case ev.Type == "item.completed" && it.Type == "command_execution":
		if it.ExitCode != nil && *it.ExitCode != 0 {
			return []Activity{{Fail, "exit " + itoa(*it.ExitCode)}}
		}
	case ev.Type == "item.completed" && it.Type == "file_change":
		var out []Activity
		for _, c := range it.Changes {
			out = append(out, Activity{Edit, c.Kind + " " + relPath(c.Path, workDir)})
		}
		return out
	case ev.Type == "item.completed" && it.Type == "agent_message":
		return []Activity{{Say, it.Text}}
	case ev.Type == "item.started" && it.Type == "mcp_tool_call":
		return []Activity{{Tool, it.Server + "." + it.Tool}}
	case ev.Type == "item.started" && it.Type == "web_search":
		return []Activity{{Search, it.Query}}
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
			out = append(out, Activity{Say, c.Text})
		case c.Type == "tool_use":
			out = append(out, claudeTool(c.Name, c.Input, workDir))
		case c.Type == "tool_result" && c.IsError:
			var msg string
			if json.Unmarshal(c.Content, &msg) != nil {
				msg = "error"
			}
			out = append(out, Activity{Fail, msg})
		}
	}
	return out
}

func claudeTool(name string, raw json.RawMessage, workDir string) Activity {
	var in map[string]any
	_ = json.Unmarshal(raw, &in)
	str := func(k string) string { s, _ := in[k].(string); return s }
	switch name {
	case "Bash":
		return Activity{Run, str("command")}
	case "Read":
		return Activity{Read, relPath(str("file_path"), workDir)}
	case "Write":
		return Activity{Edit, "write " + relPath(str("file_path"), workDir)}
	case "Edit", "MultiEdit":
		return Activity{Edit, "update " + relPath(str("file_path"), workDir)}
	case "Glob":
		return Activity{Search, str("pattern")}
	case "Grep":
		return Activity{Search, "grep " + str("pattern")}
	case "WebSearch":
		return Activity{Search, str("query")}
	case "WebFetch":
		return Activity{Read, str("url")}
	}
	return Activity{Tool, name}
}

// unwrapShell shows `/bin/zsh -lc "mvn test"` as `mvn test`.
func unwrapShell(cmd string) string {
	for _, sh := range []string{"/bin/zsh -lc ", "/bin/bash -lc ", "bash -lc ", "/bin/sh -c ", "sh -c "} {
		if rest, ok := strings.CutPrefix(cmd, sh); ok {
			rest = strings.TrimSpace(rest)
			if len(rest) >= 2 && (rest[0] == '"' || rest[0] == '\'') && rest[len(rest)-1] == rest[0] {
				rest = rest[1 : len(rest)-1]
				if cmd[len(sh)] == '"' {
					rest = strings.ReplaceAll(rest, `\"`, `"`)
				}
			}
			return rest
		}
	}
	return cmd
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
