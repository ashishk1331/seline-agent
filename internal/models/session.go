package models

type Session struct {
	Model

	ChatId string
}

func NewSession(id string) *Session {
	s := &Session{}
	s.InitNow()
	s.ID = id
	return s
}
