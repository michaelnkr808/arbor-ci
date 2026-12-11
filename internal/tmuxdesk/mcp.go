package tmuxdesk

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
)

// This file hands every Claude agent Arbor's MCP servers (docs/reference/mcp.md).
//
// The idea in plain words: every Claude command line Arbor builds goes
// through claudeFlags, whatever the start is (a new agent, a resume, a
// restart, a restore, a branch, a move-in). So the --mcp-config flag is
// added there and nowhere else, and no way of starting an agent can miss it
// (mcp_guard_test.go holds that line). What file to name is the app's
// business (MCPConfigFor): it knows the projects and Arbor's home.

// MCPConfigFor, when set, is the file of MCP servers for a Claude agent
// started for projectID ("" when the start did not say) in dir: a path in
// MCPConfigDir, or "" to pass none. main sets it once at start; tests and the
// read-only commands leave it nil, and then no flag is added.
var MCPConfigFor func(projectID, dir string) string

// MCPConfigDir is the folder of Arbor's own MCP files, so a restart can tell
// Arbor's --mcp-config from one the owner gave (IsArborMCPConfig). main sets
// it with MCPConfigFor.
var MCPConfigDir string

// mcpFlags are the words that hand the agent Arbor's servers: --mcp-config
// and the file, as two words (the form the tester proved on Claude Code). The
// flag takes several files, so it is put where a flag always follows it or
// the line ends (claudeFlags).
func mcpFlags(o StartOptions) []string {
	if MCPConfigFor == nil {
		return nil
	}
	path := MCPConfigFor(o.ProjectID, o.Dir)
	if path == "" || strings.HasPrefix(path, "-") || strings.ContainsAny(path, "\n\r\x00") {
		return nil
	}
	return []string{"--mcp-config", tmuxSafe(path)}
}

// IsArborMCPConfig reports whether path is one of the files Arbor hands out
// (in MCPConfigDir), as opposed to an --mcp-config of the owner's own.
func IsArborMCPConfig(path string) bool {
	if MCPConfigDir == "" || path == "" {
		return false
	}
	dir := filepath.Dir(filepath.Clean(path))
	own := filepath.Clean(MCPConfigDir)
	if dir == own {
		return true
	}
	if real, err := filepath.EvalSymlinks(own); err == nil && dir == real {
		return true
	}
	return false
}

// WithoutArborMCP is args with Arbor's own --mcp-config taken out: the flag
// and its one file, written the way mcpFlags writes it, and the
// --mcp-config=FILE spelling. An --mcp-config of the owner's own stays, and
// so does Arbor's file when it is one of several files after one flag (Arbor
// never writes it so).
func WithoutArborMCP(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if v, ok := strings.CutPrefix(a, "--mcp-config="); ok && IsArborMCPConfig(v) {
			continue
		}
		if a == "--mcp-config" && i+1 < len(args) && IsArborMCPConfig(args[i+1]) &&
			(i+2 == len(args) || strings.HasPrefix(args[i+2], "-")) {
			i++
			continue
		}
		out = append(out, a)
	}
	return out
}

// MCPOption is the tmux pane option that records which list of Arbor's MCP
// servers the Claude agent in the pane was started with: a short fingerprint
// (the hash in the handed-out file's name, never the servers themselves,
// which hold secrets), or MCPNone, and the project the start was made for.
// Set at every start and restart, so a later Arbor can tell an agent that runs
// with an old list (docs/reference/mcp.md). An agent started before Arbor kept
// it has none: unknown, never called out of date.
//
// It belongs to the pane Arbor started, not to its session: a pane option,
// whose value also names the pane it was written for (set-option -F expands
// #{pane_id} as it is set). tmux falls back to the window's, the session's or
// the global option of the same name for a pane that has none of its own, so
// a second pane in the session (a claude run there by hand) would otherwise
// read the agent's record; with the pane id inside, any value read for
// another pane is ignored, and pane ids are never reused within a server. A
// pane option also travels with the pane when Arbor shows it beside itself.
// A server option of this name (set -s) would hide every pane's record in a
// format; with the pane id inside, that makes nobody out of date, never the
// wrong agent.
const MCPOption = "@arbor-mcp"

