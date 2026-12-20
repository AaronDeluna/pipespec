package adapter

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"

	"github.com/AaronDeluna/pipespec/internal/agent"
)

// Claude runs Claude Code: `claude -p --output-format stream-json`.
//
// What it takes from the agent folder:
//   - AGENT.md      → --append-system-prompt-file
//   - settings.json → --settings (model, permissions, hooks)
//   - mcp.json      → --mcp-config (the agent's own MCP servers)
//
// MCP servers are strict: the agent sees only its own mcp.json and the bus.
// When the bus offers permissions, every action that settings.json does not
// allow is sent to the person at the terminal instead of being denied.
// The binary can be overridden with PIPESPEC_CLAUDE_BIN.
type Claude struct{}

func (Claude) Run(ctx context.Context, req Request) (Result, error) {
	args := []string{"-p", "--output-format", "stream-json", "--verbose", "--strict-mcp-config"}
	if req.Agent.Dir != "" {
		skills, err := req.Agent.Skills()
		if err != nil {
			return Result{}, err
		}
		if len(skills) > 0 { // AGENT.md and the index of the skills
			text, err := req.Agent.Instructions()
			if err != nil {
				return Result{}, err
			}
			args = append(args, "--append-system-prompt", text)
		} else if p := fileIfExists(req.Agent.InstructionsPath()); p != "" {
			args = append(args, "--append-system-prompt-file", p)
		}
		if p := fileIfExists(filepath.Join(req.Agent.Dir, "settings.json")); p != "" {
			args = append(args, "--settings", p)
		}
		if p := fileIfExists(filepath.Join(req.Agent.Dir, "mcp.json")); p != "" {
			args = append(args, "--mcp-config", p)
		}
	}
	if req.Bus != nil {
		cfg, err := json.Marshal(map[string]any{
			"mcpServers": map[string]any{
				BusServerName: map[string]any{"command": req.Bus.Command, "args": req.Bus.Args},
			},
		})
		if err != nil {
			return Result{}, err
		}
		args = append(args, "--mcp-config", string(cfg), "--allowedTools", "mcp__"+BusServerName)
		if req.Bus.Permissions {
			args = append(args, "--permission-prompt-tool", "mcp__"+BusServerName+"__permission")
		}
	}

	code, out, err := execute(ctx, req, req.Prompt, func(l []byte) []Activity { return claudeActivity(l, req.WorkDir) }, binary("claude", "PIPESPEC_CLAUDE_BIN"), args...)
	res := parseClaudeStream(out)
	res.ExitCode = code
	return res, err
}

// parseClaudeStream reads the final "result" event of stream-json output.
func parseClaudeStream(out []byte) Result {
	var res Result
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		var ev struct {
			Type   string `json:"type"`
			Result string `json:"result"`
			Usage  struct {
				InputTokens         int `json:"input_tokens"`
				OutputTokens        int `json:"output_tokens"`
				CacheCreationTokens int `json:"cache_creation_input_tokens"`
				CacheReadTokens     int `json:"cache_read_input_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil || ev.Type != "result" {
			continue
		}
		res.Output = ev.Result
		res.Usage = Usage{
			InputTokens:  ev.Usage.InputTokens + ev.Usage.CacheCreationTokens + ev.Usage.CacheReadTokens,
			OutputTokens: ev.Usage.OutputTokens,
		}
	}
	return res
}

// withInstructions puts AGENT.md in front of the prompt, for CLIs that have no
// separate flag for a system prompt.
func withInstructions(a agent.Agent, prompt string) (string, error) {
	text, err := a.Instructions()
	if err != nil || text == "" {
		return prompt, err
	}
	return text + "\n\n---\n\n" + prompt, nil
}
