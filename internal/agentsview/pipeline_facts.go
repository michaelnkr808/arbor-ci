package agentsview

import (
	"path/filepath"
	"strings"

	"github.com/michaelnkr808/arbor/internal/workspace"
)

// This file is what the Pipeline page (internal/app/pipeline.go) reads about
// the agents: every project of the list and its live agents, each with the
// folder it works in and, for a crew worker, the branch Claude Code recorded.
//
// The idea in plain words: the page draws each piece of work in the step it
// is in, and a piece of work is found from the agents that sit on a branch of
// their own. Everything here is read from what the list already holds; the
// one file read (which branch a folder has checked out) is BranchOf, which
// the page calls in a command, never while drawing. Nothing here acts on an
// agent.

// PipelineProject is one project of the list, in list order.
type PipelineProject struct {
	ID, Name string
	Dir      string // the project's folder ("" when unknown)
	Lead     string // the lead's name, "" for none
}

// PipelineAgent is one live agent of a project.
type PipelineAgent struct {
	Row  Row
	Lead bool // the project's lead
	// Dir is the folder the agent works in ("" when unknown); for a crew
	// worker it is its own worktree ("" when it has none).
	Dir string
	// Branch is the branch when it is known without reading a file: a crew
	// worker's worktree branch, as Claude Code recorded it.
	Branch string
	// NeedsYou is the list's own test (Row.NeedsYou), and for a crew worker
	// a BLOCKED report its lead has not handled yet.
	NeedsYou bool
}

// PipelineFacts is every project of the list (not Other, Recent, Personal
// or another machine's) and its live agents: the agents of the list, and
// each lead's workers that have not finished. Folds are ignored.
func (m *State) PipelineFacts() ([]PipelineProject, []PipelineAgent) {
	var projects []PipelineProject
	known := map[string]bool{}
	var agents []PipelineAgent
	for _, r := range m.agentRowsWith(false) {
		if r.Remote != nil || r.ProjectID == "" || r.ProjectID == RecentKey || r.ProjectID == workspace.PersonalID {
			continue
		}
		if r.Head {
			if known[r.ProjectID] {
				continue
			}
			known[r.ProjectID] = true
			name := m.agents.Projects[r.ProjectID].Name
			if name == "" {
				name = r.Name
			}
			projects = append(projects, PipelineProject{ID: r.ProjectID, Name: name, Dir: m.projectFolder(r.ProjectID), Lead: m.LeadOf(r.ProjectID)})
			continue
		}
		if !isAgentRow(r) || r.Worker || r.Dim || strings.HasPrefix(r.Key, "worktree:") {
			continue
		}
		agents = append(agents, PipelineAgent{Row: r, Lead: m.IsLead(r), Dir: m.agentDir(r), NeedsYou: r.NeedsYou()})
		if r.Session == nil {
			continue
		}
		lead := m.agents.Crews[r.Session.ID]
		for _, w := range lead.Workers {
			if workerFinished(w) {
				continue
			}
			wr := m.workerRow(r, w)
			wr.ProjectID = r.ProjectID
			agents = append(agents, PipelineAgent{Row: wr, Dir: w.WorktreePath, Branch: w.WorktreeBranch, NeedsYou: wr.Warn && wr.Rank == RankNeedsYou})
		}
	}
	return projects, agents
}

// BranchOf is the branch the folder dir is in has checked out, and the top of
// that work tree. branch is "" for the main work tree of a repository (the
// project folder itself), a detached HEAD, or a folder in no repository (top
// is "" then too); detached is true for a linked worktree on a detached HEAD
// (a worktree of its own, but on no branch). It reads two small files, never
// runs git, and may be called from any goroutine.
func BranchOf(dir string) (branch, top string, detached bool) {
	if dir == "" || !filepath.IsAbs(dir) {
		return "", "", false
	}
	top, dotgit := workTreeTop(dir)
	if top == "" {
		return "", "", false
	}
	gitdir := linkedWorktreeGitdir(dotgit)
	if gitdir == "" {
		return "", top, false // the main work tree: no branch of its own
	}
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(top, gitdir)
	}
	head := strings.TrimSpace(readSmallFile(filepath.Join(gitdir, "HEAD")))
	if b, ok := strings.CutPrefix(head, "ref: refs/heads/"); ok && b != "" {
		return b, top, false
	}
	return "", top, head != ""
}

// InRepository reports whether dir is in a git work tree. It reads the file
// system only, like BranchOf.
func InRepository(dir string) bool {
	if dir == "" || !filepath.IsAbs(dir) {
		return false
	}
	top, _ := workTreeTop(dir)
	return top != ""
}

// PointAtPipelineAgent puts the list's cursor on the agent with this row key,
// the way PointAtAgent does; for a crew worker (leadKey set) its lead's
// workers line is opened first so the worker has a row. It shows nothing and
// types nothing. It reports whether the cursor is on that row now.
func (m *State) PointAtPipelineAgent(key, leadKey string) bool {
	if leadKey != "" {
		if m.agents.CrewOpen == nil {
			m.agents.CrewOpen = map[string]bool{}
		}
		m.agents.CrewOpen[leadKey] = true
	}
	return m.PointAtAgent(key)
}
