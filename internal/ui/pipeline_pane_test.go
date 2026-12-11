package ui

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/michaelnkr808/arbor/internal/pipeline"
)

var pipeNow = time.Date(2026, 3, 4, 15, 0, 0, 0, time.UTC)

func pipeAgo(d time.Duration) time.Time { return pipeNow.Add(-d) }

// pipeFacts is one project with n pieces of work spread over the steps, made
// up: branches with agents, draft and ready pull requests, and work whose
// agent asks the owner something.
func pipeFacts(n int) pipeline.Facts {
	f := pipeline.Facts{
		Projects: []pipeline.Project{{ID: "p1", Name: "arbor", Lead: "boss", Git: pipeline.GitYes, Repo: "o/arbor", RepoKnown: true}},
		GH:       pipeline.GH{Status: pipeline.GHOK, ReadAt: pipeAgo(2 * time.Minute), GoodAt: pipeAgo(2 * time.Minute)},
		Commits:  map[string]time.Time{},
		Now:      pipeNow,
	}
	type work struct {
		branch string
		pr     int
		title  string
		draft  bool
		role   string
		state  pipeline.AgentState
		age    time.Duration
	}
	all := []work{
		{"fix-login-timeout", 0, "", false, "worker", pipeline.StateWorking, 6 * time.Minute},
		{"search-index", 0, "", false, "agent", pipeline.StateIdle, 55 * time.Minute},
		{"docs-typos", 0, "", false, "worker", pipeline.StateWorking, 3 * time.Minute},
		{"palette-docs", 208, "palette docs", true, "worker", pipeline.StateWorking, 15 * time.Minute},
		{"lead-rules", 203, "lead rules section", false, "lead", pipeline.StateIdle, 2 * time.Hour},
		{"sweep-dead-panes", 207, "sweep dead panes", false, "", pipeline.StateIdle, 12 * time.Minute},
		{"diff-notes-scroll", 205, "diff notes scroll", false, "worker", pipeline.StateNeedsYou, time.Hour},
		{"export-retry", 0, "", false, "worker", pipeline.StateWorking, time.Minute},
		{"tmux-crash-repro", 0, "", false, "agent", pipeline.StateIdle, 3 * time.Hour},
		{"theme-contrast", 0, "", false, "worker", pipeline.StateWorking, 20 * time.Minute},
		{"cache-trim", 0, "", false, "worker", pipeline.StateWorking, 9 * time.Minute},
		{"setup-copy", 0, "", false, "agent", pipeline.StateIdle, 40 * time.Minute},
		{"inbox-paging", 210, "inbox paging", true, "agent", pipeline.StateIdle, 70 * time.Minute},
		{"first-run-copy", 204, "first run copy", false, "worker", pipeline.StateWorking, 25 * time.Minute},
	}
	for i, w := range all[:n] {
		top := "/wt/" + w.branch
		if w.role != "" {
			f.Agents = append(f.Agents, pipeline.Agent{Key: "k" + strconv.Itoa(i), ProjectID: "p1", Name: w.role + "-" + strconv.Itoa(i), Role: w.role, State: w.state, Branch: w.branch, Top: top})
			f.Commits[top] = pipeAgo(w.age)
		}
		if w.pr > 0 {
			f.PRs = append(f.PRs, pipeline.PR{Repo: "o/arbor", Number: w.pr, Title: w.title, URL: "https://github.com/o/arbor/pull/" + strconv.Itoa(w.pr),
				HeadRef: w.branch, Draft: w.draft, ProjectID: "p1", Updated: pipeAgo(w.age)})
		}
	}
	return f
}

// pipePage draws the page the way the app does: its title, the box, the text
// inside, and a bottom line.
func pipePage(f pipeline.Facts, sel string, w, h int) string {
	b := pipeline.Build(f)[0]
	if sel == "" {
		if items := b.Items(); len(items) > 0 {
			sel = items[0].ID
		}
	}
	text := strings.Join(RenderPipeline(PipelineView{Board: b, Selected: sel, Read: "GitHub read 2m ago", Now: pipeNow}, w-2, h-4), "\n")
	page := RenderPage("Pipeline", PipelineTitle("arbor", 1, 2), text, w, h-1)
	return ansi.Strip(page) + "\n" + ansi.Truncate(" Esc back  j k move  h l block  [ ] project  ↵ agent  o pull request", w, "")
}

