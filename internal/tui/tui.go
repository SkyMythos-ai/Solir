package tui

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/SkyMythos-ai/skybot/internal/domain"
	"github.com/SkyMythos-ai/skybot/internal/supervisor"
)

const (
	cReset = "\033[0m"
	cBold  = "\033[1m"
	cDim   = "\033[2m"
	cBlue  = "\033[38;5;69m"
	cGreen = "\033[38;5;42m"
	cAmber = "\033[38;5;214m"
	cRed   = "\033[38;5;203m"
	cCyan  = "\033[38;5;81m"
)

func writef(out io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(out, format, args...)
}

func writeln(out io.Writer, args ...any) {
	_, _ = fmt.Fprintln(out, args...)
}

// Run launches the interactive ANSI terminal UI loop.
func Run(ctx context.Context, eng *supervisor.Engine, in io.Reader, out io.Writer, webAddr string) error {
	printBanner(out, eng.State(), webAddr)
	scanner := bufio.NewScanner(in)
	for {
		writef(out, "\n%sSkyBot>%s ", cBold+cBlue, cReset)
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if line == "/quit" || line == "/exit" || line == "quit" || line == "exit" {
			writeln(out, "Bye — 本地数字员工与沉淀技能已自动保存在 ~/.skybot")
			return nil
		}
		if err := handleLine(ctx, eng, out, line, webAddr); err != nil {
			writef(out, "%s错误：%v%s\n", cRed, err, cReset)
		}
	}
	return scanner.Err()
}

func handleLine(ctx context.Context, eng *supervisor.Engine, out io.Writer, line, webAddr string) error {
	if !strings.HasPrefix(line, "/") {
		task, err := eng.DispatchTask(ctx, supervisor.DispatchInput{Goal: line, Source: "tui"})
		if err != nil {
			return err
		}
		printTaskDetail(out, task)
		return nil
	}
	fields := strings.Fields(line)
	cmd := strings.ToLower(fields[0])
	args := fields[1:]
	if handled, err := handleReadCommand(eng, out, cmd, webAddr); handled {
		return err
	}
	return handleActionCommand(ctx, eng, out, cmd, args)
}

func handleReadCommand(eng *supervisor.Engine, out io.Writer, cmd, webAddr string) (bool, error) {
	switch cmd {
	case "/help":
		printHelp(out, webAddr)
	case "/employees", "/emp":
		printEmployees(out, eng.State())
	case "/tasks":
		printTasks(out, eng.State())
	case "/im":
		printIMAdapters(out, eng.State())
	case "/models":
		printModels(out, eng.State())
	case "/web":
		writef(out, "独立浏览器 Web 端已精简；请启动原生客户端 %sSolir.app%s（或 %ssolird --socket%s）\n", cCyan, cReset, cCyan, cReset)
	default:
		return false, nil
	}
	return true, nil
}

func handleActionCommand(ctx context.Context, eng *supervisor.Engine, out io.Writer, cmd string, args []string) error {
	switch cmd {
	case "/new":
		return cmdNewEmployee(eng, out, args)
	case "/approve":
		return cmdApproveTask(eng, out, args)
	case "/reject":
		return cmdRejectTask(eng, out, args)
	case "/confirm-skill", "/skill":
		return cmdConfirmSkill(eng, out, args)
	case "/im-sim":
		return cmdSimIM(ctx, eng, out, args)
	case "/use-model":
		return cmdUseModel(eng, out, args)
	case "/export":
		return cmdExportEmployee(eng, out, args)
	default:
		return fmt.Errorf("未知命令 %s，输入 /help 查看所有指令", cmd)
	}
}

func printEmployees(out io.Writer, snap domain.State) {
	writef(out, "\n%s数字员工队伍（共 %d 位）%s\n", cBold, len(snap.Employees), cReset)
	for _, emp := range snap.Employees {
		writef(out, "  • %s%s%s (%s) — %s | 已完成 %d | 技能 %d 项\n",
			cCyan, emp.ID, cReset, emp.Name, emp.Role, emp.CompletedCount, len(emp.Skills))
	}
}

