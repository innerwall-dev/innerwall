package reconcile

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nolateral/nolateral/internal/agent/enforce/nft"
	"github.com/nolateral/nolateral/internal/agent/enforce/nft/nfttest"
	nolateralv1 "github.com/nolateral/nolateral/internal/gen/nolateral/v1"
)

// earlierKernel is the fake kernel with a table of the earlier release's
// name beside the owned one: it lists that table while it is present,
// prints it as listing, removes it on its teardown script, and records
// whether the owned table was in the kernel at that moment.
type earlierKernel struct {
	*nfttest.Kernel
	present        bool
	listing        string
	listErr        error
	lists          int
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

func (k *earlierKernel) List(ctx context.Context, table string) (string, error) {
	if table != nft.EarlierTable {
		return k.Kernel.List(ctx, table)
	}
	k.lists++
	return k.listing, k.listErr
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

// earlierListing is the enforced table the earlier release (v0.6.0)
// rendered, from the fixture the nft package keeps verbatim, as the
// kernel holds it: without the two statements that declare and delete
// the table before it is built.
func earlierListing(t *testing.T) string {
	t.Helper()
	path := filepath.Join("..", "enforce", "nft", "testdata", "earlier-v0.6.0", "enforced.nft")
	data, err := os.ReadFile(path) //nolint:gosec // test fixture
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitN(string(data), "\n", 3)
	if len(lines) != 3 {
		t.Fatalf("fixture %s is short", path)
	}
	return lines[2]
}

// foreignEarlierListing is a table of the earlier name that other
// software wrote.
const foreignEarlierListing = "table inet innerwall {\n\tchain input {\n\t\ttype filter hook input priority filter; policy drop;\n\t\ttcp dport 22 accept\n\t}\n}\n"

// lockedBuffer is a log sink the test reads after the reconciler writes.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func earlierTableReconciler(t *testing.T, k *earlierKernel, log *slog.Logger) *Reconciler {
	t.Helper()
	if log == nil {
		log = quiet
	}
	dir := t.TempDir()
	return New(Config{
		Target: HostTarget, Runner: k, File: File{Path: FilePath(dir, HostTarget)}, MarksPath: nft.MarksPath(dir),
		EarlierTable: nft.EarlierTable, Sleep: func(context.Context, time.Duration) {}, Log: log,
		Now: func() time.Time { return time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC) },
	})
}

func earlierTableSnapshot() *nolateralv1.DesiredUpdate {
	return snap(desired(1, enforced, []string{"seg1"}, map[string]uint64{"A": 1}),
		[]*nolateralv1.Segment{segment("seg1", tcpRule("a/tcp", 80, "A"))}, addrSet("A", 1, "10.0.0.1"))
}

// TestEarlierTableRemovedAfterOwnedTable (K1): the table the product's
// earlier release owned, as that release rendered it, is removed once the
// owned table is installed, never before. With nothing held nothing is
// installed and it stays; the first convergence that installs the owned
// table removes it, with the owned table already in the kernel; a removal
// that fails is tried again at the next convergence while the owned table
// enforces; and once it is gone nothing more is applied for it.
func TestEarlierTableRemovedAfterOwnedTable(t *testing.T) {
	ctx := context.Background()
	k := &earlierKernel{Kernel: &nfttest.Kernel{}, present: true, listing: earlierListing(t), failRemoval: 1}
	r := earlierTableReconciler(t, k, nil)

	r.Converge(ctx)
	if !k.present || k.removals != 0 || k.lists != 0 {
		t.Fatalf("with nothing installed: earlier present = %v, removals = %d, lists = %d", k.present, k.removals, k.lists)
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

// TestUnrecognizedEarlierTableLeft (K1): a table of the earlier name that
// is not the earlier release's own (other software's, an empty one, or
// the earlier release's with a rule mixed in that it never wrote) is left
// in place after the owned table is installed, reported once at warn
// level, and not read again by the same process.
func TestUnrecognizedEarlierTableLeft(t *testing.T) {
	ctx := context.Background()
	terminal := "\t\tlog prefix \"innerwall \" group 200 drop comment \"innerwall terminal enforced\"\n"
	for _, tc := range []struct{ name, listing string }{
		{"foreign", foreignEarlierListing},
		{"empty", "table inet innerwall {\n}\n"},
		{"mixed", strings.Replace(earlierListing(t), terminal, "\t\ttcp dport 22 drop\n"+terminal, 1)},
	} {
		k := &earlierKernel{Kernel: &nfttest.Kernel{}, present: true, listing: tc.listing}
		var logs lockedBuffer
		r := earlierTableReconciler(t, k, slog.New(slog.NewTextHandler(&logs, nil)))
		if _, err := r.Accept(earlierTableSnapshot()); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			if eff := r.Converge(ctx); eff.GetInbound().GetActivation() != committed {
				t.Fatalf("%s: effective = %v", tc.name, eff)
			}
		}
		if !k.present || k.removals != 0 || k.lists != 1 {
			t.Fatalf("%s: earlier present = %v, removals = %d, lists = %d", tc.name, k.present, k.removals, k.lists)
		}
		const report = "a table named innerwall exists that this agent did not recognize as an earlier release's and has left in place"
		out := logs.String()
		if n := strings.Count(out, report); n != 1 || !strings.Contains(out, "level=WARN msg=\""+report) {
			t.Fatalf("%s: reported %d times:\n%s", tc.name, n, out)
		}
	}
}

// TestEarlierTableUnreadable (K1): when the table of the earlier name
// cannot be listed nothing is removed, and the next convergence reads it
// again and removes it once it is recognized.
func TestEarlierTableUnreadable(t *testing.T) {
	ctx := context.Background()
	k := &earlierKernel{Kernel: &nfttest.Kernel{}, present: true, listing: earlierListing(t), listErr: nfttest.ErrInjected}
	r := earlierTableReconciler(t, k, nil)
	if _, err := r.Accept(earlierTableSnapshot()); err != nil {
		t.Fatal(err)
	}
	if eff := r.Converge(ctx); eff.GetInbound().GetActivation() != committed {
		t.Fatalf("effective = %v", eff)
	}
	if !k.present || k.removals != 0 || k.lists != 1 {
		t.Fatalf("an unreadable table: earlier present = %v, removals = %d, lists = %d", k.present, k.removals, k.lists)
	}
	k.listErr = nil
	r.Converge(ctx)
	if k.present || k.removals != 1 || k.lists != 2 || !k.ownedAtRemoval {
		t.Fatalf("after the retry: earlier present = %v, removals = %d, lists = %d", k.present, k.removals, k.lists)
	}
}

// TestNoEarlierTable (K1): a host that never had the earlier release's
// table installs its own and applies nothing else.
func TestNoEarlierTable(t *testing.T) {
	ctx := context.Background()
	k := &earlierKernel{Kernel: &nfttest.Kernel{}}
	r := earlierTableReconciler(t, k, nil)
	if _, err := r.Accept(earlierTableSnapshot()); err != nil {
		t.Fatal(err)
	}
	if eff := r.Converge(ctx); eff.GetInbound().GetActivation() != committed {
		t.Fatalf("effective = %v", eff)
	}
	if k.removals != 0 || k.lists != 0 || len(k.Applied()) != 1 {
		t.Fatalf("removals = %d, lists = %d, applied = %q", k.removals, k.lists, k.Applied())
	}
}
