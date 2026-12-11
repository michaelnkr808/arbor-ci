package tracking

import "github.com/michaelnkr808/arbor/internal/tree"

// StartingRecord is the record a key on a "starting" row goes to: the row of
// an agent Arbor started ("tmux:" and its tmux session) that no poll has
// listed yet. Until a listing binds the record (rule row 5), the record is
// known by that very key (its LiveKey), and it is the only record that can
// be: tmux names are unique on this computer. A record that does not stand
// for a running agent (paused, stopped by a restart, ended by you, ended,
// folded, adopted) is never taken. nil when no record, or more than one, is
// known by the key. This is a match by key, on purpose (agent-tracking.md,
// "Matched by something other than the process"): the row has no process to
// bind by yet.
func StartingRecord(nodes map[string]*tree.Node, key string) *tree.Node {
	if key == "" {
		return nil
	}
	var hit *tree.Node
	for _, n := range nodes {
		if !n.Type.IsAgent() || n.Outside || n.LiveKey != key || n.Paused || n.StoppedByRestart || n.EndedByYou ||
			n.Status == tree.StatusKilled || n.Status == tree.StatusFolded {
			continue
		}
		if hit != nil {
			return nil
		}
		hit = n
	}
	return hit
}

func StartingKeyStays(o, f *tree.Node) bool {
	return o.LiveKey == "tmux:"+o.Process.TmuxSession && f.Process.TmuxSession == o.Process.TmuxSession &&
		f.Process.TmuxPane == o.Process.TmuxPane && claudeOf(o).Same(claudeOf(f))
}