func printTasks(out io.Writer, snap domain.State) {
	if len(snap.Tasks) == 0 {
		writeln(out, "暂无任务。直接输入自然语言即可向 SkyBot 派活！")
		return
	}
	writef(out, "\n%s最近任务（共 %d 项）%s\n", cBold, len(snap.Tasks), cReset)
	limit := min(len(snap.Tasks), 8)
	for _, t := range snap.Tasks[:limit] {
		writef(out, "  • %s [%s] %s -> %s (%s)\n", t.ID, colorStatus(t.Status), t.Title, t.EmployeeName, t.Source)
	}
}

func printIMAdapters(out io.Writer, snap domain.State) {
	writef(out, "\n%s企业 IM 适配器%s\n", cBold, cReset)
	for _, a := range snap.IMAdapters {
		state := cGreen + "已启用" + cReset
		if !a.Enabled {
			state = cDim + "已停用" + cReset
		}
		writef(out, "  • %-10s %-14s [%s] 回调: %s\n", a.ID, a.Name, state, a.WebhookHint)
	}
}

func printModels(out io.Writer, snap domain.State) {
	writef(out, "\n%s已配置模型与运行时%s\n", cBold, cReset)
	for _, m := range snap.Models {
		def := ""
		if m.IsDefault {
			def = cGreen + " [默认]" + cReset
		}
		writef(out, "  • %-16s %-32s (%s)%s\n", m.ID, m.Name, m.ModelID, def)
	}
}

func cmdNewEmployee(eng *supervisor.Engine, out io.Writer, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("用法: /new <名称> <职责描述>")
	}
	emp, err := eng.CreateEmployee(args[0], strings.Join(args[1:], " "), "用户自定义本地数字员工", args[1:])
	if err != nil {
		return err
	}
	writef(out, "%s已创建数字员工：%s (%s)%s\n", cGreen, emp.Name, emp.ID, cReset)
	return nil
}

func cmdApproveTask(eng *supervisor.Engine, out io.Writer, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法: /approve <task-id>")
	}
	t, err := eng.ApproveTask(args[0], "TUI 用户")
	if err != nil {
		return err
	}
	printTaskDetail(out, t)
	return nil
}

func cmdRejectTask(eng *supervisor.Engine, out io.Writer, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法: /reject <task-id> [原因]")
	}
	reason := ""
	if len(args) > 1 {
		reason = strings.Join(args[1:], " ")
	}
	t, err := eng.RejectTask(args[0], "TUI 用户", reason)
	if err != nil {
		return err
	}
	printTaskDetail(out, t)
	return nil
}

func cmdConfirmSkill(eng *supervisor.Engine, out io.Writer, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法: /confirm-skill <task-id>")
	}
	sk, err := eng.ConfirmSkill(args[0])
	if err != nil {
		return err
	}
	writef(out, "%s已确认沉淀永久技能：%s（%s）%s\n", cGreen, sk.Name, sk.ID, cReset)
	return nil
}

func cmdSimIM(ctx context.Context, eng *supervisor.Engine, out io.Writer, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("用法: /im-sim <feishu|dingtalk|wecom|slack> <群消息内容>")
	}
	t, msg, err := eng.SimulateIMInbound(ctx, args[0], "群成员", strings.Join(args[1:], " "))
	if err != nil {
		return err
	}
	writef(out, "%s已模拟接收 [%s] 群消息（来自 %s）：%s%s\n", cCyan, msg.Channel, msg.Sender, msg.Text, cReset)
	printTaskDetail(out, t)
	return nil
}

func cmdUseModel(eng *supervisor.Engine, out io.Writer, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法: /use-model <model-id>")
	}
	if err := eng.SetDefaultModel(args[0]); err != nil {
		return err
	}
	writef(out, "%s默认模型已切换为：%s%s\n", cGreen, args[0], cReset)
	return nil
}

