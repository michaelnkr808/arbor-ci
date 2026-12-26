package app

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/michaelnkr808/arbor/internal/programs"
)

func TestWithNoAgentProgramTheListTitleSaysSo(t *testing.T) {
	e := onlyOnPath(t, "")
	send(e.m, tea.WindowSizeMsg{Width: 160, Height: 45})
	for look := range 3 {
		if s := oneScreenText(e.m); strings.Contains(s, "looking for your agents") || !strings.Contains(s, "no agent program found") {
			t.Fatalf("look %d:\n%s", look, s)
		}
		feed(e.m, e.m.agents.StartClaude())
	}
}

func TestWithAnyAgentProgramTheListTitleIsNotThatNoneWasFound(t *testing.T) {
	for _, k := range programs.All() {
		if k.IsClaudeCode() {
			continue
		}
		t.Run(k.Name, func(t *testing.T) {
			e := onlyOnPath(t, k.Program)
			send(e.m, tea.WindowSizeMsg{Width: 160, Height: 45})
			if s := oneScreenText(e.m); strings.Contains(s, "no agent program found") {
				t.Errorf("%s is installed:\n%s", k.Name, s)
			}
		})
	}
}
