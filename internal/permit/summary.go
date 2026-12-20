package permit

import (
	"encoding/json"
	"strings"
)

// Summary turns a request into one or two readable lines: the action and,
// when the agent gave one, its reason.
func Summary(r Request) string {
	if why := Reason(r); why != "" {
		return Action(r) + "\n# " + why
	}
	return Action(r)
}

// Reason is what the agent said the action is for, in its own words: the
// description of a Bash command. Empty when it gave none.
func Reason(r Request) string {
	return inputString(r, "description")
}

func inputString(r Request, key string) string {
	var in map[string]any
	_ = json.Unmarshal(r.Input, &in)
	s, _ := in[key].(string)
	return strings.TrimSpace(s)
}

// Action is the action itself: the command for Bash, the file for edits,
// the URL for fetches, compact JSON otherwise.
func Action(r Request) string {
	str := func(key string) string { return inputString(r, key) }
	switch r.Tool {
	case "Bash":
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
