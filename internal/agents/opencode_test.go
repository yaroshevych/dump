package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseOpencodeConversation(t *testing.T) {
	root := t.TempDir()
	sessionID := "ses_test_001"
	projectID := "project_abc"

	sessionDir := filepath.Join(root, "session", projectID)
	msgDir := filepath.Join(root, "message", sessionID)
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(msgDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sessionPath := filepath.Join(sessionDir, sessionID+".json")
	sessionJSON := `{
  "id": "ses_test_001",
  "projectID": "project_abc",
  "time": {
    "created": 1710000000000,
    "updated": 1710000100000
  }
}`
	if err := os.WriteFile(sessionPath, []byte(sessionJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	userMsg := `{
  "id": "msg_1",
  "sessionID": "ses_test_001",
  "role": "user",
  "time": {
    "created": 1710000001000
  },
  "summary": {
    "title": "Please update the docs"
  },
  "model": {
    "providerID": "prov",
    "modelID": "m1"
  }
}`
	if err := os.WriteFile(filepath.Join(msgDir, "msg_1.json"), []byte(userMsg), 0o644); err != nil {
		t.Fatal(err)
	}

	assistantMsg := `{
  "id": "msg_2",
  "sessionID": "ses_test_001",
  "role": "assistant",
  "time": {
    "created": 1710000002000,
    "completed": 1710000003000
  },
  "modelID": "m2",
  "providerID": "prov",
  "finish": "stop"
}`
	if err := os.WriteFile(filepath.Join(msgDir, "msg_2.json"), []byte(assistantMsg), 0o644); err != nil {
		t.Fatal(err)
	}

	conv, warnings, err := ParseOpencodeConversation(sessionPath, time.Unix(0, 0))
	if err != nil {
		t.Fatalf("ParseOpencodeConversation error: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %#v", warnings)
	}
	if conv.Agent != "opencode" {
		t.Fatalf("unexpected agent: %s", conv.Agent)
	}
	if conv.ConversationID != sessionID {
		t.Fatalf("unexpected conversation id: %s", conv.ConversationID)
	}
	if conv.Model != "prov/m2" {
		t.Fatalf("unexpected model: %s", conv.Model)
	}
	if len(conv.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(conv.Messages))
	}
	if conv.Messages[0].Role != "user" || conv.Messages[0].Text != "Please update the docs" {
		t.Fatalf("unexpected first message: %#v", conv.Messages[0])
	}
	if conv.Messages[1].Role != "assistant" || conv.Messages[1].Text != "metadata only (no assistant text in local storage); finish=stop" {
		t.Fatalf("unexpected second message: %#v", conv.Messages[1])
	}
}

func TestParseOpencodeConversationIncludesSessionDiffFiles(t *testing.T) {
	root := t.TempDir()
	sessionID := "ses_test_diff"
	projectID := "project_diff"

	sessionDir := filepath.Join(root, "session", projectID)
	msgDir := filepath.Join(root, "message", sessionID)
	diffDir := filepath.Join(root, "session_diff")
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(msgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(diffDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sessionPath := filepath.Join(sessionDir, sessionID+".json")
	sessionJSON := `{
  "id": "ses_test_diff",
  "projectID": "project_diff",
  "title": "Session title fallback",
  "time": {
    "created": 1710000000000,
    "updated": 1710000100000
  }
}`
	if err := os.WriteFile(sessionPath, []byte(sessionJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	// Metadata-only message to force session title fallback path.
	assistantMsg := `{
  "id": "msg_meta",
  "sessionID": "ses_test_diff",
  "role": "assistant",
  "time": {
    "created": 1710000002000
  },
  "modelID": "m2",
  "providerID": "prov",
  "finish": "stop"
}`
	if err := os.WriteFile(filepath.Join(msgDir, "msg_meta.json"), []byte(assistantMsg), 0o644); err != nil {
		t.Fatal(err)
	}

	diffJSON := `[
  {"file":"src/main.go","additions":12,"deletions":3},
  {"file":"README.md","additions":1,"deletions":0}
]`
	if err := os.WriteFile(filepath.Join(diffDir, sessionID+".json"), []byte(diffJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	conv, warnings, err := ParseOpencodeConversation(sessionPath, time.Unix(0, 0))
	if err != nil {
		t.Fatalf("ParseOpencodeConversation error: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %#v", warnings)
	}
	if len(conv.Messages) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(conv.Messages))
	}
	if conv.Messages[0].Role != "user" || conv.Messages[0].Text != "Session title fallback" {
		t.Fatalf("unexpected first message: %#v", conv.Messages[0])
	}
	if conv.Messages[1].Role != "system" || conv.Messages[1].RawType != "session_diff" {
		t.Fatalf("unexpected second message: %#v", conv.Messages[1])
	}
	if !strings.Contains(conv.Messages[1].Text, "src/main.go (+12/-3)") {
		t.Fatalf("session diff summary missing src/main.go: %q", conv.Messages[1].Text)
	}
	if !strings.Contains(conv.Messages[1].Text, "README.md (+1/-0)") {
		t.Fatalf("session diff summary missing README.md: %q", conv.Messages[1].Text)
	}
}
