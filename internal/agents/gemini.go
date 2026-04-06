package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"dump/internal/model"
)

func DiscoverGeminiSessions() ([]SessionFile, error) {
	home := userHomeDir()
	root := filepath.Join(home, ".gemini", "tmp")
	if stat, err := os.Stat(root); err != nil || !stat.IsDir() {
		return nil, sourceRootMissing("gemini", root)
	}

	files := []SessionFile{}
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".json") {
			return nil
		}
		parent := filepath.Base(filepath.Dir(path))
		if parent != "chats" {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		files = append(files, SessionFile{Path: path, ModTime: info.ModTime()})
		return nil
	})

	sort.Slice(files, func(i, j int) bool { return files[i].ModTime.After(files[j].ModTime) })
	return files, nil
}

func ParseGeminiConversation(path string, modTime time.Time) (model.Conversation, []string, error) {
	conv := model.Conversation{
		Agent:          "gemini",
		ConversationID: sanitizeFilePart(fileStem(path)),
		SourcePath:     path,
		UpdatedAt:      modTime,
	}
	warnings := []string{}

	data, err := os.ReadFile(path)
	if err != nil {
		return conv, warnings, err
	}

	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return conv, warnings, err
	}

	if sessionID, _ := root["sessionId"].(string); strings.TrimSpace(sessionID) != "" {
		conv.ConversationID = sanitizeFilePart(sessionID)
	}
	if t, ok := parseTimeValue(root["startTime"]); ok {
		conv.StartedAt = &t
	}
	if t, ok := parseTimeValue(root["lastUpdated"]); ok && t.After(conv.UpdatedAt) {
		conv.UpdatedAt = t
	}

	rawMessages, _ := root["messages"].([]any)
	for _, raw := range rawMessages {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		msg := model.Message{
			Role:    "unknown",
			RawType: anyToString(item["type"]),
			Text:    flattenText(item["content"]),
		}
		if msg.Text == "" {
			msg.Text = flattenText(item["text"])
		}
		if msg.Text == "" {
			continue
		}
		if t := parseMessageTimestamp(item); t != nil {
			msg.Timestamp = t
			if conv.StartedAt == nil || t.Before(*conv.StartedAt) {
				conv.StartedAt = t
			}
			if t.After(conv.UpdatedAt) {
				conv.UpdatedAt = *t
			}
		}
		msg.Role = normalizeRole(anyToString(item["type"]))
		if msg.Role == "unknown" {
			msg.Role = "assistant"
		}
		if m, _ := item["model"].(string); strings.TrimSpace(m) != "" {
			conv.Model = strings.TrimSpace(m)
		}
		conv.Messages = append(conv.Messages, msg)
	}

	if len(conv.Messages) == 0 {
		warnings = append(warnings, "no messages extracted")
	}
	return conv, warnings, nil
}
