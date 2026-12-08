package models

type Message struct {
	Model

	SessionID   string `db:"session_id"`
	Role        string `db:"role"`
	Content     string `db:"content"`
	ToolName    string `db:"tool_name"`
	ToolCallId  string `db:"tool_call_id"`
	TokenIn     int    `db:"token_in"`
	TokenOut    int    `db:"token_out"`
	TotalTokens int    `db:"total_tokens"`
}

func NewMessage(
	session_id, role, content, tool_name, tool_call_id string,
	token_in, token_out, total_tokens int,
) *Message {
	m := &Message{
		SessionID:   session_id,
		Role:        role,
		Content:     content,
		ToolName:    tool_name,
		ToolCallId:  tool_call_id,
		TokenIn:     token_in,
		TokenOut:    token_out,
		TotalTokens: total_tokens,
	}
	m.InitNow()
	return m
}
