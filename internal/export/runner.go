package export

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"dump/internal/agents"
	"dump/internal/cli"
	"dump/internal/model"
)

type Summary struct {
	RequestedAgents []string
	ByAgent         map[string]AgentStats
	OutputRoot      string
	SkippedTotal    int
	FailedTotal     int
}

type AgentStats struct {
	Exported int
	Skipped  int
	Failed   int
}

type Runner struct {
	Now     func() time.Time
	Stdout  io.Writer
	Stderr  io.Writer
	Verbose bool
}

func (r Runner) Run(cfg cli.Config) (Summary, error) {
	nowFn := r.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	stdout := r.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := r.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	outRoot, err := filepath.Abs(cfg.OutDir)
	if err != nil {
		return Summary{}, err
	}
	if err := os.MkdirAll(outRoot, 0o755); err != nil {
		return Summary{}, err
	}

	summary := Summary{
		RequestedAgents: append([]string{}, cfg.Agents...),
		ByAgent:         map[string]AgentStats{},
		OutputRoot:      outRoot,
	}
	var sinceCutoff time.Time
	if cfg.Since != nil {
		sinceCutoff = nowFn().Add(-1 * *cfg.Since)
	}

	for _, agent := range cfg.Agents {
		stats := AgentStats{}
		sessions, discErr := discoverSessions(agent)
		if discErr != nil {
			var missing *agents.ErrSourceRootMissing
			if errors.As(discErr, &missing) {
				fmt.Fprintf(stderr, "warning: %s\n", discErr.Error())
				summary.ByAgent[agent] = stats
				continue
			}
			return Summary{}, discErr
		}
		sort.Slice(sessions, func(i, j int) bool { return sessions[i].ModTime.After(sessions[j].ModTime) })
		seenNames := map[string]bool{}

		for _, session := range sessions {
			if stats.Exported >= cfg.Limit {
				break
			}
			conv, warnings, parseErr := parseConversation(agent, session.Path, session.ModTime)
			if parseErr != nil {
				stats.Failed++
				if r.Verbose || cfg.Verbose {
					fmt.Fprintf(stderr, "warn: parse failed (%s): %v\n", session.Path, parseErr)
				}
				continue
			}
			if len(conv.Messages) == 0 {
				stats.Skipped++
				if r.Verbose || cfg.Verbose {
					fmt.Fprintf(stderr, "warn: skipped empty conversation (%s)\n", session.Path)
				}
				continue
			}
			for _, w := range warnings {
				if r.Verbose || cfg.Verbose {
					fmt.Fprintf(stderr, "warn: %s (%s)\n", w, session.Path)
				}
			}

			if !sinceCutoff.IsZero() {
				if conv.UpdatedAt.Before(sinceCutoff) {
					stats.Skipped++
					continue
				}
			}

			absSource, absErr := filepath.Abs(conv.SourcePath)
			if absErr == nil {
				conv.SourcePath = absSource
			}

			dstPath := buildOutputPath(outRoot, conv, seenNames)
			if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
				return Summary{}, err
			}
			content := renderConversationMarkdown(conv, nowFn())
			if err := os.WriteFile(dstPath, []byte(content), 0o644); err != nil {
				return Summary{}, err
			}
			stats.Exported++
		}

		summary.SkippedTotal += stats.Skipped
		summary.FailedTotal += stats.Failed
		summary.ByAgent[agent] = stats
	}

	fmt.Fprintln(stdout, formatSummaryLine(summary))
	return summary, nil
}

func buildOutputPath(outRoot string, conv model.Conversation, seen map[string]bool) string {
	stamp := conv.UpdatedAt
	if stamp.IsZero() {
		stamp = time.Now()
	}
	baseID := sanitizeFilePart(conv.ConversationID)
	if baseID == "" {
		baseID = "unknown"
	}
	base := fmt.Sprintf("%s_%s.md", compactTime(stamp), baseID)
	name := base
	if seen[name] {
		name = fmt.Sprintf("%s_%s.md", strings.TrimSuffix(base, ".md"), shortHash(conv.SourcePath))
	}
	seen[name] = true
	return filepath.Join(outRoot, conv.Agent, name)
}

func formatSummaryLine(summary Summary) string {
	parts := []string{"exported:"}
	for _, agent := range summary.RequestedAgents {
		stats := summary.ByAgent[agent]
		parts = append(parts, fmt.Sprintf("%s=%d", agent, stats.Exported))
		parts = append(parts, fmt.Sprintf("%s_skipped=%d", agent, stats.Skipped))
		parts = append(parts, fmt.Sprintf("%s_failed=%d", agent, stats.Failed))
	}
	parts = append(parts, fmt.Sprintf("skipped=%d", summary.SkippedTotal))
	parts = append(parts, fmt.Sprintf("failed=%d", summary.FailedTotal))
	parts = append(parts, fmt.Sprintf("out=%s", summary.OutputRoot))
	return strings.Join(parts, " ")
}

func discoverSessions(agent string) ([]agents.SessionFile, error) {
	switch agent {
	case "codex":
		return agents.DiscoverCodexSessions()
	case "claude":
		return agents.DiscoverClaudeSessions()
	case "gemini":
		return agents.DiscoverGeminiSessions()
	case "opencode":
		return agents.DiscoverOpencodeSessions()
	default:
		return nil, fmt.Errorf("unknown agent: %s", agent)
	}
}

func parseConversation(agent, path string, modTime time.Time) (model.Conversation, []string, error) {
	switch agent {
	case "codex":
		return agents.ParseCodexConversation(path, modTime)
	case "claude":
		return agents.ParseClaudeConversation(path, modTime)
	case "gemini":
		return agents.ParseGeminiConversation(path, modTime)
	case "opencode":
		return agents.ParseOpencodeConversation(path, modTime)
	default:
		return model.Conversation{}, nil, fmt.Errorf("unknown agent: %s", agent)
	}
}

func compactTime(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	return t.UTC().Format("20060102T150405Z")
}

func shortHash(value string) string {
	h := sha1.Sum([]byte(value))
	return hex.EncodeToString(h[:])[:8]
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
