package agentsview

import (
	"strings"

	"github.com/michaelnkr808/arbor/internal/common"
	"github.com/michaelnkr808/arbor/internal/programs"
)

// A "starting" row (unlistedRows) stands for an agent Arbor started (c, w,
// :close, :restart, R) that no poll has listed yet. Keys that need the agent
// as it runs (r, d, :close, :restart) refuse it with a reason until the list
// shows it: in a moment, or, once the start has taken longer than a start
// takes (StartLate), the truth: it has not finished starting, and Enter shows
// its pane to see why.

// StartingState and StartLateState are the restart rows' states of a
// starting row (RestartRows), which :restart skips with StartingWhy's words.
const (
	StartingState  = "starting"
	StartLateState = "not finished starting"
)

// IsStartingRow reports whether row is the "starting" row of an agent Arbor
// started that no poll has listed yet (not one on the trust or Code Mode
// question: those have answers of their own).
func IsStartingRow(row Row) bool {
	return strings.HasPrefix(row.Key, "tmux:") && row.Session == nil && row.NodeID == "" && !row.Head &&
		row.Remote == nil && programs.ByRuntime(row.Runtime).IsClaudeCode() && row.State == StartingState
}

// StartingWhy is why the key what does nothing on a starting or an ended row,
// "" for any other row.
func (m *State) StartingWhy(row Row, what string) string {
	if why := m.EndedWhy(row, what); why != "" {
		return why
	}
	if !IsStartingRow(row) {
		return ""
	}
	return StartingWords(common.CleanLine(firstText(row.Name, row.TmuxName), 30), what, row.StartLate)
}

// StartingWords is the refusal of key what on a starting row of agent name.
func StartingWords(name, what string, late bool) string {
	if late {
		return name + " has not finished starting, so " + what + " did nothing; Enter opens it to see why"
	}
	return name + " is still starting, so " + what + " did nothing; try again in a moment"
}

const EndedState = "ended"

func IsEndedRow(row Row) bool {
	return strings.HasPrefix(row.Key, "tmux:") && row.Session == nil && row.NodeID == "" && !row.Head &&
		row.Remote == nil && programs.ByRuntime(row.Runtime).IsClaudeCode() && row.State == EndedState
}

func (m *State) EndedWhy(row Row, what string) string {
	if !IsEndedRow(row) {
		return ""
	}
	return EndedWords(common.CleanLine(firstText(row.Name, row.TmuxName), 30), what)
}

func EndedWords(name, what string) string {
	return name + " has ended and its pane is still open (close it with :sweep or in tmux), so " + what + " did nothing"
}