func cmdExportEmployee(eng *supervisor.Engine, out io.Writer, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("用法: /export <employee-id>")
	}
	bundle, outPath, err := eng.ExportEmployeeBundle(args[0])
	if err != nil {
		return err
	}
	writef(out, "%s已导出便携资产包 (%s)：%s（含 %d 项已确认技能）%s\n",
		cGreen, bundle.Schema, outPath, len(bundle.Employee.Skills), cReset)
	return nil
}

func printBanner(out io.Writer, snap domain.State, webAddr string) {
	defModel := "local-demo"
	for _, m := range snap.Models {
		if m.IsDefault {
			defModel = m.Name
			break
		}
	}
	writef(out, "%s╔══════════════════════════════════════════════════════════════════════╗%s\n", cBlue, cReset)
	writef(out, "%s║  SkyBot OSS · 本地数字员工主管 + 多企业 IM 协同工作台 (Apache-2.0)   ║%s\n", cBlue, cReset)
	writef(out, "%s╚══════════════════════════════════════════════════════════════════════╝%s\n", cBlue, cReset)
	writef(out, "%s数字员工:%s %d 位  |  %sIM 适配器:%s %d 个  |  %s默认模型:%s %s\n",
		cDim, cReset, len(snap.Employees),
		cDim, cReset, len(snap.IMAdapters),
		cDim, cReset, defModel)
	writef(out, "%s提示:%s 直接输入任务目标即可由 SkyBot 分派执行；输入 %s/help%s 查看指令（图形界面请使用原生 %sSolir.app%s）\n",
		cDim, cReset, cCyan, cReset, cCyan, cReset)
}

func printHelp(out io.Writer, _ string) {
	writef(out, `
可用指令：
  <直接输入任意目标>              由 SkyBot 智能分派给最合适的数字员工执行
  /employees                      查看数字员工团队与已沉淀技能数
  /new <名称> <职责>              新建一位本地数字员工
  /tasks                          查看最近任务与审批状态
  /approve <task-id>              批准处于等待确认状态的高风险任务
  /reject <task-id> [原因]        暂缓并驳回高风险任务
  /confirm-skill <task-id>        将已完成任务的经验沉淀为员工永久技能
  /im                             查看飞书/钉钉/企微/Slack 适配器状态
  /im-sim <channel> <消息>        模拟在企业 IM 群 @SkyBot 派发任务
  /models                         查看已配置的模型与运行时
  /use-model <model-id>           切换默认模型
  /export <employee-id>           导出 skybot.bundle/v1 便携资产包
  /quit                           退出 SkyBot TUI
`)
}

func printTaskDetail(out io.Writer, t domain.Task) {
	writef(out, "\n%s任务 %s%s · %s | 负责员工：%s%s%s\n",
		cBold, t.ID, cReset, colorStatus(t.Status), cCyan, t.EmployeeName, cReset)
	for _, l := range t.Logs {
		writef(out, "  %s\n", l)
	}
	if t.Status == domain.TaskWaitingApproval && t.Approval != nil {
		writef(out, "%s[等待人工拍板]%s 动作：%s（影响：%s）\n",
			cAmber, cReset, t.Approval.Action, t.Approval.ImpactScope)
		writef(out, "  输入 %s/approve %s%s 批准续跑，或 %s/reject %s%s 暂缓。\n",
			cCyan, t.ID, cReset, cCyan, t.ID, cReset)
		return
	}
	if t.Status == domain.TaskCompleted {
		writef(out, "%s交付摘要：%s%s\n", cGreen, t.ResultSummary, cReset)
		if t.SkillCandidate != nil && !t.SkillCandidate.Confirmed {
			writef(out, "%s[可沉淀技能]%s %s — 输入 %s/confirm-skill %s%s 永久保存到该员工\n",
				cAmber, cReset, t.SkillCandidate.Name, cCyan, t.ID, cReset)
		}
	}
}

func colorStatus(s domain.TaskStatus) string {
	switch s {
	case domain.TaskCompleted:
		return cGreen + "已完成" + cReset
	case domain.TaskWaitingApproval:
		return cAmber + "待审批" + cReset
	case domain.TaskRejected:
		return cRed + "已暂缓" + cReset
	default:
		return cBlue + string(s) + cReset
	}
}
