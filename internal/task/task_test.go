package task

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/trace"
)

func TestQueue(t *testing.T) {
	dir := t.TempDir()
	add := func(id string, state State) {
		tk, err := Create(dir, id, "x", "a")
		if err != nil {
			t.Fatal(err)
		}
		if state != Running {
			tk.Apply(trace.Event{Event: "test"}, func(s *Status) { s.State = state })
		}
	}
	add("B-run", Running)
	add("C-wait", WaitingApproval)
	add("D-esc", Escalated)
	add("E-done", Done)
	os.MkdirAll(filepath.Join(dir, "A-new"), 0o755)
	os.WriteFile(filepath.Join(dir, "A-new", DescriptionFile), []byte("new"), 0o644)
	os.MkdirAll(filepath.Join(dir, "F-empty"), 0o755)
	os.MkdirAll(filepath.Join(dir, ArchiveDir, "2026-12", "G-old"), 0o755)

	ready, escalated, err := Queue(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"A-new", "B-run", "C-wait"}; !reflect.DeepEqual(ready, want) {
		t.Errorf("ready = %v, want %v", ready, want)
	}
	if want := []string{"D-esc"}; !reflect.DeepEqual(escalated, want) {
		t.Errorf("escalated = %v, want %v", escalated, want)
	}
}
