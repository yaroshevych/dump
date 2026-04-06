package cli

import "testing"

func TestParseArgsAcceptsOpencodeAgent(t *testing.T) {
	cfg, err := ParseArgs([]string{
		"--agent", "opencode",
		"--out", "/tmp/out",
	}, nil)
	if err != nil {
		t.Fatalf("ParseArgs error: %v", err)
	}
	if len(cfg.Agents) != 1 || cfg.Agents[0] != "opencode" {
		t.Fatalf("unexpected agents: %#v", cfg.Agents)
	}
}

func TestParseArgsRejectsUnknownAgent(t *testing.T) {
	_, err := ParseArgs([]string{
		"--agent", "unknown",
		"--out", "/tmp/out",
	}, nil)
	if err == nil {
		t.Fatal("expected error")
	}
}
