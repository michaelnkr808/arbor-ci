package ui

import (
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/michaelnkr808/arbor/internal/pipeline"
)

// This file draws the Pipeline page: one project's work as a block diagram.
//
// The idea in plain words: each step is a box, the boxes of the main flow sit
// in a row joined by arrows, a side path (work that waits on you) is a dashed
// box under them with a dashed arrow from each box its work came from, and
// every piece of work is a short line inside the box it is in. A strip at the
// bottom says everything about the selected piece of work. The drawing knows
// nothing about which steps there are: it draws the blocks and arrows of the
// board it is given (internal/pipeline), so a later slice's own steps need no
// change here. The layout is computed: the main row shares the width, the
// side row sits under it, the boxes are as tall as the fullest one needs (or
// as the window allows, then a box says "+N more" and scrolls to keep the
// selected work in sight).

// PipelineView is what the page draws.
type PipelineView struct {
	Board    pipeline.Board
	Selected string // the selected item's id ("" for none)
	Read     string // how old the pull requests are ("GitHub read 2m ago"); "" for nothing to say
	Now      time.Time
}

// PipelineTitle is the page's title extra: which project, of how many.
func PipelineTitle(name string, index, count int) string {
	if count <= 1 {
		return name
	}
	return "project " + strconv.Itoa(index) + " of " + strconv.Itoa(count) + ": " + name
}

// pipeCls is a cell's colour.
type pipeCls int

const (
	pcText pipeCls = iota
	pcDim
	pcBorder
	pcAccent
	pcNeeds
	pcWorking
	pcHead
	pcSel
)

type pipeCell struct {
	r    rune
	cont bool // the second column of a wide rune
	cls  pipeCls
}

type pipeCanvas struct {
	w, h  int
	cells [][]pipeCell
}

func newPipeCanvas(w, h int) *pipeCanvas {
	c := &pipeCanvas{w: w, h: h, cells: make([][]pipeCell, h)}
	for i := range c.cells {
		row := make([]pipeCell, w)
		for j := range row {
			row[j] = pipeCell{r: ' ', cls: pcText}
		}
		c.cells[i] = row
	}
	return c
}

// put writes s at row, col in one colour, clipped to the canvas; a wide rune
// that does not fit whole is left out. It returns the column after the text.
func (c *pipeCanvas) put(row, col int, s string, cls pipeCls) int {
	if row < 0 || row >= c.h {
		return col
	}
	for _, r := range s {
		rw := ansi.StringWidth(string(r))
		if rw <= 0 {
			continue
		}
		if col < 0 {
			col += rw
			continue
		}
		if col+rw > c.w {
			break
		}
		c.cells[row][col] = pipeCell{r: r, cls: cls}
		for k := 1; k < rw; k++ {
			c.cells[row][col+k] = pipeCell{cont: true, cls: cls}
		}
		col += rw
	}
	return col
}

// blank reports whether a run of cells holds nothing yet.
func (c *pipeCanvas) blank(row, col, n int) bool {
	if row < 0 || row >= c.h || col < 0 || col+n > c.w {
		return false
	}
	for k := 0; k < n; k++ {
		if cell := c.cells[row][col+k]; cell.r != ' ' || cell.cont {
			return false
		}
	}
	return true
}

func pipeStyle(cls pipeCls) lipgloss.Style {
	switch cls {
	case pcDim:
		return ThemeOn(ThemeDim)
	case pcBorder:
		return ThemeOn(ThemeBorder)
	case pcAccent:
		return ThemeOn(ThemeAccent)
	case pcNeeds:
		return ThemeOn(ThemeNeeds)
	case pcWorking:
		return ThemeOn(ThemeWorking)
	case pcHead:
		return ThemeOn(ThemeText).Bold(true)
	case pcSel:
		return ThemeOn(ThemeAccent).Bold(true)
	case pcText:
	}
	return ThemeOn(ThemeText)
}

// lines renders the canvas, one styled line per row, each exactly w wide.
func (c *pipeCanvas) lines() []string {
	out := make([]string, c.h)
	for i, row := range c.cells {
		var b strings.Builder
		var run strings.Builder
		cur := pcText
		flush := func() {
			if run.Len() > 0 {
				b.WriteString(pipeStyle(cur).Render(run.String()))
				run.Reset()
			}
		}
		for _, cell := range row {
			if cell.cont {
				continue
			}
			if cell.cls != cur {
				flush()
				cur = cell.cls
			}
			run.WriteRune(cell.r)
		}
		flush()
		out[i] = b.String()
	}
	return out
}

