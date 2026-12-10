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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/nolateral/nolateral/internal/agent/enforce/nft"
	"github.com/nolateral/nolateral/internal/agent/reconcile"
)

// earlierTableScript is the table the earlier release (v0.6.0) rendered
// for an enforced policy of one rule, ruleA, admitting the first peer on
// the allowed port with mark value 1: every other new inbound connection
// is dropped. It is that release's renderer's output for this policy,
// statement for statement, in the form of the fixtures under
// testdata/earlier-v0.6.0, so the agent recognizes it as that release's
// own.
func earlierTableScript() string {
	const set = "r_0191e5c0_0000_7000_8000_00000000000a_tcp"
	match := fmt.Sprintf("tcp dport { %d }", portAllowed)
	return "table inet innerwall {}\ndelete table inet innerwall\ntable inet innerwall {\n" +
		"\tset " + set + "_v4 {\n\t\ttype ipv4_addr\n\t\tflags interval\n\t\telements = { " + peerIP + "/32 }\n\t}\n" +
		"\tset " + set + "_v6 {\n\t\ttype ipv6_addr\n\t\tflags interval\n\t}\n" +
		"\tchain inbound {\n\t\ttype filter hook input priority filter + 10; policy accept;\n" +
		"\t\tiif \"lo\" accept\n\t\tct state established,related accept\n" +
		"\t\tip saddr @" + set + "_v4 " + match + " ct state untracked accept comment \"innerwall rule " + ruleA + " untracked\"\n" +
		"\t\tip saddr @" + set + "_v4 " + match + " ct mark set (ct mark & 0x0000ffff) | 0x00010000 accept comment \"innerwall rule " + ruleA + " mark 1\"\n" +
		"\t\tip6 saddr @" + set + "_v6 " + match + " ct state untracked accept comment \"innerwall rule " + ruleA + " untracked\"\n" +
		"\t\tip6 saddr @" + set + "_v6 " + match + " ct mark set (ct mark & 0x0000ffff) | 0x00010000 accept comment \"innerwall rule " + ruleA + " mark 1\"\n" +
		"\t\tlog prefix \"innerwall \" group 200 drop comment \"innerwall terminal enforced\"\n" +
		"\t}\n}\n"
}

// foreignEarlierScripts are tables of the earlier release's name that
// the agent must leave: one other software wrote, with no rule carrying
// the earlier release's comment; an empty one; and the earlier release's
// own with a rule appended that it never wrote. None of them drops what
// the suite sends.
func foreignEarlierScripts(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"foreign": "table inet innerwall {}\ndelete table inet innerwall\ntable inet innerwall {\n" +
			"\tchain input {\n\t\ttype filter hook input priority filter; policy accept;\n\t\ttcp dport 22 accept\n\t}\n}\n",
		"empty": "table inet innerwall {}\ndelete table inet innerwall\ntable inet innerwall {}\n",
		"mixed": earlierFixture(t, "visibility") + "add rule inet innerwall observe tcp dport 22 accept\n",
	}
}

// earlierFixtures are the scripts the earlier release (v0.6.0) rendered in
// every mode, copied verbatim from that release's testdata.
var earlierFixtures = []string{"visibility", "simulation", "enforced", "no-peers-any-port", "empty-enforced"}

func earlierFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "earlier-v0.6.0", name+".nft")) //nolint:gosec // test fixture
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// failingList is the real runner whose listing of one table fails.
type failingList struct{ nft.ExecRunner }

func (failingList) List(context.Context, string) (string, error) {
	return "", errors.New("nft: listing failed")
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
	return newEarlierTableDriverIn(runner, os.Getenv(envStateDir))
}

