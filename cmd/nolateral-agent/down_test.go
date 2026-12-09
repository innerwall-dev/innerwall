package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/nolateral/nolateral/internal/agent/enforce/nft"
)

// TestDescribeRemoval (K2): the kill switch says which tables it removed,
// the earlier release's table only when the host held it, and says when it
// could not tell.
func TestDescribeRemoval(t *testing.T) {
	owned := nft.DefaultTable
	both := describeRemoval(owned, nft.Removal{Removed: []string{owned, nft.EarlierTable}})
	if !strings.Contains(both, `table "`+owned+`" was deleted`) || !strings.Contains(both, `table "`+nft.EarlierTable+`" was in the kernel and was deleted too`) {
		t.Fatalf("both:\n%s", both)
	}
	ownedOnly := describeRemoval(owned, nft.Removal{Removed: []string{owned}})
	if !strings.Contains(ownedOnly, "was deleted") || strings.Contains(ownedOnly, nft.EarlierTable) {
		t.Fatalf("owned only:\n%s", ownedOnly)
	}
	earlierOnly := describeRemoval(owned, nft.Removal{Removed: []string{nft.EarlierTable}})
	if !strings.Contains(earlierOnly, `table "`+owned+`" was not in the kernel`) || !strings.Contains(earlierOnly, "deleted too") {
		t.Fatalf("earlier only:\n%s", earlierOnly)
	}
	unread := describeRemoval(owned, nft.Removal{Unread: errors.New("nft: not found")})
	if !strings.Contains(unread, "could not be read") || !strings.Contains(unread, nft.EarlierTable) {
		t.Fatalf("unread:\n%s", unread)
	}
}
