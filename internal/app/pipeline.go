package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/michaelnkr808/arbor/internal/agentsview"
	"github.com/michaelnkr808/arbor/internal/common"
	"github.com/michaelnkr808/arbor/internal/gitwork"
	"github.com/michaelnkr808/arbor/internal/inboxview"
	"github.com/michaelnkr808/arbor/internal/pipeline"
	"github.com/michaelnkr808/arbor/internal/ui"
)

// This file is the Pipeline page (:pipeline): each project's work in flight
// as a block diagram, read only.
//
// The idea in plain words: the owner asks "where is each piece of work, and
// does any of it wait on me?" The page answers from facts Arbor already
// reads: which agent sits on which branch (Arbor's records and the crew
// files, via the list), the open pull requests the inbox reads (with their
// head branch and draft flag from the same gh call), and, while the page is
// open, when each branch last had a commit. internal/pipeline turns those
// facts into boards; internal/ui/pipeline_pane.go draws one.
//
// The page never acts on an agent. Its keys move between the pieces of work
// and the projects; Enter closes it and puts the list's cursor on the work's
// agent (nothing typed, nothing shown beside Arbor); o opens the pull
// request in the browser, as the inbox does. Every other key is swallowed and
// says so once.
//
// Reading which branch a folder has checked out and the last commit time
// touch the disk, so they run in a command (pipelineRead), never in a draw;
// the draw uses what the last read found. While the page is open the read
// runs again every pipelineEvery; a commit time is read again at most every
// pipelineCommitEvery per work tree.

// pipelineState is the page's own memory. It is never saved.
type pipelineState struct {
	project string // the project shown
	sel     string // the selected piece of work's id ("" for the first)
	said    bool   // the "only shows" notice was given since the page opened
	// gen changes on every opening and closing: a tick of an older opening
	// does nothing.
	gen     int
	reading bool // a read is running
	done    bool // a read has ended: the branches are known
	// What the reads found: the branch of each folder an agent works in,
	// whether each project's folder is in a git repository, and the last
	// commit time of each work tree (and when it was read).
	branches map[string]pipeBranch
	git      map[string]pipeline.GitState
	commits  map[string]time.Time
	commitAt map[string]time.Time
}

// pipeBranch is the branch a folder has checked out and its work tree's top;
// detached is true for a worktree of its own on a detached HEAD.
type pipeBranch struct {
	branch, top string
	detached    bool
}

// How often the page reads again while open, and how often one work tree's
// last commit is read. A read reads at most pipelineMaxCommits commit times.
const (
	pipelineEvery       = 5 * time.Second
	pipelineCommitEvery = time.Minute
	pipelineMaxCommits  = 40
	pipelineGitTimeout  = 10 * time.Second
)

// The page's messages: a read ended, and the time to read again came.
type (
	pipelineReadMsg struct {
		branches map[string]pipeBranch
		git      map[string]pipeline.GitState
		commits  map[string]time.Time
		readAt   time.Time
	}
	pipelineTickMsg struct{ gen int }
)

// pipelineOpen starts the page on the project the list's cursor is in (the
// first project when it is in none). It reads the branches and starts the
// same pull request read Tab starts (rate limited the same way).
func (m *Model) pipelineOpen() tea.Cmd {
	m.pipe.gen++
	m.pipe.sel, m.pipe.said = "", false
	m.pipe.project = ""
	if p, ok := m.cursorProject(); ok {
		m.pipe.project = p.ID
	}
	return tea.Batch(m.pipelineRead(), m.inboxTick(true))
}

// pipelineClosed runs when the page closes: its ticks stop.
func (m *Model) pipelineClosed() { m.pipe.gen++ }

