package agents

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"dump/internal/model"
)

func DiscoverClaudeSessions() ([]SessionFile, error) {
	home := userHomeDir()
	root := filepath.Join(home, ".claude", "projects")
	if stat, err := os.Stat(root); err != nil || !stat.IsDir() {
		return nil, sourceRootMissing("claude", root)
	}
	files, err := discoverByExt(root, ".jsonl")
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime.After(files[j].ModTime) })
	return files, nil
}

func ParseClaudeConversation(path string, modTime time.Time) (model.Conversation, []string, error) {
	conv := model.Conversation{
		Agent:          "claude",
		ConversationID: sanitizeFilePart(fileStem(path)),
		SourcePath:     path,
		UpdatedAt:      modTime,
	}
	warnings := []string{}
	var startedAtSet bool

	err := readJSONLines(path, func(entry map[string]any) error {
		if t := parseMessageTimestamp(entry); t != nil {
			if !startedAtSet || t.Before(*conv.StartedAt) {
				conv.StartedAt = t
				startedAtSet = true
			}
			if t.After(conv.UpdatedAt) {
				conv.UpdatedAt = *t
			}
		}

		if msgObj, ok := entry["message"].(map[string]any); ok {
			if role, ok := msgObj["role"].(string); ok {
				if strings.TrimSpace(role) != "" {
					entry["role"] = role
				}
			}
			if modelName, ok := msgObj["model"].(string); ok {
				if strings.TrimSpace(modelName) != "" && normalizeRole(anyToString(entry["role"])) == "assistant" {
					conv.Model = strings.TrimSpace(modelName)
				}
			}
		}

		msg := normalizeGenericMessage(entry)
		if msg.Text != "" {
			if msg.Role == "unknown" {
				if typ, _ := entry["type"].(string); typ != "" {
					msg.Role = normalizeRole(typ)
				}
			}
			if msg.Role == "unknown" {
				msg.Role = "assistant"
			}
			if typ, _ := entry["type"].(string); typ != "" {
				msg.RawType = typ
			}
			conv.Messages = append(conv.Messages, msg)
		}
		return nil
	})
	if err != nil {
		return conv, warnings, err
	}

	if len(conv.Messages) == 0 {
		warnings = append(warnings, "no messages extracted")
	}
	return conv, warnings, nil
}

func anyToString(v any) string {
	s, _ := v.(string)
	return s
}
