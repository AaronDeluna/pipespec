package scaffold

import (
	"path/filepath"
	"testing"

	"github.com/AaronDeluna/pipespec/internal/adapter"
	"github.com/AaronDeluna/pipespec/internal/flow"
)

func TestInitProducesValidFlow(t *testing.T) {
	for _, rt := range Runtimes {
		t.Run(rt, func(t *testing.T) {
			root := t.TempDir()
			if _, err := Init(filepath.Join(root, flow.DirName), rt); err != nil {
				t.Fatal(err)
			}
			p, err := flow.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			if issues := flow.Validate(p, adapter.Has); flow.HasErrors(issues) {
				t.Fatalf("init made an invalid flow: %v", issues)
			}
			if _, err := Init(filepath.Join(root, flow.DirName), rt); err == nil {
				t.Error("second init must refuse to overwrite")
			}
		})
	}
}
