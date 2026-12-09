package nft

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// EarlierTable is the name of the table the product's earlier release
// owned. An agent of this release removes it once its own table is
// installed, and the local kill switch removes it beside the owned table,
// so a host moved to this release is never left with a table nothing
// manages.
const EarlierTable = "innerwall"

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

// RemoveTable deletes the inet table named table if the kernel holds it,
// in one transaction, and reports whether it did. An absent table is not
// an error and nothing is applied. The name must be given: an empty one
// would name the owned table.
func RemoveTable(ctx context.Context, runner Runner, table string) (bool, error) {
	if table == "" {
		return false, errors.New("nft: removing a table needs its name")
	}
	if runner == nil {
		runner = ExecRunner{}
	}
	names, err := runner.Tables(ctx)
	if err != nil {
		return false, err
	}
	if !slices.Contains(names, table) {
		return false, nil
	}
	if err := runner.Apply(ctx, RenderTeardown(Options{Table: table})); err != nil {
		return false, fmt.Errorf("removing the table %s: %w", table, err)
	}
	return true, nil
}
