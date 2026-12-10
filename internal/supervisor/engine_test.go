package supervisor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/SkyMythos-ai/skybot/internal/domain"
	"github.com/SkyMythos-ai/skybot/internal/store"
)

func TestDispatchApproveSkillAndExportLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "skybot-home"))
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	eng := NewEngine(st, nil, nil)
	ctx := context.Background()

	// 1. Simulate inbound IM message with high-risk keyword.
	task, msg, err := eng.SimulateIMInbound(ctx, "dingtalk", "TechLead", "@SkyBot 修复结算接口并准备提交变更")
	if err != nil {
		t.Fatalf("SimulateIMInbound: %v", err)
	}
	if msg.Channel != "dingtalk" || task.Status != domain.TaskWaitingApproval {
		t.Fatalf("expected waiting_approval from dingtalk, got status=%s", task.Status)
	}
	if task.EmployeeID != "backend-engineer" {
		t.Fatalf("expected routed to backend-engineer, got %s", task.EmployeeID)
	}

	// 2. Build platform-specific approval card.
	card, err := eng.BuildApprovalCard(task.ID, "")
	if err != nil || card.Channel != "dingtalk" {
		t.Fatalf("BuildApprovalCard failed: %v, %+v", err, card)
	}

	// 3. Approve task -> completed.
	doneTask, err := eng.ApproveTask(task.ID, "Alice")
	if err != nil {
		t.Fatalf("ApproveTask: %v", err)
	}
	if doneTask.Status != domain.TaskCompleted {
		t.Fatalf("expected completed, got %s", doneTask.Status)
	}

	// 4. Confirm distilled skill -> persisted into Employee.Skills.
	promoted, err := eng.ConfirmSkill(task.ID)
	if err != nil {
		t.Fatalf("ConfirmSkill: %v", err)
	}
	if promoted.Name == "" {
		t.Fatalf("expected non-empty promoted skill")
	}

	// 5. Export portable bundle.
	bundle, bundlePath, err := eng.ExportEmployeeBundle("backend-engineer")
	if err != nil {
		t.Fatalf("ExportEmployeeBundle: %v", err)
	}
	if bundle.Schema != "skybot.bundle/v1" {
		t.Fatalf("unexpected bundle schema: %s", bundle.Schema)
	}
	if _, statErr := os.Stat(bundlePath); statErr != nil {
		t.Fatalf("exported bundle file missing: %v", statErr)
	}
}

func TestSupervisorL0BoundaryParsing(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "skybot-home"))
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	eng := NewEngine(st, nil, nil)
	ctx := context.Background()

	if _, err := eng.DispatchTask(ctx, DispatchInput{Goal: "   \t\n  "}); err == nil {
		t.Fatalf("expected blank Goal to fail at L0")
	}
	if _, err := eng.AddModel(domain.ModelProfile{Name: " ", BaseURL: "https://example.com", ModelID: "m"}); err == nil {
		t.Fatalf("expected blank model Name to fail at L0")
	}
	added, err := eng.AddModel(domain.ModelProfile{
		Name:    "  Custom  ",
		BaseURL: "  https://api.example.com/v1  ",
		ModelID: "  custom-v1  ",
	})
	if err != nil {
		t.Fatalf("AddModel failed: %v", err)
	}
	if added.Name != "Custom" || added.BaseURL != "https://api.example.com/v1" || added.ModelID != "custom-v1" {
		t.Fatalf("expected L0 trimmed model profile, got %+v", added)
	}

	task, err := eng.DispatchTask(ctx, DispatchInput{
		Goal:      "  部署前检查并准备发布  ",
		Source:    "  ",
		IMChannel: "  feishu  ",
		Sender:    "  Alice  ",
	})
	if err != nil {
		t.Fatalf("DispatchTask failed: %v", err)
	}
	if task.Goal != "部署前检查并准备发布" || task.Source != "cli" {
		t.Fatalf("unexpected normalized task: %+v", task)
	}
	approved, err := eng.ApproveTask(" "+task.ID+" ", "  Bob  ")
	if err != nil {
		t.Fatalf("ApproveTask failed: %v", err)
	}
	if approved.Approval == nil || approved.Approval.DecidedBy != "Bob" {
		t.Fatalf("expected trimmed actor 'Bob', got %+v", approved.Approval)
	}
}
