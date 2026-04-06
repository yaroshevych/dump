package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"dump/internal/model"
)

func DiscoverOpencodeSessions() ([]SessionFile, error) {
	root := resolveOpencodeStorageRoot(userHomeDir())
	if stat, err := os.Stat(root); err != nil || !stat.IsDir() {
		return nil, sourceRootMissing("opencode", root)
	}
	sessionRoot := filepath.Join(root, "session")
	files, err := discoverByExt(sessionRoot, ".json")
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime.After(files[j].ModTime) })
	return files, nil
}

func ParseOpencodeConversation(path string, modTime time.Time) (model.Conversation, []string, error) {
	conv := model.Conversation{
		Agent:          "opencode",
		ConversationID: sanitizeFilePart(fileStem(path)),
		SourcePath:     path,
		UpdatedAt:      modTime,
	}
	warnings := []string{}

	data, err := os.ReadFile(path)
	if err != nil {
		return conv, warnings, err
	}
	var session map[string]any
	if err := json.Unmarshal(data, &session); err != nil {
		return conv, warnings, err
	}

	sessionID := strings.TrimSpace(anyToString(session["id"]))
	if sessionID != "" {
		conv.ConversationID = sanitizeFilePart(sessionID)
	}
	if t, ok := parseOpencodeUnixMS(session, "time", "created"); ok {
		conv.StartedAt = &t
	}
	if t, ok := parseOpencodeUnixMS(session, "time", "updated"); ok && t.After(conv.UpdatedAt) {
		conv.UpdatedAt = t
	}
	sessionTitle := strings.TrimSpace(anyToString(session["title"]))

	storageRoot := opencodeStorageRootFromSessionPath(path)
	msgDir := filepath.Join(storageRoot, "message", sessionID)
	msgEntries, _ := os.ReadDir(msgDir)
	type msgFile struct {
		path string
		ts   time.Time
	}
	msgFiles := make([]msgFile, 0, len(msgEntries))
	for _, d := range msgEntries {
		if d.IsDir() || !strings.EqualFold(filepath.Ext(d.Name()), ".json") {
			continue
		}
		p := filepath.Join(msgDir, d.Name())
		ts := time.Time{}
		if info, err := d.Info(); err == nil {
			ts = info.ModTime()
		}
		msgFiles = append(msgFiles, msgFile{path: p, ts: ts})
	}

	parsed := make([]model.Message, 0, len(msgFiles))
	for _, f := range msgFiles {
		msgData, err := os.ReadFile(f.path)
		if err != nil {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal(msgData, &m); err != nil {
			continue
		}

		msg := model.Message{
			Role:    normalizeRole(anyToString(m["role"])),
			RawType: anyToString(m["role"]),
		}
		if msg.Role == "unknown" {
			msg.Role = "assistant"
		}

		if t, ok := parseOpencodeUnixMS(m, "time", "created"); ok {
			msg.Timestamp = &t
			if conv.StartedAt == nil || t.Before(*conv.StartedAt) {
				conv.StartedAt = &t
			}
			if t.After(conv.UpdatedAt) {
				conv.UpdatedAt = t
			}
		} else if !f.ts.IsZero() {
			ts := f.ts
			msg.Timestamp = &ts
		}

		if modelID := strings.TrimSpace(anyToString(m["modelID"])); modelID != "" {
			conv.Model = formatOpencodeModel(modelID, strings.TrimSpace(anyToString(m["providerID"])))
		} else if modelObj, ok := m["model"].(map[string]any); ok {
			modelID := strings.TrimSpace(anyToString(modelObj["modelID"]))
			if modelID != "" {
				conv.Model = formatOpencodeModel(modelID, strings.TrimSpace(anyToString(modelObj["providerID"])))
			}
		}

		// Opencode message files are metadata-heavy; keep a readable fallback text.
		msg.Text = extractOpencodeMessageText(m)
		if strings.TrimSpace(msg.Text) == "" {
			continue
		}
		parsed = append(parsed, msg)
	}

	sort.Slice(parsed, func(i, j int) bool {
		ti := parsed[i].Timestamp
		tj := parsed[j].Timestamp
		if ti == nil && tj == nil {
			return i < j
		}
		if ti == nil {
			return false
		}
		if tj == nil {
			return true
		}
		return ti.Before(*tj)
	})
	conv.Messages = parsed
	if files := readOpencodeTouchedFiles(storageRoot, sessionID); len(files) > 0 {
		ts := conv.UpdatedAt
		conv.Messages = append([]model.Message{{
			Timestamp: &ts,
			Role:      "system",
			RawType:   "session_diff",
			Text:      formatOpencodeTouchedFiles(files),
		}}, conv.Messages...)
	}
	if sessionTitle != "" && !hasSubstantialOpencodeText(parsed) {
		conv.Messages = append([]model.Message{{
			Timestamp: conv.StartedAt,
			Role:      "user",
			RawType:   "session_title",
			Text:      sessionTitle,
		}}, conv.Messages...)
	}

	if len(conv.Messages) == 0 {
		warnings = append(warnings, "no messages extracted")
	}
	return conv, warnings, nil
}

func resolveOpencodeStorageRoot(home string) string {
	switch runtime.GOOS {
	case "windows":
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			return filepath.Join(localAppData, "opencode", "storage")
		}
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "opencode", "storage")
		}
		return filepath.Join(home, ".local", "share", "opencode", "storage")
	default:
		return filepath.Join(home, ".local", "share", "opencode", "storage")
	}
}

