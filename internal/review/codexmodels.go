package review

import (
	"context"
	"errors"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/michaelnkr808/arbor/internal/codexcli"
	"github.com/michaelnkr808/arbor/internal/common"
	"github.com/michaelnkr808/arbor/internal/workspace"
)

// ModelsMsg is the answer of the read of Codex's own model list.
type ModelsMsg struct {
	Names []string
	Err   error
}

func readCodexModelsCmd(client *codexcli.Client) tea.Cmd {
	return func() tea.Msg {
		names, err := client.BundledModels(context.Background())
		return ModelsMsg{Names: names, Err: err}
	}
}

func (rv *State) activeBackend(i int) string {
	if i < len(rv.Switch) && len(rv.Switch[i].Backends) > 0 {
		return rv.Switch[i].Backends[rv.Switch[i].At]
	}
	return rv.Roles[i].Backend
}

func (rv *State) readCodexModels(h Host) tea.Cmd {
	if rv == nil || rv.Phase != Picking || rv.Cursor >= len(rv.Roles) {
		return nil
	}
	if rv.activeBackend(rv.Cursor) != workspace.BackendCodex || !h.ClaimCodexModels() {
		return nil
	}
	return readCodexModelsCmd(h.Deps().CodexClient())
}

func codexOptions(h Host, own string) []string {
	opts := slices.Clone(h.CodexModels())
	if own != "" && !slices.Contains(opts, own) {
		opts = append([]string{own}, opts...)
	}
	return append(opts, "")
}

// HandleModels keeps the list that was read and puts it in the Codex rows of
// the open picker, if there is one. A failure only leaves a line in the log.
func HandleModels(h Host, rv *State, msg ModelsMsg) {
	if msg.Err != nil {
		if retryable(msg.Err) {
			h.ReleaseCodexModels()
		}
		_ = h.LogEvent("Codex model list not read, the short list stays: " + common.CleanLine(msg.Err.Error(), 160))
		return
	}
	h.SetCodexModels(msg.Names)
	if rv == nil || rv.Phase != Picking {
		return
	}
	for i, r := range rv.Roles {
		if i >= len(rv.Models) {
			break
		}
		if i < len(rv.Switch) && len(rv.Switch[i].Backends) > 0 {
			c := &rv.Switch[i]
			c.Rows[c.At] = rv.Models[i]
			for j, b := range c.Backends {
				if b == workspace.BackendCodex && j < len(c.Rows) {
					c.Rows[j] = carryChoice(c.Rows[j], modelsFor(h, r, b))
				}
			}
			rv.Models[i] = c.Rows[c.At]
		} else if r.Backend == workspace.BackendCodex {
			rv.Models[i] = carryChoice(rv.Models[i], modelRow(h, r))
		}
	}
}

func retryable(err error) bool {
	var e *codexcli.Error
	return errors.Is(err, codexcli.ErrNotInstalled) || (errors.As(err, &e) && e.TimedOut)
}

func carryChoice(old, fresh ModelRow) ModelRow {
	if old.At < 0 || old.At >= len(old.Options) {
		return fresh
	}
	if at := slices.Index(fresh.Options, old.Model()); at >= 0 {
		fresh.At = at
	}
	return fresh
}
