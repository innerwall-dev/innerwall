package sync_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nolateral/nolateral/internal/agent/enforce/nft"
	"github.com/nolateral/nolateral/internal/agent/enforce/nft/nfttest"
	"github.com/nolateral/nolateral/internal/agent/reconcile"
	agentsync "github.com/nolateral/nolateral/internal/agent/sync"
	nolateralv1 "github.com/nolateral/nolateral/internal/gen/nolateral/v1"
)

// The daemon's desired-state path, over the model of the owned table:
// every stream starts from a snapshot, every piece of desired state is
// answered with effective state read back from the kernel, and an agent
// started onto an earlier-format policy file and a table of another
// layout, staged under this release's names, keeps that table enforcing
// until its first snapshot rebuilds it.

var quietLog = slog.New(slog.NewTextHandler(io.Discard, nil))

// setA is the id of the one set these tests use, 64 hexadecimal
// characters as the control plane's ids are.
var setA = func() string {
	sum := sha256.Sum256([]byte("set A"))
	return hex.EncodeToString(sum[:])
}()

// desiredSnapshot is a snapshot of revision rev: rule a/tcp admits set A,
// at generation 3, to port 22.
func desiredSnapshot(rev uint64, features ...string) *nolateralv1.SyncResponse {
	const gen = 3
	return desiredMsg(&nolateralv1.DesiredUpdate{Target: reconcile.HostTarget, Piece: &nolateralv1.DesiredUpdate_Snapshot{Snapshot: &nolateralv1.DesiredSnapshot{
		Desired: &nolateralv1.TargetDesiredState{Target: reconcile.HostTarget, RequiredFeatures: features, Inbound: &nolateralv1.DirectionDesired{
			Direction: nolateralv1.Direction_DIRECTION_INBOUND, Revision: rev, SegmentIds: []string{"seg"},
			Mode: nolateralv1.EnforcementMode_ENFORCEMENT_MODE_ENFORCED, Barrier: map[string]uint64{setA: gen},
		}},
		Segments: []*nolateralv1.Segment{{Id: "seg", Rules: []*nolateralv1.SegmentRule{{
			RuleId: "a/tcp", Protocol: nolateralv1.Protocol_PROTOCOL_TCP, Ports: []*nolateralv1.PortRange{{Start: 22, End: 22}}, SetIds: []string{setA},
		}}}},
		Sets: []*nolateralv1.PeerSet{{SetId: setA, ElementType: nolateralv1.SetElementType_SET_ELEMENT_TYPE_ADDRESS, Reach: nolateralv1.Reach_REACH_EXACT, Generation: gen, Members: []string{"10.0.0.1"}}},
	}}})
}

func desiredChange(from, to uint64, added ...string) *nolateralv1.SyncResponse {
	return desiredMsg(&nolateralv1.DesiredUpdate{Target: reconcile.HostTarget, Piece: &nolateralv1.DesiredUpdate_SetChange{SetChange: &nolateralv1.PeerSetChange{
		SetId: setA, FromGeneration: from, ToGeneration: to, Added: added,
	}}})
}

func desiredMsg(u *nolateralv1.DesiredUpdate) *nolateralv1.SyncResponse {
	return &nolateralv1.SyncResponse{Msg: &nolateralv1.SyncResponse_DesiredUpdate{DesiredUpdate: u}}
}

// expectEffective returns the next effective state the agent sends,
// skipping heartbeats and inventory.
func (c *conn) expectEffective(t *testing.T) *nolateralv1.EffectiveState {
	t.Helper()
	for {
		if e := c.expect(t).GetEffectiveState(); e != nil {
			return e
		}
	}
}

// expectEnded waits for the daemon to end the stream, and fails if the
// agent says anything on it first other than heartbeats and inventory.
func (c *conn) expectEnded(t *testing.T) {
	t.Helper()
	for {
		select {
		case m := <-c.in:
			if m.GetEffectiveState() != nil {
				t.Fatalf("agent answered %v on a stream it should have ended", m)
			}
		case <-c.closed:
			return
		case <-time.After(10 * time.Second):
			t.Fatal("the daemon kept the stream open")
		}
	}
}

// agent is the agent's desired-state path over one modeled kernel, as the
// agent binary builds it.
type agent struct {
	dir  string
	k    *nfttest.Kernel
	rec  *reconcile.Reconciler
	host *reconcile.Host
}