// selectedLeadRules is the id of the lead-rules work.
func selectedLeadRules(f pipeline.Facts) string {
	for _, it := range pipeline.Build(f)[0].Items() {
		if it.Branch == "lead-rules" {
			return it.ID
		}
	}
	return ""
}

func checkPipeGolden(t *testing.T, name, screen string, w, h int) {
	t.Helper()
	lines := strings.Split(screen, "\n")
	if len(lines) != h {
		t.Errorf("%s: %d rows, want %d", name, len(lines), h)
	}
	for i, l := range lines {
		if ansi.StringWidth(l) > w {
			t.Errorf("%s: row %d is %d wide", name, i, ansi.StringWidth(l))
		}
	}
	golden := "testdata/pipeline_" + name + ".txt"
	if os.Getenv("PIPELINE_GOLDEN") != "" {
		if err := os.WriteFile(golden, []byte(screen+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (PIPELINE_GOLDEN=1 writes it)", err)
	}
	if string(want) != screen+"\n" {
		t.Errorf("%s differs from %s:\n%s", name, golden, screen)
	}
}

// The page at the two sizes, with 7 and with 14 pieces of work.
func TestPipelineGoldens(t *testing.T) {
	for _, n := range []int{7, 14} {
		for _, size := range [][2]int{{100, 30}, {80, 24}, {50, 20}, {30, 12}} {
			f := pipeFacts(n)
			name := strconv.Itoa(n) + "_" + strconv.Itoa(size[0]) + "x" + strconv.Itoa(size[1])
			checkPipeGolden(t, name, pipePage(f, selectedLeadRules(f), size[0], size[1]), size[0], size[1])
		}
	}
}

// At every size a "+N more" line stays inside its box, and the work that
// needs you keeps its name (shortened last).
func TestSmallSizesKeepBordersAndNames(t *testing.T) {
	more := regexp.MustCompile(`\+\d+ more`)
	inside := regexp.MustCompile(`[│┆][^│┆]*\+\d+ more[^│┆]*[│┆]`)
	for w := 24; w <= 120; w += 2 {
		for h := 10; h <= 34; h += 2 {
			f := pipeFacts(14)
			screen := pipePage(f, selectedLeadRules(f), w, h)
			for _, l := range strings.Split(screen, "\n") {
				if more.MatchString(l) && !inside.MatchString(l) {
					t.Errorf("%dx%d: a +N more line outside its box: %q", w, h, l)
				}
			}
		}
	}
	f := pipeFacts(14)
	screen := pipePage(f, selectedLeadRules(f), 50, 20)
	if !strings.Contains(screen, "◆#205") {
		t.Errorf("the needs-you work lost its name at 50x20:\n%s", screen)
	}
}

// A full block keeps the selected work in sight and says how many more
// there are.
func TestAFullBlockScrollsToTheSelectedWork(t *testing.T) {
	f := pipeFacts(14)
	var last string
	for _, it := range pipeline.Build(f)[0].Items() {
		if it.Block == pipeline.Working {
			last = it.Name()
		}
	}
	var lastID string
	for _, it := range pipeline.Build(f)[0].Items() {
		if it.Name() == last {
			lastID = it.ID
		}
	}
	screen := pipePage(f, lastID, 80, 24)
	if !strings.Contains(screen, "more") {
		t.Errorf("no +N more line:\n%s", screen)
	}
	if !strings.Contains(screen, "▸") || !strings.Contains(screen, "▸ "+last) {
		t.Errorf("the selected work %q is not in sight:\n%s", last, screen)
	}
}

// Every size gives exactly the rows and columns asked for, small ones too,
// with names that are long or wide.
func TestPipelineFitsEverySize(t *testing.T) {
	f := pipeFacts(14)
	f.Agents[0].Branch = strings.Repeat("長い名前", 30)
	f.Agents[1].Name = strings.Repeat("x", 300)
	for _, size := range [][2]int{{20, 6}, {40, 10}, {60, 16}, {80, 24}, {100, 30}, {160, 45}, {240, 60}} {
		b := pipeline.Build(f)[0]
		lines := RenderPipeline(PipelineView{Board: b, Selected: b.Items()[0].ID, Now: pipeNow}, size[0], size[1])
		if len(lines) != size[1] {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w != size[0] {
				t.Errorf("%v: line %d is %d wide", size, i, w)
			}
		}
	}
}

// A cut explaining line ends in "…" after a whole word.
func TestExplainingLinesAreCutAtAWord(t *testing.T) {
	note := " gh is not logged in (gh auth login); pull requests unknown, so branches with an agent show under working"
	got := clipWords(note, 78)
	if !strings.HasSuffix(got, "…") || strings.HasSuffix(got, " …") || ansi.StringWidth(got) > 78 {
		t.Errorf("cut %q", got)
	}
	if !strings.HasPrefix(note, strings.TrimSuffix(got, "…")+" ") {
		t.Errorf("%q is not cut after a whole word", got)
	}
	if clipWords("short", 78) != "short" || clipWords("abcdefghij", 5) != "abcd…" {
		t.Error("clipWords on a short line or one long word")
	}
	f := pipeFacts(1)
	f.GH = pipeline.GH{Status: pipeline.GHNotLogged}
	s := pipePage(f, "", 80, 24)
	if !strings.Contains(s, "pull requests unknown, so branches…") {
		t.Errorf("the not-logged-in line is not cut with …:\n%s", s)
	}
}

// The strip says a branch's pull request is not known unless a good read
// listed its repository in full.
func TestTheStripSaysNotKnownWhenItIsNot(t *testing.T) {
	for _, c := range []struct {
		gh   pipeline.GH
		want string
	}{
		{pipeline.GH{Status: pipeline.GHOK}, "no open pull request"},
		{pipeline.GH{Status: pipeline.GHMissing}, "whether it has a pull request is not known"},
		{pipeline.GH{Status: pipeline.GHNotLogged}, "whether it has a pull request is not known"},
		{pipeline.GH{Status: pipeline.GHNotRead}, "whether it has a pull request is not known"},
		{pipeline.GH{Status: pipeline.GHOK, Unsure: map[string]bool{"o/arbor": true}}, "whether it has a pull request is not known"},
		{pipeline.GH{Status: pipeline.GHOK, Unsure: map[string]bool{"o/arbor": true}, Full: map[string]bool{"o/arbor": true}}, "whether it has a pull request is not known"},
	} {
		f := pipeFacts(1)
		f.GH = c.gh
		s := pipePage(f, "", 100, 30)
		if !strings.Contains(s, "working: on a branch, "+c.want) && !strings.Contains(s, "working: on a branch; "+c.want) {
			t.Errorf("%+v: the strip does not say %q:\n%s", c.gh, c.want, s)
		}
	}
}

// The honest lines show on the page: not a git repository, nothing in
// flight with agents in the folder, gh missing.
func TestPipelineHonestLinesShow(t *testing.T) {
	f := pipeFacts(0)
	f.Projects[0].Git = pipeline.GitNo
	f.Agents = []pipeline.Agent{{Key: "a", ProjectID: "p1", Name: "a", Role: "agent"}}
	if s := pipePage(f, "", 80, 24); !strings.Contains(s, pipeline.NoteNotGit) || !strings.Contains(s, "1 agent of this project") {
		t.Errorf("no-git page:\n%s", s)
	}
	f = pipeFacts(0)
	f.Projects[0].Lead = ""
	f.Agents = []pipeline.Agent{{Key: "a", ProjectID: "p1", Name: "a", Role: "agent"}}
	f.GH = pipeline.GH{Status: pipeline.GHMissing}
	s := pipePage(f, "", 100, 30)
	for _, want := range []string{"no lead", "gh is not installed", "1 agent works in the project folder itself", pipeline.NoteNothingSeen, "no agent on a branch", "not known"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q on the page:\n%s", want, s)
		}
	}
}
