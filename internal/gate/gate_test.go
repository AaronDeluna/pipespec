package gate

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseVerdict(t *testing.T) {
	cases := []struct {
		out    string
		passed bool
		ok     bool
	}{
		{"всё хорошо\nPASS", true, true},
		{"пункт 2 не выполнен\nFAIL: нет тестов", false, true},
		{"**FAIL** — нет тестов", false, true},
		{"PASS по первому\nFAIL: второй", false, true},
		{"не знаю", false, false},
		{"PASSWORD leaked", false, false},
	}
	for _, c := range cases {
		passed, _, ok := ParseVerdict(c.out)
		if passed != c.passed || ok != c.ok {
			t.Errorf("ParseVerdict(%q) = %v, %v; want %v, %v", c.out, passed, ok, c.passed, c.ok)
		}
	}
}

func TestShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh syntax")
	}
	dir := t.TempDir()
	out, err := Shell(context.Background(), "exit 0", dir, nil, filepath.Join(dir, "gate.log"))
	if err != nil || !out.Passed {
		t.Fatalf("exit 0: %+v %v", out, err)
	}
	out, err = Shell(context.Background(), `echo "$X boom"; exit 3`, dir, []string{"X=big"}, filepath.Join(dir, "gate.log"))
	if err != nil || out.Passed {
		t.Fatalf("exit 3: %+v %v", out, err)
	}
	if want := "big boom"; !strings.Contains(out.Details, want) {
		t.Errorf("details should contain the output tail %q: %s", want, out.Details)
	}
}
