package app

import (
	"testing"

	"github.com/michaelnkr808/arbor/internal/agentsview"
)

func TestPinAutopilotRefusesEveryProgramButClaude(t *testing.T) {
	good := agentsview.RestartRow{Key: "k", Name: "the lead", ProjectID: "p1", Runtime: "claude", State: "idle",
		ListID: "abc", SessionID: "conv", Cwd: "/w/p", TmuxName: "lead", Pane: "%4", PID: 77}
	for word, want := range map[string]string{"claude": "", "codex": `"the lead" is not a Claude agent`, "opencode": `"the lead" is not a Claude agent`, "zzz": `"the lead" is not a Claude agent`} {
		r := good
		r.Runtime = word
		if _, why := autopilotUsable(r, ""); why != want {
			t.Errorf("%q: %q, want %q", word, why, want)
		}
		r.Worker = true
		if _, why := autopilotUsable(r, ""); word != "claude" && why != want {
			t.Errorf("%q worker: %q, want %q", word, why, want)
		}
	}
}