// pipelineRead reads, in a command, which branch each agent's folder has
// checked out, whether each project's folder is in a git repository, and the
// last commit times that are due. It returns nil while a read runs.
func (m *Model) pipelineRead() tea.Cmd {
	if m.pipe.reading {
		return nil
	}
	m.pipe.reading = true
	projects, agents := m.agents.PipelineFacts()
	var dirs, projectDirs []string
	tops := map[string]bool{}
	for _, a := range agents {
		switch {
		case a.Branch != "" && a.Dir != "":
			tops[a.Dir] = true // a crew worker: its worktree is the top
		case a.Dir != "":
			dirs = append(dirs, a.Dir)
		}
	}
	for _, p := range projects {
		if p.Dir != "" {
			projectDirs = append(projectDirs, p.Dir)
		}
	}
	now := m.oneNow()
	due := map[string]time.Time{}
	for top, at := range m.pipe.commitAt {
		due[top] = at
	}
	commit := m.pipelineCommitReader()
	return func() tea.Msg {
		msg := pipelineReadMsg{branches: map[string]pipeBranch{}, git: map[string]pipeline.GitState{}, commits: map[string]time.Time{}, readAt: now}
		for _, d := range dirs {
			b, top, detached := agentsview.BranchOf(d)
			msg.branches[d] = pipeBranch{branch: common.CleanLine(b, 200), top: top, detached: detached}
			if b != "" && top != "" {
				tops[top] = true
			}
		}
		for _, d := range projectDirs {
			if agentsview.InRepository(d) {
				msg.git[d] = pipeline.GitYes
			} else {
				msg.git[d] = pipeline.GitNo
			}
		}
		n := 0
		for top := range tops {
			if at, ok := due[top]; ok && now.Sub(at) < pipelineCommitEvery {
				continue
			}
			if n >= pipelineMaxCommits {
				break
			}
			n++
			if t, ok := commit(top); ok {
				msg.commits[top] = t
			} else {
				msg.commits[top] = time.Time{} // read, nothing found: not read again before it is due
			}
		}
		return msg
	}
}

// pipelineCommitReader reads one work tree's last commit time with the
// hardened git of internal/gitwork (read only). Tests replace it.
var pipelineCommitTime = func(top string) (time.Time, bool) {
	g, err := gitwork.New(top)
	if err != nil {
		return time.Time{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), pipelineGitTimeout)
	defer cancel()
	t, err := g.LastCommitTime(ctx, top)
	return t, err == nil
}

func (m *Model) pipelineCommitReader() func(string) (time.Time, bool) { return pipelineCommitTime }

// pipelineUpdate takes the page's messages. The bool is false for any other.
func (m *Model) pipelineUpdate(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case pipelineReadMsg:
		p := &m.pipe
		p.reading, p.done = false, true
		p.branches, p.git = msg.branches, msg.git
		if p.commits == nil {
			p.commits, p.commitAt = map[string]time.Time{}, map[string]time.Time{}
		}
		for top, t := range msg.commits {
			p.commits[top] = t
			p.commitAt[top] = msg.readAt
		}
		if m.one.overlay != ovPipeline {
			return nil, true
		}
		gen := p.gen
		return tea.Tick(pipelineEvery, func(time.Time) tea.Msg { return pipelineTickMsg{gen: gen} }), true
	case pipelineTickMsg:
		if msg.gen != m.pipe.gen || m.one.overlay != ovPipeline {
			return nil, true
		}
		return m.pipelineRead(), true
	}
	return nil, false
}

// ---- the facts and the view ----