// box draws a box's border with its title set in the top edge.
func (c *pipeCanvas) box(row, col, w, h int, title string, dashed bool, cls pipeCls) {
	if w < 2 || h < 2 {
		return
	}
	hz, vt := "─", "│"
	if dashed {
		hz, vt = "┄", "┆"
	}
	c.put(row, col, "╭", cls)
	next := col + 1
	if title != "" && w > 4 {
		t := " " + ansi.Truncate(title, w-4, "…") + " "
		next = c.put(row, next, t, pcHead)
	}
	c.put(row, next, strings.Repeat(hz, max(0, col+w-1-next)), cls)
	c.put(row, col+w-1, "╮", cls)
	for r := row + 1; r < row+h-1; r++ {
		c.put(r, col, vt, cls)
		c.put(r, col+w-1, vt, cls)
	}
	c.put(row+h-1, col, "╰"+strings.Repeat(hz, w-2)+"╯", cls)
}

// markCls is the colour of an item's mark.
func markCls(mark string) pipeCls {
	switch mark {
	case "◆":
		return pcNeeds
	case "●":
		return pcWorking
	}
	return pcDim
}

// RenderPipeline draws the page's text: exactly height lines of width
// columns.
func RenderPipeline(v PipelineView, width, height int) []string {
	width, height = max(1, width), max(1, height)
	c := newPipeCanvas(width, height)
	b := v.Board
	wide := width >= 96
	// The heading: the project, its lead, whose steps these are; how old
	// the pull requests are on the right.
	head := " " + b.Project.Name + " · "
	if b.Project.Lead != "" {
		head += "lead " + b.Project.Lead
	} else {
		head += "no lead"
	}
	head += " · Arbor's steps"
	if wide {
		head += ", from branches and pull requests"
	}
	right := v.Read
	if right != "" {
		right += " "
	}
	c.put(0, 0, clipWords(head, max(1, width-ansi.StringWidth(right)-1)), pcHead)
	if right != "" && ansi.StringWidth(head)+ansi.StringWidth(right)+1 <= width {
		c.put(0, width-ansi.StringWidth(right), right, pcDim)
	}
	if b.NoGit {
		row := 2
		for _, n := range b.Notes {
			c.put(row, 0, clipWords(" "+n, width), pcText)
			row++
		}
		if b.Agents > 0 {
			c.put(row, 0, clipWords(" "+plural(b.Agents, "agent")+" of this project, none of them on a branch", width), pcDim)
		}
		return c.lines()
	}
	var mains, sides []pipeline.BlockItems
	for _, bl := range b.Blocks {
		if bl.Block.Place == pipeline.Main {
			mains = append(mains, bl)
		} else {
			sides = append(sides, bl)
		}
	}
	selected, haveSel := b.Find(v.Selected)
	// The rows below the diagram: a rule, the strip, the legend.
	stripH := 2
	if height >= 26 && wide {
		stripH = 3
	}
	if height < 16 {
		stripH = 1
	}
	top := 2
	if height < 18 {
		top = 1
	}
	sideRows := 0
	sideCap := 1
	if height >= 26 {
		sideCap = 2
	}
	for _, s := range sides {
		sideRows = max(sideRows, min(sideCap, max(1, len(s.Items))))
	}
	sideH := 0
	if len(sides) > 0 {
		sideH = 2 + sideRows + 2 // the connectors, the border, the items
	}
	notes := b.Notes
	fixed := top + 2 + sideH + 1 + stripH + 1
	room := height - fixed - len(notes)
	for room < 1 && len(notes) > 0 {
		notes = notes[:len(notes)-1]
		room = height - fixed - len(notes)
	}
	room = max(1, room)
	// The main row shares the width; any spare column goes to the first
	// boxes.
	const margin, gap = 1, 4
	n := max(1, len(mains))
	pos := make([]int, len(mains))
	blkW := make([]int, len(mains))
	each := (width - 2*margin - (n-1)*gap) / n
	spare := width - 2*margin - (n-1)*gap - each*n
	col := margin
	for i := range mains {
		blkW[i] = each
		if i < spare {
			blkW[i]++
		}
		pos[i] = col
		col += blkW[i] + gap
	}
	most := 1
	for _, bl := range mains {
		most = max(most, len(bl.Items))
	}
	per := 1
	if most*2 <= room && each >= 18 {
		per = 2
	}
	capLines := min(room, max(3, most*per))
	mainTop := top
	mainH := capLines + 2
	where := map[pipeline.BlockID]int{}
	for i, bl := range mains {
		where[bl.Block.ID] = i
		c.box(mainTop, pos[i], blkW[i], mainH, blockTitle(bl, blkW[i]), false, pcBorder)
		drawItems(c, v, bl, mainTop+1, pos[i]+1, blkW[i]-2, capLines, per)
	}
	for _, e := range b.Edges { // the flow between neighbours
		i, ok1 := where[e.From]
		j, ok2 := where[e.To]
		if e.Kind == pipeline.Flow && ok1 && ok2 && j == i+1 {
			c.put(mainTop+1, pos[i]+blkW[i], strings.Repeat("─", gap-1)+"▶", pcBorder)
		}
	}
	// The side row.
	row := mainTop + mainH
	// The side row only when it fits above the rule and the strip: on a
	// window too short for it, its boxes and arrows are left out whole (the
	// work that needs you is still in the strip and the list).
	if len(sides) > 0 && row+sideH <= height-1-stripH-1 {
		sideTop := row + 2
		k := len(sides)
		sw := (width - 2*margin - (k-1)*gap) / k
		if len(mains) >= 2 {
			sw = min(sw, blkW[0]+gap+blkW[1])
		}
		sidePos := map[pipeline.BlockID][2]int{}
		x := margin
		for _, s := range sides {
			c.box(sideTop, x, sw, sideRows+2, blockTitle(s, sw), true, pcNeeds)
			drawSideItems(c, v, s, sideTop+1, x+1, sw-2, sideRows)
			sidePos[s.Block.ID] = [2]int{x, sw}
			x += sw + gap
		}
		for _, e := range b.Edges {
			i, ok := where[e.From]
			sp, ok2 := sidePos[e.To]
			if e.Kind != pipeline.Aside || !ok || !ok2 {
				continue
			}
			drawAside(c, pos[i]+blkW[i]/2, row, sideTop, sp[0], sp[1], e.Label)
		}
		row = sideTop + sideRows + 2
	}
	for _, note := range notes {
		c.put(row, 0, clipWords(" "+note, width), pcDim)
		row++
	}
	// The strip and the legend, from the bottom up.
	legend := " ● an agent works  ○ idle  ◆ asks you  · nobody on it  age: since the last commit or GitHub update"
	if ansi.StringWidth(legend) > width {
		legend = " ● works ○ idle ◆ asks you · nobody   age: since last commit or GitHub update"
	}
	c.put(height-1, 0, clipWords(legend, width), pcDim)
	stripTop := height - 1 - stripH
	if stripTop-1 > row-1 {
		c.put(stripTop-1, 1, strings.Repeat("─", max(0, width-2)), pcBorder)
	}
	if haveSel {
		for i, l := range stripLines(selected, v.Now, stripH) {
			cls := pcDim
			if i == 0 {
				cls = pcText
			}
			c.put(stripTop+i, 0, clipWords(l, width), cls)
		}
	}
	return c.lines()
}