func opencodeStorageRootFromSessionPath(sessionPath string) string {
	// <root>/session/<project>/<session>.json
	projectDir := filepath.Dir(sessionPath)
	sessionDir := filepath.Dir(projectDir)
	return filepath.Dir(sessionDir)
}

func parseOpencodeUnixMS(obj map[string]any, topKey, nestedKey string) (time.Time, bool) {
	top, ok := obj[topKey].(map[string]any)
	if !ok {
		return time.Time{}, false
	}
	v, ok := top[nestedKey]
	if !ok {
		return time.Time{}, false
	}
	switch n := v.(type) {
	case float64:
		if n <= 0 {
			return time.Time{}, false
		}
		return time.UnixMilli(int64(n)), true
	case int64:
		if n <= 0 {
			return time.Time{}, false
		}
		return time.UnixMilli(n), true
	case json.Number:
		ms, err := n.Int64()
		if err != nil || ms <= 0 {
			return time.Time{}, false
		}
		return time.UnixMilli(ms), true
	default:
		return time.Time{}, false
	}
}

func extractOpencodeMessageText(m map[string]any) string {
	role := strings.TrimSpace(anyToString(m["role"]))
	if summary, ok := m["summary"].(map[string]any); ok {
		if title := strings.TrimSpace(anyToString(summary["title"])); title != "" {
			return title
		}
	}
	if s := strings.TrimSpace(flattenText(m["content"])); s != "" {
		return s
	}
	if s := strings.TrimSpace(flattenText(m["text"])); s != "" {
		return s
	}
	if role != "" {
		if finish := strings.TrimSpace(anyToString(m["finish"])); finish != "" {
			return "metadata only (no " + role + " text in local storage); finish=" + finish
		}
		return "metadata only (no " + role + " text in local storage)"
	}
	return ""
}

func formatOpencodeModel(modelID, providerID string) string {
	if providerID == "" {
		return modelID
	}
	return providerID + "/" + modelID
}

type opencodeTouchedFile struct {
	File      string `json:"file"`
	Additions int64  `json:"additions"`
	Deletions int64  `json:"deletions"`
}

func readOpencodeTouchedFiles(storageRoot, sessionID string) []opencodeTouchedFile {
	if storageRoot == "" || sessionID == "" {
		return nil
	}
	path := filepath.Join(storageRoot, "session_diff", sessionID+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var files []opencodeTouchedFile
	if err := json.Unmarshal(data, &files); err != nil {
		return nil
	}
	out := make([]opencodeTouchedFile, 0, len(files))
	for _, f := range files {
		f.File = strings.TrimSpace(f.File)
		if f.File == "" {
			continue
		}
		out = append(out, f)
	}
	return out
}

func formatOpencodeTouchedFiles(files []opencodeTouchedFile) string {
	if len(files) == 0 {
		return ""
	}
	max := len(files)
	if max > 80 {
		max = 80
	}
	lines := make([]string, 0, max+2)
	lines = append(lines, "Touched files:")
	for i := 0; i < max; i++ {
		f := files[i]
		if f.Additions != 0 || f.Deletions != 0 {
			lines = append(lines, fmt.Sprintf("- %s (+%d/-%d)", f.File, f.Additions, f.Deletions))
			continue
		}
		lines = append(lines, "- "+f.File)
	}
	if len(files) > max {
		lines = append(lines, fmt.Sprintf("- ... and %d more files", len(files)-max))
	}
	return strings.Join(lines, "\n")
}

func hasSubstantialOpencodeText(messages []model.Message) bool {
	for _, m := range messages {
		text := strings.TrimSpace(m.Text)
		if text == "" {
			continue
		}
		if strings.HasPrefix(text, "metadata only (no ") {
			continue
		}
		return true
	}
	return false
}
