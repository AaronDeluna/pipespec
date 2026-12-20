package i18n

import (
	"regexp"
	"slices"
	"testing"
)

var verb = regexp.MustCompile(`%[-0-9]*[a-z]`)

// A translation must take the same arguments in the same order.
func TestVerbsMatch(t *testing.T) {
	for en, tr := range ru {
		if !slices.Equal(verb.FindAllString(en, -1), verb.FindAllString(tr, -1)) {
			t.Errorf("verbs differ:\n  %q\n  %q", en, tr)
		}
	}
}

func TestFallback(t *testing.T) {
	if T("ru", "no such text") != "no such text" || T("en", "done") != "done" || T("ru", "done") != "готово" {
		t.Fatal("T falls back to English")
	}
}