// blockTitle is a box's title: its step and how much work is in it
// ("ready for review · 3"), the dot left out when the box is narrow.
func blockTitle(bl pipeline.BlockItems, w int) string {
	title := string(bl.Block.ID)
	if len(bl.Items) == 0 {
		return title
	}
	n := strconv.Itoa(len(bl.Items))
	if long := title + " · " + n; ansi.StringWidth(long) <= w-4 {
		return long
	}
	return title + " " + n
}

// drawItems draws a main block's work in its lines rows (per rows each),
// keeping the selected one in sight. Everything stays inside the block: a
// "+N more" line is drawn only on a row of its own inside it, and left out
// when there is none.
func drawItems(c *pipeCanvas, v PipelineView, bl pipeline.BlockItems, row, col, inner, lines, per int) {
	items := bl.Items
	if inner < 1 || lines < 1 {
		return
	}
	if len(items) == 0 {
		c.put(row, col, clipWords("  "+bl.Block.Empty, inner), pcDim)
		return
	}
	start, n := window(items, v.Selected, max(1, lines/per))
	for k, it := range items[start : start+n] {
		r := row + k*per
		sel := it.ID == v.Selected
		age := pipeline.Age(v.Now, it.LastMove)
		if per == 2 {
			drawName(c, r, col, inner, it, sel)
			who := whoOn(it)
			if age != "" {
				who += " · " + age
			}
			if inner > 2 {
				c.put(r+1, col+2, ansi.Truncate(who, inner-2, "…"), pcDim)
			}
			continue
		}
		drawName(c, r, col, inner, it, sel, age)
	}
	if moreRow := row + n*per; n < len(items) && moreRow < row+lines {
		c.put(moreRow, col, clipWords("  +"+strconv.Itoa(len(items)-n)+" more", inner), pcDim)
	}
}

