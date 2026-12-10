package nft

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// EarlierTable is the name of the inet table the product's earlier
// release owned. An agent of this release removes a table of that name
// once its own table is installed, and the local kill switch removes it
// beside the owned table, but only when RecognizeEarlier finds it to be
// that release's own: a table of the same name that other software
// created is never touched (ADR-0003, ADR-0025 decision 3).
const EarlierTable = "innerwall"

// What the earlier release wrote into its table, fixed here because they
// are history: they do not follow this release's renderer.
const (
	// earlierInbound and earlierObserve are the earlier release's two
	// base chains: inbound for a simulated or enforced table, observe for
	// a visibility table.
	earlierInbound = "inbound"
	earlierObserve = "observe"
	// earlierComment begins the comment on every rule the earlier release
	// wrote with one.
	earlierComment = "innerwall "
)

// earlierHooks are the declaration of the earlier release's base chain as
// nft prints it: the symbolic priority current nft prints, and the
// numeric one older nft prints for the same value.
var earlierHooks = []string{
	"type filter hook input priority filter + 10; policy accept;",
	"type filter hook input priority 10; policy accept;",
}

// earlierUncommented are the two rules the earlier release wrote, ahead
// of every commented rule in its inbound chain, without a comment.
var earlierUncommented = []string{
	`iif "lo" accept`,
	`ct state established,related accept`,
}

// earlierSetName is how the earlier release named every set: one per
// rule and address family.
var earlierSetName = regexp.MustCompile(`^r_[A-Za-z0-9_]+_v[46]$`)

// ErrNotEarlier marks a table of the earlier release's name that
// RecognizeEarlier does not find to be that release's own.
var ErrNotEarlier = errors.New("this agent does not recognize it as the earlier release's own")

func notEarlier(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrNotEarlier}, a...)...)
}

// RecognizeEarlier decides whether listing, the kernel's listing of the
// inet table named table as `nft list table inet <table>` prints it, is
// a table the earlier release of this agent wrote. It returns nil when
// it is, and otherwise an error wrapping ErrNotEarlier that says why.
//
// The table is the earlier release's own when all of these hold:
//
//   - it holds sets and chains and nothing else (no map, flowtable,
//     stateful object, table flag or table comment);
//   - every set is named r_<letters, digits, underscores>_v4 or _v6;
//   - it holds exactly one chain, named inbound or observe, declared
//     `type filter hook input priority filter + 10; policy accept;`
//     (or with the numeric priority 10, as older nft prints it), and a
//     table whose chain is observe holds no set;
//   - every rule in that chain carries a comment that begins
//     "innerwall ", except that the inbound chain may also hold the two
//     rules `iif "lo" accept` and `ct state established,related
//     accept`, which that release wrote without one;
//   - at least one rule carries that comment.
//
// Every table that release wrote passes: a visibility table (the observe
// chain and its one commented rule), and a simulated or enforced table
// with any number of rules, with or without peers (the inbound chain,
// the two uncommented rules, two commented rules per rule and address
// family, and a commented terminal rule). None of it depends on a host's
// policy. A table that is empty, holds a rule without the comment beside
// the two above, or holds anything that release never wrote, does not
// pass, and neither does a listing that is not of the named table. The
// first release's visibility table was empty; such a table drops
// nothing, and it is left in place like any table this cannot recognize.
func RecognizeEarlier(table, listing string) error {
	var lines []string
	for _, line := range strings.Split(listing, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) < 2 || lines[0] != "table inet "+table+" {" || lines[len(lines)-1] != "}" {
		return notEarlier("the listing is not of the inet table %s", table)
	}
	body := lines[1 : len(lines)-1]
	var chain string
	sets, commented := 0, 0
	for i := 0; i < len(body); {
		f := strings.Fields(body[i])
		if len(f) != 3 || f[2] != "{" || (f[0] != "set" && f[0] != "chain") {
			return notEarlier("it holds %q, which the earlier release never wrote", body[i])
		}
		end, err := blockEnd(body, i)
		if err != nil {
			return err
		}
		inner := body[i+1 : end]
		i = end + 1
		if f[0] == "set" {
			if !earlierSetName.MatchString(f[1]) {
				return notEarlier("it holds the set %q, a name the earlier release never gave a set", f[1])
			}
			sets++
			continue
		}
		if f[1] != earlierInbound && f[1] != earlierObserve {
			return notEarlier("it holds the chain %q, a name the earlier release never gave a chain", f[1])
		}
		if chain != "" {
			return notEarlier("it holds more than one chain")
		}
		chain = f[1]
		if len(inner) == 0 || !slices.Contains(earlierHooks, inner[0]) {
			return notEarlier("its chain %q is not declared as the earlier release declared its chain", chain)
		}
		for _, rule := range inner[1:] {
			switch {
			case hasEarlierComment(rule):
				commented++
			case chain == earlierInbound && slices.Contains(earlierUncommented, rule):
			default:
				return notEarlier("its chain %q holds a rule the earlier release did not write: %s", chain, rule)
			}
		}
	}
	switch {
	case chain == "":
		return notEarlier("it holds no chain")
	case chain == earlierObserve && sets > 0:
		return notEarlier("it holds sets beside the chain %q", chain)
	case commented == 0:
		return notEarlier("no rule in it carries the earlier release's comment")
	}
	return nil
}

