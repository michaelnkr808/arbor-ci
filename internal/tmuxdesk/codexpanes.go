package tmuxdesk

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// CodexPane is a tmux pane that runs the Codex CLI.
type CodexPane struct {
	Session string    // the tmux session the pane belongs to
	PaneID  string    // tmux's id for the pane, such as "%12"; capture it with CapturePaneByID
	Path    string    // the folder the pane is in
	Created time.Time // when the session was created
}

// CodexPanes lists the panes that run codex, one per session (the first codex
// pane found; a session's other panes are ignored). Codex has no list of its own that Arbor can read, so this is how a
// Codex agent is found: by the program that tmux says runs in a pane. Only the
// session names, programs and folders are read, never a screen. With no tmux
// server running it returns an empty list and no error.
func (d *Desk) CodexPanes(ctx context.Context) ([]CodexPane, error) {
	codex, _, err := d.AgentPanes(ctx)
	return codex, err
}

func (d *Desk) AgentPanes(ctx context.Context) (codex, openCode []CodexPane, err error) {
	// The session name comes first; a tab keeps the fields apart. The start
	// command is last, so a tab inside it cannot shift the other fields. A
	// viewer's pane (viewer.go) gets a "v" before its pane id, so the line is
	// skipped: it shows another computer, never a Codex agent of this one.
	out, err := d.tmux(ctx, d.Timeout, "list-panes", "-a", "-F",
		"#{session_name}\t#{?"+ViewerOption+",v,}#{pane_id}\t#{pane_current_command}\t#{pane_current_path}\t#{session_created}\t#{pane_start_command}")
	if err != nil {
		if noServer(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	return parsePanes(out, IsCodexCommand), parsePanes(out, IsOpenCodeCommand), nil
}

func parseCodexPanes(out string) []CodexPane { return parsePanes(out, IsCodexCommand) }

// parsePanes picks the panes runs counts out of the list-panes output. A line
// it cannot read is skipped, and a session is listed once.
func parsePanes(out string, runs func(current, start string) bool) []CodexPane {
	var panes []CodexPane
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.SplitN(line, "\t", 6)
		if len(f) != 6 || f[0] == "" || seen[f[0]] || !paneIDPattern.MatchString(f[1]) {
			continue
		}
		if !runs(f[2], f[5]) {
			continue
		}
		seen[f[0]] = true
		pane := CodexPane{Session: f[0], PaneID: f[1], Path: f[3]}
		if secs, err := strconv.ParseInt(f[4], 10, 64); err == nil {
			pane.Created = time.Unix(secs, 0)
		}
		panes = append(panes, pane)
	}
	return panes
}

// IsCodexCommand reports whether a pane runs codex. current is the program
// running now (tmux's pane_current_command); start is the command the pane
// was started with. Either one naming codex counts: the first is true for a
// codex started from a shell, the second for a session Arbor started through
// "env -u KEY ... codex".
//
// A start command that runs a codex subcommand which is not an agent (exec,
// review, login and so on) does not count: it is a one-shot job, not a
// long-lived session.
func IsCodexCommand(current, start string) bool {
	program, next := startProgram(start)
	if program == ProgramCodex {
		return !nonAgentSubcommands[next]
	}
	return filepath.Base(strings.TrimSpace(current)) == ProgramCodex
}

func IsOpenCodeCommand(current, start string) bool {
	if program, next := startProgram(start); program == ProgramOpenCode {
		return !openCodeJobs[next]
	}
	return filepath.Base(strings.TrimSpace(current)) == ProgramOpenCode
}

var openCodeJobs = map[string]bool{
	"run": true, "serve": true, "service": true, "models": true, "auth": true, "debug": true, "session": true,
	"upgrade": true, "uninstall": true, "mcp": true, "stats": true, "export": true, "import": true,
	"github": true, "web": true, "acp": true, "agent": true, "completion": true, "pr": true,
}

// nonAgentSubcommands are codex subcommands that do a job and exit (or serve
// other programs) rather than being an agent session. "resume" and "fork"
// open the interactive agent, so they are not here.
var nonAgentSubcommands = map[string]bool{
	"exec": true, "review": true, "login": true, "logout": true, "delete": true,
	"app-server": true, "mcp-server": true, "mcp": true, "debug": true, "doctor": true,
}

// startProgram is the program name in a start command, skipping the "env"
// that Arbor puts in front: "env", its "-u NAME" options and NAME=value
// words. next is the word after the program ("" when there is none). The
// words are read the way tmux quotes them (startWords).
func startProgram(start string) (program, next string) {
	words := startWords(start)
	if len(words) == 1 && strings.ContainsAny(words[0], " \t") {
		words = startWords(words[0])
	}
	for i := 0; i < len(words); i++ {
		w := words[i]
		switch {
		case w == "":
		case filepath.Base(w) == "env":
		case w == "-u":
			i++ // the variable name that follows
		case strings.Contains(w, "="):
		default:
			if i+1 < len(words) {
				next = words[i+1]
			}
			return filepath.Base(w), next
		}
	}
	return "", ""
}

func startWords(s string) []string {
	var words []string
	var w strings.Builder
	in, quote := false, byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				w.WriteByte(c)
			}
		case c == '\\' && i+1 < len(s):
			i, in = i+1, true
			if quote == '"' {
				i = unescape(s, i, &w)
			} else {
				w.WriteByte(s[i])
			}
		case quote == '"':
			if c == '"' {
				quote = 0
			} else {
				w.WriteByte(c)
			}
		case c == '"' || c == '\'':
			quote, in = c, true
		case c == ' ' || c == '\t' || c == '\n':
			if in {
				words = append(words, w.String())
				w.Reset()
			}
			in = false
		default:
			w.WriteByte(c)
			in = true
		}
	}
	if in {
		words = append(words, w.String())
	}
	return words
}

func unescape(s string, i int, w *strings.Builder) int {
	if s[i] >= '0' && s[i] <= '7' {
		n, j := 0, i
		for ; j < len(s) && j < i+3 && s[j] >= '0' && s[j] <= '7'; j++ {
			n = n*8 + int(s[j]-'0')
		}
		w.WriteByte(byte(n))
		return j - 1
	}
	if c, ok := map[byte]byte{'n': '\n', 't': '\t', 'r': '\r', 'a': '\a', 'b': '\b', 'f': '\f', 'v': '\v', 'e': 0x1b, 's': ' '}[s[i]]; ok {
		w.WriteByte(c)
	} else {
		w.WriteByte(s[i])
	}
	return i
}
