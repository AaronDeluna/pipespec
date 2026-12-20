// Package gate runs the checks at the end of a step.
//
// Three kinds exist (see flow.GateKind): shell — pass on exit code 0;
// judge — an LLM checks the result against a checklist and answers PASS or
// FAIL; human — the runner stops and waits for `pipespec approve`. The human
// gate needs no code here: it is a state of the task.
package gate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"

	"github.com/AaronDeluna/pipespec/internal/adapter"
)

// Outcome of a gate.
type Outcome struct {
	Passed  bool
	Summary string // one line for the trace and the console
	Details string // what the agent should read before the next attempt
	Output  string // the end of what a shell gate printed, to show why it failed
}

// tailLines is how much of the gate output goes back to the agent on failure.
const tailLines = 60

// Shell runs a command through the system shell in workDir. The full output
// goes to logPath.
func Shell(ctx context.Context, command, workDir string, env []string, logPath string) (Outcome, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	var out bytes.Buffer
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = &out
	cmd.Stderr = &out

	runErr := cmd.Run()
	if err := os.WriteFile(logPath, out.Bytes(), 0o644); err != nil {
		return Outcome{}, err
	}
	if ctx.Err() != nil {
		return Outcome{}, ctx.Err()
	}
	var exitErr *exec.ExitError
	switch {
	case runErr == nil:
		return Outcome{Passed: true, Summary: "`" + command + "`: exit 0"}, nil
	case errors.As(runErr, &exitErr):
		return Outcome{
			Output:  tail(out.String(), tailLines),
			Summary: fmt.Sprintf("`%s`: exit %d", command, exitErr.ExitCode()),
			Details: fmt.Sprintf("Gate `%s` exited with code %d. End of output:\n\n```\n%s\n```\n",
				command, exitErr.ExitCode(), tail(out.String(), tailLines)),
		}, nil
	default:
		return Outcome{}, runErr
	}
}

// JudgeRequest runs an LLM judge.
type JudgeRequest struct {
	Adapter   adapter.Adapter
	Request   adapter.Request // Prompt is filled in by Judge
	Checklist string          // checklist text
	Handoff   string          // handoff.md of the step being checked
	StageDir  string          // where the step's artifacts are
}

// Judge asks an LLM to check the step result against a checklist.
func Judge(ctx context.Context, j JudgeRequest) (Outcome, error) {
	j.Request.Prompt = judgePrompt(j.Checklist, j.Handoff, j.StageDir)
	res, err := j.Adapter.Run(ctx, j.Request)
	if err != nil {
		return Outcome{}, err
	}
	if res.ExitCode != 0 {
		return Outcome{}, fmt.Errorf("judge exited with code %d, log: %s", res.ExitCode, j.Request.LogPath)
	}
	passed, reason, ok := ParseVerdict(res.Output)
	if !ok {
		return Outcome{
			Summary: "judge gave no PASS/FAIL verdict",
			Details: "The judge gave no verdict. Its answer:\n\n" + res.Output,
		}, nil
	}
	if passed {
		return Outcome{Passed: true, Summary: "judge: PASS"}, nil
	}
	return Outcome{
		Summary: "judge: FAIL " + firstLine(reason),
		Details: "The judge checked the result against the checklist and rejected it:\n\n" + res.Output,
	}, nil
}

func judgePrompt(checklist, handoff, stageDir string) string {
	return fmt.Sprintf(`You are a judge. Check the result of a stage strictly against the checklist. Do not fix anything.

## Checklist
%s

## The stage's handoff.md
%s

The stage's artifacts are in %s.

Answer briefly, item by item. On the last line write exactly one of:
PASS
FAIL: <main reason>
`, checklist, handoff, stageDir)
}

var verdictRe = regexp.MustCompile(`(?i)^[\s*_#>` + "`" + `]*(PASS|FAIL)\b[\s*_:` + "`" + `-]*(.*)$`)

// ParseVerdict finds the last line that starts with PASS or FAIL.
func ParseVerdict(output string) (passed bool, reason string, ok bool) {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		m := verdictRe.FindStringSubmatch(strings.TrimSpace(lines[i]))
		if m == nil {
			continue
		}
		return strings.EqualFold(m[1], "PASS"), strings.TrimSpace(strings.Trim(m[2], "*_` ")), true
	}
	return false, "", false
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
