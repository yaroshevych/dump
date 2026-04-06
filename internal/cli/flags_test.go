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

func TestParseArgsExpandsAllAgentAlias(t *testing.T) {
	cfg, err := ParseArgs([]string{
		"--agent", "all",
		"--out", "/tmp/out",
	}, nil)
	if err != nil {
		t.Fatalf("ParseArgs error: %v", err)
	}
	want := []string{"codex", "claude", "gemini", "opencode"}
	if len(cfg.Agents) != len(want) {
		t.Fatalf("unexpected agents length: got=%d want=%d (%#v)", len(cfg.Agents), len(want), cfg.Agents)
	}
	for i := range want {
		if cfg.Agents[i] != want[i] {
			t.Fatalf("unexpected agent at %d: got=%s want=%s", i, cfg.Agents[i], want[i])
		}
	}
}

func TestParseArgsDefaultsToAllAgentsAndCurrentDir(t *testing.T) {
	cfg, err := ParseArgs(nil, nil)
	if err != nil {
		t.Fatalf("ParseArgs error: %v", err)
	}
	want := []string{"codex", "claude", "gemini", "opencode"}
	if len(cfg.Agents) != len(want) {
		t.Fatalf("unexpected agents length: got=%d want=%d (%#v)", len(cfg.Agents), len(want), cfg.Agents)
	}
	for i := range want {
		if cfg.Agents[i] != want[i] {
			t.Fatalf("unexpected agent at %d: got=%s want=%s", i, cfg.Agents[i], want[i])
		}
	}
	if cfg.OutDir != "." {
		t.Fatalf("unexpected out dir: %q", cfg.OutDir)
	}
}
