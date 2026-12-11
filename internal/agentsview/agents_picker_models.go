package agentsview

import (
	"context"
	"errors"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/michaelnkr808/arbor/internal/common"
	"github.com/michaelnkr808/arbor/internal/modellist"
	"github.com/michaelnkr808/arbor/internal/programs"
	"github.com/michaelnkr808/arbor/internal/tmuxdesk"
)

const openCodeModelPrompt = "OpenCode model, written provider/model (such as opencode/big-pickle)"

var listOpenCodeModels = func(ctx context.Context) (modellist.Result, error) {
	return modellist.Get(ctx, programs.ByID(programs.IDOpenCode))
}

type modelFetch int

const (
	fetchNone modelFetch = iota
	fetchLoading
	fetchDone
	fetchFailed
)

type openCodeModels struct {
	state modelFetch
	names []string
	err   string
	gen   int
}

type openCodeModelsMsg struct {
	picker *agentPicker
	gen    int
	res    modellist.Result
	err    error
}

func (m *State) fetchOpenCodeModels(p *agentPicker) tea.Cmd {
	if !p.onOpenCode() || p.models.state == fetchLoading || m.programMissing(p.pickedProgram) {
		return nil
	}
	p.models = openCodeModels{state: fetchLoading, gen: p.models.gen + 1}
	gen, ctx := p.models.gen, m.agents.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return func() tea.Msg {
		res, err := listOpenCodeModels(ctx)
		return openCodeModelsMsg{picker: p, gen: gen, res: res, err: err}
	}
}

func (m *State) handleOpenCodeModels(msg openCodeModelsMsg) {
	p := msg.picker
	if p == nil || msg.gen != p.models.gen {
		return
	}
	got := openCodeModels{state: fetchDone, gen: p.models.gen}
	switch {
	case msg.err != nil && !errors.Is(msg.err, modellist.ErrNoModels):
		got.state, got.err = fetchFailed, msg.err.Error()
	default:
		for _, n := range msg.res.Names {
			if tmuxdesk.CheckOpenCodeModel(n) == nil {
				got.names = append(got.names, n)
			}
		}
	}
	p.models = got
	if p != m.agents.Picker {
		return
	}
	m.syncPicker(p)
	if mn := p.Menu; mn != nil && mn.kind == choiceModel && !mn.typing {
		keep := ""
		if mn.cursor < len(mn.items) && !mn.items[mn.cursor].other {
			keep = mn.items[mn.cursor].value
		}
		mn.items = m.openCodeModelItems(p)
		mn.cursor = openCodeModelCursor(mn.items, keep)
	}
}

func (m *State) openCodeModelItems(p *agentPicker) []menuItem {
	items := []menuItem{{name: "default", detail: "OpenCode's own", value: ""}}
	if line, why := openCodeModelsLine(p.models); line != "" {
		items = append(items, menuItem{name: line, dim: true, refusal: why, identity: -1})
	}
	for _, n := range p.models.names {
		items = append(items, menuItem{name: cleanModelName(n), value: n})
	}
	return append(items, menuItem{name: otherModelLabel, detail: "a full model name", other: true})
}

func openCodeModelsLine(ms openCodeModels) (line, why string) {
	switch {
	case ms.state == fetchLoading:
		return "loading OpenCode's models…", "OpenCode's models are still loading; default and other… work now"
	case ms.state == fetchFailed:
		return "could not list models", "OpenCode's models could not be listed: " + common.CleanLine(ms.err, 120)
	case ms.state == fetchDone && len(ms.names) == 0:
		return "no models listed", "OpenCode listed no models Arbor may use; default and other… still work"
	}
	return "", ""
}

func openCodeModelNote(p *agentPicker) string {
	ms := p.models
	switch {
	case ms.state == fetchLoading:
		return "loading OpenCode's models…"
	case ms.state == fetchFailed:
		return "OpenCode's models could not be listed: " + common.CleanLine(ms.err, 120)
	case ms.state == fetchDone && len(ms.names) == 0:
		return "OpenCode listed no models Arbor may use"
	case ms.state == fetchDone && p.OCModel == "":
		return "OpenCode's own; " + strconv.Itoa(len(ms.names)) + " listed"
	case ms.state == fetchDone:
		return strconv.Itoa(len(ms.names)) + " listed by OpenCode"
	case p.OCModel == "":
		return "OpenCode's own"
	}
	return ""
}

func openCodeModelCursor(items []menuItem, model string) int {
	for i, it := range items {
		if !it.other && !it.dim && it.value == model {
			return i
		}
	}
	return len(items) - 1
}

func cleanModelName(name string) string { return common.CleanLine(name, 60) }