// pipelineFacts gathers the facts from what Arbor holds: the list's projects
// and agents, the inbox's last pull request read, what the page's reads
// found.
func (m *Model) pipelineFacts() pipeline.Facts {
	projects, agents := m.agents.PipelineFacts()
	res := m.inbox.PRs
	f := pipeline.Facts{Now: m.oneNow(), Reading: !m.pipe.done, Commits: m.pipe.commits}
	switch {
	case res.At.IsZero():
		f.GH.Status = pipeline.GHNotRead
	case res.Note == inboxview.NoteNoGH:
		f.GH.Status = pipeline.GHMissing
	case res.Note == inboxview.NoteNotLogged:
		f.GH.Status = pipeline.GHNotLogged
	case res.Failed:
		f.GH.Status = pipeline.GHUnreachable
	default:
		f.GH.Status, f.GH.Note = pipeline.GHOK, common.CleanLine(res.Note, 200)
	}
	f.GH.ReadAt, f.GH.GoodAt = res.At, m.inbox.PRGoodAt()
	f.GH.Unsure, f.GH.Full = res.Unsure, res.Full
	repoKnown := res.Repos != nil && (f.GH.Status == pipeline.GHOK || f.GH.Status == pipeline.GHUnreachable)
	for _, p := range projects {
		git := pipeline.GitUnknown
		if g, ok := m.pipe.git[p.Dir]; ok {
			git = g
		}
		f.Projects = append(f.Projects, pipeline.Project{
			ID: p.ID, Name: common.CleanLine(p.Name, 60), Lead: common.CleanLine(p.Lead, 40), Git: git,
			Repo: res.Repos[p.ID], RepoKnown: repoKnown,
		})
	}
	for _, a := range agents {
		r := a.Row
		pa := pipeline.Agent{Key: r.Key, ProjectID: r.ProjectID, Name: common.CleanLine(r.Name, 60), Role: "agent"}
		switch {
		case r.Worker:
			pa.Role, pa.LeadKey = "worker", r.LeadKey
		case a.Lead:
			pa.Role = "lead"
		}
		word, _ := oneStateOf(r)
		if r.Worker {
			word = r.State
		}
		pa.Words = common.CleanLine(word, 30)
		switch {
		case a.NeedsYou:
			pa.State = pipeline.StateNeedsYou
		case word == "work" || r.Worker && r.State == "running":
			pa.State = pipeline.StateWorking
		default:
			pa.State = pipeline.StateIdle
		}
		if a.Branch != "" {
			pa.Branch, pa.Top = common.CleanLine(a.Branch, 200), a.Dir
		} else if b, ok := m.pipe.branches[a.Dir]; ok {
			pa.Branch, pa.Top, pa.Detached = b.branch, b.top, b.detached
		}
		f.Agents = append(f.Agents, pa)
	}
	for _, p := range res.PRs {
		f.PRs = append(f.PRs, pipeline.PR{Repo: p.Repo, Number: p.Number, Title: p.Title, URL: p.URL, HeadRef: p.HeadRef, Draft: p.Draft, ProjectID: p.ProjectID, Updated: p.Updated})
	}
	return f
}

// pipelineBoard is the board of the project the page shows, its place among
// the boards and how many there are. ok is false when there is no project.
func (m *Model) pipelineBoard() (b pipeline.Board, index, count int, ok bool) {
	boards := pipeline.Build(m.pipelineFacts())
	if len(boards) == 0 {
		return pipeline.Board{}, 0, 0, false
	}
	at := 0
	for i, bd := range boards {
		if bd.Project.ID == m.pipe.project {
			at = i
		}
	}
	m.pipe.project = boards[at].Project.ID
	b = boards[at]
	if _, found := b.Find(m.pipe.sel); !found {
		m.pipe.sel = ""
		if items := b.Items(); len(items) > 0 {
			m.pipe.sel = items[0].ID
		}
	}
	return b, at + 1, len(boards), true
}

// pipelineText draws the page's text.
func (m *Model) pipelineText(width, height int) string {
	b, _, _, ok := m.pipelineBoard()
	if !ok {
		return ui.PanelDim(" No project to show: add one with :project add PATH.")
	}
	read := ""
	if res := m.inbox.PRs; !res.At.IsZero() && !res.Failed && res.Note != inboxview.NoteNoGH && res.Note != inboxview.NoteNotLogged {
		read = "GitHub read " + pipeline.Ago(m.oneNow(), res.At)
		if pipeline.Age(m.oneNow(), res.At) == "now" {
			read = "GitHub read just now"
		}
	}
	v := ui.PipelineView{Board: b, Selected: m.pipe.sel, Read: read, Now: m.oneNow()}
	return strings.Join(ui.RenderPipeline(v, width, height), "\n")
}

// pipelineTitle is the page's title extra: which project, of how many.
func (m *Model) pipelineTitle() string {
	b, index, count, ok := m.pipelineBoard()
	if !ok {
		return ""
	}
	return ui.PipelineTitle(b.Project.Name, index, count)
}

// ---- the keys ----

