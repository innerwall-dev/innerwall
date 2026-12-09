package gateway_test

import (
	"context"
	"testing"
	"time"

	nolateralv1 "github.com/nolateral/nolateral/internal/gen/nolateral/v1"
	"github.com/nolateral/nolateral/internal/registry"
	"github.com/nolateral/nolateral/internal/storetest"
)

// TestKillSwitchIsReportedOnTheSyncPath walks issue #64 over a real
// stream: an enforced workload synced on its version reports its owned
// table present; after the kill switch its next heartbeat says absent and
// the record says so, with the instant, while the sync state still names
// the acknowledged version; a heartbeat whose read failed changes nothing;
// and the applied acknowledgement of a resent snapshot, which reinstalls
// the table, records it present again.
func TestKillSwitchIsReportedOnTheSyncPath(t *testing.T) {
	st := storetest.Open(t)
	h := newHarness(t, st)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	token, _, err := h.service.MintToken(ctx, "t", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	a := enrollAgent(t, h, token, "h-1", "10.0.0.10/24")
	a.connect(nil)
	a.expectHelloAck()
	v := a.expectSnapshot().GetVersion()
	a.applied()
	heartbeat := func(state nolateralv1.OwnedTableState) {
		a.send(&nolateralv1.SyncRequest{Msg: &nolateralv1.SyncRequest_Heartbeat{Heartbeat: &nolateralv1.Heartbeat{UptimeSeconds: 30, OwnedTable: state}}})
	}
	heartbeat(nolateralv1.OwnedTableState_OWNED_TABLE_STATE_PRESENT)
	waitFor(t, st, a.id, "present", func(w *registry.Workload) bool {
		return w.SyncState == nolateralv1.SyncState_SYNC_STATE_SYNCED && w.OwnedTable == nolateralv1.OwnedTableState_OWNED_TABLE_STATE_PRESENT
	})

	heartbeat(nolateralv1.OwnedTableState_OWNED_TABLE_STATE_ABSENT)
	w := waitFor(t, st, a.id, "absent", func(w *registry.Workload) bool {
		return w.OwnedTable == nolateralv1.OwnedTableState_OWNED_TABLE_STATE_ABSENT
	})
	if w.OwnedTableAbsentSince == nil || w.SyncState != nolateralv1.SyncState_SYNC_STATE_SYNCED || w.EffectiveRevision != v {
		t.Fatalf("after the kill switch: since %v, %v v%d", w.OwnedTableAbsentSince, w.SyncState, w.EffectiveRevision)
	}
	since := *w.OwnedTableAbsentSince

	heartbeat(nolateralv1.OwnedTableState_OWNED_TABLE_STATE_UNSPECIFIED)
	a.send(&nolateralv1.SyncRequest{Msg: &nolateralv1.SyncRequest_Heartbeat{Heartbeat: &nolateralv1.Heartbeat{UptimeSeconds: 60, DroppedFlowRecords: 1, OwnedTable: nolateralv1.OwnedTableState_OWNED_TABLE_STATE_ABSENT}}})
	w = waitFor(t, st, a.id, "still absent", func(w *registry.Workload) bool { return w.DroppedFlowRecords == 1 })
	if w.OwnedTable != nolateralv1.OwnedTableState_OWNED_TABLE_STATE_ABSENT || w.OwnedTableAbsentSince == nil || !w.OwnedTableAbsentSince.Equal(since) {
		t.Fatalf("a later heartbeat moved the removal: %v since %v, want since %v", w.OwnedTable, w.OwnedTableAbsentSince, since)
	}

	// The operator resends a snapshot; the agent applies it, which
	// reinstalls the table.
	a.disconnect()
	a.connect(nil)
	a.expectHelloAck()
	a.expectSnapshot()
	a.applied()
	w = waitFor(t, st, a.id, "present after the resent snapshot", func(w *registry.Workload) bool {
		return w.OwnedTable == nolateralv1.OwnedTableState_OWNED_TABLE_STATE_PRESENT
	})
	if w.OwnedTableAbsentSince != nil {
		t.Fatalf("absent instant after reinstall = %v", w.OwnedTableAbsentSince)
	}
}
