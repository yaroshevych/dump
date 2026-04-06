package export

import (
	"fmt"
	"strings"
	"time"

	"dump/internal/model"
)

func renderConversationMarkdown(conv model.Conversation, exportedAt time.Time) string {
	var b strings.Builder
	b.WriteString("# Conversation Export\n\n")
	b.WriteString(fmt.Sprintf("- Agent: %s\n", conv.Agent))
	b.WriteString(fmt.Sprintf("- Conversation ID: %s\n", valueOrUnknown(conv.ConversationID)))
	b.WriteString(fmt.Sprintf("- Model: %s\n", valueOrUnknown(conv.Model)))
	b.WriteString(fmt.Sprintf("- Started: %s\n", formatTimePtr(conv.StartedAt)))
	b.WriteString(fmt.Sprintf("- Updated: %s\n", formatTime(conv.UpdatedAt)))
	b.WriteString(fmt.Sprintf("- Source: %s\n", conv.SourcePath))
	b.WriteString(fmt.Sprintf("- Exported At: %s\n", formatTime(exportedAt)))
	b.WriteString("\n---\n\n")
	b.WriteString("## Messages\n\n")

	for i, msg := range conv.Messages {
		b.WriteString(fmt.Sprintf("### %d. %s (%s)\n", i+1, valueOrUnknown(msg.Role), formatTimePtr(msg.Timestamp)))
		if msg.Text == "" {
			b.WriteString("_empty_\n\n")
			continue
		}
		text := normalizeLF(strings.TrimSpace(msg.Text))
		b.WriteString(text)
		if !strings.HasSuffix(text, "\n") {
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	return normalizeLF(b.String())
}

func normalizeLF(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

func formatTimePtr(t *time.Time) string {
	if t == nil {
		return "unknown"
	}
	return formatTime(*t)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	return t.UTC().Format(time.RFC3339)
}

func valueOrUnknown(s string) string {
	if strings.TrimSpace(s) == "" {
		return "unknown"
	}
	return s
}
