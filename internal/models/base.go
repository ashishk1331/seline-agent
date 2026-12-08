package models

import (
	"time"

	"github.com/oklog/ulid/v2"
)

type Model struct {
	ID string

	CreatedAt int64
}

func (m *Model) InitNow() {
	m.ID = ulid.Make().String()
	m.CreatedAt = time.Now().UnixMilli()
}
