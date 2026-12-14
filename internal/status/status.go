package status

import (
	"context"
	"math/rand"
	"sync"

	"github.com/ashishk1331/seline-agent/internal/constants"
)

type Sender func(frameType string, text string)

type Status struct {
	mu     sync.Mutex
	send   Sender
	active bool
	last   string
}

func New() *Status {
	return &Status{}
}

func (s *Status) SetSender(send Sender) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.send = send
}

func (s *Status) Start(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()

	phrase := constants.ThinkingPhrases[rand.Intn(len(constants.ThinkingPhrases))]
	s.active = true
	s.last = phrase
	if s.send != nil {
		s.send("status", phrase)
	}
}

func (s *Status) Update(ctx context.Context, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.active || s.send == nil || message == s.last {
		return nil
	}
	s.last = message
	s.send("status", message)
	return nil
}

func (s *Status) Finish(ctx context.Context, final string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.active = false
	s.last = ""
	if s.send != nil {
		s.send("text", final)
	}
}
