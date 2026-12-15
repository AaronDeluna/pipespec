package adapter

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Qwen runs Qwen Code and its forks (GigaCode is one): the same flags, the
// same stream-json events, a different binary and config folder.
//
//	<bin> --output-format stream-json --approval-mode yolo <prompt>
//
// What it takes from the agent folder:
//   - AGENT.md      → --append-system-prompt
//   - settings.json → the model: {"model": {"name": "..."}}, passed as -m
//   - mcp.json      → the agent's own MCP servers, next to the bus
//
// The CLI has no flag for its config folder, so the rest of the settings
// come from the user's ~/.<bin>/settings.json. Headless there is nobody to
// approve tool calls, so they run in yolo mode: gates decide what counts.
// The binary can be overridden with PIPESPEC_<BIN>_BIN.
type Qwen struct {
	Bin string // qwen, gigacode
}

func (q Qwen) Run(ctx context.Context, req Request) (Result, error) {
	args := []string{"--output-format", "stream-json", "--approval-mode", "yolo"}
	if req.Agent.Dir != "" {
		instr, err := req.Agent.Instructions()
		if err != nil {
			return Result{}, err
		}
		if instr != "" {
			args = append(args, "--append-system-prompt", instr)
		}
		if m := qwenModel(filepath.Join(req.Agent.Dir, "settings.json")); m != "" {
			args = append(args, "-m", m)
		}
	}
	servers := map[string]any{}
	if req.Agent.Dir != "" {
		var own struct {
			MCPServers map[string]any `json:"mcpServers"`
		}
		if data, err := os.ReadFile(filepath.Join(req.Agent.Dir, "mcp.json")); err == nil {
			if err := json.Unmarshal(data, &own); err != nil {
				return Result{}, err
			}
			for k, v := range own.MCPServers {
				servers[k] = v
			}
		}
	}
	if req.Bus != nil {
		servers[BusServerName] = map[string]any{"command": req.Bus.Command, "args": req.Bus.Args}
	}
	if len(servers) > 0 {
		cfg, _ := json.Marshal(map[string]any{"mcpServers": servers})
		names := make([]string, 0, len(servers))
		for k := range servers {
			names = append(names, k)
		}
		sort.Strings(names)
		args = append(args, "--mcp-config", string(cfg))
		for _, n := range names { // only these: no MCP servers from the user's own config
			args = append(args, "--allowed-mcp-server-names", n)
		}
	}
	args = append(args, req.Prompt)

	req.Env = append(req.Env, "QWEN_CODE_SUPPRESS_YOLO_WARNING=1")
	code, out, err := execute(ctx, req, "", func(l []byte) []Activity { return claudeActivity(l, req.WorkDir) },
		binary(q.Bin, "PIPESPEC_"+upper(q.Bin)+"_BIN"), args...)
	res := parseClaudeStream(out)
	res.ExitCode = code
	return res, err
}

// qwenModel reads model.name from a Qwen-style settings.json.
func qwenModel(path string) string {
	var cfg struct {
		Model struct {
			Name string `json:"name"`
		} `json:"model"`
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	_ = json.Unmarshal(data, &cfg)
	return cfg.Model.Name
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}