// hasEarlierComment reports whether rule, as nft prints it, ends in a
// comment that begins earlierComment, after a statement of its own.
func hasEarlierComment(rule string) bool {
	const key = ` comment "`
	i := strings.LastIndex(rule, key)
	if i <= 0 || !strings.HasSuffix(rule, `"`) {
		return false
	}
	text := rule[i+len(key) : len(rule)-1]
	return strings.HasPrefix(text, earlierComment) && !strings.Contains(text, `"`)
}

// blockEnd returns the index of the line that closes the block lines[start]
// opens, counting braces outside quoted strings.
func blockEnd(lines []string, start int) (int, error) {
	depth := 0
	for j := start; j < len(lines); j++ {
		quoted := false
		for _, c := range lines[j] {
			switch {
			case c == '"':
				quoted = !quoted
			case quoted:
			case c == '{':
				depth++
			case c == '}':
				depth--
			}
		}
		if depth == 0 {
			return j, nil
		}
		if depth < 0 {
			break
		}
	}
	return 0, notEarlier("its blocks do not close as nft prints them")
}

// Earlier is what RemoveEarlierTable found and did.
type Earlier struct {
	// Present says the kernel held an inet table of the earlier name.
	Present bool
	// Removed says that table was the earlier release's own and is gone.
	Removed bool
	// Left is why a table of that name is in the kernel and was left in
	// place: it wraps ErrNotEarlier. Nil when there is none or it was
	// removed.
	Left error
}

// RemoveEarlierTable removes the inet table named table, in one
// transaction, when the kernel holds it and RecognizeEarlier finds it to
// be the earlier release's own. An absent table is not an error and
// nothing is applied. A table of that name that is not recognized is
// left in place and Left says why. A failure to list the tables or the
// table removes nothing and is returned, as is a failed removal: nothing
// is ever removed on uncertainty. The name must be given: an empty one
// would name the owned table.
func RemoveEarlierTable(ctx context.Context, runner Runner, table string) (Earlier, error) {
	if table == "" {
		return Earlier{}, errors.New("nft: removing the earlier table needs its name")
	}
	if runner == nil {
		runner = ExecRunner{}
	}
	names, err := runner.Tables(ctx)
	if err != nil {
		return Earlier{}, err
	}
	if !slices.Contains(names, table) {
		return Earlier{}, nil
	}
	listing, err := runner.List(ctx, table)
	if err != nil {
		return Earlier{Present: true}, err
	}
	if err := RecognizeEarlier(table, listing); err != nil {
		return Earlier{Present: true, Left: err}, nil
	}
	if err := runner.Apply(ctx, RenderTeardown(Options{Table: table})); err != nil {
		return Earlier{Present: true}, fmt.Errorf("removing the table %s: %w", table, err)
	}
	return Earlier{Present: true, Removed: true}, nil
}
