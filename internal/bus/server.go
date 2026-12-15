package bus

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AaronDeluna/pipespec/internal/permit"
	"github.com/AaronDeluna/pipespec/internal/trace"
)

// PermissionTool is the tool name agent CLIs call to ask for permission.
const PermissionTool = "permission"

// Default limits. Where they will live in pipespec.yaml is an open question,
// see docs/eng/decisions.md.
const (
	MaxQuestionsPerStage = 5
	MaxAskDepth          = 2
)

// Asker is the agent that started this bus server.
type Asker struct {
	Agent string
	Step  int    // 1-based step of the asker in the pipeline
	Stage string // stage folder name of the asker
	Depth int    // 0 for an agent run by the runner, +1 for each nested question
}

// AnswerFunc wakes up another agent to answer a question. It is provided by
// the runner, which knows how to start agents.
type AnswerFunc func(ctx context.Context, to string, question string, asker Asker) (string, error)

// Server is the bus as seen by one agent.
type Server struct {
	Store    Store
	Asker    Asker
	Pipeline []string // agent names in pipeline order
	Answer   AnswerFunc

	// Permit is the address of the permission broker in `pipespec run`.
	// Empty: the permission tool is not offered and the CLI denies on its own.
	Permit    string
	TracePath string // where permission decisions are recorded
}

// AskInput is the input of the ask tool.
type AskInput struct {
	To       string `json:"to" jsonschema:"name of an agent from an earlier stage"`
	Question string `json:"question" jsonschema:"a question that makes sense without the context of your stage"`
}

// AskOutput is the result of the ask tool.
type AskOutput struct {
	Answer string `json:"answer"`
}

// InboxOutput is the result of the read_inbox tool.
type InboxOutput struct {
	Messages []InboxMessage `json:"messages"`
}

// InboxMessage is one message in the inbox.
type InboxMessage struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
	From string `json:"from"`
	Body string `json:"body"`
}

// Serve runs the MCP server over stdio until the client disconnects.
func (s *Server) Serve(ctx context.Context, version string) error {
	srv := mcp.NewServer(&mcp.Implementation{Name: "pipespec-bus", Version: version}, nil)
	mcp.AddTool(srv, &mcp.Tool{
		Name: "ask",
		Description: "Ask the agent of an earlier stage a question. " +
			"It answers based on its own handoff. Use it only when you cannot continue without the answer.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in AskInput) (*mcp.CallToolResult, AskOutput, error) {
		answer, err := s.Ask(ctx, in.To, in.Question)
		return nil, AskOutput{Answer: answer}, err
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "read_inbox",
		Description: "Read the messages addressed to you.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, InboxOutput, error) {
		msgs, err := s.Store.Inbox(s.Asker.Agent)
		out := InboxOutput{Messages: []InboxMessage{}}
		for _, m := range msgs {
			out.Messages = append(out.Messages, InboxMessage{ID: m.ID, Type: string(m.Type), From: m.From, Body: m.Body})
		}
		return nil, out, err
	})
	if s.Permit != "" {
		srv.AddTool(&mcp.Tool{
			Name:        PermissionTool,
			Description: "Asks the person running pipespec whether the agent may perform an action.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"tool_name":   map[string]any{"type": "string"},
					"input":       map[string]any{"type": "object"},
					"tool_use_id": map[string]any{"type": "string"},
				},
				"required": []string{"tool_name", "input"},
			},
		}, s.permission)
	}
	return srv.Run(ctx, &mcp.StdioTransport{})
}

// permission answers Claude Code's --permission-prompt-tool protocol:
// {"behavior":"allow","updatedInput":{...}} or {"behavior":"deny","message":"..."}.
func (s *Server) permission(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args struct {
		ToolName string          `json:"tool_name"`
		Input    json.RawMessage `json:"input"`
	}
	if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
		return nil, err
	}
	if len(args.Input) == 0 {
		args.Input = json.RawMessage("{}")
	}
	r := permit.Request{Agent: s.Asker.Agent, Tool: args.ToolName, Input: args.Input}
	d, err := permit.Ask(ctx, s.Permit, r)
	if err != nil {
		d = permit.Decision{Message: err.Error()}
	}

	verdict := "denied"
	reply := map[string]any{"behavior": "deny", "message": d.Message}
	if d.Allow {
		verdict = "allowed"
		reply = map[string]any{"behavior": "allow", "updatedInput": args.Input}
	} else if d.Message == "" {
		reply["message"] = "denied by the user"
	}
	if s.TracePath != "" {
		detail := verdict + " " + args.ToolName + ": " + strings.ReplaceAll(permit.Summary(r), "\n", " ")
		if !d.Allow && d.Message != "" {
			detail += " (" + d.Message + ")"
		}
		trace.Append(s.TracePath, trace.Event{Event: trace.Permission, Step: s.Asker.Step, Agent: s.Asker.Agent, Detail: detail})
	}
	text, _ := json.Marshal(reply)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}}, nil
}

// Ask checks the route and limits, records the question, gets the answer and
// records it too.
func (s *Server) Ask(ctx context.Context, to, question string) (string, error) {
	if err := s.CheckAsk(to); err != nil {
		return "", err
	}
	q, err := s.Store.Append(Message{Type: Question, From: s.Asker.Agent, To: to, Stage: s.Asker.Stage, Body: question})
	if err != nil {
		return "", err
	}
	answer, err := s.Answer(ctx, to, question, s.Asker)
	if err != nil {
		return "", fmt.Errorf("agent %s could not answer: %w", to, err)
	}
	_, err = s.Store.Append(Message{Type: Answer, From: to, To: s.Asker.Agent, ReplyTo: q.ID, Body: answer})
	return answer, err
}

// CheckAsk enforces the default route rule (ask only earlier steps) and the
// limits.
func (s *Server) CheckAsk(to string) error {
	if s.Asker.Depth >= MaxAskDepth {
		return fmt.Errorf("question depth limit reached (%d): answer yourself with what you know", MaxAskDepth)
	}
	allowed := s.Pipeline
	if s.Asker.Step-1 < len(allowed) {
		allowed = allowed[:s.Asker.Step-1]
	}
	ok := false
	for _, a := range allowed {
		ok = ok || a == to
	}
	if !ok {
		if len(allowed) == 0 {
			return fmt.Errorf("there is no one to ask at the first stage")
		}
		return fmt.Errorf("you can only ask earlier stages: %s", strings.Join(unique(allowed), ", "))
	}
	msgs, err := s.Store.List()
	if err != nil {
		return err
	}
	asked := 0
	for _, m := range msgs {
		if m.Type == Question && m.From == s.Asker.Agent && m.Stage == s.Asker.Stage {
			asked++
		}
	}
	if asked >= MaxQuestionsPerStage {
		return fmt.Errorf("question limit per stage reached (%d)", MaxQuestionsPerStage)
	}
	return nil
}

func unique(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}
