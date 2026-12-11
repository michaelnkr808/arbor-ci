package scenario

import (
	"strings"
	"testing"
)

// :pipeline shows the project's work as steps: two agents started with c,
// each on its own arbor/ branch with no pull request, are both under
// working; Esc goes back to the list.
func TestPipelineShowsTwoAgentsAtWork(t *testing.T) {
	d, pane := open(t)
	var branches []string
	for range 2 {
		name := startAgent(d, pane)
		a, _, ok := agentIn(d, name)
		if !ok {
			t.Fatalf("no stand-in runs for %s", name)
		}
		branches = append(branches, strings.TrimSpace(d.Git(a.Cwd, "rev-parse", "--abbrev-ref", "HEAD")))
	}
	for _, b := range branches {
		if !strings.HasPrefix(b, "arbor/") {
			t.Fatalf("an agent is on %q, not an arbor/ branch", b)
		}
	}
	d.Keys(pane, ":")
	d.Type(pane, "pipeline")
	d.Keys(pane, "Enter")
	d.WaitScreen(pane, "both branches under working", func(s string) bool {
		return strings.Contains(s, "working · 2") && strings.Contains(s, branches[0]) && strings.Contains(s, branches[1])
	})
	d.Press(pane, "Escape", "the list again", func(s string) bool {
		return onList(s) && !strings.Contains(s, "working · 2")
	})
}
