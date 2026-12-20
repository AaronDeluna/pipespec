package runner

import (
	"bufio"
	"os"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/adapter"
)

// TestReplay prints a real agent log the way a run shows it:
// PIPESPEC_REPLAY=path/agent.log go test ./internal/runner -run Replay -v
func TestReplay(t *testing.T) {
	path := os.Getenv("PIPESPEC_REPLAY")
	if path == "" {
		t.Skip("set PIPESPEC_REPLAY")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for sc.Scan() {
		for _, a := range adapter.ParseCodexLine(sc.Bytes(), os.Getenv("PIPESPEC_REPLAY_DIR")) {
			printActivity(os.Stdout, "    ", a, look{width: 100, lang: "ru"})
		}
	}
}
