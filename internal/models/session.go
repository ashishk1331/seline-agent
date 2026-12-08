package models

type Session struct {
	Model

	ChatId string
}

// NewSession builds a session whose ID matches the on-disk session's ID, so
// database rows and JSONL files refer to the same conversation.
func NewSession(id string) *Session {
	s := &Session{}
	s.InitNow()
	s.ID = id
	return s
}
