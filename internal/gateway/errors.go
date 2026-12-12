package gateway

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/ashishk1331/seline-agent/internal/chatclient"
	"github.com/ashishk1331/seline-agent/internal/logging"
)

func (g *Gateway) notify(ctx context.Context, update *models.Update, message string) {
	if update.Message == nil {
		return
	}
	if _, err := g.bot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   fmt.Sprintf("[⚠️ Error] %s", message),
	}); err != nil {
		logging.Log.Error("Unable to notify user about the error", "message", message, "err", err)
	}
}

func (g *Gateway) handleError(ctx context.Context, update *models.Update, err error) {
	var httpErr *chatclient.HTTPStatusError
	switch {
	case errors.As(err, &httpErr) && httpErr.Code == 429:
		logging.Log.Warn("Rate limited by gateway")
		g.notify(ctx, update, "Rate limited. Wait a moment and try again.")

	case errors.As(err, &httpErr):
		logging.Log.Error("HTTP error from gateway", "status", httpErr.Code)
		g.notify(ctx, update, fmt.Sprintf("Gateway returned an error (%d).", httpErr.Code))

	case isTimeout(err):
		logging.Log.Error("LLM timeout", "err", err)
		g.notify(ctx, update, "Timed out waiting on model. Try again")

	case isNetworkError(err):
		logging.Log.Error("Network error", "err", err)
		g.notify(ctx, update, "Network error. Please try again.")

	default:
		logging.Log.Error("Unhandled error in agent pipeline", "err", err)
		g.notify(ctx, update, "Something went wrong. Please try again.")
	}
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func isNetworkError(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr)
}
