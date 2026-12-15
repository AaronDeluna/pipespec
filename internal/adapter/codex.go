package adapter

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
)

// Codex runs OpenAI Codex CLI: `codex exec --json`.
//
// Codex has no flag for a system prompt, so AGENT.md is put in front of the
// prompt. Codex keeps auth in CODEX_HOME, so the adapter does not move it to
// the agent folder yet: the agent uses the user's Codex config (see
// docs/eng/adapters.md). The binary can be overridden with PIPESPEC_CODEX_BIN.
type Codex struct{}

func (Codex) Run(ctx context.Context, req Request) (Result, error) {
	prompt, err := withInstructions(req.Agent, req.Prompt)
	if err != nil {
		return Result{}, err
	}
	args := []string{"exec", "--json", "--skip-git-repo-check", "--sandbox", "workspace-write", "--cd", req.WorkDir}
	if req.Bus != nil {
		cmd, _ := json.Marshal(req.Bus.Command)
		busArgs, _ := json.Marshal(req.Bus.Args)
		args = append(args,
			"-c", "mcp_servers."+BusServerName+".command="+string(cmd),
			"-c", "mcp_servers."+BusServerName+".args="+string(busArgs),
		)
	}
	args = append(args, "-") // read the prompt from stdin

	code, out, err := execute(ctx, req, prompt, binary("codex", "PIPESPEC_CODEX_BIN"), args...)
	res := parseCodexStream(out)
	res.ExitCode = code
	return res, err
}

// parseCodexStream takes the last agent message and sums token usage.
func parseCodexStream(out []byte) Result {
	var res Result
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		var ev struct {
			Type string `json:"type"`
			Item struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"item"`
			Usage struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		switch {
		case ev.Type == "item.completed" && ev.Item.Type == "agent_message":
			res.Output = ev.Item.Text
		case ev.Type == "turn.completed":
			res.Usage.InputTokens += ev.Usage.InputTokens
			res.Usage.OutputTokens += ev.Usage.OutputTokens
		}
	}
	return res
}
