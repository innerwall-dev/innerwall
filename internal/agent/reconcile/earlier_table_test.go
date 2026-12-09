package reconcile

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nolateral/nolateral/internal/agent/enforce/nft"
	"github.com/nolateral/nolateral/internal/agent/enforce/nft/nfttest"
	nolateralv1 "github.com/nolateral/nolateral/internal/gen/nolateral/v1"
)

// earlierKernel is the fake kernel with the earlier release's table
// beside the owned one: it lists that table while it is present, removes
// it on its teardown script, and records whether the owned table was in
// the kernel at that moment.
type earlierKernel struct {
	*nfttest.Kernel
	present        bool
	failRemoval    int
	removals       int
	ownedAtRemoval bool
}

func (k *earlierKernel) Tables(ctx context.Context) ([]string, error) {
	names, err := k.Kernel.Tables(ctx)
	if k.present {
		names = append(names, nft.EarlierTable)
	}
	return names, err
}

func (k *earlierKernel) Apply(ctx context.Context, script string) error {
	if script != nft.RenderTeardown(nft.Options{Table: nft.EarlierTable}) {
		return k.Kernel.Apply(ctx, script)
	}
	if k.failRemoval > 0 {
		k.failRemoval--
		return nfttest.ErrInjected
	}
	owned, err := k.Kernel.Tables(ctx)
	if err != nil {
		return err
	}
	k.ownedAtRemoval = slices.Contains(owned, nft.DefaultTable)
	k.present = false
	k.removals++
	return nil
}

func earlierTableReconciler(t *testing.T, k *earlierKernel) *Reconciler {
	t.Helper()
	dir := t.TempDir()
	return New(Config{
		Target: HostTarget, Runner: k, File: File{Path: FilePath(dir, HostTarget)}, MarksPath: nft.MarksPath(dir),
		EarlierTable: nft.EarlierTable, Sleep: func(context.Context, time.Duration) {}, Log: quiet,
		Now: func() time.Time { return time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC) },
	})
}

func earlierTableSnapshot() *nolateralv1.DesiredUpdate {
	return snap(desired(1, enforced, []string{"seg1"}, map[string]uint64{"A": 1}),
		[]*nolateralv1.Segment{segment("seg1", tcpRule("a/tcp", 80, "A"))}, addrSet("A", 1, "10.0.0.1"))
}

// TestEarlierTableRemovedAfterOwnedTable (K1): the table the product's
// earlier release owned is removed once the owned table is installed,
// never before. With nothing held nothing is installed and it stays; the
// first convergence that installs the owned table removes it, with the
// owned table already in the kernel; a removal that fails is tried again
// at the next convergence while the owned table enforces; and once it is
// gone nothing more is applied for it.
func TestEarlierTableRemovedAfterOwnedTable(t *testing.T) {
	ctx := context.Background()
	k := &earlierKernel{Kernel: &nfttest.Kernel{}, present: true, failRemoval: 1}
	r := earlierTableReconciler(t, k)

	r.Converge(ctx)
	if !k.present || k.removals != 0 {
		t.Fatalf("with nothing installed: earlier present = %v, removals = %d", k.present, k.removals)
	}

	if _, err := r.Accept(earlierTableSnapshot()); err != nil {
		t.Fatal(err)
	}
	eff := r.Converge(ctx)
	if eff.GetInbound().GetActivation() != committed {
		t.Fatalf("effective = %v", eff)
	}
	if !k.present || k.removals != 0 || k.Snapshot() == nil {
		t.Fatalf("after a failed removal: earlier present = %v, removals = %d, owned table = %v", k.present, k.removals, k.Snapshot() != nil)
	}

	r.Converge(ctx)
	if k.present || k.removals != 1 || !k.ownedAtRemoval {
		t.Fatalf("after the retry: earlier present = %v, removals = %d, owned table at removal = %v", k.present, k.removals, k.ownedAtRemoval)
	}
	if eff := r.Converge(ctx); eff.GetInbound().GetActivation() != committed || k.removals != 1 {
		t.Fatalf("a later convergence: effective = %v, removals = %d", eff, k.removals)
	}
}

// TestNoEarlierTable (K1): a host that never had the earlier release's
// table installs its own and applies nothing else.
func TestNoEarlierTable(t *testing.T) {
	ctx := context.Background()
	k := &earlierKernel{Kernel: &nfttest.Kernel{}}
	r := earlierTableReconciler(t, k)
	if _, err := r.Accept(earlierTableSnapshot()); err != nil {
		t.Fatal(err)
	}
	if eff := r.Converge(ctx); eff.GetInbound().GetActivation() != committed {
		t.Fatalf("effective = %v", eff)
	}
	if k.removals != 0 || len(k.Applied()) != 1 {
		t.Fatalf("removals = %d, applied = %q", k.removals, k.Applied())
	}
}
