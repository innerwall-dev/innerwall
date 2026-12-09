package reconcile

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/nolateral/nolateral/internal/agent/enforce/nft"
	"github.com/nolateral/nolateral/internal/agent/enforce/nft/nfttest"
	nolateralv1 "github.com/nolateral/nolateral/internal/gen/nolateral/v1"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

const (
	enforced   = nolateralv1.EnforcementMode_ENFORCEMENT_MODE_ENFORCED
	simulation = nolateralv1.EnforcementMode_ENFORCEMENT_MODE_SIMULATION
	visibility = nolateralv1.EnforcementMode_ENFORCEMENT_MODE_VISIBILITY
	inbound    = nolateralv1.Direction_DIRECTION_INBOUND
	committed  = nolateralv1.ActivationState_ACTIVATION_STATE_COMMITTED
	notActive  = nolateralv1.ActivationState_ACTIVATION_STATE_NOT_ACTIVATED
	unknown    = nolateralv1.ActivationState_ACTIVATION_STATE_UNKNOWN
)

// sid is the set id of name: 64 hexadecimal characters, as the control
// plane's ids are.
func sid(name string) string {
	sum := sha256.Sum256([]byte("set " + name))
	return hex.EncodeToString(sum[:])
}

func addrSet(name string, gen uint64, members ...string) *nolateralv1.PeerSet {
	return &nolateralv1.PeerSet{SetId: sid(name), ElementType: nolateralv1.SetElementType_SET_ELEMENT_TYPE_ADDRESS, Reach: nolateralv1.Reach_REACH_EXACT, Generation: gen, Members: members}
}

func tcpRule(id string, port uint32, sets ...string) *nolateralv1.SegmentRule {
	r := &nolateralv1.SegmentRule{RuleId: id, Protocol: nolateralv1.Protocol_PROTOCOL_TCP, Ports: []*nolateralv1.PortRange{{Start: port, End: port}}}
	for _, s := range sets {
		r.SetIds = append(r.SetIds, sid(s))
	}
	return r
}

func segment(id string, rules ...*nolateralv1.SegmentRule) *nolateralv1.Segment {
	return &nolateralv1.Segment{Id: id, Rules: rules}
}

func desired(rev uint64, mode nolateralv1.EnforcementMode, segs []string, barrier map[string]uint64, features ...string) *nolateralv1.TargetDesiredState {
	b := map[string]uint64{}
	for name, floor := range barrier {
		b[sid(name)] = floor
	}
	return &nolateralv1.TargetDesiredState{Target: HostTarget, RequiredFeatures: features, Inbound: &nolateralv1.DirectionDesired{
		Direction: inbound, Revision: rev, SegmentIds: segs, Mode: mode, Barrier: b,
	}}
}

func snap(d *nolateralv1.TargetDesiredState, segs []*nolateralv1.Segment, sets ...*nolateralv1.PeerSet) *nolateralv1.DesiredUpdate {
	return &nolateralv1.DesiredUpdate{Target: HostTarget, Piece: &nolateralv1.DesiredUpdate_Snapshot{Snapshot: &nolateralv1.DesiredSnapshot{Desired: d, Segments: segs, Sets: sets}}}
}

func pieceDesired(d *nolateralv1.TargetDesiredState) *nolateralv1.DesiredUpdate {
	return &nolateralv1.DesiredUpdate{Target: HostTarget, Piece: &nolateralv1.DesiredUpdate_Desired{Desired: d}}
}

func pieceSegment(s *nolateralv1.Segment) *nolateralv1.DesiredUpdate {
	return &nolateralv1.DesiredUpdate{Target: HostTarget, Piece: &nolateralv1.DesiredUpdate_Segment{Segment: s}}
}

func pieceSet(s *nolateralv1.PeerSet) *nolateralv1.DesiredUpdate {
	return &nolateralv1.DesiredUpdate{Target: HostTarget, Piece: &nolateralv1.DesiredUpdate_Set{Set: s}}
}

func pieceChange(name string, from, to uint64, added, removed []string) *nolateralv1.DesiredUpdate {
	return &nolateralv1.DesiredUpdate{Target: HostTarget, Piece: &nolateralv1.DesiredUpdate_SetChange{SetChange: &nolateralv1.PeerSetChange{
		SetId: sid(name), FromGeneration: from, ToGeneration: to, Added: added, Removed: removed,
	}}}
}

// rig is one reconciler over a fake kernel and a state directory.
type rig struct {
	t   *testing.T
	dir string
	k   *nfttest.Kernel
	r   *Reconciler
}

func newRig(t *testing.T) *rig {
	t.Helper()
	g := &rig{t: t, dir: t.TempDir(), k: &nfttest.Kernel{}}
	g.r = g.reconciler()
	return g
}

// reconciler returns a new reconciler over the rig's kernel and
// directory: the same agent after a restart.
func (g *rig) reconciler() *Reconciler {
	return New(Config{
		Target: HostTarget, Runner: g.k, File: File{Path: FilePath(g.dir, HostTarget)}, MarksPath: nft.MarksPath(g.dir),
		Features: []string{"known-feature"}, Sleep: func(context.Context, time.Duration) {},
		Now: func() time.Time { return time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC) }, Log: quiet,
	})
}

func (g *rig) path() string { return filepath.Join(g.dir, "desired-host.bin") }

// send accepts u and converges, failing the test on a persistence error.
func (g *rig) send(u *nolateralv1.DesiredUpdate) *nolateralv1.EffectiveState {
	g.t.Helper()
	if _, err := g.r.Accept(u); err != nil {
		g.t.Fatal(err)
	}
	return g.r.Converge(context.Background())
}

// installed returns the effective state's installed sets by set id.
func installed(e *nolateralv1.EffectiveState) map[string]uint64 {
	out := map[string]uint64{}
	for _, s := range e.GetInstalledSets() {
		out[s.GetSetId()] = s.GetGeneration()
	}
	return out
}
