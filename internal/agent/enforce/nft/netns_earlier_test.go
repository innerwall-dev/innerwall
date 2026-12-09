//go:build netns

package nft_test

// The earlier-table suite (K1): a host that still holds the table the
// product's earlier release owned is moved to this release's table
// without a moment of neither, and the earlier table is gone at the end.
// It runs in the same topology, and the same way, as the rest of the
// network-namespace suite.

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/nolateral/nolateral/internal/agent/enforce/nft"
	"github.com/nolateral/nolateral/internal/agent/reconcile"
)

// earlierTableScript is an enforced table under the earlier release's
// name: the first peer is admitted on the allowed port and every other
// new inbound connection is dropped. It is a fixture of this test alone.
func earlierTableScript() string {
	t := nft.EarlierTable
	return fmt.Sprintf("table inet %s {}\ndelete table inet %s\ntable inet %s {\n"+
		"\tchain inbound {\n\t\ttype filter hook input priority filter + 10; policy accept;\n"+
		"\t\tiif \"lo\" accept\n\t\tct state established,related accept\n"+
		"\t\tip saddr %s tcp dport %d accept\n\t\tdrop\n\t}\n}\n", t, t, t, peerIP, portAllowed)
}

// orderingExec is the real runner. When it is asked to remove the
// earlier table it first records whether the owned table is already in
// the kernel.
type orderingExec struct {
	nft.ExecRunner
	mu             sync.Mutex
	removals       int
	ownedAtRemoval bool
}

func (r *orderingExec) Apply(ctx context.Context, script string) error {
	if script == nft.RenderTeardown(nft.Options{Table: nft.EarlierTable}) {
		owned, err := nft.TablePresent(ctx, r.ExecRunner, tableName)
		if err != nil {
			return err
		}
		r.mu.Lock()
		r.removals++
		r.ownedAtRemoval = owned
		r.mu.Unlock()
	}
	return r.ExecRunner.Apply(ctx, script)
}

// newEarlierTableDriver is newAgentDriver with the earlier table named,
// as the daemon names it.
func newEarlierTableDriver(runner nft.Runner) *agentDriver {
	dir := os.Getenv(envStateDir)
	return &agentDriver{
		rec: reconcile.New(reconcile.Config{
			Target: reconcile.HostTarget, Runner: runner,
			File:    reconcile.File{Path: reconcile.FilePath(dir, reconcile.HostTarget)},
			Earlier: reconcile.EarlierPolicyPath(dir), MarksPath: nft.MarksPath(dir),
			Table: tableName, NflogGroup: nflogGroup, EarlierTable: nft.EarlierTable,
		}),
		sets: map[string]heldSet{},
	}
}

// TestEarlierTableInNamespace is the parent of the K1 test. The target
// starts with an enforced table of the earlier release's name, which
// admits the first peer on the allowed port and drops the rest, and the
// peer sees it enforce. An agent of this release starts and receives a
// desired state with the same policy: it installs its own table, and
// only then removes the earlier one. The peer sees the same policy
// enforced afterwards, by the owned table alone.
func TestEarlierTableInNamespace(t *testing.T) {
	_, inNamespace := namespace(t)
	child := newChild(t, inNamespace(os.Args[0], "-test.run=^TestNetnsRole$", "-test.v"), "earlier-table")
	child.expectReady("earlier")
	expectDial(t, peerIP, portAllowed, connected)
	expectDial(t, peerIP, portDenied, timedOut)
	expectDial(t, peer2IP, portAllowed, timedOut)
	child.proceed()
	child.expectReady("moved")
	expectDial(t, peerIP, portAllowed, connected)
	expectDial(t, peerIP, portDenied, timedOut)
	expectDial(t, peer2IP, portAllowed, timedOut)
	child.proceed()
	child.wait()
}

func runEarlierTable(t *testing.T) {
	ctx := context.Background()
	stdin := bufio.NewScanner(os.Stdin)
	waitGo := func() {
		t.Helper()
		if !stdin.Scan() {
			t.Fatal("parent closed stdin")
		}
	}
	upTarget(t)
	if err := (nft.ExecRunner{}).Apply(ctx, earlierTableScript()); err != nil {
		t.Fatalf("installing the earlier table: %v", err)
	}
	fmt.Println("READY earlier")
	waitGo()

	runner := &orderingExec{}
	agent := newEarlierTableDriver(runner)
	if err := agent.rec.Restore(ctx); err != nil {
		t.Fatalf("a start with nothing persisted: %v", err)
	}
	if present, err := nft.TablePresent(ctx, nil, nft.EarlierTable); err != nil || !present || runner.removals != 0 {
		t.Fatalf("before the owned table is installed: earlier table present = %v, %v, removals = %d", present, err, runner.removals)
	}
	if err := agent.apply(ctx, enforced, tcpRule(ruleA, portAllowed, peerIP)); err != nil {
		t.Fatal(err)
	}
	if runner.removals != 1 || !runner.ownedAtRemoval {
		t.Fatalf("removals = %d, owned table in the kernel at the removal = %v", runner.removals, runner.ownedAtRemoval)
	}
	if present, err := nft.TablePresent(ctx, nil, nft.EarlierTable); err != nil || present {
		t.Fatalf("earlier table after the move: present = %v, %v", present, err)
	}
	if present, err := nft.TablePresent(ctx, nil, tableName); err != nil || !present {
		t.Fatalf("owned table after the move: present = %v, %v", present, err)
	}
	if out := listing(t, "list", "tables", "inet"); strings.Contains(out, "table inet "+nft.EarlierTable+"\n") {
		t.Fatalf("tables after the move:\n%s", out)
	}

	// Another start on the moved host finds nothing to remove and applies
	// nothing for it.
	again := newEarlierTableDriver(runner)
	if err := again.rec.Restore(ctx); err != nil {
		t.Fatal(err)
	}
	if runner.removals != 1 {
		t.Fatalf("a later start removed again: removals = %d", runner.removals)
	}
	fmt.Println("READY moved")
	waitGo()
}
