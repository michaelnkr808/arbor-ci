package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/michaelnkr808/arbor/internal/crew"
	"github.com/michaelnkr808/arbor/internal/inboxview"
	"github.com/michaelnkr808/arbor/internal/ui"
)

// pipeScene is the key scene with work in flight: the lead bg-one's first
// worker runs in a worktree of its own on arbor/first, which has a draft pull
// request, and a second pull request (#9, ready for review) has nobody on
// it. The page is open.
func pipeScene(t *testing.T) *keyScene {
	t.Helper()
	sc := oneSceneKeys(t, 120, 34)
	m := sc.m
	lead := m.agents.Inner().Crews["ag000001"]
	lead.Workers = append([]crew.Worker(nil), lead.Workers...)
	lead.Workers[0].WorktreePath = t.TempDir()
	lead.Workers[0].WorktreeBranch = "arbor/first"
	m.agents.Inner().Crews["ag000001"] = lead
	feed(m, command(m, "pipeline"))
	pipeFakePRs(m, sc.a.ID)
	m.View()
	if m.one.overlay != ovPipeline {
		t.Fatalf(":pipeline did not open the page (notice %q)", m.notice)
	}
	return sc
}

// pipeFakePRs puts a pull request read in place, as the inbox's read leaves
// it.
func pipeFakePRs(m *Model, projectID string) {
	now := m.oneNow()
	m.inbox.PRs = inboxview.PRResult{At: now, Repos: map[string]string{projectID: "o/web"}, PRs: []inboxview.PR{
		{Repo: "o/web", Number: 7, Title: "first things", URL: "https://github.com/o/web/pull/7", HeadRef: "arbor/first", Draft: true, ProjectID: projectID, Updated: now.Add(-time.Hour)},
		{Repo: "o/web", Number: 9, Title: "the inbox", URL: "https://github.com/o/web/pull/9", HeadRef: "fix-x", ProjectID: projectID, Updated: now.Add(-2 * time.Hour)},
	}}
}

// pipeSelect selects the piece of work whose name starts with name.
func pipeSelect(t *testing.T, m *Model, name string) {
	t.Helper()
	b, _, _, _ := m.pipelineBoard()
	for _, it := range b.Items() {
		if strings.HasPrefix(it.Name(), name) {
			m.pipe.sel = it.ID
			return
		}
	}
	t.Fatalf("no %q on the board", name)
}

// The page opens on the cursor's project and shows each piece of work in
// its step, the agents in the project folder counted, and its own keys in
// the bottom line.
func TestPipelinePageShowsTheWork(t *testing.T) {
	m := pipeScene(t).m
	s := oneScreenText(m)
	for _, want := range []string{"Pipeline", "draft · 1", "#7 first things", "ready for review · 1", "#9 the inbox",
		"no agent on a branch", "agents work in the project folder itself", "↵ agent", "o pull request"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q on the page:\n%s", want, s)
		}
	}
	pipeSelect(t, m, "#7")
	if s := oneScreenText(m); !strings.Contains(s, "branch arbor/first, linked to #7 by its name") || !strings.Contains(s, "worker") {
		t.Errorf("the strip does not say what the work is:\n%s", s)
	}
	press(m, "esc")
	if m.one.overlay != ovNone || strings.Contains(oneScreenText(m), "#7 first things") {
		t.Errorf("Esc did not go back to the list: overlay %q", m.one.overlay.name())
	}
}

// Opening the page reads the pull requests exactly as Tab does: the same gh
// calls, no other.
func TestPipelineAddsNoGitHubCall(t *testing.T) {
	calls := func(open func(m *Model) tea.Cmd) []string {
		sc := oneSceneKeys(t, 120, 30)
		m := sc.m
		var mu sync.Mutex
		var got []string
		m.inboxPoller = &inboxview.Poller{
			LookPath: func(string) (string, error) { return "/fake/gh", nil },
			RepoOf:   func(context.Context, string) string { return "o/web" },
			FolderIn: func(context.Context, string) (string, bool) { return ".", true },
			Run: func(_ context.Context, _, _ string, args ...string) ([]byte, error) {
				mu.Lock()
				got = append(got, strings.Join(args, " "))
				mu.Unlock()
				if args[0] == "auth" {
					return nil, nil
				}
				return []byte("[]"), nil
			},
		}
		feed(m, open(m))
		mu.Lock()
		defer mu.Unlock()
		return got
	}
	tab := calls(func(m *Model) tea.Cmd { return pressCmd(m, "tab") })
	page := calls(func(m *Model) tea.Cmd { return command(m, "pipeline") })
	if len(tab) == 0 || strings.Join(page, "\n") != strings.Join(tab, "\n") {
		t.Errorf("the page's gh calls differ from Tab's:\npage %q\ntab  %q", page, tab)
	}
}

// pipeKeys are the page's own keys and the ones it hands on.
var pipeKeys = map[string]bool{
	"esc": true, "j": true, "k": true, "up": true, "down": true, "h": true, "l": true, "left": true, "right": true,
	"g": true, "G": true, "home": true, "end": true, "[": true, "]": true, "enter": true, "o": true,
	":": true, "?": true, ",": true,
	// The documented exceptions: W and the backtick leave the page and do
	// what they do on the list, as on every page (see
	// TestPipelineWAndBacktickLeaveThePage).
	nextUpKey: true, flipKey: true,
}

