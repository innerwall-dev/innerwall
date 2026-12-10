package nft

import (
	"context"
	"fmt"
	"slices"
)

// TablePresent reports whether the owned table is in the kernel. The
// local kill switch deletes it without the daemon (ADR-0011), so what the
// agent last applied is not evidence that it is still installed.
func TablePresent(ctx context.Context, runner Runner, table string) (bool, error) {
	if runner == nil {
		runner = ExecRunner{}
	}
	names, err := runner.Tables(ctx)
	if err != nil {
		return false, err
	}
	return slices.Contains(names, Options{Table: table}.table()), nil
}

// Teardown deletes the owned table: the local kill switch. It touches no
// other table and leaves the persisted desired state in place, so the next
// daemon start restores it; stopping enforcement for good means stopping
// the daemon too, and the command that calls this says so (ADR-0011).
func Teardown(ctx context.Context, runner Runner, opts Options) error {
	if runner == nil {
		runner = ExecRunner{}
	}
	if err := runner.Apply(ctx, RenderTeardown(opts)); err != nil {
		return fmt.Errorf("removing the owned table: %w", err)
	}
	return nil
}

// Removal is what TeardownWithEarlier did.
type Removal struct {
	// Removed names the tables that were in the kernel and are gone, the
	// owned table first.
	Removed []string
	// Unread is why the tables the kernel held could not be read before
	// the owned table was deleted; the owned table was deleted all the
	// same, Removed is empty, and no table of the earlier name was
	// touched.
	Unread error
	// EarlierLeft is why a table of the earlier name is in the kernel and
	// was left in place: its listing could not be read, RecognizeEarlier
	// did not find it to be the earlier release's own (ErrNotEarlier), or
	// its removal failed. Nil when there is none or it was removed.
	EarlierLeft error
}

// TeardownWithEarlier is the local kill switch on a host that may still
// hold the earlier release's table. It deletes the owned table in one
// transaction of its own, whether or not the kernel holds it, and then,
// in a second, the table named EarlierTable when the kernel holds it and
// RecognizeEarlier finds it to be the earlier release's own. Nothing else
// is touched. The owned table's deletion never depends on the earlier
// table: when the tables cannot be read, the earlier table's listing
// cannot be read, it is not recognized, or its removal fails, the owned
// table is deleted all the same, the earlier name is left in place, and
// the Removal says why. Only a failure to delete the owned table is an
// error.
func TeardownWithEarlier(ctx context.Context, runner Runner, opts Options) (Removal, error) {
	if runner == nil {
		runner = ExecRunner{}
	}
	owned := opts.table()
	names, listErr := runner.Tables(ctx)
	var left error
	recognized := false
	if listErr == nil && owned != EarlierTable && slices.Contains(names, EarlierTable) {
		listing, err := runner.List(ctx, EarlierTable)
		if err != nil {
			left = fmt.Errorf("its rules could not be read to recognize it as the earlier release's own: %w", err)
		} else {
			left = RecognizeEarlier(EarlierTable, listing)
			recognized = left == nil
		}
	}
	if err := runner.Apply(ctx, RenderTeardown(opts)); err != nil {
		return Removal{}, fmt.Errorf("removing the owned table: %w", err)
	}
	if listErr != nil {
		return Removal{Unread: listErr}, nil
	}
	var r Removal
	if slices.Contains(names, owned) {
		r.Removed = append(r.Removed, owned)
	}
	if recognized {
		if err := runner.Apply(ctx, RenderTeardown(Options{Table: EarlierTable})); err != nil {
			left = fmt.Errorf("it is the earlier release's own, but removing it failed: %w", err)
		} else {
			r.Removed = append(r.Removed, EarlierTable)
		}
	}
	r.EarlierLeft = left
	return r, nil
}
