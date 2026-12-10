package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/SkyMythos-ai/skybot/internal/domain"
	"github.com/SkyMythos-ai/skybot/internal/projects"
	"github.com/SkyMythos-ai/skybot/internal/store"
	"github.com/SkyMythos-ai/skybot/internal/supervisor"
	"github.com/SkyMythos-ai/skybot/internal/tui"
)

const version = "v0.1.0-alpha"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "skybot: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "tui"
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}
	if cmd == "coordinator-mcp" {
		return runCoordinatorMCP(args)
	}
	home, err := store.ResolveHome()
	if err != nil {
		return err
	}
	st, err := store.Open(home)
	if err != nil {
		return err
	}
	return dispatchCommand(context.Background(), cmd, home, supervisor.NewEngine(st, nil, nil), args)
}

func runCoordinatorMCP(args []string) error {
	fs := flag.NewFlagSet("coordinator-mcp", flag.ContinueOnError)
	bridgeURL := fs.String("bridge-url", "", "Coordinator loopback bridge URL")
	bridgeToken := fs.String("bridge-token", "", "Coordinator loopback bridge bearer token")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return projects.RunCoordinatorMCPServer(context.Background(), *bridgeURL, *bridgeToken, os.Stdin, os.Stdout)
}

func dispatchCommand(ctx context.Context, cmd, home string, eng *supervisor.Engine, args []string) error {
	switch cmd {
	case "version", "--version", "-v":
		fmt.Printf("SkyBot %s (Apache-2.0) | home=%s\n", version, home)
		return nil
	case "help", "--help", "-h":
		printUsage()
		return nil
	case "tui":
		return tui.Run(ctx, eng, os.Stdin, os.Stdout, "")
	case "run":
		return runGoalCmd(ctx, eng, args)
	case "employee":
		return runEmployee(eng, args)
	case "im":
		return runIM(ctx, eng, args)
	case "model":
		return runModel(eng, args)
	default:
		return fmt.Errorf("unknown command %q (run 'skybot help')", cmd)
	}
}

func runGoalCmd(ctx context.Context, eng *supervisor.Engine, args []string) error {
	goal := strings.TrimSpace(strings.Join(args, " "))
	if goal == "" {
		return fmt.Errorf("usage: skybot run \"<goal>\"")
	}
	t, err := eng.DispatchTask(ctx, supervisor.DispatchInput{Goal: goal, Source: "cli"})
	if err != nil {
		return err
	}
	fmt.Printf("Task %s [%s] -> %s\n", t.ID, t.Status, t.EmployeeName)
	for _, l := range t.Logs {
		fmt.Printf("  %s\n", l)
	}
	if t.Status == domain.TaskWaitingApproval && t.Approval != nil {
		fmt.Printf("Waiting approval via %s: %s\n", t.Approval.Channel, t.Approval.Action)
		return nil
	}
	fmt.Printf("Summary: %s\n", t.ResultSummary)
	return nil
}

func runEmployee(eng *supervisor.Engine, args []string) error {
	sub := "list"
	if len(args) > 0 {
		sub = args[0]
		args = args[1:]
	}
	switch sub {
	case "list":
		for _, e := range eng.State().Employees {
			fmt.Printf("%-20s %-16s skills=%d completed=%d\n", e.ID, e.Name, len(e.Skills), e.CompletedCount)
		}
		return nil
	case "create":
		if len(args) < 2 {
			return fmt.Errorf("usage: skybot employee create <name> <role> [keywords...]")
		}
		emp, err := eng.CreateEmployee(args[0], args[1], "", args[2:])
		if err != nil {
			return err
		}
		fmt.Printf("Created employee %s (%s)\n", emp.ID, emp.Name)
		return nil
	case "export":
		if len(args) < 1 {
			return fmt.Errorf("usage: skybot employee export <employee-id>")
		}
		bundle, outPath, err := eng.ExportEmployeeBundle(args[0])
		if err != nil {
			return err
		}
		fmt.Printf("Exported %s (%d skills) -> %s\n", bundle.Schema, len(bundle.Employee.Skills), outPath)
		return nil
	default:
		return fmt.Errorf("unknown employee subcommand %q", sub)
	}
}

func runIM(ctx context.Context, eng *supervisor.Engine, args []string) error {
	sub := "list"
	if len(args) > 0 {
		sub = args[0]
		args = args[1:]
	}
	switch sub {
	case "list":
		for _, a := range eng.State().IMAdapters {
			fmt.Printf("%-10s %-14s enabled=%v webhook=%s\n", a.ID, a.Name, a.Enabled, a.WebhookHint)
		}
		return nil
	case "simulate":
		if len(args) < 2 {
			return fmt.Errorf("usage: skybot im simulate <feishu|dingtalk|wecom|slack> <message>")
		}
		t, msg, err := eng.SimulateIMInbound(ctx, args[0], "CLI 模拟用户", strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		fmt.Printf("IM [%s] -> Task %s [%s] (%s)\n", msg.Channel, t.ID, t.Status, t.EmployeeName)
		return nil
	default:
		return fmt.Errorf("unknown im subcommand %q", sub)
	}
}

func runModel(eng *supervisor.Engine, args []string) error {
	sub := "list"
	if len(args) > 0 {
		sub = args[0]
	}
	if sub == "list" {
		for _, m := range eng.State().Models {
			fmt.Printf("%-16s default=%v provider=%s model=%s\n", m.ID, m.IsDefault, m.Provider, m.ModelID)
		}
		return nil
	}
	return fmt.Errorf("unknown model subcommand %q", sub)
}

func printUsage() {
	fmt.Println(`SkyBot — Open-Source Local AI Supervisor & Multi-IM Workspace (Apache-2.0)

Usage:
  skybot tui                               Launch interactive terminal UI (default)
  skybot run "<goal>"                      Dispatch a one-shot task via SkyBot
  skybot employee [list|create|export]     Manage digital employees & portable bundles
  skybot im [list|simulate]                Inspect or simulate Feishu/DingTalk/WeCom/Slack
  skybot model list                        List configured model profiles
  skybot coordinator-mcp                   Run stdio MCP bridge for external Agent CLI coordinators
  skybot version                           Show version and SKYBOT_HOME`)
}