// W and the backtick are the two keys the page hands on, as every page does:
// they close it, and what they then do is what they do on the list. The page
// itself has acted on no agent when they arrive.
func TestPipelineWAndBacktickLeaveThePage(t *testing.T) {
	for _, key := range []string{nextUpKey, flipKey} {
		sc := pipeScene(t)
		m := sc.m
		tmux := len(sc.tmuxCalls(t))
		if cmd, ok := m.oneOverlayKey(keyOf(key)); cmd != nil || ok {
			t.Errorf("%q: the page kept it (ok %v) or acted (cmd %v)", key, ok, cmd != nil)
		}
		if m.one.overlay != ovNone || len(sc.tmuxCalls(t)) != tmux {
			t.Errorf("%q: the page did not close cleanly: overlay %q", key, m.one.overlay.name())
		}
	}
}

// Every key that acts on an agent on the list, and every letter and digit,
// does nothing on the page: nothing is sent to tmux, no command runs, the
// list's cursor, rows and the agent beside Arbor stay, and the page stays
// open on the same work.
func TestPipelineKeysActOnNoAgent(t *testing.T) {
	sc := pipeScene(t)
	m := sc.m
	pipeSelect(t, m, "#7")
	var all []string
	for _, view := range []string{ui.KeyAgents, ui.KeyOne} {
		for _, k := range ui.KeysOf(view) {
			all = append(all, k.Keys...)
		}
	}
	for _, r := range "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-=+*!/\\@#$%^&()~ " {
		all = append(all, string(r))
	}
	all = append(all, "tab", "ctrl+b", "pgup", "pgdown", "shift+up")
	type state struct {
		cursor, sel, project string
		rows, tmux           int
		shown                bool
	}
	now := func() state {
		row, _ := m.agents.CursorRow()
		return state{row.Key, m.pipe.sel, m.pipe.project, len(m.agents.AgentRows()), len(sc.tmuxCalls(t)), m.agents.IsShown()}
	}
	checked, said := 0, 0
	for _, key := range all {
		if pipeKeys[key] {
			continue
		}
		before := now()
		_, cmd := m.Update(keyOf(key))
		m.View()
		checked++
		if strings.Contains(m.notice, "Pipeline only shows") {
			said++
		}
		if cmd != nil {
			t.Errorf("%q started a command on the page", key)
		}
		if m.one.overlay != ovPipeline {
			t.Fatalf("%q closed the page (overlay %q)", key, m.one.overlay.name())
		}
		if after := now(); after != before {
			t.Errorf("%q changed something: %+v, was %+v", key, after, before)
		}
	}
	if checked < 80 {
		t.Errorf("only %d keys pressed", checked)
	}
	if said == 0 {
		t.Error("the page never said it only shows")
	}
}

// Enter puts the list's cursor on the work's agent (a worker's row is opened
// under its lead) and shows or types nothing; on work nobody is on it says
// so and stays.
func TestPipelineEnterGoesToTheAgent(t *testing.T) {
	sc := pipeScene(t)
	m := sc.m
	pipeSelect(t, m, "#9")
	press(m, "enter")
	if m.one.overlay != ovPipeline || !strings.Contains(m.notice, "Nobody is on #9") {
		t.Errorf("Enter on work nobody is on: overlay %q, notice %q", m.one.overlay.name(), m.notice)
	}
	tmux := len(sc.tmuxCalls(t))
	pipeSelect(t, m, "#7")
	cmd := pressCmd(m, "enter")
	row, _ := m.agents.CursorRow()
	if m.one.overlay != ovNone || row.Key != "worker:ag000001:w1" {
		t.Errorf("Enter: overlay %q, cursor on %q", m.one.overlay.name(), row.Key)
	}
	if cmd != nil || m.agents.IsShown() || len(sc.tmuxCalls(t)) != tmux {
		t.Errorf("Enter did more than move the cursor: cmd %v, shown %v", cmd != nil, m.agents.IsShown())
	}
}

// o opens the selected work's pull request in the browser.
func TestPipelineOOpensThePullRequest(t *testing.T) {
	m := pipeScene(t).m
	var opened []string
	m.inboxOpener = func(_ context.Context, url string) error {
		opened = append(opened, url)
		return nil
	}
	pipeSelect(t, m, "#9")
	feed(m, pressCmd(m, "o"))
	if len(opened) != 1 || opened[0] != "https://github.com/o/web/pull/9" {
		t.Errorf("opened %q (notice %q)", opened, m.notice)
	}
}

// j, k, h, l and g, G move between the pieces of work.
func TestPipelineMoves(t *testing.T) {
	m := pipeScene(t).m
	b, _, _, _ := m.pipelineBoard()
	items := b.Items()
	if len(items) != 2 {
		t.Fatalf("items %d", len(items))
	}
	press(m, "g")
	first := m.pipe.sel
	press(m, "j")
	if m.pipe.sel == first || m.pipe.sel != items[1].ID {
		t.Errorf("j did not move")
	}
	press(m, "h")
	if m.pipe.sel != first {
		t.Errorf("h did not go to the step before")
	}
	press(m, "G")
	if m.pipe.sel != items[1].ID {
		t.Errorf("G did not go to the last")
	}
}

// The page reads again while it is open and stops when it closes.
func TestPipelineReadsAgainOnlyWhileOpen(t *testing.T) {
	m := pipeScene(t).m
	gen := m.pipe.gen
	if cmd, _ := m.pipelineUpdate(pipelineTickMsg{gen: gen}); cmd == nil {
		t.Error("a tick of the open page read nothing")
	}
	m.pipe.reading = false
	press(m, "esc")
	if cmd, _ := m.pipelineUpdate(pipelineTickMsg{gen: gen}); cmd != nil {
		t.Error("a tick after the page closed read again")
	}
}
