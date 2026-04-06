package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"
)

var allowedAgents = map[string]struct{}{
	"codex":    {},
	"claude":   {},
	"gemini":   {},
	"opencode": {},
	"all":      {},
}

// ArgError indicates invalid command-line arguments.
type ArgError struct {
	Message string
}

func (e *ArgError) Error() string {
	return e.Message
}

// Config is the parsed CLI configuration.
type Config struct {
	Agents  []string
	OutDir  string
	Since   *time.Duration
	Limit   int
	Verbose bool
}

type repeatedStringFlag []string

func (r *repeatedStringFlag) String() string {
	return strings.Join(*r, ",")
}

func (r *repeatedStringFlag) Set(value string) error {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return errors.New("agent value cannot be empty")
	}
	*r = append(*r, value)
	return nil
}

// ParseArgs parses and validates dump CLI flags.
func ParseArgs(args []string, stderr io.Writer) (Config, error) {
	_ = stderr
	fs := flag.NewFlagSet("dump", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var agents repeatedStringFlag
	var outDir string
	var sinceRaw string
	var limit int
	var verbose bool

	fs.Var(&agents, "agent", "agent to export (repeatable): codex|claude|gemini|opencode|all")
	fs.StringVar(&outDir, "out", "", "output root directory")
	fs.StringVar(&sinceRaw, "since", "", "duration filter (e.g. 24h)")
	fs.IntVar(&limit, "limit", 50, "max conversations per agent")
	fs.BoolVar(&verbose, "verbose", false, "verbose logging")

	if err := fs.Parse(args); err != nil {
		return Config{}, &ArgError{Message: err.Error()}
	}

	if len(agents) == 0 {
		return Config{}, &ArgError{Message: "missing required --agent (repeatable)"}
	}
	if strings.TrimSpace(outDir) == "" {
		return Config{}, &ArgError{Message: "missing required --out"}
	}
	if limit < 1 {
		return Config{}, &ArgError{Message: "--limit must be >= 1"}
	}

	uniqueAgents := make([]string, 0, len(agents))
	seen := map[string]bool{}
	for _, a := range agents {
		if _, ok := allowedAgents[a]; !ok {
			return Config{}, &ArgError{Message: fmt.Sprintf("unknown agent: %s", a)}
		}
		if a == "all" {
			for _, expanded := range []string{"codex", "claude", "gemini", "opencode"} {
				if !seen[expanded] {
					seen[expanded] = true
					uniqueAgents = append(uniqueAgents, expanded)
				}
			}
			continue
		}
		if !seen[a] {
			seen[a] = true
			uniqueAgents = append(uniqueAgents, a)
		}
	}

	var since *time.Duration
	if strings.TrimSpace(sinceRaw) != "" {
		d, err := time.ParseDuration(sinceRaw)
		if err != nil {
			return Config{}, &ArgError{Message: fmt.Sprintf("invalid --since duration: %v", err)}
		}
		if d < 0 {
			return Config{}, &ArgError{Message: "--since must be >= 0"}
		}
		since = &d
	}

	return Config{
		Agents:  uniqueAgents,
		OutDir:  outDir,
		Since:   since,
		Limit:   limit,
		Verbose: verbose,
	}, nil
}

// Usage returns compact command help text.
func Usage() string {
	return "Usage: dump --agent <name> [--agent <name> ...] --out <dir> [--since <duration>] [--limit <n>] [--verbose]"
}
