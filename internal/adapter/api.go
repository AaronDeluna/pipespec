package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// APIConfigFile is the config of an agent on the api runtime.
const APIConfigFile = "api.json"

// APIConfig is agents/<name>/api.json. The key itself is never stored: the
// file names the environment variable that holds it.
type APIConfig struct {
	BaseURL     string   `json:"base_url,omitempty"`    // e.g. https://llm.corp/v1; "": api.base_url of pipespec.yaml
	Model       string   `json:"model,omitempty"`       // "": api.model of pipespec.yaml
	APIKeyEnv   string   `json:"api_key_env,omitempty"` // "": PIPESPEC_API_KEY
	Tools       []string `json:"tools"`                 // read, write, shell; empty: text only
	MaxTurns    int      `json:"max_turns,omitempty"`   // 0: 40
	Temperature *float64 `json:"temperature,omitempty"`
}

// ReadAPIConfig reads api.json of an agent folder and fills what it leaves
// out from env (the runner passes the api block of pipespec.yaml there),
// then from the process environment. dir may be empty (a judge).
func ReadAPIConfig(dir string, env []string) (APIConfig, error) {
	get := func(k string) string {
		if v := envValue(env, k); v != "" {
			return v
		}
		return os.Getenv(k)
	}
	var c APIConfig
	if dir != "" {
		data, err := os.ReadFile(filepath.Join(dir, APIConfigFile))
		if err != nil && !os.IsNotExist(err) {
			return c, err
		}
		if err == nil {
			if err := json.Unmarshal(data, &c); err != nil {
				return c, fmt.Errorf("%s: %w", filepath.Join(dir, APIConfigFile), err)
			}
		} else {
			c.Tools = []string{"read"}
		}
	}
	if c.BaseURL == "" {
		c.BaseURL = get("PIPESPEC_API_BASE_URL")
	}
	if c.Model == "" {
		c.Model = get("PIPESPEC_API_MODEL")
	}
	if c.APIKeyEnv == "" {
		c.APIKeyEnv = get("PIPESPEC_API_KEY_ENV")
	}
	if c.APIKeyEnv == "" {
		c.APIKeyEnv = "PIPESPEC_API_KEY"
	}
	if c.MaxTurns <= 0 {
		c.MaxTurns = 40
	}
	return c, nil
}

// API runs an agent straight on an OpenAI-compatible chat completions API,
// without any agent CLI. PipeSpec itself runs the loop: it sends the prompt,
// executes the tools the model calls and sends the results back, until the
// model answers without a tool call.
//
// Tools, enabled per agent in api.json:
//   - read:  read_file, list_files, search (inside the project only)
//   - write: write_file, edit_file (inside the project only)
//   - shell: run_command (sh -c in the project root)
//
// The final answer is written to handoff.md if the agent did not write it.
// There is no bus: an api agent cannot ask earlier stages.
type API struct {
	Client *http.Client // nil: a client without a global timeout, the context decides
}

