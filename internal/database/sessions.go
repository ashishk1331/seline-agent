package database

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ashishk1331/seline-agent/internal/models"
)

type SessionRepository struct {
	conn *sql.DB
}

// Ensure creates the session row if it does not exist yet. chat_id is left
// NULL until the agent is tied to a chat.
func (repo *SessionRepository) Ensure(ctx context.Context, s models.Session) error {
	var existing string
	err := repo.conn.QueryRowContext(ctx, `SELECT id FROM sessions WHERE id = ?`, s.ID).Scan(&existing)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	_, err = repo.conn.ExecContext(
		ctx,
		InsertQuery("sessions", []string{"id", "created_at"}),
		s.ID, s.CreatedAt,
	)
	return err
}
