package runner

import (
	"bytes"
	"strings"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/adapter"
)

func render(a adapter.Activity, width int) string {
	var b bytes.Buffer
	printActivity(&b, "    ", a, look{width: width, lang: "ru"})
	return b.String()
}

func TestSayIsWrappedNotCut(t *testing.T) {
	text := strings.Repeat("слово ", 40) + "конец."
	got := render(adapter.Activity{Kind: adapter.Say, Text: text}, 60)
	if !strings.Contains(got, "конец.") || strings.Contains(got, "…") {
		t.Fatalf("the whole message must be shown:\n%s", got)
	}
	for _, l := range strings.Split(strings.TrimRight(got, "\n"), "\n") {
		if runeLen(l) > 60 {
			t.Fatalf("line wider than the terminal: %q", l)
		}
	}
	if !strings.HasPrefix(got, "    › слово") || !strings.Contains(got, "\n      слово") {
		t.Fatalf("continuation lines are indented under the text:\n%s", got)
	}
}

func TestCommandShowsCommentAndSize(t *testing.T) {
	cmd := "# Добавляю Wrapper\nmkdir -p .mvn\ncat > a <<'EOF'\nx\nEOF"
	got := render(adapter.Activity{Kind: adapter.Run, Text: cmd}, 100)
	want := "    # Добавляю Wrapper\n    $ mkdir -p .mvn  (+3 стр.)\n"
	if got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func TestFailShowsTheCause(t *testing.T) {
	out := "[INFO] Scanning\n[ERROR] Could not create local repository at /Users/x/.m2\n[ERROR] \n[ERROR] Re-run Maven using the -X switch to enable full debug logging.\n[ERROR] [Help 1] http://cwiki.apache.org/x\n"
	got := render(adapter.Activity{Kind: adapter.Fail, Text: "exit 1", Output: out}, 100)
	if !strings.Contains(got, "✗ exit 1") || !strings.Contains(got, "Could not create local repository") || strings.Contains(got, "Re-run Maven") {
		t.Fatalf("got:\n%s", got)
	}
	got = render(adapter.Activity{Kind: adapter.Fail, Text: "exit 2", Output: "a\nb\nc\nd\ne\n"}, 100)
	if strings.Contains(got, " a\n") || !strings.Contains(got, " e\n") {
		t.Fatalf("without an error line the end is shown:\n%s", got)
	}
}

func TestFailSkipsMavenBoilerplate(t *testing.T) {
	out := "[ERROR] To see the full stack trace of the errors, re-run Maven with the -e switch.\n[ERROR] Re-run Maven using the -X switch to enable full debug logging.\n[ERROR] \n[ERROR] For more information about the errors and possible solutions, please read the following articles:\n[ERROR] [Help 1] http://cwiki.apache.org/x\n"
	got := render(adapter.Activity{Kind: adapter.Fail, Text: "exit 1", Output: out}, 100)
	if got != "      ✗ exit 1\n" {
		t.Fatalf("only boilerplate: show nothing under the failure, got:\n%s", got)
	}
}

func TestFailKeepsTheMavenCause(t *testing.T) {
	out := "[ERROR] Failed to execute goal org.apache.maven.plugins:maven-compiler-plugin:3.14.1:compile (default-compile) on project fastwork: Fatal error compiling: error: release version 21 not supported -> [Help 1]\n[ERROR] \n[ERROR] To see the full stack trace of the errors, re-run Maven with the -e switch.\n[ERROR] [Help 1] http://cwiki.apache.org/x\n"
	got := failLines(out, 4)
	if len(got) != 1 || !strings.Contains(got[0], "release version 21 not supported") {
		t.Fatalf("got %q", got)
	}
}

func TestLongCauseIsWrapped(t *testing.T) {
	line := "[ERROR] " + strings.Repeat("x ", 60) + "release version 21 not supported"
	got := strings.Join(wrapCause([]string{line}, 50), "\n")
	if !strings.Contains(got, "release version 21 not supported") {
		t.Fatalf("the end of a long line must stay visible:\n%s", got)
	}
}
