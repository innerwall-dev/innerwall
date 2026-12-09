package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/nolateral/nolateral/internal/agent/collect"
	"github.com/nolateral/nolateral/internal/agent/enforce/nft"
	"github.com/nolateral/nolateral/internal/agent/enforce/nft/nfttest"
	"github.com/nolateral/nolateral/internal/agent/reconcile"
	nolateralv1 "github.com/nolateral/nolateral/internal/gen/nolateral/v1"
)

const restoreSetID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// persistDesired writes revision 4 of the host target's desired state to
// stateDir the way the agent does, through a reconciler over a kernel
// the test then throws away.
func persistDesired(t *testing.T, stateDir string) {
	t.Helper()
	r := reconcile.New(reconcile.Config{
		Target: reconcile.HostTarget, Runner: &nfttest.Kernel{}, File: reconcile.File{Path: reconcile.FilePath(stateDir, reconcile.HostTarget)},
		MarksPath: nft.MarksPath(stateDir), Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	_, err := r.Accept(&nolateralv1.DesiredUpdate{Target: reconcile.HostTarget, Piece: &nolateralv1.DesiredUpdate_Snapshot{Snapshot: &nolateralv1.DesiredSnapshot{
		Desired: &nolateralv1.TargetDesiredState{Target: reconcile.HostTarget, Inbound: &nolateralv1.DirectionDesired{
			Direction: nolateralv1.Direction_DIRECTION_INBOUND, Revision: 4, SegmentIds: []string{"seg"}, Mode: nolateralv1.EnforcementMode_ENFORCEMENT_MODE_ENFORCED,
		}},
		Segments: []*nolateralv1.Segment{{Id: "seg", Rules: []*nolateralv1.SegmentRule{{RuleId: "a/tcp", Protocol: nolateralv1.Protocol_PROTOCOL_TCP, SetIds: []string{restoreSetID}}}}},
		Sets:     []*nolateralv1.PeerSet{{SetId: restoreSetID, ElementType: nolateralv1.SetElementType_SET_ELEMENT_TYPE_ADDRESS, Reach: nolateralv1.Reach_REACH_EXACT, Generation: 2, Members: []string{"10.0.0.1"}}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
}

func restoreOptions(stateDir string, k nft.Runner) daemonOptions {
	return daemonOptions{stateDir: stateDir, table: nft.DefaultTable, nflogGroup: nft.DefaultNflogGroup, log: slog.New(slog.NewTextHandler(io.Discard, nil)), runner: k}
}

// TestStartRestoresPersistedDesiredState is a start after a reboot with
// persisted desired state: before anything is dialed the owned table is
// rebuilt from it, and effective state and presence read it back.
func TestStartRestoresPersistedDesiredState(t *testing.T) {
	dir := t.TempDir()
	persistDesired(t, dir)
	k := &nfttest.Kernel{}
	e := restoreEnforcement(context.Background(), restoreOptions(dir, k), &collect.Gaps{})
	tb := k.Snapshot()
	if tb == nil || tb.Dirs[uint32(nolateralv1.Direction_DIRECTION_INBOUND)].Revision != 4 || tb.Gens[restoreSetID[:32]] != 2 {
		t.Fatalf("restored kernel = %+v", tb)
	}
	if eff := e.rec.Effective(context.Background()); eff.GetInbound().GetActivation() != nolateralv1.ActivationState_ACTIVATION_STATE_COMMITTED {
		t.Fatalf("effective state = %v", eff)
	}
	if st := e.presence.Check(context.Background()); st != nolateralv1.OwnedTableState_OWNED_TABLE_STATE_PRESENT {
		t.Fatalf("presence = %v", st)
	}
}

// TestStartWithUnreadableDesiredStateInstallsNothing is a start onto
// persisted desired state of a newer format with no table in the kernel:
// nothing is installed in its place, effective state is UNKNOWN with the
// reason, and the heartbeat reports the owned table absent (ADR-0024
// decision 8).
func TestStartWithUnreadableDesiredStateInstallsNothing(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(reconcile.FilePath(dir, reconcile.HostTarget), []byte("nolateral-desired-v99\n{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	k := &nfttest.Kernel{}
	e := restoreEnforcement(context.Background(), restoreOptions(dir, k), &collect.Gaps{})
	if len(k.Applied()) != 0 || k.Snapshot() != nil {
		t.Fatal("something was installed in place of the unreadable desired state")
	}
	if eff := e.rec.Effective(context.Background()); eff.GetInbound().GetActivation() != nolateralv1.ActivationState_ACTIVATION_STATE_UNKNOWN || eff.GetInbound().GetReason() == "" {
		t.Fatalf("effective state = %v", eff)
	}
	if st := e.presence.Check(context.Background()); st != nolateralv1.OwnedTableState_OWNED_TABLE_STATE_ABSENT {
		t.Fatalf("presence = %v, want absent", st)
	}
}

// TestStartWithEarlierFormatDesiredStateInstallsNothing is a host
// rebooted onto persisted desired state of an earlier format, with no
// table in the kernel. Nothing is loaded from the file or installed in
// its place, effective state is UNKNOWN with a reason that names the
// format, as the start's log line does, the heartbeat reports
// enforcement absent, and the file stays where it is (ADR-0024 decision
// 8).
func TestStartWithEarlierFormatDesiredStateInstallsNothing(t *testing.T) {
	dir := t.TempDir()
	path := reconcile.FilePath(dir, reconcile.HostTarget)
	body := []byte("{}")
	sum := sha256.Sum256(body)
	data := append(append([]byte("nolateral-desired-v1\n"), body...), sum[:]...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	k := &nfttest.Kernel{}
	var logged bytes.Buffer
	o := restoreOptions(dir, k)
	o.log = slog.New(slog.NewTextHandler(&logged, nil))
	e := restoreEnforcement(context.Background(), o, &collect.Gaps{})
	if len(k.Applied()) != 0 || k.Snapshot() != nil {
		t.Fatal("something was installed from desired state of an earlier format")
	}
	const format = "of an earlier format"
	eff := e.rec.Effective(context.Background())
	if reason := eff.GetInbound().GetReason(); eff.GetInbound().GetActivation() != nolateralv1.ActivationState_ACTIVATION_STATE_UNKNOWN ||
		!strings.Contains(reason, format) {
		t.Fatalf("effective state = %v", eff)
	}
	if line := logged.String(); !strings.Contains(line, "PERSISTED DESIRED STATE NOT RESTORED") || !strings.Contains(line, format) {
		t.Fatalf("start log = %s", line)
	}
	if st := e.presence.Check(context.Background()); st != nolateralv1.OwnedTableState_OWNED_TABLE_STATE_ABSENT {
		t.Fatalf("presence = %v, want absent", st)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) { //nolint:gosec // the test's own temporary file
		t.Fatalf("the persisted file was changed before any desired state was installed: %v", err)
	}
}
