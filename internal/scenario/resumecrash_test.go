package scenario

import (
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/michaelnkr808/arbor/internal/workspace"
)

// Arbor dies in the moment between starting a paused lead again and writing
// that it runs. The next Arbor finds the lead's record paused while its
// conversation runs: w on the paused row starts nothing, and says the agent
// is already back (its other row is it). Following that, the lead runs
// once, as itself, and stays the lead.
func TestACrashMidResumeAndTheAdvice(t *testing.T) {
	d, one := open(t)
	lead, proj := makeLead(d, one)
	reply(d, one, lead, "first message for "+lead)
	old, _, _ := agentIn(d, lead)
	act(d, one, lead, "w", "the pause question", func(s string) bool { return strings.Contains(s, "Pause "+lead+"?") })
	confirm(d, one, "Pause "+lead+"?")
	waitRow(d, one, lead, "paused")
	arbor := 0
	for _, p := range d.Panes() {
		if p.ID == one {
			arbor = p.PID
		}
	}
	selectRow(d, one, lead)
	d.Keys(one, "w")
	d.Wait(lead+" to start again", Timeout, func() bool {
		a, _, ok := agentIn(d, lead)
		return ok && a.PID != old.PID && a.SessionID == old.SessionID
	})
	_ = syscall.Kill(arbor, syscall.SIGKILL) // before its answer is written

	two := d.StartArbor("again")
	toList(d, two)
	waitRow(d, two, lead, "paused")
	d.WaitScreen(two, "its other row (the process, adopted)", func(s string) bool { return strings.Count(s, lead+" ◆") == 2 })
	selectRow(d, two, lead)
	d.Keys(two, "w")
	d.WaitText(two, "it is already back: its other row is it")
	time.Sleep(4 * time.Second) // a few polls: nothing else starts
	noCopies(d, lead)
	if p, ok, err := workspace.Open(d.ArborHome).ProjectByID(proj.ID); err != nil || !ok || p.Lead != lead {
		t.Errorf("the project's lead is %q, want %s (err %v)", p.Lead, lead, err)
	}
}
