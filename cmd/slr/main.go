package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/SkyMythos-ai/skybot/internal/store"
	"github.com/SkyMythos-ai/skybot/internal/supervisor"
	"github.com/SkyMythos-ai/skybot/internal/tui"
)

const cliVersion = "v1.0.0-solir"

// slr is the short CLI entrypoint for Solir (alias for `solir`).
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "slr: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "help"
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}

	home, err := store.ResolveHome()
	if err != nil {
		return err
	}
	st, err := store.Open(home)
	if err != nil {
		return err
	}
	eng := supervisor.NewEngine(st, nil, nil)
	ctx := context.Background()

	switch cmd {
	case "version", "--version", "-v":
		fmt.Printf("Solir CLI (slr) %s | Stave Architecture | home=%s\n", cliVersion, home)
		return nil
	case "tui":
		return tui.Run(ctx, eng, os.Stdin, os.Stdout, "")
	case "run":
		return runDispatch(ctx, eng, args)
	case "help", "--help", "-h":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q (run 'slr help')", cmd)
	}
}

func runDispatch(ctx context.Context, eng *supervisor.Engine, args []string) error {
	goal := strings.TrimSpace(strings.Join(args, " "))
	if goal == "" {
		return fmt.Errorf("usage: slr run \"<goal>\"")
	}
	t, err := eng.DispatchTask(ctx, supervisor.DispatchInput{Goal: goal, Source: "slr-cli"})
	if err != nil {
		return err
	}
	fmt.Printf("Task %s [%s] -> %s\n", t.ID, t.Status, t.EmployeeName)
	return nil
}

func printUsage() {
	fmt.Println(`Solir (slr) — Local-First AI Agent Workbench (Stave Architecture)

Usage:
  slr tui                              Launch interactive terminal UI
  slr run "<goal>"                     Dispatch a one-shot task
  slr version                          Show Solir version and home path
  (Use solird or Solir.app for the zero-port native workbench)`)
}
