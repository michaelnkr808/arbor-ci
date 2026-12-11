package scenario

import (
	"strings"
	"syscall"
	"testing"
)

func TestAnEndedAgentWhosePaneStaysReadsDoneAndItsKeysSaySo(t *testing.T) {
	d, pane := open(t)
	name := startAgent(d, pane)
	d.Tmux("set-option", "-w", "-t", "="+name+":", "remain-on-exit", "on")
	a, _, ok := agentIn(d, name)
	if !ok {
		t.Fatalf("no agent runs in %s\n%s", name, d.Dump())
	}
	if err := syscall.Kill(a.PID, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	d.Wait("its pane to stay with its program ended", Timeout, func() bool {
		return strings.Contains(d.Tmux("list-panes", "-t", "="+name+":", "-F", "#{pane_dead}"), "1")
	})
	row := waitRow(d, pane, name, "done")
	if strings.Contains(row, "asks") || strings.Contains(row, "term") {
		t.Fatalf("the row of the ended agent: %q\n%s", row, d.Dump())
	}
	for _, key := range []string{"d", "w"} {
		act(d, pane, name, key, key+"'s answer that it ended", func(s string) bool {
			return strings.Contains(bottomLine(s), name+" has ended and its pane is still open (close it with :sweep or in tmux)")
		})
	}
}
