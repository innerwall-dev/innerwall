package nft

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// tablesRunner answers the table list and nothing else.
type tablesRunner struct {
	Runner
	tables []string
	err    error
}

func (r *tablesRunner) Tables(context.Context) ([]string, error) { return r.tables, r.err }

// TestTablePresent reads the owned table's presence from the kernel's
// table list, by name, among tables the agent does not own.
func TestTablePresent(t *testing.T) {
	ctx := context.Background()
	runner := &tablesRunner{tables: []string{"filter", "nolateral"}}
	if present, err := TablePresent(ctx, runner, ""); err != nil || !present {
		t.Fatalf("present = %v, %v", present, err)
	}
	runner.tables = []string{"filter", "nolateral2"}
	if present, err := TablePresent(ctx, runner, ""); err != nil || present {
		t.Fatalf("after removal: present = %v, %v", present, err)
	}
	if present, err := TablePresent(ctx, runner, "nolateral2"); err != nil || !present {
		t.Fatalf("a table of another name: present = %v, %v", present, err)
	}
	runner.err = errors.New("nft: not found")
	if _, err := TablePresent(ctx, runner, ""); err == nil {
		t.Fatal("a failed read reported an answer")
	}
	if got := parseTables("table inet filter\ntable inet nolateral\n\n"); !slices.Equal(got, []string{"filter", "nolateral"}) {
		t.Fatalf("parseTables = %q", got)
	}
}

// removeRunner lists tables and records the scripts applied.
type removeRunner struct {
	Runner
	tables  []string
	err     error
	applied []string
}

func (r *removeRunner) Tables(context.Context) ([]string, error) { return r.tables, r.err }

func (r *removeRunner) Apply(_ context.Context, script string) error {
	r.applied = append(r.applied, script)
	return nil
}

// TestRemoveTable removes a table only when the kernel holds it, by
// name, in one script that names nothing else, and refuses an empty name,
// which would mean the owned table.
func TestRemoveTable(t *testing.T) {
	ctx := context.Background()
	runner := &removeRunner{tables: []string{"filter", DefaultTable}}
	if removed, err := RemoveTable(ctx, runner, EarlierTable); err != nil || removed || len(runner.applied) != 0 {
		t.Fatalf("absent: removed = %v, %v, applied %q", removed, err, runner.applied)
	}
	runner.tables = append(runner.tables, EarlierTable)
	removed, err := RemoveTable(ctx, runner, EarlierTable)
	if err != nil || !removed {
		t.Fatalf("present: removed = %v, %v", removed, err)
	}
	if want := "table inet " + EarlierTable + " {}\ndelete table inet " + EarlierTable + "\n"; !slices.Equal(runner.applied, []string{want}) {
		t.Fatalf("applied %q", runner.applied)
	}
	if _, err := RemoveTable(ctx, runner, ""); err == nil {
		t.Fatal("an empty name was accepted")
	}
}

// TestTeardownWithEarlier (K2): the kill switch deletes the owned table
// and the earlier release's table in one transaction, each whether or not
// the kernel holds it, and says which were there; when the tables cannot
// be read it deletes them all the same.
func TestTeardownWithEarlier(t *testing.T) {
	ctx := context.Background()
	both := RenderTeardown(Options{}) + RenderTeardown(Options{Table: EarlierTable})
	for _, tc := range []struct {
		name   string
		tables []string
		want   []string
	}{
		{"both", []string{"filter", EarlierTable, DefaultTable}, []string{DefaultTable, EarlierTable}},
		{"owned only", []string{"filter", DefaultTable}, []string{DefaultTable}},
		{"earlier only", []string{EarlierTable}, []string{EarlierTable}},
		{"neither", []string{"filter"}, nil},
	} {
		runner := &removeRunner{tables: tc.tables}
		r, err := TeardownWithEarlier(ctx, runner, Options{})
		if err != nil || r.Unread != nil || !slices.Equal(r.Removed, tc.want) {
			t.Fatalf("%s: removal = %+v, %v; want %q", tc.name, r, err, tc.want)
		}
		if !slices.Equal(runner.applied, []string{both}) {
			t.Fatalf("%s: applied %q", tc.name, runner.applied)
		}
	}
	runner := &removeRunner{err: errors.New("nft: not found")}
	r, err := TeardownWithEarlier(ctx, runner, Options{})
	if err != nil || r.Unread == nil || r.Removed != nil || !slices.Equal(runner.applied, []string{both}) {
		t.Fatalf("unreadable tables: removal = %+v, %v, applied %q", r, err, runner.applied)
	}
}
