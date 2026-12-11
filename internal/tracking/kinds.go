package tracking

import (
	"strings"

	"github.com/michaelnkr808/arbor/internal/programs"
	"github.com/michaelnkr808/arbor/internal/tree"
)

// Which records and listings the one rule binds by their process, asked of
// the programs table (internal/programs Tracking) and nowhere else: every
// place that builds an Index, syncs a project or picks a process to stop
// goes through these (guard_kinds_test.go fails a second, hand-written
// condition). A record of a program Arbor does not know is never bound to
// a process and never claims a Claude Code listing.

// BindsByProcess reports whether n is an agent record the rule binds by its
// process: an agent node of a program tracked by its process (Claude Code,
// and a record saved with no runtime word). A Codex agent follows its row
// key; a record of any other program is not followed at all.
func BindsByProcess(n *tree.Node) bool {
	return n != nil && n.Type == tree.NodeAgent && ListsByProcess(n.AgentRuntime)
}

// ListsByProcess reports whether a listing of an agent of this runtime word
// is one the rule binds by its process (a Claude Code session); any other is
// matched by its row key only.
func ListsByProcess(runtime string) bool {
	return programs.ByRuntime(runtime).Tracking == programs.TrackByProcess
}

// RecordKey is the Agents view's row key of an agent node, "" when it has
// none: the key it lists under now (LiveKey, kept in memory only), else the
// key of its program and id (programs RowKey). A Claude Code agent started
// in tmux and saved before the list showed it has its tmux key as its id
// ("tmux:<name>") and is known by it, as in the run that started it; no
// other program's record is ever known by a "tmux:" key.
func RecordKey(n *tree.Node) string {
	switch k := programs.ByRuntime(n.AgentRuntime); {
	case n.LiveKey != "":
		return n.LiveKey
	case n.Type != tree.NodeAgent || n.ClaudeID == "":
		return ""
	case k.IsClaudeCode() && strings.HasPrefix(n.ClaudeID, "tmux:"):
		return n.ClaudeID
	default:
		return k.RowKey(n.ClaudeID)
	}
}

// FollowsNothing reports whether n is an agent record of a program this
// build can't see alive: one Arbor does not know (the unknown row). Such a
// record is a later Arbor's: the poll, repairStale and the pass after a
// reopen never end, rewrite or remove it, whether its process runs or not.
// Only the person's d forgets it.
func FollowsNothing(n *tree.Node) bool {
	return n != nil && n.Type == tree.NodeAgent && programs.ByRuntime(n.AgentRuntime).Tracking == programs.TrackNone
}
