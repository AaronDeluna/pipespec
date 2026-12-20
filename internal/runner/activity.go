package runner

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/i18n"
)

var activityMark = map[string]string{
	adapter.Say:    "›",
	adapter.Run:    "$",
	adapter.Read:   "◦ read",
	adapter.Edit:   "✎",
	adapter.Search: "⌕",
	adapter.Tool:   "⚙",
	adapter.Fail:   "  ✗",
}

const activityWidth = 110

// printActivity prints one agent action as a single short line.
func printActivity(w io.Writer, indent string, a adapter.Activity, lang string) {
	text := strings.Join(strings.Fields(a.Text), " ") // one line, no runs of spaces
	if text == "" {
		return
	}
	if utf8.RuneCountInString(text) > activityWidth {
		text = string([]rune(text)[:activityWidth]) + "…"
	}
	mark := i18n.T(lang, activityMark[a.Kind])
	if mark == "" {
		mark = "·"
	}
	fmt.Fprintf(w, "%s%s %s\n", indent, mark, text)
}
