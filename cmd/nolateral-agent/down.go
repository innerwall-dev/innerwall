package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/nolateral/nolateral/internal/agent/enforce/nft"
	"github.com/nolateral/nolateral/internal/agent/reconcile"
	"github.com/nolateral/nolateral/internal/cli"
)

// runDown is the local kill switch (ADR-0011): it deletes the owned
// nftables table, and the earlier release's table when the host still
// holds one, and nothing else, without the control plane. Root on the
// host outranks the platform, and the command says exactly what it did
// and what happens next.
func runDown(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("nolateral-agent down", flag.ContinueOnError)
	stateDir := fs.String("state-dir", stateDirDefault(), "directory holding the persisted desired state")
	table := fs.String("nft-table", nft.DefaultTable, "name of the owned nftables table")
	if err := cli.Parse(fs, args, 0); err != nil {
		return err
	}
	removal, err := nft.TeardownWithEarlier(ctx, nil, nft.Options{Table: *table})
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "ENFORCEMENT REMOVED FROM THIS HOST.\n")
	fmt.Fprint(os.Stderr, describeRemoval(*table, removal))
	fmt.Fprintf(os.Stderr, "This agent no longer evaluates or drops any inbound connection; every other firewall table on the host is untouched.\n")
	held, err := reconcile.File{Path: reconcile.FilePath(*stateDir, reconcile.HostTarget)}.Load()
	switch {
	case err != nil:
		fmt.Fprintf(os.Stderr, "The persisted desired state could not be read (%v); a running or restarted daemon installs the next snapshot it receives.\n", err)
	case held == nil:
		fmt.Fprintf(os.Stderr, "No persisted desired state is on disk; a running or restarted daemon installs the next snapshot it receives.\n")
	default:
		fmt.Fprintf(os.Stderr, "The persisted desired state (%s mode) stays on disk: the next daemon start installs it again, and a daemon that is still running reinstalls it at its next convergence. Until then a running daemon reports the table gone on its next heartbeat, and the control plane shows enforcement removed on this host. To keep enforcement off, stop the daemon too.\n",
			strings.ToLower(strings.TrimPrefix(held.Desired.Mode.String(), "ENFORCEMENT_MODE_")))
	}
	return nil
}

// describeRemoval says which tables the kill switch removed: the owned
// table, and the earlier release's table when the host still held one.
func describeRemoval(owned string, r nft.Removal) string {
	if r.Unread != nil {
		return fmt.Sprintf("The owned nftables table %q and the earlier release's table %q are deleted; which of them was in the kernel could not be read (%v).\n", owned, nft.EarlierTable, r.Unread)
	}
	var b strings.Builder
	if slices.Contains(r.Removed, owned) {
		fmt.Fprintf(&b, "The owned nftables table %q was deleted.\n", owned)
	} else {
		fmt.Fprintf(&b, "The owned nftables table %q was not in the kernel.\n", owned)
	}
	if owned != nft.EarlierTable && slices.Contains(r.Removed, nft.EarlierTable) {
		fmt.Fprintf(&b, "The earlier release's table %q was in the kernel and was deleted too.\n", nft.EarlierTable)
	}
	return b.String()
}
