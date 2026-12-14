package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ashishk1331/seline-agent/internal/chatclient"
	"github.com/ashishk1331/seline-agent/internal/config"
	"github.com/ashishk1331/seline-agent/internal/contextmgr"
	"github.com/ashishk1331/seline-agent/internal/logging"
	"github.com/ashishk1331/seline-agent/internal/tools"
	"github.com/ashishk1331/seline-agent/internal/types"
)

type Agent struct {
	ctxmgr *contextmgr.ContextManager
	client *chatclient.Client
	tools  *tools.Registry
	cfg    *config.Config
}

func NewAgent(
	ctxmgr *contextmgr.ContextManager,
	client *chatclient.Client,
	registry *tools.Registry,
	cfg *config.Config,
) *Agent {
	return &Agent{ctxmgr: ctxmgr, client: client, tools: registry, cfg: cfg}
}

func (a *Agent) Complete(ctx context.Context, message *string) (string, error) {
	return a.complete(ctx, message, a.cfg.MaxToolCalls, -1)
}

func (a *Agent) complete(ctx context.Context, message *string, maxToolCalls, checkpoint int) (string, error) {
	if maxToolCalls <= 0 {
		logging.Log.Error("Maximum tool call limit reached.")
		return "", fmt.Errorf("maximum tool call limit reached")
	}

	if checkpoint < 0 {
		checkpoint = a.ctxmgr.Checkpoint()
	}

	if err := ctx.Err(); err != nil {
		a.ctxmgr.Rollback(checkpoint)
		return "", err
	}

	if message != nil {
		a.ctxmgr.Append(ctx, types.Message{Role: "user", Content: *message}, nil)
	}

	data, err := a.client.Complete(ctx, a.ctxmgr.GetContext())
	if err != nil {
		if ctx.Err() != nil {
			a.ctxmgr.Rollback(checkpoint)
		}
		return "", err
	}
	if data == nil || len(data.Choices) == 0 {
		logging.Log.Error("No response from API.")
		return "", fmt.Errorf("no response from API")
	}

	msg := data.Choices[0].Message
	usage := data.Usage

	if len(msg.ToolCalls) == 0 && strings.TrimSpace(contentToString(msg.Content)) == "" {
		logging.Log.Warn("empty completion, retrying once", "finish_reason", data.Choices[0].FinishReason)
		if retryData, rerr := a.client.Complete(ctx, a.ctxmgr.GetContext()); rerr == nil && retryData != nil && len(retryData.Choices) > 0 {
			data = retryData
			msg = data.Choices[0].Message
			usage = data.Usage
		}
	}

	if len(msg.ToolCalls) > 0 {

		a.ctxmgr.Append(ctx, msg, &usage)

		for _, tc := range msg.ToolCalls {
			if err := ctx.Err(); err != nil {
				a.ctxmgr.Rollback(checkpoint)
				return "", err
			}

			args := map[string]any{}
			if tc.Function.Arguments != "" {
				if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
					logging.Log.Error("failed to decode tool arguments", "tool", tc.Function.Name, "err", err)
				}
			}

			result := a.tools.Call(ctx, tc.Function.Name, args)

			a.ctxmgr.Append(ctx, types.Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				Content:    result,
			}, nil)
		}

		return a.complete(ctx, nil, maxToolCalls-1, checkpoint)
	}

	content := contentToString(msg.Content)
	if strings.TrimSpace(content) == "" {
		return "", fmt.Errorf("empty completion from provider (finish_reason=%s)", data.Choices[0].FinishReason)
	}
	a.ctxmgr.Append(ctx, types.Message{Role: "assistant", Content: content}, &usage)
	logging.Log.Info("Seline reply", "content", content)
	return content, nil
}

func contentToString(content any) string {
	if s, ok := content.(string); ok {
		return s
	}
	if content == nil {
		return ""
	}
	b, _ := json.Marshal(content)
	return string(b)
}
