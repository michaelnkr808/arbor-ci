package tmuxdesk

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestNoClaudeStartMissesTheMCPFlag holds the line mcp.go draws: Arbor's MCP
// servers reach every Claude agent because every Claude command line is built
// by startArgs (through claudeFlags, which adds --mcp-config). So claudeFlags
// may be called from startArgs only, and a tmux command that starts a program
// (new-session, new-window, split-window, respawn-pane, respawn-window,
// display-popup, by full or short name, in a function or a package-level
// const or var: starters) may be built only in the places listed here. A new way to start claude fails this test until it
// goes through startArgs or is added here knowingly (one that never runs
// claude: Arbor itself, a viewer's ssh, the stand-in pane).
func TestNoClaudeStartMissesTheMCPFlag(t *testing.T) {
	allowed := map[string]bool{
		"internal/tmuxdesk/start.go startArgs":          true, // every Claude and Codex agent
		"internal/tmuxdesk/restore.go respawnIn":        true, // the same, in a leftover pane (through startArgs)
		"internal/tmuxdesk/viewer.go StartViewer":       true, // ssh to another computer
		"internal/tmuxdesk/sidebar.go splitHolder":      true, // the stand-in pane
		"internal/tmuxdesk/sidebar.go switchLocked":     true, // the stand-in pane
		"internal/tmuxdesk/sidebar.go recreateSession":  true, // the stand-in pane
		"cmd/arbor/selfstart.go plan":                   true, // Arbor itself
		"cmd/arbor/selfstart.go restart":                true, // Arbor itself
		"cmd/arbor/selfstart.go reuse":                  true, // Arbor itself
		"internal/scenario/harness.go StartArbor":       true, // the test harness starting Arbor
		"internal/scenario/harness.go StartArborWindow": true, // the test harness starting Arbor
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) && path != root {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		starts, flagCalls := startSites(rel, f)
		found = append(found, starts...)
		for _, where := range flagCalls {
			if where != "internal/tmuxdesk/start.go startArgs" {
				t.Errorf("%s calls claudeFlags: only startArgs may", where)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(found)
	found = slices.Compact(found)
	for _, w := range found {
		if !allowed[w] {
			t.Errorf("%s builds a tmux command that starts a program: a Claude agent started there would miss Arbor's MCP servers; build it with startArgs, or list it in this test if it never runs claude", w)
		}
	}
	for w := range allowed {
		if !slices.Contains(found, w) {
			t.Errorf("%s is listed but builds no such command any more: take it off the list", w)
		}
	}
}

// Every tmux command that starts a program, by its full name and its
// short names (tmux takes either, and any unique prefix of a full name,
// which these cover as far as code would write them).
var starters = map[string]bool{
	"new-session": true, "new": true,
	"new-window": true, "neww": true,
	"split-window": true, "splitw": true,
	"respawn-pane": true, "respawnp": true,
	"respawn-window": true, "respawnw": true,
	"display-popup": true, "popup": true,
}

// startSites are the places in a file ("FILE FUNC", or "FILE package level"
// for a package's const and var) that name a tmux command which starts a
// program, and those that call claudeFlags.
func startSites(rel string, f *ast.File) (starts, flagCalls []string) {
	for _, decl := range f.Decls {
		// A function's body, or a package-level const or var (a command
		// name kept in a constant counts where the constant is).
		var body ast.Node
		where := rel + " package level"
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Body == nil {
				continue
			}
			body, where = d.Body, rel+" "+d.Name.Name
		case *ast.GenDecl:
			body = d
		default:
			continue
		}
		ast.Inspect(body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				if s, err := strconv.Unquote(n.Value); err == nil && n.Kind == token.STRING && starters[s] {
					starts = append(starts, where)
				}
			case *ast.CallExpr:
				if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "claudeFlags" {
					flagCalls = append(flagCalls, where)
				}
			}
			return true
		})
	}
	return starts, flagCalls
}

// The guard sees a command by a short name, in a package-level constant or
// variable, and the commands beyond the four long ones.
func TestStartSitesSeesShortNamesAndConstants(t *testing.T) {
	src := `package x
const c = "neww"
var v = []string{"respawn-window"}
func a() { _ = []string{"splitw", "-t", "x"} }
func b() { _ = "display-popup" }
func d() { _ = "respawnp" }
func e() { _ = "send-keys" }
func g() { claudeFlags(nil) }
`
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	starts, calls := startSites("x.go", f)
	if got := strings.Join(starts, ","); got != "x.go package level,x.go package level,x.go a,x.go b,x.go d" {
		t.Fatalf("starts %s", got)
	}
	if len(calls) != 1 || calls[0] != "x.go g" {
		t.Fatalf("claudeFlags calls %v", calls)
	}
}