// pipelineKey is the page's own keys. Every key that is not one of them does
// nothing here (it says so once): the page never acts on an agent.
func (m *Model) pipelineKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	b, _, _, _ := m.pipelineBoard()
	items := b.Items()
	at := 0
	for i, it := range items {
		if it.ID == m.pipe.sel {
			at = i
		}
	}
	pick := func(i int) {
		if len(items) > 0 {
			m.pipe.sel = items[max(0, min(len(items)-1, i))].ID
		}
	}
	switch msg.String() {
	case "esc":
		m.closeOverlay()
	case "j", "down":
		pick(at + 1)
	case "k", "up":
		pick(at - 1)
	case "g", "home":
		pick(0)
	case "G", "end":
		pick(len(items) - 1)
	case "h", "left":
		m.pipelineBlockStep(b, items, at, -1)
	case "l", "right":
		m.pipelineBlockStep(b, items, at, 1)
	case "[":
		m.pipelineProjectStep(-1)
	case "]":
		m.pipelineProjectStep(1)
	case "enter":
		if len(items) == 0 {
			m.notice = "Nothing to go to: no work in flight in this project"
			return nil, true
		}
		return m.pipelineGo(items[at]), true
	case "o":
		if len(items) == 0 {
			m.notice = "o opens a pull request; this project has no work in flight"
			return nil, true
		}
		return m.pipelineOpenPR(items[at]), true
	default:
		if !m.pipe.said {
			m.pipe.said = true
			m.notice = "Pipeline only shows: ↵ goes to the work's agent on the list"
		}
	}
	return nil, true
}

// pipelineBlockStep moves to the first piece of work of the next (or the
// previous) block that has any, in the order the page lists them.
func (m *Model) pipelineBlockStep(b pipeline.Board, items []pipeline.Item, at, dir int) {
	if len(items) == 0 {
		return
	}
	cur := items[at].Block
	var starts []int // where each block with work starts in items
	for i, it := range items {
		if i == 0 || it.Block != items[i-1].Block {
			starts = append(starts, i)
		}
	}
	for k, s := range starts {
		if items[s].Block != cur {
			continue
		}
		if next := k + dir; next >= 0 && next < len(starts) {
			m.pipe.sel = items[starts[next]].ID
		}
		return
	}
}

// pipelineProjectStep shows the project before or after this one.
func (m *Model) pipelineProjectStep(dir int) {
	boards := pipeline.Build(m.pipelineFacts())
	for i, b := range boards {
		if b.Project.ID == m.pipe.project {
			if j := i + dir; j >= 0 && j < len(boards) {
				m.pipe.project, m.pipe.sel = boards[j].Project.ID, ""
			}
			return
		}
	}
}

// pipelineGo is Enter: the page closes and the list's cursor goes to the
// work's first agent (a crew worker's row is opened under its lead). Nothing
// is typed and nothing is shown beside Arbor.
func (m *Model) pipelineGo(it pipeline.Item) tea.Cmd {
	if len(it.Agents) == 0 {
		m.notice = "Nobody is on " + common.CleanLine(it.Name(), 60) + ": no agent to go to"
		return nil
	}
	a := it.Agents[0]
	m.closeOverlay()
	m.inboxClose()
	if !m.agents.PointAtPipelineAgent(a.Key, a.LeadKey) {
		m.notice = common.CleanLine(a.Name, 60) + " is not on the list any more"
		return nil
	}
	m.one.onPinned = false
	return nil
}

// pipelineOpenPR is o: the work's pull request in the browser, from the
// address gh gave, checked the way the inbox checks it.
func (m *Model) pipelineOpenPR(it pipeline.Item) tea.Cmd {
	if it.PR == nil {
		m.notice = "o opens a pull request; " + common.CleanLine(it.Name(), 60) + " has none"
		return nil
	}
	url, repo, n := it.PR.URL, it.PR.Repo, it.PR.Number
	if !inboxview.PRURLOK(url, repo, n) {
		m.notice = "gh gave no address for that pull request"
		return nil
	}
	open := openInBrowser
	if m.inboxOpener != nil {
		open = m.inboxOpener
	}
	m.notice = "Opening " + common.CleanLine(repo, 60) + "#" + strconv.Itoa(n) + " in the browser"
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), inboxOpenTimeout)
		defer cancel()
		return inboxOpenedMsg{err: open(ctx, url)}
	}
}
