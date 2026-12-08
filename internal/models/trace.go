package models

type TraceType string

const (
	TraceLLM      TraceType = "llm"
	TraceToolCall TraceType = "tool"
	TraceError    TraceType = "error"
)

type StatusType string

const (
	StatusOK    StatusType = "ok"
	StatusError StatusType = "error"
)

type Trace struct {
	Model

	Type       TraceType  `db:"type"`
	Name       string     `db:"name"`
	StartedAt  uint64     `db:"started_at"`
	DurationMS uint64     `db:"duration_ms"`
	TokensIn   uint64     `db:"tokens_in"`
	TokensOut  uint64     `db:"tokens_out"`
	Status     StatusType `db:"status"`
}

func NewTrace(
	trace_type TraceType, name string,
	started_at, duration_ms, tokens_in, tokens_out uint64,
	status StatusType,
) *Trace {
	return &Trace{
		Type:       trace_type,
		Name:       name,
		StartedAt:  started_at,
		DurationMS: duration_ms,
		TokensIn:   tokens_in,
		TokensOut:  tokens_out,
		Status:     status,
	}
}
