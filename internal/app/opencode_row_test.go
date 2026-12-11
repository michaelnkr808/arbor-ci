package app

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/michaelnkr808/arbor/internal/common"
	"github.com/michaelnkr808/arbor/internal/tree"
)

func openCodePaneLine(session, dir string) string {
	return session + "\t%5\topencode\t" + dir + "\t1700000000\t/usr/bin/env -u A OPENCODE_CONFIG=/h/x.json /opt/bin/opencode --standalone"
}

func nodeOpenCodePaneLine(session, dir string) string {
	return session + "\t%5\tnode\t" + dir + "\t1700000000\t/usr/bin/env -u A \"/Users/x/Library/Application Support/arbor/bin/opencode\" --standalone"
}

func openCodeRecords(m *Model) []*tree.Node {
	var out []*tree.Node
	for _, n := range m.tree.State().Nodes {
		if n.AgentRuntime == "opencode" {
			out = append(out, n)
		}
	}
	return out
}

func openCodeEnv(t *testing.T) *deskEnv {
	e := newDeskEnv(t)
	e.setSessions("oc")
	e.setPanes(openCodePaneLine("oc", e.a.Path))
	e.listing()
	e.poll(t)
	goView(e.m, common.ViewAgents)
	e.m.agents.PointAgentsAt("opencode:oc")
	e.m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	_ = oneScreenText(e.m)
	return e
}

func TestEveryKeyOnARunningOpenCodeRowGivesTheTablesReason(t *testing.T) {
	for key, want := range map[string]string{
		"w": "Arbor doesn't stop OpenCode agents yet; quit it in its pane",
		"d": "Arbor doesn't stop OpenCode agents yet; quit it in its pane",
		"b": "Arbor can't branch OpenCode agents yet",
		"u": "Arbor can't fold OpenCode agents yet",
		"r": "Arbor can't tell when to type into OpenCode agents yet",
		"A": "Arbor can't tell when to type into OpenCode agents yet",
	} {
		e := openCodeEnv(t)
		press(e.m, key)
		if e.m.notice != want {
			t.Errorf("%s: %q, want %q", key, e.m.notice, want)
		}
		for _, name := range []string{"kill-pane", "send-keys", "kill-session", "load-buffer", "paste-buffer", "capture-pane"} {
			if got := e.tmuxCallsNamed(t, name); len(got) != 0 {
				t.Errorf("%s reached the pane: %q", key, got)
			}
		}
	}
}

func TestRestartAndCloseOnAnOpenCodeRowGiveTheTablesReasons(t *testing.T) {
	for c, want := range map[string]string{
		"restart": "No agent can be restarted right now (1 agent skipped, for example oc: Arbor doesn't restart OpenCode agents yet; quit it in its pane)",
		"close":   "Not closed: oc: Arbor doesn't close OpenCode agents yet; quit it in its pane",
	} {
		e := openCodeEnv(t)
		command(e.m, c)
		if e.m.notice != want {
			t.Errorf("%s: %q", c, e.m.notice)
		}
	}
}

func TestAnOpenCodeRecordFollowsItsPaneAndEndsWhenItIsGone(t *testing.T) {
	e := openCodeEnv(t)
	if got := rowNames(e.m); !contains(got, "oc | running") {
		t.Fatalf("rows %v", got)
	}
	for i := 0; i < 4; i++ {
		e.poll(t)
	}
	recs := openCodeRecords(e.m)
	if len(recs) != 1 || recs[0].ClaudeID != "oc" || recs[0].LiveKey != "opencode:oc" || recs[0].Status == tree.StatusKilled {
		t.Fatalf("records %+v", recs)
	}
	e.setPanes()
	e.setSessions()
	for i := 0; i < 8; i++ {
		e.poll(t)
	}
	for _, n := range openCodeRecords(e.m) {
		if n.Status != tree.StatusKilled {
			t.Errorf("a record whose pane is gone still runs: %+v", n)
		}
	}
	if got := rowNames(e.m); contains(got, "oc | running") {
		t.Errorf("rows %v", got)
	}
}

func TestAnOpenCodeAgentThatShowsAsNodeUnderAHomeWithASpaceKeepsItsRecord(t *testing.T) {
	e := newDeskEnv(t)
	e.setSessions("oc")
	e.setPanes(nodeOpenCodePaneLine("oc", e.a.Path))
	e.listing()
	for i := 0; i < 8; i++ {
		e.poll(t)
	}
	if got := rowNames(e.m); !contains(got, "oc | running") {
		t.Fatalf("rows %v", got)
	}
	recs := openCodeRecords(e.m)
	if len(recs) != 1 || recs[0].Status == tree.StatusKilled || recs[0].LiveKey != "opencode:oc" {
		t.Fatalf("records %+v", recs)
	}
	recs[0].Kept = true
	for i := 0; i < 8; i++ {
		e.poll(t)
	}
	if n := openCodeRecords(e.m)[0]; n.Status == tree.StatusKilled {
		t.Errorf("the record ended while its pane lives: %+v", n)
	}
}

func TestTheOneScreenShowsAnOpenCodeRowsWordStateAndWarning(t *testing.T) {
	e := openCodeEnv(t)
	screen := oneScreenText(e.m)
	line := ""
	for _, l := range strings.Split(screen, "\n") {
		if strings.Contains(l, " oc ") || strings.HasSuffix(strings.TrimSpace(l), " oc") {
			line = l
			break
		}
	}
	if !strings.Contains(line, "opencode") || !strings.Contains(line, "running") {
		t.Errorf("the row reads %q:\n%s", line, screen)
	}
	if !strings.Contains(strings.Join(strings.Fields(screen), " "), "OpenCode does not ask before it edits files or runs") {
		t.Errorf("no warning:\n%s", screen)
	}
}

func TestLeadOnAnOpenCodeRowIsRefusedAndWritesNothing(t *testing.T) {
	e := openCodeEnv(t)
	command(e.m, "lead")
	if e.m.notice != "It can't lead: Arbor never types into an OpenCode agent on its own" {
		t.Errorf("notice %q", e.m.notice)
	}
	if p, _, _ := e.m.ws.ProjectByID(e.a.ID); p.Lead != "" {
		t.Errorf("lead %q was saved", p.Lead)
	}
}

func TestAnEndedOpenCodeRecordHasNoRow(t *testing.T) {
	e := openCodeEnv(t)
	recs := openCodeRecords(e.m)
	if len(recs) != 1 {
		t.Fatalf("records %+v", recs)
	}
	recs[0].Kept = true
	e.setPanes()
	e.setSessions()
	for i := 0; i < 8; i++ {
		e.poll(t)
	}
	n := openCodeRecords(e.m)[0]
	if n.Status != tree.StatusKilled {
		t.Fatalf("the record still runs: %+v", n)
	}
	for _, r := range rowNames(e.m) {
		if strings.Contains(r, "oc") {
			t.Errorf("rows %v", rowNames(e.m))
		}
	}
}

func TestTheKeyBarOnAnOpenCodeRowOffersOnlyWhatWorks(t *testing.T) {
	e := openCodeEnv(t)
	screen := oneScreenText(e.m)
	lines := strings.Split(screen, "\n")
	bar := lines[len(lines)-1]
	for _, gone := range []string{"r reply", "b branch", "u fold"} {
		if strings.Contains(bar, gone) {
			t.Errorf("the bar offers %q: %q", gone, bar)
		}
	}
	if !strings.Contains(bar, "↵ open") {
		t.Errorf("bar %q", bar)
	}
}