// MCPNone is the fingerprint of a Claude start that was handed none of
// Arbor's servers.
const MCPNone = "none"

// mcpPrintPattern is a fingerprint: the 16 hex digits of a handed-out file's
// name (workspace mcpContent).
var mcpPrintPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// MCPPrintOfPath is the fingerprint in the name of one of Arbor's handed-out
// files ("" for a path that is not one).
func MCPPrintOfPath(path string) string {
	p := strings.TrimSuffix(filepath.Base(path), ".json")
	if !strings.HasSuffix(path, ".json") || !mcpPrintPattern.MatchString(p) {
		return ""
	}
	return p
}

// startMCPPrint is what a start's command line hands the agent of Arbor's
// servers: the fingerprint of Arbor's file after --mcp-config, MCPNone when
// there is none, or "" when it is not known (no hook: tests and the read-only
// commands; a Codex agent, which never gets Arbor's servers).
func startMCPPrint(o StartOptions, args []string) string {
	if MCPConfigFor == nil || o.Program == ProgramCodex || o.Program == ProgramOpenCode {
		return ""
	}
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--mcp-config" && IsArborMCPConfig(args[i+1]) {
			if p := MCPPrintOfPath(args[i+1]); p != "" {
				return p
			}
		}
	}
	return MCPNone
}

// MCPRecord is what a start recorded about the MCP list it handed the
// agent: the fingerprint, and the project id the start was made for ("" when
// it did not say: then the agent's folder chose the project, as for the
// start itself).
type MCPRecord struct {
	Print   string
	Project string
}

// EncodeMCPOption is the option value for the pane paneID: "%12:print:project".
// mcpOptionArgs writes it with #{pane_id} for the pane, which tmux fills in.
func EncodeMCPOption(paneID string, r MCPRecord) string {
	return paneID + ":" + r.Print + ":" + r.Project
}

// DecodeMCPOption reads the option value as tmux reports it for the pane
// paneID; the zero record (unknown) for a value that is not ours, was written
// for another pane (a value tmux found on the window, the session or the
// server), or holds no usable fingerprint.
func DecodeMCPOption(v, paneID string) MCPRecord {
	parts := strings.Split(v, ":")
	if len(parts) != 3 || !paneIDPattern.MatchString(paneID) || parts[0] != paneID ||
		(parts[1] != MCPNone && !mcpPrintPattern.MatchString(parts[1])) {
		return MCPRecord{}
	}
	if parts[2] != "" && !UsableProjectID(parts[2]) {
		return MCPRecord{}
	}
	return MCPRecord{Print: parts[1], Project: parts[2]}
}

// mcpOptionArgs is the tmux command that records on the pane target (a pane
// id, or "=name:" for the one pane of a session just made) what the start's
// command line (args) handed the agent of Arbor's servers. When that is not
// known (a Codex agent, no hook) it clears an old record instead: a pane that
// is used again (respawn) must not keep the last agent's. ProjectID was
// checked (checkStartOptions), so nothing in the value is a tmux format but
// #{pane_id}.
func mcpOptionArgs(target string, o StartOptions, args []string) []string {
	print := startMCPPrint(o, args)
	project := o.ProjectID
	if !UsableProjectID(project) {
		project = ""
	}
	if print == "" {
		return []string{"set-option", "-p", "-u", "-t", target, MCPOption}
	}
	return []string{"set-option", "-p", "-F", "-t", target, MCPOption, "#{pane_id}:" + print + ":" + project}
}

// setMCPOption records it on a pane that was just made (Start,
// StartRecorded). Best effort, like the project tag: the agent is never
// failed for it. A new pane has no record to clear, so an unknown one writes
// nothing.
func (d *Desk) setMCPOption(ctx context.Context, target string, o StartOptions, args []string) {
	if startMCPPrint(o, args) == "" {
		return
	}
	_, _ = d.tmux(ctx, d.Timeout, mcpOptionArgs(target, o, args)...)
}