// drawSideItems draws a side path's work, one line each, with where it came
// from (dropped first when the line is short), inside the box like the main
// blocks.
func drawSideItems(c *pipeCanvas, v PipelineView, bl pipeline.BlockItems, row, col, inner, rows int) {
	items := bl.Items
	if inner < 1 || rows < 1 {
		return
	}
	if len(items) == 0 {
		c.put(row, col, clipWords("  "+bl.Block.Empty, inner), pcDim)
		return
	}
	start, n := window(items, v.Selected, rows)
	for k, it := range items[start : start+n] {
		age := pipeline.Age(v.Now, it.LastMove)
		var tails []string
		if it.From != "" {
			tails = append(tails, strings.TrimSpace("from "+string(it.From)+"  "+age))
		}
		drawName(c, row+k, col, inner, it, it.ID == v.Selected, append(tails, age)...)
	}
	if n < len(items) && n < rows {
		c.put(row+n, col, clipWords("  +"+strconv.Itoa(len(items)-n)+" more", inner), pcNeeds)
	}
}

// window is which of a block's items fit: all of them, or rows-1 of them
// around the selected one and a "+N more" line (with one row, the selected
// one alone).
func window(items []pipeline.Item, sel string, rows int) (start, n int) {
	if len(items) <= rows {
		return 0, len(items)
	}
	n = max(1, rows-1)
	at := 0
	for i, it := range items {
		if it.ID == sel {
			at = i
		}
	}
	if at >= n {
		start = at - n + 1
	}
	return start, n
}

// nameKeeps is how many columns an item's name keeps before the parts after
// it (where the work came from, its age) are dropped: the name goes last.
const nameKeeps = 12

// drawName draws one item's line in inner columns: the selection bar, its
// mark, its name and, on the right, the first of tails (from the fullest to
// the shortest) that leaves the name its room; with none, no tail. The name
// is shortened with "…" only when nothing else is left to drop.
func drawName(c *pipeCanvas, row, col, inner int, it pipeline.Item, sel bool, tails ...string) {
	if inner < 1 {
		return
	}
	cls := pcText
	if sel {
		c.put(row, col, "▸", pcSel)
		cls = pcSel
	}
	if inner < 2 {
		return
	}
	mark := it.Mark()
	c.put(row, col+1, mark, markCls(mark))
	name := it.Name()
	room := inner - 2
	need := min(ansi.StringWidth(name), nameKeeps)
	for _, tail := range tails {
		if tail == "" {
			continue
		}
		if tw := ansi.StringWidth(tail); room-tw-1 >= need {
			c.put(row, col+inner-tw, tail, pcDim)
			room -= tw + 1
			break
		}
	}
	if room > 0 {
		c.put(row, col+2, ansi.Truncate(name, room, "…"), cls)
	}
}

// whoOn is who is on a piece of work, in one or two words.
func whoOn(it pipeline.Item) string {
	if len(it.Agents) == 0 {
		return "nobody"
	}
	s := it.Agents[0].Role
	if len(it.Agents) > 1 {
		s += " +" + strconv.Itoa(len(it.Agents)-1)
	}
	return s
}

