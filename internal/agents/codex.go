package agents

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"dump/internal/model"
)

func DiscoverCodexSessions() ([]SessionFile, error) {
	home := userHomeDir()
	root := filepath.Join(home, ".codex", "sessions")
	if stat, err := os.Stat(root); err != nil || !stat.IsDir() {
		return nil, sourceRootMissing("codex", root)
	}
	files, err := discoverByExt(root, ".jsonl")
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime.After(files[j].ModTime) })
	return files, nil
}

func ParseCodexConversation(path string, modTime time.Time) (model.Conversation, []string, error) {
	conv := model.Conversation{
		Agent:          "codex",
		ConversationID: sanitizeFilePart(fileStem(path)),
		SourcePath:     path,
		UpdatedAt:      modTime,
	}

	warnings := []string{}
	var startedAtSet bool

	err := readJSONLines(path, func(entry map[string]any) error {
		typ, _ := entry["type"].(string)
		if t := parseMessageTimestamp(entry); t != nil {
			if !startedAtSet || t.Before(*conv.StartedAt) {
				conv.StartedAt = t
				startedAtSet = true
			}
			if t.After(conv.UpdatedAt) {
				conv.UpdatedAt = *t
			}
		}

		if typ == "turn_context" {
			if payload, ok := entry["payload"].(map[string]any); ok {
				if m, ok := payload["model"].(string); ok && strings.TrimSpace(m) != "" {
					conv.Model = strings.TrimSpace(m)
				}
			}
			return nil
		}

		msg := normalizeGenericMessage(entry)
		if msg.Text != "" {
			msg.RawType = typ
			conv.Messages = append(conv.Messages, msg)
		}
		return nil
	})
	if err != nil {
		return conv, warnings, err
	}

	if conv.Model == "" {
		for i := len(conv.Messages) - 1; i >= 0; i-- {
			// model can be encoded in text payload headers in some logs; keep unknown in v1.
			_ = i
			break
		}
	}

	if len(conv.Messages) == 0 {
		warnings = append(warnings, "no messages extracted")
	}
	return conv, warnings, nil
}

func discoverByExt(root, ext string) ([]SessionFile, error) {
	files := []SessionFile{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || !strings.EqualFold(filepath.Ext(path), ext) {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil
		}
		files = append(files, SessionFile{Path: path, ModTime: info.ModTime()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func normalizeGenericMessage(entry map[string]any) model.Message {
	msg := model.Message{Role: "unknown"}
	if t := parseMessageTimestamp(entry); t != nil {
		msg.Timestamp = t
	}

	if role, ok := entry["role"].(string); ok {
		msg.Role = normalizeRole(role)
	}
	if typ, ok := entry["type"].(string); ok && msg.Role == "unknown" {
		msg.Role = normalizeRole(typ)
	}

	if messageObj, ok := entry["message"].(map[string]any); ok {
		if role, ok := messageObj["role"].(string); ok {
			msg.Role = normalizeRole(role)
		}
		if text := flattenText(messageObj["content"]); text != "" {
			msg.Text = text
		}
		if msg.Text == "" {
			msg.Text = flattenText(messageObj["text"])
		}
	}

	if payloadObj, ok := entry["payload"].(map[string]any); ok {
		if msg.Text == "" {
			if text := flattenText(payloadObj["content"]); text != "" {
				msg.Text = text
			}
		}
		if msg.Text == "" {
			if text := flattenText(payloadObj["text"]); text != "" {
				msg.Text = text
			}
		}
	}

	if msg.Text == "" {
		if text := flattenText(entry["content"]); text != "" {
			msg.Text = text
		}
	}
	if msg.Text == "" {
		msg.Text = flattenText(entry["text"])
	}
	msg.Text = strings.TrimSpace(msg.Text)
	if msg.Role == "unknown" && msg.Text != "" {
		msg.Role = "assistant"
	}
	return msg
}
