package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/nolateral/nolateral/internal/agent/enforce/nft"
)

// TestDescribeRemoval (K2): the kill switch says which tables it removed,
// the earlier release's table only when the host held it as that
// release's own, says in one line when a table of that name was left and
// why, and says when it could not tell.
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
	if !strings.Contains(unread, "is deleted") || !strings.Contains(unread, "could not be read") || !strings.Contains(unread, `"`+nft.EarlierTable+`", if there is one, was left in place`) {
		t.Fatalf("unread:\n%s", unread)
	}
	left := describeRemoval(owned, nft.Removal{Removed: []string{owned}, EarlierLeft: fmt.Errorf("%w: it holds no chain", nft.ErrNotEarlier)})
	lines := strings.Split(strings.TrimSpace(left), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `table "`+owned+`" was deleted`) ||
		!strings.Contains(lines[1], `table "`+nft.EarlierTable+`" was left in place`) ||
		!strings.Contains(lines[1], "does not recognize it as the earlier release's own: it holds no chain") ||
		strings.Contains(left, "deleted too") {
		t.Fatalf("left:\n%s", left)
	}
}