// drawAside draws a side path's dashed arrow from the bottom of a main block
// (its middle column cx; the block ends on row bottom-1) to the side box at
// sideTop, x..x+w-1, with its label.
func drawAside(c *pipeCanvas, cx, bottom, sideTop, x, w int, label string) {
	put := func(r, col int, s string) { c.put(r, col, s, pcNeeds) }
	labelAt := func(r int) {
		if label != "" && c.blank(r, cx+2, ansi.StringWidth(label)) {
			c.put(r, cx+2, label, pcDim)
		}
	}
	switch {
	case cx > x && cx < x+w-1: // straight down into the box
		put(bottom, cx, "┆")
		put(bottom+1, cx, "▼")
		labelAt(bottom)
	case cx >= x+w: // down, then left into the box's side
		mid := sideTop + 1
		for r := bottom; r < mid; r++ {
			put(r, cx, "┆")
		}
		put(mid, cx, "╯")
		put(mid, x+w, "◀"+strings.Repeat("┄", max(0, cx-x-w-1)))
		labelAt(bottom + 1)
	default: // down, then right into the box's side
		mid := sideTop + 1
		for r := bottom; r < mid; r++ {
			put(r, cx, "┆")
		}
		put(mid, cx, "╰"+strings.Repeat("┄", max(0, x-cx-2))+"▶")
		labelAt(bottom + 1)
	}
}

// stripLines are the lines about the selected piece of work: what it is and
// where, who is on it and how long ago it moved, and what the keys do.
func stripLines(it pipeline.Item, now time.Time, n int) []string {
	first := " ▸ " + it.Name() + " · " + blockWords(it)
	if it.Branch != "" {
		first += " · branch " + it.Branch
		if it.Linked && it.PR != nil {
			first += ", linked to #" + strconv.Itoa(it.PR.Number) + " by its name"
		}
	}
	if it.ByRepo {
		first += " · put in this project by its repository"
	}
	var on []string
	for _, a := range it.Agents {
		words := a.Role
		if a.Words != "" {
			words += ", " + a.Words
		}
		on = append(on, a.Name+" ("+words+")")
	}
	who := "   on it: nobody"
	if len(on) > 0 {
		who = "   on it: " + strings.Join(on, " · ")
	}
	if len(it.Others) > 0 {
		who += " · also in " + strings.Join(it.Others, ", ")
	}
	var ages []string
	if a := pipeline.Ago(now, it.LastCommit); a != "" {
		ages = append(ages, "last commit "+a)
	}
	if it.PR != nil {
		if a := pipeline.Ago(now, it.PR.Updated); a != "" {
			ages = append(ages, "GitHub update "+a)
		}
	}
	keys := "   ↵ goes to " + firstAgent(it) + " on the list"
	if len(it.Agents) == 0 {
		keys = "   nobody is on it: ↵ has no agent to go to"
	}
	if it.PR != nil {
		keys += " · o opens #" + strconv.Itoa(it.PR.Number) + " in the browser"
	}
	when := strings.Join(ages, " · ")
	switch {
	case n >= 3:
		if when != "" {
			who += "   " + when
		}
		return []string{first, who, keys}
	case n == 2:
		if when != "" {
			who += " · " + when
		}
		return []string{first, who}
	}
	return []string{first}
}

// firstAgent is the agent Enter goes to: the first one listed (the one that
// asks you, else the lead, else by name).
func firstAgent(it pipeline.Item) string {
	if len(it.Agents) == 0 {
		return ""
	}
	return it.Agents[0].Name
}

// clipWords fits an explaining line into w columns: a line that is too long
// ends in "…", cut after a whole word when one ends in its second half (else
// mid-word), so what is left reads as a cut sentence, never as a whole one.
func clipWords(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= w {
		return s
	}
	cut := ansi.Truncate(s, w-1, "")
	if i := strings.LastIndexByte(cut, ' '); i > 0 && ansi.StringWidth(cut[:i]) >= w/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:·") + "…"
}

// blockWords says what the block means for this piece of work.
func blockWords(it pipeline.Item) string {
	switch it.Block {
	case pipeline.Working:
		if it.PRUnknown {
			return "working: on a branch; whether it has a pull request is not known"
		}
		return "working: on a branch, no open pull request"
	case pipeline.Draft:
		return "draft pull request"
	case pipeline.Ready:
		return "ready for review: open, not a draft"
	case pipeline.NeedsYou:
		if it.From != "" {
			return "needs you (otherwise " + string(it.From) + ")"
		}
		return "needs you"
	}
	return string(it.Block)
}