func newAgent(t *testing.T, features ...string) *agent {
	t.Helper()
	a := &agent{dir: t.TempDir(), k: &nfttest.Kernel{}}
	a.rec = reconcile.New(reconcile.Config{
		Target: reconcile.HostTarget, Runner: a.k,
		File:    reconcile.File{Path: reconcile.FilePath(a.dir, reconcile.HostTarget)},
		Earlier: reconcile.EarlierPolicyPath(a.dir), MarksPath: nft.MarksPath(a.dir), Features: features,
		Sleep: func(context.Context, time.Duration) {}, Log: quietLog,
	})
	a.host = reconcile.NewHost(a.rec)
	return a
}

func (a *agent) config(dial agentsync.Dialer) agentsync.Config {
	return agentsync.Config{Dial: dial, Desired: a.host, Log: quietLog}
}

func connect(t *testing.T, srv *fakeServer) *conn {
	t.Helper()
	c := <-srv.conns
	if c.expect(t).GetHello() == nil {
		t.Fatal("expected Hello")
	}
	c.send(t, helloAck(0, 0))
	return c
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// TestDesiredStreamIsAnsweredWithEffectiveState: every piece is answered
// with effective state read back from the kernel, a set change included,
// and a set change whose base is not held is reported refused.
func TestDesiredStreamIsAnsweredWithEffectiveState(t *testing.T) {
	srv, dial := startServer(t)
	a := newAgent(t)
	runDaemon(t, a.config(dial))
	c := connect(t, srv)

	c.send(t, desiredSnapshot(1))
	e := c.expectEffective(t)
	if e.GetTarget() != reconcile.HostTarget || e.GetInbound().GetActivation() != nolateralv1.ActivationState_ACTIVATION_STATE_COMMITTED ||
		e.GetInbound().GetRevision() != 1 || len(e.GetInstalledSets()) != 1 || e.GetInstalledSets()[0].GetGeneration() != 3 {
		t.Fatalf("effective state = %v", e)
	}
	if tb := a.k.Snapshot(); tb.Dirs[uint32(nolateralv1.Direction_DIRECTION_INBOUND)].Revision != 1 {
		t.Fatalf("kernel direction map = %v", tb.Dirs)
	}

	c.send(t, desiredChange(3, 4, "10.0.0.2"))
	e = c.expectEffective(t)
	if e.GetInstalledSets()[0].GetGeneration() != 4 || len(e.GetRefusedSetChanges()) != 0 {
		t.Fatalf("after the change: %v", e)
	}
	c.send(t, desiredChange(9, 10, "10.0.0.3"))
	e = c.expectEffective(t)
	if rs := e.GetRefusedSetChanges(); len(rs) != 1 || rs[0].GetHeldGeneration() != 4 || e.GetInstalledSets()[0].GetGeneration() != 4 {
		t.Fatalf("refused change: %v", e)
	}
}

// TestPieceBeforeSnapshotEndsTheStream: an incremental piece of desired
// state before the stream's snapshot ends the stream with nothing
// applied, even one whose base an earlier stream sent; the next stream
// starts afresh from its snapshot (ADR-0024 decision 7).
func TestPieceBeforeSnapshotEndsTheStream(t *testing.T) {
	srv, dial := startServer(t)
	a := newAgent(t)
	runDaemon(t, a.config(dial))

	c := connect(t, srv)
	c.send(t, desiredSnapshot(1))
	c.expectEffective(t)
	c.close()
	applies := len(a.k.Applied())

	c = connect(t, srv)
	c.send(t, desiredChange(3, 4, "10.0.0.2"))
	c.expectEnded(t)
	if len(a.k.Applied()) != applies {
		t.Fatal("a piece before the stream's snapshot was applied")
	}

	c = connect(t, srv)
	c.send(t, desiredSnapshot(2))
	if e := c.expectEffective(t); e.GetInbound().GetRevision() != 2 {
		t.Fatalf("effective state = %v", e)
	}
}

// earlierLayout is a table in the earlier release's layout: no layout
// marker, no generation map, one set per rule named from the rule.
const earlierLayout = `table inet nolateral {
	set rule_a_tcp_v4 {
		type ipv4_addr
		elements = { 10.0.0.1 }
	}
	chain inbound {
		type filter hook input priority filter + 10; policy accept;
		ct state established,related accept
		ip saddr @rule_a_tcp_v4 tcp dport 22 meta mark set 0x00010000 accept
		drop
	}
}
`

// keepsEnforcing is what the reason says of a target whose only persisted
// state is the earlier release's policy file while the earlier table is
// in the kernel.
const keepsEnforcing = "the table it installed keeps enforcing until the first snapshot"

// TestEarlierPolicyFileThroughTheDaemon is an agent started onto an
// earlier release's policy file and a table of the earlier layout.
// Nothing is loaded from the file and the kernel is left as it is: the
// earlier table keeps enforcing, effective state on the stream is
// UNKNOWN with the reason until the first snapshot, and the heartbeat
// reports the table present. The first snapshot rebuilds the table in the
// current layout in one transaction, numbering the rule with the value the
// earlier allocation gave it, and only then is the earlier file removed
// (ADR-0024 decisions 8, 9). The state is staged under this release's
// table name and allocation format; since nothing of an earlier install
// is read (ADR-0025 decision 2), only the policy file can be met outside
// a test, by an agent pointed at an earlier state directory.
func TestEarlierPolicyFileThroughTheDaemon(t *testing.T) {
	srv, dial := startServer(t)
	a := newAgent(t)
	if err := a.k.Apply(context.Background(), earlierLayout); err != nil {
		t.Fatal(err)
	}
	// The earlier allocation gave a/tcp the value 5.
	alloc := nft.NewAllocator()
	if _, err := alloc.AllocateIDs([]string{"r1", "r2", "r3", "r4", "a/tcp"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := alloc.Save(nft.MarksPath(a.dir)); err != nil {
		t.Fatal(err)
	}
	body := []byte("\x08\x05\x10\x03")
	sum := sha256.Sum256(body)
	if err := os.WriteFile(reconcile.EarlierPolicyPath(a.dir), append(append([]byte("innerwall-policy-v1\n"), body...), sum[:]...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.host.Restore(context.Background()); err == nil || !strings.Contains(err.Error(), keepsEnforcing) || strings.Contains(err.Error(), "nothing is enforced") {
		t.Fatalf("restoring onto the earlier policy file with its table present = %v", err)
	}
	if n := len(a.k.Applied()); n != 1 {
		t.Fatalf("the restore wrote the kernel: %d transactions", n)
	}
	before := a.k.Snapshot()
	if before.Comment != "" || before.HasGens {
		t.Fatalf("the earlier table was changed: %+v", before)
	}

	cfg := a.config(dial)
	cfg.OwnedTable = func(ctx context.Context) nolateralv1.OwnedTableState {
		if ok, _ := nft.TablePresent(ctx, a.k, ""); ok {
			return nolateralv1.OwnedTableState_OWNED_TABLE_STATE_PRESENT
		}
		return nolateralv1.OwnedTableState_OWNED_TABLE_STATE_ABSENT
	}
	runDaemon(t, cfg)
	c := <-srv.conns
	if c.expect(t).GetHello() == nil {
		t.Fatal("expected Hello")
	}
	c.send(t, helloAck(1, 0))
	for {
		if hb := c.expect(t).GetHeartbeat(); hb != nil {
			if hb.GetOwnedTable() != nolateralv1.OwnedTableState_OWNED_TABLE_STATE_PRESENT {
				t.Fatalf("heartbeat before the first snapshot = %v", hb)
			}
			break
		}
	}
	if eff := a.rec.Effective(context.Background()); eff.GetInbound().GetActivation() != nolateralv1.ActivationState_ACTIVATION_STATE_UNKNOWN ||
		!strings.Contains(eff.GetInbound().GetReason(), "earlier release") || !strings.Contains(eff.GetInbound().GetReason(), keepsEnforcing) ||
		strings.Contains(eff.GetInbound().GetReason(), "nothing is enforced") {
		t.Fatalf("effective state before the first snapshot = %v", eff)
	}
	if len(a.k.Applied()) != 1 || !exists(reconcile.EarlierPolicyPath(a.dir)) {
		t.Fatal("something changed before the first snapshot")
	}

	c.send(t, desiredSnapshot(1))
	e := c.expectEffective(t)
	if e.GetInbound().GetActivation() != nolateralv1.ActivationState_ACTIVATION_STATE_COMMITTED || e.GetInbound().GetRevision() != 1 {
		t.Fatalf("effective state after the first snapshot = %v", e)
	}
	scripts := a.k.Applied()
	if len(scripts) != 2 || !strings.Contains(scripts[1], "delete table inet nolateral") || a.rec.LastApply() != nft.ApplyFull {
		t.Fatalf("the first snapshot was not one rebuild: %d transactions, kind %s", len(scripts), a.rec.LastApply())
	}
	if !strings.Contains(scripts[1], `"nolateral rule a/tcp mark 5"`) {
		t.Fatalf("the rebuild did not keep the earlier mark of a/tcp:\n%s", scripts[1])
	}
	if tb := a.k.Snapshot(); tb.Comment != nft.LayoutMarker || !tb.HasGens || !tb.HasDirs {
		t.Fatalf("the table is not in the current layout: %+v", tb)
	}
	if exists(reconcile.EarlierPolicyPath(a.dir)) {
		t.Fatal("the earlier policy file survived the first installed desired state")
	}
}
