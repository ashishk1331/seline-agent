package contextmgr

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/ashishk1331/seline-agent/internal/chatclient"
	"github.com/ashishk1331/seline-agent/internal/config"
	"github.com/ashishk1331/seline-agent/internal/database"
	"github.com/ashishk1331/seline-agent/internal/logging"
	"github.com/ashishk1331/seline-agent/internal/models"
	"github.com/ashishk1331/seline-agent/internal/prompts"
	"github.com/ashishk1331/seline-agent/internal/types"
)

type ContextManager struct {
	*Session

	cfg     *config.Config
	prompts *prompts.PromptBase
	client  *chatclient.Client
	repos   *database.Repositories

	mu                sync.Mutex
	context           []types.Message
	compactionContext []types.Message
	maxTokens         int
	currentTokens     int
}

func New(cfg *config.Config, p *prompts.PromptBase, client *chatclient.Client, repos *database.Repositories) (*ContextManager, error) {
	session, err := NewSession(cfg, "")
	if err != nil {
		return nil, err
	}

	if err := repos.Sessions.Ensure(context.Background(), *models.NewSession(session.SessionID)); err != nil {
		return nil, fmt.Errorf("ensuring session row: %w", err)
	}

	loaded, err := session.loadMessagesFromSession()
	if err != nil {
		return nil, err
	}

	c := &ContextManager{
		Session: session,
		cfg:     cfg,
		prompts: p,
		client:  client,
		repos:   repos,
		context: append(
			[]types.Message{{Role: "system", Content: p.GetSystemPrompt()}},
			loaded...,
		),
		compactionContext: []types.Message{
			{Role: "system", Content: p.GetCompactionPrompt()},
		},
		maxTokens:     cfg.MaxContextTokens,
		currentTokens: session.retrieveConsumption().CurrentTokens,
	}
	return c, nil
}

func (c *ContextManager) Append(ctx context.Context, msg types.Message, usage *types.Usage) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.context = append(c.context, msg)
	if err := c.appendMessageToSession(msg); err != nil {
		logging.Log.Error("failed to persist message", "err", err)
	}

	var tokenIn, tokenOut, tokenTotal int
	if usage != nil {
		tokenIn, tokenOut, tokenTotal = usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens
	}
	if err := c.repos.Messages.Insert(ctx, *models.NewMessage(
		c.SessionID, msg.Role, msg.Content, msg.Name, msg.ToolCallID,
		tokenIn, tokenOut, tokenTotal,
	)); err != nil {
		logging.Log.Error("failed to insert message into database", "err", err)
	}

	if usage != nil {
		c.currentTokens = usage.TotalTokens
		c.detectAndCompactLocked(ctx)
	}

	if err := c.dumpConsumption(c.consumptionLocked()); err != nil {
		logging.Log.Error("failed to persist consumption", "err", err)
	}
}

func (c *ContextManager) GetContext() []types.Message {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]types.Message, len(c.context))
	copy(out, c.context)
	return out
}

func (c *ContextManager) GetConsumption() Consumption {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.consumptionLocked()
}

func (c *ContextManager) consumptionLocked() Consumption {
	remaining := c.maxTokens - c.currentTokens
	pct := 0.0
	if c.maxTokens > 0 {
		pct = math.Round(float64(c.currentTokens)/float64(c.maxTokens)*100*100) / 100
	}
	return Consumption{
		CurrentTokens:          c.currentTokens,
		CurrentTokensInWords:   inWords(c.currentTokens),
		MaxTokens:              c.maxTokens,
		MaxTokensInWords:       inWords(c.maxTokens),
		RemainingTokens:        remaining,
		RemainingTokensInWords: inWords(remaining),
		PercentageUsed:         pct,
	}
}

func (c *ContextManager) Checkpoint() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.context)
}

func (c *ContextManager) Rollback(checkpoint int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.context) > checkpoint {
		c.context = c.context[:checkpoint]
		if err := c.overwriteMessagesInSession(c.context[1:]); err != nil {
			logging.Log.Error("failed to rewrite session on rollback", "err", err)
		}
	}
}

func (c *ContextManager) detectAndCompactLocked(ctx context.Context) {
	if float64(c.currentTokens) < float64(c.maxTokens)*c.cfg.CompactionThreshold {
		return
	}
	if len(c.context) <= c.cfg.CompactionRecentN+1 {
		logging.Log.Error("[CONTEXT] not enough messages to compact", "length", len(c.context))
		return
	}

	logging.Log.Info("[CONTEXT] Auto-compaction triggered.")

	n := c.cfg.CompactionRecentN
	recent := append([]types.Message(nil), c.context[len(c.context)-n:]...)
	previous := c.context[1 : len(c.context)-n]
	prevTokens := c.currentTokens

	compactionInput := append(
		append([]types.Message(nil), c.compactionContext...),
		types.Message{Role: "user", Content: c.messagesIron(previous)},
	)

	summary, usage, err := c.compaction(ctx, compactionInput)
	if err != nil || summary == "" {
		logging.Log.Error("[CONTEXT] Compaction failed. Keeping existing context.", "err", err)
		return
	}

	rebuilt := []types.Message{
		{Role: "system", Content: c.prompts.GetSystemPrompt()},
		{Role: "system", Content: fmt.Sprintf("[Compacted summary of earlier conversation: %s]", summary)},
	}
	rebuilt = append(rebuilt, recent...)
	c.context = rebuilt

	if usage != nil {
		c.currentTokens = usage.TotalTokens
	}

	if err := c.overwriteMessagesInSession(c.context[1:]); err != nil {
		logging.Log.Error("failed to rewrite session after compaction", "err", err)
	}
	if err := c.dumpConsumption(c.consumptionLocked()); err != nil {
		logging.Log.Error("failed to persist consumption after compaction", "err", err)
	}

	logging.Log.Info("[CONTEXT] Compaction completed.", "before", prevTokens, "after", c.currentTokens)
}

func (c *ContextManager) compaction(ctx context.Context, messages []types.Message) (string, *types.Usage, error) {
	data, err := c.client.Complete(ctx, messages)
	if err != nil || data == nil {
		logging.Log.Error("No response from API during compaction.", "err", err)
		return "", nil, err
	}
	if len(data.Choices) == 0 {
		return "", nil, nil
	}
	return contentToString(data.Choices[0].Message.Content), &data.Usage, nil
}

func (c *ContextManager) messagesIron(messages []types.Message) string {
	lines := make([]string, 0, len(messages))
	for _, m := range messages {
		lines = append(lines, fmt.Sprintf("[%s] %s", m.Role, contentToString(m.Content)))
	}
	return strings.Join(lines, "\n")
}

func inWords(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%gM", math.Round(float64(n)/1_000_000*10)/10)
	case n >= 1_000:
		return fmt.Sprintf("%gK", math.Round(float64(n)/1_000*10)/10)
	default:
		return fmt.Sprintf("%d", n)
	}
}

func contentToString(content any) string {
	switch v := content.(type) {
	case nil:
		return ""
	case string:
		return v
	case []types.ContentPart:
		parts := make([]string, 0, len(v))
		for _, p := range v {
			parts = append(parts, p.Text)
		}
		return strings.Join(parts, " ")
	case []any:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				if t, ok := m["text"].(string); ok {
					parts = append(parts, t)
				}
			}
		}
		return strings.Join(parts, " ")
	default:
		return fmt.Sprintf("%v", v)
	}
}
