package setupscan

import (
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/michaelnkr808/arbor/internal/common"
)

// requirements checks what Arbor needs: tmux, claude, git, gh (optional)
// and a /close command.
func requirements(sys System, folders []Folder) []Requirement {
	darwin := runtime.GOOS == "darwin"
	pick := func(mac, other string) string {
		if darwin {
			return mac
		}
		return other
	}
	out := []Requirement{
		program(sys, "tmux", []string{"-V"}, false, "Arbor runs inside tmux and shows agents beside itself with it",
			pick("brew install tmux", "install tmux with your package manager (for example: sudo apt install tmux)")),
		program(sys, "claude", []string{"--version"}, false, "Claude Code itself",
			"install Claude Code (https://docs.anthropic.com/en/docs/claude-code/setup), then run claude once to log in"),
		program(sys, "git", []string{"--version"}, false, "each agent gets its own worktree",
			pick("xcode-select --install", "install git with your package manager (for example: sudo apt install git)")),
		// gh is only looked up: running it, even gh --version, makes it write
		// a device id under ~/.local/state.
		program(sys, "gh", nil, true, "only for opening pull requests",
			pick("brew install gh", "see https://cli.github.com")),
	}
	return append(out, closeRequirement(sys, folders))
}

// program checks one program: found on PATH, and runs args (a --version
// that writes nothing; tmux -V, git --version and claude --version leave no
// file behind). No args: it is only looked up.
func program(sys System, name string, args []string, optional bool, why, fix string) Requirement {
	req := Requirement{Name: name, Optional: optional}
	path, err := sys.LookPath(name)
	if err != nil {
		req.Status, req.Detail, req.Fix = Missing, "not found ("+why+")", fix
		return req
	}
	if len(args) == 0 {
		req.Status, req.Detail = Ready, "found at "+Tilde(path, sys.UserHome)
		return req
	}
	out, err := sys.Run(path, args...)
	if err != nil {
		said := firstLine(out)
		if said == "" {
			said = err.Error()
		}
		req.Status = Broken
		req.Detail = "found at " + path + ", but " + name + " " + strings.Join(args, " ") + " failed: " + said
		req.Fix = "run " + name + " " + strings.Join(args, " ") + " in a terminal to see what is wrong"
		return req
	}
	req.Status, req.Detail = Ready, firstLine(out)
	if req.Detail == "" {
		req.Detail = path
	}
	return req
}

// firstLine is the first non-empty line of out, cleaned and kept short.
func firstLine(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return common.CleanLine(l, 100)
		}
	}
	return ""
}

// closeRequirement looks for a plain /close command, which Arbor's :close
// types: in Claude Code's own folder, else in the projects' .claude folders.
func closeRequirement(sys System, folders []Folder) Requirement {
	req := Requirement{Name: "/close command"}
	if sys.CloseCommand == nil {
		req.Status, req.Detail = Missing, "not checked"
		return req
	}
	if sys.CloseCommand(sys.UserHome, "") {
		req.Status, req.Detail = Ready, "a close skill or command in "+Tilde(sys.ClaudeDir, sys.UserHome)
		return req
	}
	have, ticked := 0, 0
	for _, f := range folders {
		if !f.Tick {
			continue
		}
		ticked++
		if sys.CloseCommand("", f.Path) {
			have++
		}
	}
	if ticked > 0 && have == ticked {
		req.Status, req.Detail = Ready, "every new project has one (in its .claude folder or one above it)"
		return req
	}
	skills := filepath.Join(sys.ClaudeDir, "skills")
	req.Status = Missing
	req.Detail = "Arbor's :close needs one, and there is none in " + Tilde(sys.ClaudeDir, sys.UserHome)
	if have > 0 {
		req.Detail += " (" + strconv.Itoa(have) + " of the " + strconv.Itoa(ticked) + " new projects have one of their own)"
	}
	req.Detail += ". Arbor's repository has an example skill in " + CloseExample + ": copy that folder into " + Tilde(skills, sys.UserHome)
	req.Fix = "from a clone of Arbor's repository: mkdir -p " + shellPath(skills, sys.UserHome) +
		" && cp -R " + CloseExample + " " + shellPath(skills, sys.UserHome) + "/"
	return req
}

// CloseExample is where Arbor's repository keeps its example /close skill.
const CloseExample = "contrib/skills/close"

// shellPath writes a path for a command line: as ~/... when that needs no
// quotes, else the whole path in single quotes (a ~ in quotes is not
// expanded).
func shellPath(path, home string) string {
	t := Tilde(path, home)
	plain := true
	for _, c := range t {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("_./~+-", c)) {
			plain = false
			break
		}
	}
	if plain {
		return t
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// Tilde writes a path under home as ~/..., for reading.
func Tilde(path, home string) string {
	if home == "" || path == "" {
		return path
	}
	home = strings.TrimSuffix(home, string(filepath.Separator))
	switch {
	case path == home:
		return "~"
	case strings.HasPrefix(path, home+string(filepath.Separator)):
		return "~" + path[len(home):]
	}
	return path
}
