package sessionlog

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestBboltDerivedIndexSnapshotAndZstdColdArchive(t *testing.T) {
	home := t.TempDir()
	st, err := Open(home)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	_, _, err = st.Append(AppendInput{
		SessionID: "sess-quantum",
		Title:     "PQC Hybrid Handshake Review",
		CLI:       "claude",
		Type:      "chat.prompt",
		Payload:   map[string]string{"text": "verify ml-kem-1024"},
	})
	if err != nil {
		t.Fatalf("Append 1: %v", err)
	}

	// 1. Snapshot checkpoint + tail delta fast hydration
	snap, err := st.WriteSnapshot("sess-quantum", json.RawMessage(`{"summary":"checkpoint-at-1"}`))
	if err != nil {
		t.Fatalf("WriteSnapshot: %v", err)
	}
	if snap.LastSeq != 1 {
		t.Fatalf("expected snapshot seq=1, got %d", snap.LastSeq)
	}
	_, _, err = st.Append(AppendInput{
		SessionID: "sess-quantum",
		Type:      "chat.reply",
		Payload:   map[string]string{"text": "tail-delta-after-checkpoint"},
	})
	if err != nil {
		t.Fatalf("Append 2: %v", err)
	}

	loadedSnap, delta, err := st.LoadFast("sess-quantum")
	if err != nil || loadedSnap == nil || len(delta) != 1 || delta[0].Seq != 2 {
		t.Fatalf("LoadFast mismatch: err=%v snap=%+v delta=%+v", err, loadedSnap, delta)
	}

	// 2. Search via pure-Go bbolt derived index & rebuild after deleting sessions.bbolt
	hits, err := st.SearchSessions("quantum handshake")
	if err != nil || len(hits) != 1 || hits[0].ID != "sess-quantum" {
		t.Fatalf("SearchSessions failed: err=%v hits=%+v", err, hits)
	}
	if err := os.Remove(st.DerivedIndexPath()); err != nil {
		t.Fatalf("delete derived bbolt index: %v", err)
	}
	reopened, err := Open(home)
	if err != nil {
		t.Fatalf("reopen after index deletion: %v", err)
	}
	hits2, err := reopened.SearchSessions("quantum")
	if err != nil || len(hits2) != 1 {
		t.Fatalf("rebuilt index search failed: err=%v hits=%+v", err, hits2)
	}

	// 3. Cold session Zstd archival & transparent replay from .jsonl.zst
	reopened.mu.Lock()
	reopened.summaries["sess-quantum"].UpdatedAt = time.Now().UTC().Add(-10 * 24 * time.Hour)
	reopened.mu.Unlock()

	archived, err := reopened.ArchiveColdSessions(7 * 24 * time.Hour)
	if err != nil || len(archived) != 1 || archived[0] != "sess-quantum" {
		t.Fatalf("ArchiveColdSessions failed: err=%v archived=%+v", err, archived)
	}
	replayed, err := reopened.Replay("sess-quantum", 0)
	if err != nil || len(replayed) != 2 {
		t.Fatalf("transparent Zstd replay failed: err=%v len=%d", err, len(replayed))
	}
}