// newEarlierTableDriverIn is newEarlierTableDriver persisting to dir.
func newEarlierTableDriverIn(runner nft.Runner, dir string) *agentDriver {
	return &agentDriver{
		rec: reconcile.New(reconcile.Config{
			Target: reconcile.HostTarget, Runner: runner,
			File:      reconcile.File{Path: reconcile.FilePath(dir, reconcile.HostTarget)},
			MarksPath: nft.MarksPath(dir),
			Table:     tableName, NflogGroup: nflogGroup, EarlierTable: nft.EarlierTable,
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

// TestEarlierRecognitionInNamespace is the parent of the recognition
// test, which needs no traffic: the target does all of it against real
// nftables and exits.
func TestEarlierRecognitionInNamespace(t *testing.T) {
	_, inNamespace := namespace(t)
	child := newChild(t, inNamespace(os.Args[0], "-test.run=^TestNetnsRole$", "-test.v"), "earlier-recognition")
	child.wait()
}

// runEarlierRecognition installs, under the earlier release's name, every
// table that release rendered, as it rendered it, and tables that are not
// its own, and reads each back as the kernel prints it. Each of that
// release's tables is recognized and removed, after a convergence and by
// the kill switch. Each other table is left in place, unchanged, by both,
// while the owned table is installed and then deleted; and a table whose
// listing fails is left by both, while the kill switch still deletes the
// owned table.
func runEarlierRecognition(t *testing.T) {
	ctx := context.Background()
	upTarget(t)
	kernel := nft.ExecRunner{}
	install := func(name, script string) {
		t.Helper()
		if err := kernel.Apply(ctx, script); err != nil {
			t.Fatalf("%s: applying to the kernel: %v", name, err)
		}
	}
	present := func(table string) bool {
		t.Helper()
		ok, err := nft.TablePresent(ctx, nil, table)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	converge := func(name string, runner nft.Runner) {
		t.Helper()
		agent := newEarlierTableDriverIn(runner, t.TempDir())
		if err := agent.rec.Restore(ctx); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := agent.apply(ctx, enforced, tcpRule(ruleA, portAllowed, peerIP)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !present(tableName) {
			t.Fatalf("%s: the owned table is not installed", name)
		}
	}

	// Every table the earlier release rendered, as the kernel prints it.
	for _, name := range earlierFixtures {
		install(name, earlierFixture(t, name))
		printed, err := kernel.List(ctx, nft.EarlierTable)
		if err != nil {
			t.Fatal(err)
		}
		if err := nft.RecognizeEarlier(nft.EarlierTable, printed); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, printed)
		}
		// Removed after a convergence that installs the owned table.
		converge(name, kernel)
		if present(nft.EarlierTable) {
			t.Fatalf("%s: the earlier table is still in the kernel after a convergence", name)
		}
		// Removed by the kill switch, beside the owned table.
		install(name, earlierFixture(t, name))
		removal, err := nft.TeardownWithEarlier(ctx, nil, nft.Options{Table: tableName})
		if err != nil || removal.Unread != nil || removal.EarlierLeft != nil || !slices.Equal(removal.Removed, []string{tableName, nft.EarlierTable}) {
			t.Fatalf("%s: the kill switch: removal = %+v, %v", name, removal, err)
		}
		if present(nft.EarlierTable) || present(tableName) {
			t.Fatalf("%s: a table is still in the kernel after the kill switch", name)
		}
	}

	// Tables of the earlier name that are not the earlier release's own.
	for name, script := range foreignEarlierScripts(t) {
		install(name, script)
		before := listing(t, "list", "table", "inet", nft.EarlierTable)
		got, err := nft.RemoveEarlierTable(ctx, kernel, nft.EarlierTable)
		if err != nil || got.Removed || !errors.Is(got.Left, nft.ErrNotEarlier) {
			t.Fatalf("%s: removal = %+v, %v\n%s", name, got, err, before)
		}
		converge(name, kernel)
		if !present(nft.EarlierTable) {
			t.Fatalf("%s: removed after a convergence", name)
		}
		removal, err := nft.TeardownWithEarlier(ctx, nil, nft.Options{Table: tableName})
		if err != nil || removal.Unread != nil || !errors.Is(removal.EarlierLeft, nft.ErrNotEarlier) || !slices.Equal(removal.Removed, []string{tableName}) {
			t.Fatalf("%s: the kill switch: removal = %+v, %v", name, removal, err)
		}
		if present(tableName) || !present(nft.EarlierTable) {
			t.Fatalf("%s: after the kill switch: owned present = %v, earlier present = %v", name, present(tableName), present(nft.EarlierTable))
		}
		if after := listing(t, "list", "table", "inet", nft.EarlierTable); after != before {
			t.Fatalf("%s: the table changed:\n%s\nbecame\n%s", name, before, after)
		}
		install(name, "delete table inet "+nft.EarlierTable+"\n")
	}

	// The earlier release's own table, whose listing fails: nothing is
	// removed for it, and the kill switch still deletes the owned table.
	install("unreadable", earlierTableScript())
	converge("unreadable", failingList{})
	if !present(nft.EarlierTable) {
		t.Fatal("unreadable: removed after a convergence")
	}
	removal, err := nft.TeardownWithEarlier(ctx, failingList{}, nft.Options{Table: tableName})
	if err != nil || removal.Unread != nil || removal.EarlierLeft == nil || errors.Is(removal.EarlierLeft, nft.ErrNotEarlier) || !slices.Equal(removal.Removed, []string{tableName}) {
		t.Fatalf("unreadable: the kill switch: removal = %+v, %v", removal, err)
	}
	if present(tableName) || !present(nft.EarlierTable) {
		t.Fatal("unreadable: the owned table stayed or the earlier one went")
	}
	install("unreadable", "delete table inet "+nft.EarlierTable+"\n")
}
