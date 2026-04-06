package main

import (
	"errors"
	"fmt"
	"os"

	"dump/internal/cli"
	"dump/internal/export"
)

func main() {
	cfg, err := cli.ParseArgs(os.Args[1:], os.Stderr)
	if err != nil {
		var argErr *cli.ArgError
		if errors.As(err, &argErr) {
			fmt.Fprintln(os.Stderr, "error:", argErr.Error())
			fmt.Fprintln(os.Stderr, cli.Usage())
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "error:", err.Error())
		os.Exit(1)
	}

	r := export.Runner{
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Verbose: cfg.Verbose,
	}
	if _, err := r.Run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err.Error())
		os.Exit(2)
	}
}
