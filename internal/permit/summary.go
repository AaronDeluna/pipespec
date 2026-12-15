package permit

import (
	"encoding/json"
	"strings"
)

// Summary turns a request into one or two readable lines: the command for
// Bash, the file for edits, the URL for fetches, compact JSON otherwise.
func Summary(r Request) string {
	var in map[string]any
	_ = json.Unmarshal(r.Input, &in)
	str := func(key string) string {
		s, _ := in[key].(string)
		return s
	}
	switch r.Tool {
	case "Bash":
		if d := str("description"); d != "" {
			return str("command") + "\n# " + d
		}
		return str("command")
	case "Edit", "MultiEdit", "Write", "Read", "NotebookEdit":
		if p := str("file_path"); p != "" {
			return p
		}
		return str("notebook_path")
	case "WebFetch":
		return str("url")
	case "WebSearch":
		return str("query")
	}
	compact := strings.TrimSpace(string(r.Input))
	if len(compact) > 300 {
		compact = compact[:300] + "…"
	}
	return compact
}

// Key identifies an exact action, so "always allow" covers repeats of the
// same command and nothing else.
func Key(r Request) string {
	return r.Agent + "\x00" + r.Tool + "\x00" + string(r.Input)
}
