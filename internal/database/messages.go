package database

import (
	"context"
	"database/sql"
	"slices"

	"github.com/ashishk1331/seline-agent/internal/models"
)

type MessageRepository struct {
	conn *sql.DB
}

var messageFields = []string{
	"id", "session_id", "role", "content", "tool_name", "tool_call_id",
	"token_in", "token_out", "total_tokens", "created_at",
}

func (repo *MessageRepository) Insert(ctx context.Context, m models.Message) error {
	args := []any{
		m.ID, m.SessionID, m.Role, m.Content, m.ToolName, m.ToolCallId,
		m.TokenIn, m.TokenOut, m.TotalTokens, m.CreatedAt,
	}

	_, err := repo.conn.ExecContext(
		ctx,
		InsertQuery("messages", messageFields),
		args...,
	)
	return err
}

// LastN returns the session's n most recent messages, oldest first. IDs are
// ULIDs, so they break ties between messages created in the same millisecond.
func (repo *MessageRepository) LastN(ctx context.Context, sessionID string, n int) ([]models.Message, error) {
	rows, err := repo.conn.QueryContext(
		ctx,
		SelectQuery("messages", messageFields)+` WHERE session_id = ? ORDER BY created_at DESC, id DESC LIMIT ?`,
		sessionID, n,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Message
	for rows.Next() {
		var m models.Message
		var toolName, toolCallID sql.NullString
		if err := rows.Scan(
			&m.ID, &m.SessionID, &m.Role, &m.Content, &toolName, &toolCallID,
			&m.TokenIn, &m.TokenOut, &m.TotalTokens, &m.CreatedAt,
		); err != nil {
			return nil, err
		}
		m.ToolName, m.ToolCallId = toolName.String, toolCallID.String
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	slices.Reverse(out)
	return out, nil
}
