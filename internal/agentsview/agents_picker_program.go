package agentsview

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/michaelnkr808/arbor/internal/common"
	"github.com/michaelnkr808/arbor/internal/programs"
	"github.com/michaelnkr808/arbor/internal/tmuxdesk"
	"github.com/michaelnkr808/arbor/internal/ui"
	"github.com/michaelnkr808/arbor/internal/workspace"
)

var pickerPrograms = []string{"", tmuxdesk.ProgramCodex, tmuxdesk.ProgramOpenCode}

const (
	effortNotApplicable = "doesn't apply"
	cantStartWord       = "can't start"
	noAskWord           = "does not ask"
	notInstalled        = "not installed"
)

func programName(program string) string {
	if program == "" {
		return programs.ByID(programs.IDClaudeCode).Name
	}
	return programs.ByProgram(program).Name
}

func (c AgentChoice) shownProgram() string { return shownProgramFor(c.startProgram, c.Identity) }

func shownProgramFor(program string, identity *AgentChoice) string {
	if program == "" && identity != nil && identity.Role.Backend == workspace.BackendCodex {
		return programName(tmuxdesk.ProgramCodex)
	}
	return programName(program)
}

func (c AgentChoice) programStart() bool {
	if !programs.ByProgram(c.startProgram).Known() {
		return false
	}
	codexRole := c.Identity != nil && c.Identity.Role.Backend == workspace.BackendCodex
	return !(programs.ByProgram(c.startProgram).IsCodex() && codexRole)
}

func (c AgentChoice) programLabel() string {
	k := programs.ByProgram(c.startProgram)
	label := k.Name
	switch {
	case c.programRefusal != "":
		label += " · " + cantStartWord
	case !k.AsksByDefault:
		label += " · " + noAskWord
	}
	label += " · " + modelWord(common.CleanLine(c.Model, 60))
	if c.Where != "" {
		label += " · " + c.Where
	}
	return label
}

func (c AgentChoice) programDetail() string {
	switch k := programs.ByProgram(c.startProgram); {
	case !k.Known():
		return ""
	case c.programMissing:
		return notInstalled
	case k.IsCodex():
		return "starts from a Codex identity"
	}
	return ""
}

func (m *State) programMissing(program string) bool {
	if m.desk == nil {
		return true
	}
	_, err := m.desk.FindProgram(program)
	return err != nil
}

func (m *State) programProblem(p *agentPicker) string {
	if !p.picksProgram() {
		return ""
	}
	k := programs.ByProgram(p.pickedProgram)
	switch {
	case k.IsCodex() && p.Identity == nil:
		return k.Rule(programs.StartPicker).Reason
	case k.IsCodex() && !m.identityIsCodex(*p.Identity):
		return common.CleanLine(p.Identity.identityName(), 24) + " starts Claude Code, not Codex: set Program back to Claude Code to start it"
	case k.IsCodex():
		return ""
	case p.Identity != nil:
		return k.Rule(programs.StartIdentity).Reason
	}
	if ok, why := k.May(programs.StartPicker); !ok {
		return why
	}
	if m.programMissing(p.pickedProgram) {
		return notInstalledReason(k)
	}
	if p.Flags != "" {
		return "Extra flags are for Claude Code agents only. Clear them on the Command line to start " + k.Name
	}
	if p.OCModel != "" {
		if err := tmuxdesk.CheckOpenCodeModel(p.OCModel); err != nil {
			return err.Error()
		}
	}
	return ""
}

func (m *State) cycleProgram(p *agentPicker) tea.Cmd {
	shown := func() string { return shownProgramFor(p.pickedProgram, p.Identity) }
	was := shown()
	for range pickerPrograms {
		i := slices.Index(pickerPrograms, p.pickedProgram)
		p.pickedProgram = pickerPrograms[(i+1)%len(pickerPrograms)]
		if shown() != was {
			break
		}
	}
	cmd := m.fetchOpenCodeModels(p)
	m.syncPicker(p)
	return cmd
}

func (m *State) programNote(p *agentPicker) string {
	refusal := ""
	if len(p.Choices) > 0 {
		refusal = p.Choices[0].programRefusal
	}
	return joinNotes(p.Note, refusal)
}

func (p *agentPicker) warning() string {
	if !p.onOpenCode() {
		return ""
	}
	return programs.ByProgram(p.pickedProgram).Warning
}

func openCodeFixedNote(kind ChoiceKind) string {
	switch kind {
	case choiceEffort:
		return "Effort doesn't apply to OpenCode"
	case choicePerms:
		return "OpenCode's permissions can't be changed here: " + programs.ByID(programs.IDOpenCode).Warning
	default:
		return ""
	}
}

