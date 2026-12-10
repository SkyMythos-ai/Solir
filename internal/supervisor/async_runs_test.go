package supervisor

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/SkyMythos-ai/skybot/internal/bus"
	"github.com/SkyMythos-ai/skybot/internal/sessionlog"
)

func TestAsyncRunGenuinelySuspendsAndResumesOnApproval(t *testing.T) {
	home := t.TempDir()
	eb := bus.NewEventBus(64)
	evCh, unsub := eb.Subscribe()
	defer unsub()

	sess, err := sessionlog.Open(home)
	if err != nil {
		t.Fatalf("sessionlog.Open: %v", err)
	}
	coord := NewRunCoordinator(eb, sess)

	resumed := false
	run, err := coord.StartRun(context.Background(), StartRunRequest{
		SessionID:    "sess-async-1",
		Goal:         "deploy release to production",
		CLI:          "claude",
		ForceApprove: true,
		ResumeFn: func(_ context.Context, r AsyncRun) (string, error) {
			resumed = true
			return "deployed-by-" + r.Decision.Actor, nil
		},
	})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	// Wait deterministically on EventBus for approval.requested (zero time.Sleep).
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer waitCancel()
	for {
		select {
		case ev := <-evCh:
			if ev.RunID == run.ID && ev.Type == "approval.requested" {
				goto approvalReady
			}
		case <-waitCtx.Done():
			t.Fatal("timed out waiting for approval.requested event")
		}
	}

approvalReady:
	cur, _ := coord.GetRun(run.ID)
	if cur.State != RunWaitingApproval {
		t.Fatalf("expected RunWaitingApproval, got %s", cur.State)
	}
	if resumed {
		t.Fatal("continuation must NOT execute before approval")
	}

	if _, err := coord.ResolveApproval(run.ID, true, "FaceID-Owner", "LGTM"); err != nil {
		t.Fatalf("ResolveApproval: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	done, err := coord.WaitRun(ctx, run.ID)
	if err != nil {
		t.Fatalf("WaitRun: %v", err)
	}
	if done.State != RunCompleted || !resumed || done.Output != "deployed-by-FaceID-Owner" {
		t.Fatalf("expected resumed completion, got state=%s resumed=%v output=%q", done.State, resumed, done.Output)
	}

	// Verify causal events were persisted to zero-SQLite sessionlog
	replayed, err := sess.Replay("sess-async-1", 0)
	if err != nil || len(replayed) < 4 {
		t.Fatalf("expected >=4 persisted run events, got err=%v len=%d", err, len(replayed))
	}
}

func TestAsyncRunApprovalLifecycleSynctest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		coord := NewRunCoordinator(bus.NewEventBus(16), nil)
		run, err := coord.StartRun(context.Background(), StartRunRequest{
			SessionID:    "sess-synctest",
			Goal:         "deploy cluster update",
			ForceApprove: true,
			ResumeFn: func(_ context.Context, r AsyncRun) (string, error) {
				return "ok:" + r.Decision.Actor, nil
			},
		})
		if err != nil {
			t.Fatalf("StartRun: %v", err)
		}
		synctest.Wait()

		cur, ok := coord.GetRun(run.ID)
		if !ok || cur.State != RunWaitingApproval {
			t.Fatalf("expected RunWaitingApproval after bubble quiescence, got ok=%v state=%s", ok, cur.State)
		}
		if _, err := coord.ResolveApproval(run.ID, true, "TouchID", "approved"); err != nil {
			t.Fatalf("ResolveApproval: %v", err)
		}
		done, err := coord.WaitRun(context.Background(), run.ID)
		if err != nil || done.State != RunCompleted || done.Output != "ok:TouchID" {
			t.Fatalf("unexpected final run: done=%+v err=%v", done, err)
		}
	})
}

func TestAsyncRunCancelsWithoutExecutingOnRejection(t *testing.T) {
	coord := NewRunCoordinator(bus.NewEventBus(16), nil)
	executed := false
	run, err := coord.StartRun(context.Background(), StartRunRequest{
		SessionID:    "sess-reject",
		Goal:         "delete database table",
		ForceApprove: true,
		ResumeFn: func(_ context.Context, _ AsyncRun) (string, error) {
			executed = true
			return "should-not-run", nil
		},
	})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if _, err := coord.ResolveApproval(run.ID, false, "Security Lead", "too risky"); err != nil {
		t.Fatalf("ResolveApproval reject: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	done, err := coord.WaitRun(ctx, run.ID)
	if err != nil {
		t.Fatalf("WaitRun: %v", err)
	}
	if done.State != RunCancelled || executed {
		t.Fatalf("expected RunCancelled and executed=false, got state=%s executed=%v", done.State, executed)
	}
}
