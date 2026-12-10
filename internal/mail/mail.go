package mail

import (
	"context"
	"sync"
	"time"
)

type Message struct {
	To, Subject, Body string
	CreatedAt         time.Time
}
type Sender interface {
	Send(context.Context, Message) error
}
type Memory struct {
	mu       sync.Mutex
	messages []Message
}

func NewMemory() *Memory { return &Memory{} }
func (m *Memory) Send(_ context.Context, msg Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages = append(m.messages, msg)
	return nil
}
func (m *Memory) Messages() []Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Message(nil), m.messages...)
}