func (m *State) programLine(c AgentChoice, pc *ui.PickerChoice) {
	if !c.onOpenCode() {
		if c.Kind == ChoicePlain && c.programStart() {
			pc.Warn = cantStartWord
		}
		return
	}
	switch c.Kind {
	case ChoicePlain:
		pc.Warn = noAskWord
		if c.programRefusal != "" {
			pc.Warn = cantStartWord
		}
	case choicePerms:
		pc.Warn, pc.Enter = programs.ByProgram(c.startProgram).Warning, "fixed"
	case choiceEffort:
		pc.Enter = "fixed"
	default:
	}
}

func joinNotes(notes ...string) string {
	var out []string
	for _, n := range notes {
		if n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return strings.Join(out, " ")
}

func (m *State) refuseBack(c AgentChoice, why string) {
	m.host.SetNotice(why)
	p := c.from
	if p == nil || p.armInputs != m.agents.inputs || p.armKey != m.agents.CursorKey {
		return
	}
	m.reopenPicker(p, why)
}

func (m *State) reopenPicker(p *agentPicker, why string) {
	if m.agents.Picker != nil {
		return
	}
	p.Menu, p.Note, p.cameBack = nil, why, true
	m.agents.Picker = p
	m.syncPicker(p)
}

func (m *State) armPicker(c AgentChoice) {
	if c.from != nil {
		c.from.armInputs, c.from.armKey, c.from.armPasted = m.agents.inputs, m.agents.CursorKey, m.keyPasted
	}
}

func (m *State) SetKeyPasted(pasted bool) { m.keyPasted = pasted }

func (c AgentChoice) startsWithoutAsking() bool {
	k := programs.ByProgram(c.startProgram)
	return k.Known() && !k.AsksByDefault
}

func pastedStartNote(c AgentChoice) string {
	return "Not started: that key came in a paste. Press it yourself to start, since " + programs.ByProgram(c.startProgram).Warning
}

func (m *State) pasteRefusal(c *AgentChoice) string {
	if c == nil || !c.startsWithoutAsking() || !m.keyPasted {
		return ""
	}
	return pastedStartNote(*c)
}

func (m *State) PickerCameBack() bool { return m.agents.Picker != nil && m.agents.Picker.cameBack }

func (m *State) NameQuestionWarning() string {
	if c := m.agents.Prompt.agent; c != nil && c.onOpenCode() {
		return programs.ByProgram(c.startProgram).Warning
	}
	return ""
}

func (m *State) OpenCodeStartInView() bool {
	if p := m.agents.Picker; p != nil {
		return p.onOpenCode()
	}
	return m.agents.Prompt.Stage == StageAgentName && m.NameQuestionWarning() != ""
}

const mayHaveStarted = " may have started anyway: tmux did not answer in time. Look for it in the list before you start another"

func (m *State) pickedStartProblem(c AgentChoice) string {
	if c.startsWithoutAsking() && (c.from == nil || c.from.armPasted) {
		return pastedStartNote(c)
	}
	if c.from == nil || !c.onOpenCode() || !m.programMissing(c.startProgram) {
		return ""
	}
	return notInstalledReason(programs.ByProgram(c.startProgram))
}

func notInstalledReason(k programs.Kind) string {
	return k.Name + " is not installed (not found on your PATH), so an " + k.Name + " agent can't start"
}

func (m *State) notePickerBack(name string, c AgentChoice) {
	if c.from == nil {
		return
	}
	if m.agents.backs == nil {
		m.agents.backs = map[string]startPick{}
	}
	m.agents.backs[name] = startPick{key: m.agents.CursorKey, inputs: m.agents.inputs, back: c.from}
}

func (m *State) backToPicker(msg AgentStartedMsg) {
	b, ok := m.agents.backs[msg.Requested]
	delete(m.agents.backs, msg.Requested)
	if tmuxdesk.StartMayHaveRun(msg.Err) {
		m.host.SetNotice(common.CleanLine(msg.Requested, common.MaxTitleRunes) + mayHaveStarted + keptNote(msg.Err))
		return
	}
	if !ok {
		return
	}
	if b.inputs != m.agents.inputs || b.key != m.agents.CursorKey {
		return
	}
	m.reopenPicker(b.back, m.host.StartFailure("agent", msg.Err))
}

func (p *agentPicker) onOpenCode() bool { return programs.ByProgram(p.pickedProgram).IsOpenCode() }

func (p *agentPicker) picksProgram() bool { return programs.ByProgram(p.pickedProgram).Known() }

func (c AgentChoice) onOpenCode() bool { return programs.ByProgram(c.startProgram).IsOpenCode() }
