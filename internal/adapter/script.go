package adapter

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

// Script runs an executable from the agent folder instead of an LLM:
// agents/<name>/run (run.cmd on Windows).
//
// It is useful for deterministic steps (formatters, generators) and for
// trying a flow without spending tokens. The script gets the prompt on stdin
// and the same PIPESPEC_* variables as any agent; it must write handoff.md to
// $PIPESPEC_STAGE_DIR like any other agent. Its stdout becomes the answer.
type Script struct{}

func (Script) Run(ctx context.Context, req Request) (Result, error) {
	if req.Agent.Dir == "" {
		return Result{}, fmt.Errorf("runtime script: the agent has no folder with a run script")
	}
	name := "run"
	if runtime.GOOS == "windows" {
		name = "run.cmd"
	}
	path := filepath.Join(req.Agent.Dir, name)
	if fileIfExists(path) == "" {
		return Result{}, fmt.Errorf("runtime script: %s not found", path)
	}
	code, out, err := execute(ctx, req, req.Prompt, nil, path)
	return Result{ExitCode: code, Output: strings.TrimSpace(string(out))}, err
}
