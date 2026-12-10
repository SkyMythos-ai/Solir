package clef

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	clefpb "github.com/SkyMythos-ai/skybot/internal/clef/pb"
	"github.com/SkyMythos-ai/skybot/internal/sandbox"
	"github.com/SkyMythos-ai/skybot/internal/sessionlog"
)

func TestClefSessionAndProjectArchiveHandlers(t *testing.T) {
	solirHome := t.TempDir()
	userHome := t.TempDir()
	sessStore, err := sessionlog.Open(solirHome)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := sandbox.OpenPolicyStore(solirHome, userHome)
	if err != nil {
		t.Fatal(err)
	}
	gw, err := NewGateway(GatewayConfig{
		SolirHome: solirHome,
		UserHome:  userHome,
		Sessions:  sessStore,
		Policy:    policy,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gw.Close() }()

	ctx := context.Background()
	peer := &peerConn{}

	createSessRaw, _ := proto.Marshal(&clefpb.CreateSessionRequest{Title: "Archive Chat"})
	sessMsg, err := gw.opSessionCreate(ctx, peer, &clefpb.RpcRequest{ReqId: "1", Payload: createSessRaw})
	if err != nil {
		t.Fatal(err)
	}
	sess := sessMsg.(*clefpb.Session)

	archSessRaw, _ := proto.Marshal(&clefpb.SetSessionArchivedRequest{SessionId: sess.GetId(), Archived: true})
	archSessMsg, err := gw.opSessionSetArchived(ctx, peer, &clefpb.RpcRequest{ReqId: "2", Payload: archSessRaw})
	if err != nil || !archSessMsg.(*clefpb.Session).GetArchived() {
		t.Fatalf("opSessionSetArchived(true) failed: msg=%+v err=%v", archSessMsg, err)
	}

	gw.stateMu.Lock()
	gw.projectsMeta["proj-1"] = &clefpb.Project{Id: "proj-1", Name: "Demo", Dir: userHome, Branch: "main"}
	gw.stateMu.Unlock()

	archProjRaw, _ := proto.Marshal(&clefpb.SetProjectArchivedRequest{ProjectId: "proj-1", Archived: true})
	archProjMsg, err := gw.opProjectSetArchived(ctx, peer, &clefpb.RpcRequest{ReqId: "3", Payload: archProjRaw})
	if err != nil || !archProjMsg.(*clefpb.Project).GetArchived() {
		t.Fatalf("opProjectSetArchived(true) failed: msg=%+v err=%v", archProjMsg, err)
	}
}
