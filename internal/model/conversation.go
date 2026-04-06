package model

import "time"

// Message is a normalized conversation message.
type Message struct {
	Timestamp *time.Time
	Role      string
	Text      string
	RawType   string
}

// Conversation is a normalized conversation from any supported source.
type Conversation struct {
	Agent          string
	ConversationID string
	SourcePath     string
	StartedAt      *time.Time
	UpdatedAt      time.Time
	Model          string
	Messages       []Message
}
