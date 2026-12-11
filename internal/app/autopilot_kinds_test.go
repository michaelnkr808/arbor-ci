package app

import (
	"testing"

	"github.com/michaelnkr808/arbor/internal/tree"
)

// :autopilot on a paused Claude or Codex agent says it is paused: a paused
// Codex record's row carries "codex" now, and the program check must not come
// first and change the words. Another program's record gets no w hint.
func TestAutopilotOnAPausedAgentSaysPaused(t *testing.T) {
	// A Claude or Codex record is told it is paused; any other program's record
	// is refused by w, so it gets no w hint: it is not a Claude agent.
	for word, want := range map[string]string{
		"":                 `"solo" is paused (w resumes it)`,
		tree.RuntimeClaude: `"solo" is paused (w resumes it)`,
		tree.RuntimeCodex:  `"solo" is paused (w resumes it)`,
		"zzz":              `"solo" is not a Claude agent`,
		"opencode":         `"solo" is not a Claude agent`,
	} {
		p := newPauseEnv(t)
		p.node("solo").AgentRuntime = word
		p.pauseOf(t, "solo")
		found := false
		for _, r := range p.m.agents.RestartRows() {
			if r.Name != "solo" {
				continue
			}
			found = true
			if _, why := autopilotUsable(r, ""); why != want {
				t.Errorf("word %q: %q", word, why)
			}
		}
		if !found {
			t.Errorf("word %q: no row for the paused agent", word)
		}
	}
}
