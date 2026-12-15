package cli

import (
	"strings"
	"testing"
)

func TestLogoPlain(t *testing.T) {
	lines := logoLines(style{})
	if len(lines) != 5 {
		t.Fatalf("want 5 lines, got %d", len(lines))
	}
	for _, l := range lines {
		t.Log(l)
		if strings.Contains(l, "\x1b") {
			t.Error("no color codes without color")
		}
	}
}
