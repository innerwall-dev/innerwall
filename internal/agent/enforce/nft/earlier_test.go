package nft

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// earlierFixtures are the tables the earlier release (v0.6.0) rendered,
// copied verbatim from that release's testdata: every mode it rendered,
// with and without peers and rules.
var earlierFixtures = []string{"visibility", "simulation", "enforced", "no-peers-any-port", "empty-enforced"}

// earlierScript returns one of the earlier release's rendered scripts as
// that release wrote it.
func earlierScript(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("testdata", "earlier-v0.6.0", name+".nft")
	data, err := os.ReadFile(path) //nolint:gosec // test fixture
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// earlierListing returns the table an earlier rendered script leaves in
// the kernel, in the form `nft list table` prints: the script without its
// first two statements, which declare and delete the table before it is
// built. The kernel's own printing of the same scripts is the
// network-namespace suite's to check.
func earlierListing(t *testing.T, name string) string {
	t.Helper()
	lines := strings.SplitN(earlierScript(t, name), "\n", 3)
	if len(lines) != 3 || lines[0] != "table inet innerwall {}" || lines[1] != "delete table inet innerwall" {
		t.Fatalf("fixture %s does not open as the earlier release's scripts do", name)
	}
	return lines[2]
}

// foreignListing is a table of the earlier name that other software
// wrote: no rule carries the earlier release's comment.
const foreignListing = `table inet innerwall {
	chain input {
		type filter hook input priority filter; policy drop;
		ct state established,related accept
		tcp dport 22 accept
	}
}
`

// TestRecognizeEarlier: every table the earlier release rendered is
// recognized, as the script left it and as the kernel prints it; a table
// of the same name that is empty, other software's, or the earlier
// release's with anything else mixed in is not, and says why.
func TestRecognizeEarlier(t *testing.T) {
	for _, name := range earlierFixtures {
		if err := RecognizeEarlier(EarlierTable, earlierListing(t, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// As the kernel prints them: counters carry values, the mark
	// expression loses its parentheses, and older nft prints the
	// priority as a number.
	printed := strings.NewReplacer(
		"counter accept", "counter packets 12 bytes 720 accept",
		"counter ct mark", "counter packets 3 bytes 180 ct mark",
		"(ct mark & 0x0000ffff) |", "ct mark & 0x0000ffff |",
	)
	for _, name := range earlierFixtures {
		listing := printed.Replace(earlierListing(t, name))
		if err := RecognizeEarlier(EarlierTable, listing); err != nil {
			t.Errorf("%s as printed: %v", name, err)
		}
		numeric := strings.ReplaceAll(listing, "priority filter + 10;", "priority 10;")
		if err := RecognizeEarlier(EarlierTable, numeric); err != nil {
			t.Errorf("%s with a numeric priority: %v", name, err)
		}
	}

	enforced := earlierListing(t, "enforced")
	visibility := earlierListing(t, "visibility")
	terminal := "\t\tlog prefix \"innerwall \" group 200 drop comment \"innerwall terminal enforced\"\n"
	for _, tc := range []struct{ name, listing string }{
		{"foreign", foreignListing},
		{"empty", "table inet innerwall {\n}\n"},
		{"empty, declared on one line", "table inet innerwall {}\n"},
		{"nothing at all", ""},
		{"mixed: an uncommented rule among the earlier release's", strings.Replace(enforced, terminal, "\t\ttcp dport 22 drop\n"+terminal, 1)},
		{"mixed: a foreign comment", strings.Replace(enforced, terminal, "\t\ttcp dport 22 drop comment \"site policy\"\n"+terminal, 1)},
		{"mixed: an uncommented terminal", strings.Replace(enforced, terminal, "\t\tdrop\n", 1)},
		{"the comment's word without its space", strings.ReplaceAll(visibility, `"innerwall observation`, `"innerwallobservation`)},
		{"only the uncommented rules", "table inet innerwall {\n\tchain inbound {\n\t\ttype filter hook input priority filter + 10; policy accept;\n\t\tiif \"lo\" accept\n\t\tct state established,related accept\n\t}\n}\n"},
		{"a chain with no rule", "table inet innerwall {\n\tchain observe {\n\t\ttype filter hook input priority filter + 10; policy accept;\n\t}\n}\n"},
		{"the uncommented rules in the observe chain", strings.Replace(visibility, "policy accept;\n", "policy accept;\n\t\tiif \"lo\" accept\n", 1)},
		{"another chain beside", strings.Replace(visibility, "\tchain observe {", "\tchain output {\n\t\ttype filter hook output priority filter; policy accept;\n\t}\n\tchain observe {", 1)},
		{"two chains of the earlier names", strings.Replace(enforced, "\tchain inbound {", "\tchain observe {\n\t\ttype filter hook input priority filter + 10; policy accept;\n\t\tct state new counter accept comment \"innerwall observation visibility\"\n\t}\n\tchain inbound {", 1)},
		{"another hook", strings.ReplaceAll(visibility, "hook input", "hook output")},
		{"another policy", strings.ReplaceAll(enforced, "policy accept;", "policy drop;")},
		{"another priority", strings.ReplaceAll(visibility, "filter + 10", "filter")},
		{"a regular chain", strings.ReplaceAll(visibility, "\t\ttype filter hook input priority filter + 10; policy accept;\n", "")},
		{"a set of another name", strings.Replace(enforced, "set r_0191e5c0_0000_7000_8000_000000000002_udp_v6 {", "set blocklist {", 1)},
		{"sets beside the observe chain", strings.Replace(visibility, "\tchain observe {", "\tset r_a_v4 {\n\t\ttype ipv4_addr\n\t\tflags interval\n\t}\n\tchain observe {", 1)},
		{"a map", strings.Replace(enforced, "\tchain inbound {", "\tmap ports {\n\t\ttype inet_service : verdict\n\t}\n\tchain inbound {", 1)},
		{"a table flag", strings.Replace(visibility, "table inet innerwall {\n", "table inet innerwall {\n\tflags dormant\n", 1)},
		{"another table's listing", strings.Replace(visibility, "table inet innerwall {", "table inet other {", 1)},
		{"a listing cut short", strings.TrimSuffix(strings.TrimSpace(enforced), "}")},
	} {
		err := RecognizeEarlier(EarlierTable, tc.listing)
		if !errors.Is(err, ErrNotEarlier) {
			t.Errorf("%s: recognized (%v):\n%s", tc.name, err, tc.listing)
		}
	}
}

// earlierRunner lists the tables, lists the table of the earlier name,
// and records the scripts applied; failures can be set for each.
type earlierRunner struct {
	Runner
	tables    []string
	tablesErr error
	listing   string
	listErr   error
	failApply string
	applied   []string
	listed    []string
}

func (r *earlierRunner) Tables(context.Context) ([]string, error) { return r.tables, r.tablesErr }

func (r *earlierRunner) List(_ context.Context, table string) (string, error) {
	r.listed = append(r.listed, table)
	return r.listing, r.listErr
}

func (r *earlierRunner) Apply(_ context.Context, script string) error {
	if script == r.failApply {
		return errors.New("nft: injected failure")
	}
	r.applied = append(r.applied, script)
	return nil
}

// TestRemoveEarlierTable (K1): a table of the earlier name is removed, in
// one script that names nothing else, only when the kernel holds it and
// it is recognized as the earlier release's own. One that is not is left
// and says why; a failed read or removal removes nothing and is an
// error; an empty name, which would mean the owned table, is refused.
func TestRemoveEarlierTable(t *testing.T) {
	ctx := context.Background()
	earlierTeardown := "table inet " + EarlierTable + " {}\ndelete table inet " + EarlierTable + "\n"

	runner := &earlierRunner{tables: []string{"filter", DefaultTable}}
	if got, err := RemoveEarlierTable(ctx, runner, EarlierTable); err != nil || got != (Earlier{}) || len(runner.applied) != 0 || len(runner.listed) != 0 {
		t.Fatalf("absent: %+v, %v, applied %q, listed %q", got, err, runner.applied, runner.listed)
	}

	for _, name := range earlierFixtures {
		runner := &earlierRunner{tables: []string{"filter", DefaultTable, EarlierTable}, listing: earlierListing(t, name)}
		got, err := RemoveEarlierTable(ctx, runner, EarlierTable)
		if err != nil || !got.Present || !got.Removed || got.Left != nil {
			t.Fatalf("%s: %+v, %v", name, got, err)
		}
		if !slices.Equal(runner.applied, []string{earlierTeardown}) || !slices.Equal(runner.listed, []string{EarlierTable}) {
			t.Fatalf("%s: applied %q, listed %q", name, runner.applied, runner.listed)
		}
	}

	terminal := "\t\tlog prefix \"innerwall \" group 200 drop comment \"innerwall terminal enforced\"\n"
	mixed := strings.Replace(earlierListing(t, "enforced"), terminal, "\t\ttcp dport 22 drop\n"+terminal, 1)
	for _, tc := range []struct{ name, listing string }{
		{"foreign", foreignListing},
		{"empty", "table inet innerwall {\n}\n"},
		{"mixed", mixed},
	} {
		runner := &earlierRunner{tables: []string{DefaultTable, EarlierTable}, listing: tc.listing}
		got, err := RemoveEarlierTable(ctx, runner, EarlierTable)
		if err != nil || !got.Present || got.Removed || !errors.Is(got.Left, ErrNotEarlier) || len(runner.applied) != 0 {
			t.Fatalf("%s: %+v, %v, applied %q", tc.name, got, err, runner.applied)
		}
	}

	runner = &earlierRunner{tables: []string{DefaultTable, EarlierTable}, listErr: errors.New("nft: listing failed")}
	if got, err := RemoveEarlierTable(ctx, runner, EarlierTable); err == nil || got.Removed || len(runner.applied) != 0 {
		t.Fatalf("an unreadable table: %+v, %v, applied %q", got, err, runner.applied)
	}
	runner = &earlierRunner{tablesErr: errors.New("nft: listing failed")}
	if got, err := RemoveEarlierTable(ctx, runner, EarlierTable); err == nil || got.Removed || len(runner.applied) != 0 || len(runner.listed) != 0 {
		t.Fatalf("unreadable tables: %+v, %v, applied %q", got, err, runner.applied)
	}
	runner = &earlierRunner{tables: []string{EarlierTable}, listing: earlierListing(t, "enforced"), failApply: earlierTeardown}
	if got, err := RemoveEarlierTable(ctx, runner, EarlierTable); err == nil || got.Removed {
		t.Fatalf("a failed removal: %+v, %v", got, err)
	}
	if _, err := RemoveEarlierTable(ctx, runner, ""); err == nil {
		t.Fatal("an empty name was accepted")
	}
}

// TestTeardownWithEarlier (K2): the kill switch deletes the owned table in
// a transaction of its own, whether or not the kernel holds it, and then
// the table of the earlier name when the kernel holds it and it is
// recognized as the earlier release's own, and says which were there. A
// table of that name that is not recognized, cannot be read, or fails to
// go is left and says why; when the tables cannot be read the owned table
// is deleted all the same and nothing else is touched. Only a failure to
// delete the owned table is an error.
func TestTeardownWithEarlier(t *testing.T) {
	ctx := context.Background()
	owned := RenderTeardown(Options{})
	earlier := RenderTeardown(Options{Table: EarlierTable})
	recognized := earlierListing(t, "enforced")
	for _, tc := range []struct {
		name    string
		tables  []string
		listing string
		want    []string
		applied []string
		left    bool
	}{
		{"both", []string{"filter", EarlierTable, DefaultTable}, recognized, []string{DefaultTable, EarlierTable}, []string{owned, earlier}, false},
		{"owned only", []string{"filter", DefaultTable}, "", []string{DefaultTable}, []string{owned}, false},
		{"earlier only", []string{EarlierTable}, earlierListing(t, "visibility"), []string{EarlierTable}, []string{owned, earlier}, false},
		{"neither", []string{"filter"}, "", nil, []string{owned}, false},
		{"a foreign table of the earlier name", []string{EarlierTable, DefaultTable}, foreignListing, []string{DefaultTable}, []string{owned}, true},
		{"an empty table of the earlier name", []string{EarlierTable, DefaultTable}, "table inet innerwall {\n}\n", []string{DefaultTable}, []string{owned}, true},
	} {
		runner := &earlierRunner{tables: tc.tables, listing: tc.listing}
		r, err := TeardownWithEarlier(ctx, runner, Options{})
		if err != nil || r.Unread != nil || !slices.Equal(r.Removed, tc.want) {
			t.Fatalf("%s: removal = %+v, %v; want %q", tc.name, r, err, tc.want)
		}
		if tc.left != errors.Is(r.EarlierLeft, ErrNotEarlier) || (!tc.left && r.EarlierLeft != nil) {
			t.Fatalf("%s: earlier left = %v", tc.name, r.EarlierLeft)
		}
		if !slices.Equal(runner.applied, tc.applied) {
			t.Fatalf("%s: applied %q", tc.name, runner.applied)
		}
	}

	// The table of the earlier name cannot be read: it is left, and the
	// owned table goes.
	runner := &earlierRunner{tables: []string{EarlierTable, DefaultTable}, listErr: errors.New("nft: listing failed")}
	r, err := TeardownWithEarlier(ctx, runner, Options{})
	if err != nil || r.EarlierLeft == nil || errors.Is(r.EarlierLeft, ErrNotEarlier) || !slices.Equal(r.Removed, []string{DefaultTable}) || !slices.Equal(runner.applied, []string{owned}) {
		t.Fatalf("an unreadable earlier table: removal = %+v, %v, applied %q", r, err, runner.applied)
	}

	// Its removal fails: it is left, and the owned table is gone.
	runner = &earlierRunner{tables: []string{EarlierTable, DefaultTable}, listing: recognized, failApply: earlier}
	r, err = TeardownWithEarlier(ctx, runner, Options{})
	if err != nil || r.EarlierLeft == nil || !slices.Equal(r.Removed, []string{DefaultTable}) || !slices.Equal(runner.applied, []string{owned}) {
		t.Fatalf("a failed earlier removal: removal = %+v, %v, applied %q", r, err, runner.applied)
	}

	// The tables cannot be read: the owned table is deleted all the same,
	// and nothing else is read or applied.
	runner = &earlierRunner{tablesErr: errors.New("nft: not found"), listing: recognized}
	r, err = TeardownWithEarlier(ctx, runner, Options{})
	if err != nil || r.Unread == nil || r.Removed != nil || r.EarlierLeft != nil || !slices.Equal(runner.applied, []string{owned}) || len(runner.listed) != 0 {
		t.Fatalf("unreadable tables: removal = %+v, %v, applied %q, listed %q", r, err, runner.applied, runner.listed)
	}

	// The owned table's deletion fails: that is the error.
	runner = &earlierRunner{tables: []string{EarlierTable, DefaultTable}, listing: recognized, failApply: owned}
	if _, err := TeardownWithEarlier(ctx, runner, Options{}); err == nil || len(runner.applied) != 0 {
		t.Fatalf("a failed owned removal: %v, applied %q", err, runner.applied)
	}

	// An owned table that is given the earlier name is the owned table:
	// it is deleted once, and not read.
	runner = &earlierRunner{tables: []string{EarlierTable}}
	r, err = TeardownWithEarlier(ctx, runner, Options{Table: EarlierTable})
	if err != nil || !slices.Equal(r.Removed, []string{EarlierTable}) || r.EarlierLeft != nil || !slices.Equal(runner.applied, []string{earlier}) || len(runner.listed) != 0 {
		t.Fatalf("the owned table under the earlier name: removal = %+v, %v, applied %q", r, err, runner.applied)
	}
}