func (a API) Run(ctx context.Context, req Request) (Result, error) {
	cfg, err := ReadAPIConfig(req.Agent.Dir, req.Env)
	if err != nil {
		return Result{}, err
	}
	switch {
	case cfg.BaseURL == "":
		return Result{}, errors.New("runtime api: no endpoint: set api.base_url in pipespec.yaml (or base_url in the agent's api.json, or PIPESPEC_API_BASE_URL)")
	case cfg.Model == "":
		return Result{}, errors.New("runtime api: no model: set model in the agent's api.json (or api.model in pipespec.yaml)")
	}
	key := os.Getenv(cfg.APIKeyEnv)

	if err := os.MkdirAll(filepath.Dir(req.LogPath), 0o755); err != nil {
		return Result{}, err
	}
	logFile, err := os.Create(req.LogPath)
	if err != nil {
		return Result{}, err
	}
	defer logFile.Close()
	log := json.NewEncoder(logFile)

	instr, err := req.Agent.Instructions()
	if err != nil {
		return Result{}, err
	}
	tools := newToolbox(req.WorkDir, cfg.Tools, req.Env)
	system := instr
	if system != "" {
		system += "\n\n"
	}
	system += tools.note()
	messages := []chatMessage{{Role: "system", Content: system}, {Role: "user", Content: req.Prompt}}

	client := a.Client
	if client == nil {
		client = &http.Client{}
	}
	var usage Usage
	var final string
	for turn := 0; ; turn++ {
		if turn >= cfg.MaxTurns {
			return Result{ExitCode: 1, Output: final, Usage: usage}, fmt.Errorf("runtime api: no final answer after %d turns (max_turns in api.json)", cfg.MaxTurns)
		}
		body := chatRequest{Model: cfg.Model, Messages: messages, Temperature: cfg.Temperature}
		if defs := tools.definitions(); len(defs) > 0 {
			body.Tools, body.ToolChoice = defs, "auto"
		}
		resp, err := chat(ctx, client, cfg.BaseURL, key, body)
		_ = log.Encode(map[string]any{"turn": turn, "response": resp, "error": errString(err)})
		if err != nil {
			return Result{ExitCode: 1, Usage: usage}, err
		}
		usage.InputTokens += resp.Usage.PromptTokens
		usage.OutputTokens += resp.Usage.CompletionTokens
		if len(resp.Choices) == 0 {
			return Result{ExitCode: 1, Usage: usage}, errors.New("runtime api: the response has no choices")
		}
		msg := resp.Choices[0].Message
		msg.Role = "assistant"
		for i := range msg.ToolCalls {
			if msg.ToolCalls[i].Type == "" {
				msg.ToolCalls[i].Type = "function"
			}
		}
		messages = append(messages, msg)
		if text := strings.TrimSpace(msg.Content); text != "" && req.Progress != nil {
			req.Progress(Activity{Kind: Say, Text: firstLineOf(text)})
		}
		if len(msg.ToolCalls) == 0 {
			final = strings.TrimSpace(msg.Content)
			break
		}
		for _, call := range msg.ToolCalls {
			out, act := tools.call(ctx, call.Function.Name, call.Function.Arguments)
			if req.Progress != nil && act.Text != "" {
				req.Progress(act)
			}
			_ = log.Encode(map[string]any{"tool": call.Function.Name, "arguments": call.Function.Arguments, "result": clipText(out, 2000)})
			messages = append(messages, chatMessage{Role: "tool", ToolCallID: call.ID, Content: out})
		}
	}

	if h := envValue(req.Env, "PIPESPEC_HANDOFF"); h != "" && final != "" && fileIfExists(h) == "" {
		if err := os.MkdirAll(filepath.Dir(h), 0o755); err == nil {
			_ = os.WriteFile(h, []byte(final+"\n"), 0o644)
		}
	}
	return Result{Output: final, Usage: usage}, nil
}

type chatMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Tools       []toolDef     `json:"tools,omitempty"`
	ToolChoice  string        `json:"tool_choice,omitempty"`
	Temperature *float64      `json:"temperature,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// chat sends one request; it retries a few times on 429 and 5xx.
func chat(ctx context.Context, client *http.Client, baseURL, key string, body chatRequest) (*chatResponse, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	url := strings.TrimRight(baseURL, "/") + "/chat/completions"
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * 2 * time.Second):
			}
		}
		hr, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		hr.Header.Set("Content-Type", "application/json")
		if key != "" {
			hr.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := client.Do(hr)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = fmt.Errorf("runtime api: %w", err)
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("runtime api: %s: %s", resp.Status, clipText(string(raw), 300))
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("runtime api: %s: %s", resp.Status, clipText(string(raw), 300))
		}
		var out chatResponse
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, fmt.Errorf("runtime api: cannot read the response: %w", err)
		}
		return &out, nil
	}
	return nil, lastErr
}

func envValue(env []string, key string) string {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func firstLineOf(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return clipText(s, 160)
}
