package agents

import (
	"bufio"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SessionFile points to one source conversation file.
type SessionFile struct {
	Path    string
	ModTime time.Time
}

// ErrSourceRootMissing indicates an expected agent source root does not exist.
type ErrSourceRootMissing struct {
	Agent string
	Root  string
}

func (e *ErrSourceRootMissing) Error() string {
	return fmt.Sprintf("source root missing for %s: %s", e.Agent, e.Root)
}

func userHomeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

func sourceRootMissing(agent, root string) error {
	return &ErrSourceRootMissing{Agent: agent, Root: root}
}

func compactRFC3339(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	return t.UTC().Format("20060102T150405Z")
}

func shortHash(value string) string {
	h := sha1.Sum([]byte(value))
	return hex.EncodeToString(h[:])[:8]
}

func normalizeRole(v string) string {
	s := strings.ToLower(strings.TrimSpace(v))
	switch {
	case strings.Contains(s, "user"), strings.Contains(s, "human"):
		return "user"
	case strings.Contains(s, "assistant"), strings.Contains(s, "model"), strings.Contains(s, "gemini"):
		return "assistant"
	case strings.Contains(s, "system"):
		return "system"
	case strings.Contains(s, "tool"), strings.Contains(s, "function"):
		return "tool"
	default:
		return "unknown"
	}
}

func parseTimeValue(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, false
	}
	return parseTimeString(s)
}

func parseTimeString(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000Z07:00",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func parseMessageTimestamp(m map[string]any) *time.Time {
	keys := []string{"timestamp", "time", "created_at", "createdAt", "ts"}
	for _, k := range keys {
		if t, ok := parseTimeValue(m[k]); ok {
			return &t
		}
	}
	return nil
}

func sanitizeFilePart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "unknown"
	}
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_.")
	if out == "" {
		return "unknown"
	}
	if len(out) > 120 {
		return out[:120]
	}
	return out
}

func fileStem(path string) string {
	name := filepath.Base(path)
	ext := filepath.Ext(name)
	return strings.TrimSuffix(name, ext)
}

func flattenText(v any) string {
	s := strings.TrimSpace(flattenTextInner(v))
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func flattenTextInner(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			part := strings.TrimSpace(flattenTextInner(item))
			if part != "" {
				parts = append(parts, part)
			}
		}
		return strings.Join(parts, "\n")
	case map[string]any:
		if text := flattenPreferredMapText(t); text != "" {
			return text
		}
		return ""
	default:
		return ""
	}
}

func flattenPreferredMapText(m map[string]any) string {
	orderedKeys := []string{"text", "content", "value", "message", "input", "output"}
	parts := []string{}
	for _, k := range orderedKeys {
		if val, ok := m[k]; ok {
			if s := strings.TrimSpace(flattenTextInner(val)); s != "" {
				parts = append(parts, s)
			}
		}
	}
	if val, ok := m["parts"]; ok {
		if s := strings.TrimSpace(flattenTextInner(val)); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		if typ, ok := m["type"].(string); ok {
			if strings.Contains(strings.ToLower(typ), "text") {
				if text, ok := m["text"].(string); ok {
					return text
				}
			}
		}
		return ""
	}
	return strings.Join(parts, "\n")
}

func readJSONLines(path string, onLine func(map[string]any) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	s := bufio.NewScanner(f)
	buf := make([]byte, 0, 64*1024)
	s.Buffer(buf, 2*1024*1024)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" {
			continue
		}
		var item map[string]any
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			continue
		}
		if err := onLine(item); err != nil {
			return err
		}
	}
	if err := s.Err(); err != nil {
		return err
	}
	return nil
}
