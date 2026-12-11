// Package programs is the list of agent programs Arbor knows (Claude Code,
// Codex, OpenCode) and, for each one, what Arbor may do with it.
//
// The idea in plain words: every agent is its own program in a tmux pane, and
// Arbor's keys and commands work above it. Each program is a different animal:
// Arbor can stop and bring back a Claude agent, only pause a Codex agent in a
// worktree of its own, and do almost nothing to an OpenCode agent yet. This
// file is the one place that says so, action by action. A program that is not
// on the list (a typo, a saved word from a newer Arbor, a program Arbor has no
// row for yet such as Antigravity or Ollama) gets the unknown row, which
// refuses everything. Nothing here is read from a file: the list is built into
// Arbor, because any file in Arbor's home is something an agent could edit.
//
// This package imports nothing else in Arbor, so every part of Arbor can read
// it. Each answer in the Claude Code and Codex rows names the code that does
// (or refuses) that action today ("dir/file.go Func, Func; dir/file.go Func",
// from internal/); those rows describe today's behaviour and must not change
// it. The rows can't be changed from outside: every lookup hands out a copy,
// and the parts a copy would share are unexported.
package programs

import (
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

// Action is one thing Arbor might do with an agent of some program.
type Action int

// The actions. A row that does not name an action refuses it.
const (
	// StartPicker is a person starting one with the c picker's plain choice
	// (no identity). Today that choice always runs Claude Code.
	StartPicker Action = iota + 1
	// StartIdentity is any start from an identity (a role file): an identity
	// picked in the c picker counts here, not as StartPicker, and so do a
	// lead's request for a new specialist and a lead's own start. A program
	// a person may start but an identity may not (OpenCode) can therefore
	// never come in through an identity picked in the picker.
	StartIdentity
	// Reply is typing into the agent: r, held messages, numbered answers.
	Reply
	// Notify is counting it in "needs you", notifications and the inbox.
	Notify
	// Usage is the context figure on its row.
	Usage
	// Pause is w: stop it and bring the same conversation back later.
	Pause
	// Branch is work on its branch and worktree: starting a new agent from
	// its conversation (a fork, b), and u folding its branch back and
	// cleaning up its worktree (agentops/agentfold.go foldKindRefusal).
	Branch
	// Close is :close: /close, then a fresh conversation under the same name.
	Close
	// Restart is :restart: stop it and start it again where it was.
	Restart
	// BringBack is offering it back after a reboot or a lost session (R).
	BringBack
	// Delete is d: end its process and forget it.
	Delete
	// ReviewManual is a review a person asks for (a review role, :review).
	ReviewManual
	// AutoReview is the automatic review of a pull request the autopilot
	// opened, posted with nobody watching. A program whose tools can change
	// files never gets it (the owner's rule): Claude Code's review runs with
	// its tools off (--tools ""), Codex's in a read-only sandbox.
	AutoReview
	// OutsideCheck is "arbor check N": the outside review a lead asks for,
	// posted with nobody watching. The same rule holds.
	OutsideCheck
	// Headless is Arbor's own small jobs (summaries, the usage refresh) and
	// headless roles: the Settings provider.
	Headless
	Drive
)

// allActions is every action, in a fixed order.
var allActions = []Action{StartPicker, StartIdentity, Reply, Notify, Usage, Pause, Branch, Close, Restart, BringBack, Delete, ReviewManual, AutoReview, OutsideCheck, Headless, Drive}

// Actions is every action, in a fixed order (a new slice each call).
func Actions() []Action { return slices.Clone(allActions) }

// Rule is a row's answer for one action.
type Rule struct {
	// Allowed is true when Arbor may do it.
	Allowed bool
	// Reason is a plain sentence for a person when it is refused, "" when
	// allowed.
	Reason string
	// Note is a condition on an allowed action, in plain words ("only in a
	// worktree of its own"); the code named in Ref enforces it.
	Note string
	// Ref names the code that does or refuses this today (Claude Code and
	// Codex rows only), as "dir/file.go Func, Func; dir/file.go Func".
	Ref string
}

// Tracking says how Arbor follows an agent of this program between polls.
type Tracking int

const (
	// TrackNone: Arbor does not follow it (the unknown row).
	TrackNone Tracking = iota
	// TrackByProcess: the node is bound to the agent's process (Claude).
	TrackByProcess
	// TrackByRowKey: the node follows its row key, the tmux name; no process
	// is ever bound to it.
	TrackByRowKey
)

// FirstPrompt says how an identity's prompt reaches a new agent.
type FirstPrompt int

const (
	// PromptNone: Arbor gives it no prompt.
	PromptNone FirstPrompt = iota
	// PromptFlag: a command-line flag names the prompt file.
	PromptFlag
	// PromptTyped: Arbor types it as the first message once the program's
	// input line shows.
	PromptTyped
)

// StateFrom says where Arbor reads whether the agent is working, idle or
// needs you.
type StateFrom int

const (
	// StateNone: Arbor can't tell; the row says "running".
	StateNone StateFrom = iota
	// StateFromSession: the program's own session files.
	StateFromSession
	// StateFromScreen: the bottom lines of its pane.
	StateFromScreen
)

// Kind is one program Arbor knows. A Kind is a copy: changing its fields
// changes nothing for the next caller.
type Kind struct {
	// ID is the word roles and settings.json use ("claudecode", "codex",
	// "opencode"); "" for the unknown row.
	ID string
	// Runtime is the word a saved agent carries (tree.Node.AgentRuntime).
	Runtime string
	// Program is the program's file name, looked for on the PATH.
	Program string
	// Name is what a person sees.
	Name string
	// AsksByDefault is true when the program asks before it edits files or
	// runs commands unless the person chose to skip that.
	AsksByDefault bool
	// Warning is the line a start must show, "" when none.
	Warning string
	// Tracking, FirstPrompt and State: see their types.
	Tracking    Tracking
	FirstPrompt FirstPrompt
	State       StateFrom

	modelsArgs []string
	rules      map[Action]Rule
	modelCheck func(name string) string
}

// Known reports whether k is a program Arbor has a row for.
func (k Kind) Known() bool { return k.ID != "" && k.rules != nil }

// ModelsArgs are the words after Program that print the models the person's
// own login offers, one per line (see ParseModels); nil when Arbor does not
// ask the program. A new slice each call.
func (k Kind) ModelsArgs() []string { return slices.Clone(k.modelsArgs) }

// Rule is k's answer for an action. An action the row does not name is
// refused, so a forgotten line can only ever refuse.
func (k Kind) Rule(a Action) Rule {
	if r, ok := k.rules[a]; ok {
		if !r.Allowed && r.Reason == "" {
			r.Reason = k.Name + ": Arbor can't do that"
		}
		return r
	}
	return Rule{Reason: k.refusal()}
}

// May reports whether Arbor may do a with an agent of k, and why not.
func (k Kind) May(a Action) (bool, string) {
	r := k.Rule(a)
	if r.Allowed {
		return true, ""
	}
	return false, r.Reason
}

// Allows is May without the reason.
func (k Kind) Allows(a Action) bool { ok, _ := k.May(a); return ok }

func (k Kind) refusal() string {
	if !k.Known() {
		return "Arbor doesn't know this program, so it does nothing with it"
	}
	return "Arbor can't do that with " + k.Name + " agents yet"
}

// OnPath reports whether k's program is on the PATH, using lookPath
// (exec.LookPath when nil). The unknown row is never available. A start
// should run the full path the lookup found, not the bare name: the pane's
// shell may have another PATH.
func (k Kind) OnPath(lookPath func(string) (string, error)) bool {
	if !k.Known() || k.Program == "" {
		return false
	}
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	_, err := lookPath(k.Program)
	return err == nil
}

// The program IDs.
const (
	IDClaudeCode = "claudecode"
	IDCodex      = "codex"
	IDOpenCode   = "opencode"
)

func yes(ref string) Rule         { return Rule{Allowed: true, Ref: ref} }
func yesIf(note, ref string) Rule { return Rule{Allowed: true, Note: note, Ref: ref} }
func no(reason, ref string) Rule  { return Rule{Reason: reason, Ref: ref} }
func notYet(name, what string) Rule {
	return Rule{Reason: "Arbor can't " + what + " " + name + " agents yet"}
}

// claudeCode is Claude Code. Its row is what Arbor does today.
var claudeCode = Kind{
	ID: IDClaudeCode, Runtime: "claude", Program: "claude", Name: "Claude Code",
	AsksByDefault: true,           // tmuxdesk/start.go claudeFlags: --dangerously-skip-permissions only when chosen
	Tracking:      TrackByProcess, // tracking/kinds.go BindsByProcess: the rule binds Claude records by process
	FirstPrompt:   PromptFlag,     // tmuxdesk/start.go claudeFlags: --append-system-prompt-file
	State:         StateFromSession,
	rules: map[Action]Rule{
		StartPicker:   yes("agentsview/agents_picker.go agentOptions"),
		StartIdentity: yes("app/agentstart.go applyRole; agentsview/agents_specialists.go StartSpecialist"),
		Reply:         yes("agentsview/answer.go answerTargetOf; agentsview/held.go sendHeld"),
		Notify:        yes("agentsview/notify.go DiffAgents"),
		Usage:         yes("agentsview/agents_tokens.go tokenTargets"),
		Pause:         yes("agentops/ship.go planFolder, startPause"),
		Branch:        yes("agentsview/agents_branch.go BranchSource; agentops/agentfold.go foldKindRefusal"),
		Close:         yes("app/close.go closeCheck; agentops/refresh_check.go RestartRefusal"),
		Restart:       yes("agentops/restartall.go planRestart"),
		BringBack:     yes("agentops/restore.go restartCandidate; agentsview/agents_repair.go staleNodes"),
		Delete: yesIf("one Arbor started only in the pane it recorded; one started outside Arbor only through its recorded Claude process, never its pane; a paused or restart-stopped one is only forgotten",
			"agentops/deleteagent.go planDelete, planDeleteStarted, planDeleteOutside, planDeleteUnrecorded"),
		ReviewManual: yes("review/review.go Refusal"),
		AutoReview: yesIf("only as the fallback when Codex or your own checker can't be used or fails; it runs with its tools off",
			"outsidecheck/outsidecheck.go run, Review; llm/headless/args.go buildArgs"),
		OutsideCheck: no("arbor check never uses Claude Code: its point is a second opinion that is not Claude", "outsidecheck/check.go CheckPR"),
		Headless:     yes("keys/providers.go Providers; agentops/roleprovider.go ProviderForRole"),
		Drive:        yes("app/autopilot.go autopilotUsable, autopilotAgents, autopilotTarget; app/leadkeep.go leadRows; app/close.go closeCheck, closeAfterPollOne; agentsview/agents_lead.go SetProjectLead"),
	},
}

// codex is the Codex CLI. Its row is what Arbor does today.
var codex = Kind{
	ID: IDCodex, Runtime: "codex", Program: "codex", Name: "Codex",
	AsksByDefault: true,            // tmuxdesk/start.go codexFlags: the bypass flag only when chosen
	Tracking:      TrackByRowKey,   // tracking/kinds.go ListsByProcess: a Codex row is matched by its key
	FirstPrompt:   PromptTyped,     // tmuxdesk/start.go checkCodexFields; agentsview/agents_codex.go takeCodexPrompt
	State:         StateFromScreen, // agentsview/agents_codex.go
	rules: map[Action]Rule{
		StartPicker:   no("The picker's plain choice starts Claude Code; Codex starts from a Codex identity", "agentsview/agents_picker.go agentOptions"),
		StartIdentity: yes("app/agentstart.go applyRole; agentsview/agents_specialists.go StartSpecialist"),
		Reply:         yes("agentsview/answer.go answerTargetOf; agentsview/held.go sendHeld"),
		Notify:        yes("agentsview/notify.go codexSeen, diffCodex"),
		Usage:         yes("agentsview/agents_tokens.go tokenTargets"),
		Pause:         yesIf("only in a worktree of its own; it comes back by its folder", "agentops/ship.go planFolder, startPause; agentsview/agents_resume.go resumeSession"),
		Branch:        yes("agentsview/agents_branch.go BranchSource, programOf; agentops/agentfold.go foldKindRefusal"),
		Close:         no("Arbor doesn't close Codex agents; quit it in its pane", "app/close.go closeCheck; agentops/refresh_check.go RestartRefusal; agentops/restartall.go planRestart"),
		Restart:       no("Arbor doesn't restart Codex agents; quit it in its pane", "agentops/restartall.go planRestart"),
		BringBack:     no("Arbor doesn't bring Codex agents back after a restart", "agentops/restore.go restartCandidate, repairStale; agentsview/agents_repair.go staleNodes"),
		Delete: yesIf("one Arbor started only in the pane it recorded; a paused or restart-stopped one is only forgotten; one started outside Arbor is refused",
			"agentops/deleteagent.go planDelete, planDeleteStarted, planDeleteUnrecorded"),
		ReviewManual: yes("review/review.go Refusal"),
		AutoReview: yesIf("when the automatic review is on and Settings' outside checker is Codex, its checks per day are above 0, Codex is installed and not near its plan limit, and today's checks are not used up",
			"outsidecheck/outsidecheck.go claim, Choose, run, Review"),
		OutsideCheck: yesIf("when Settings' outside checker is Codex, its checks per day are above 0, Codex is installed and not near its plan limit, and today's checks are not used up",
			"outsidecheck/check.go CheckPR; outsidecheck/outsidecheck.go Choose"),
		Headless: yes("keys/providers.go Providers; agentops/roleprovider.go ProviderForRole"),
		Drive:    no("Arbor types into a Codex agent only when you reply; it never drives one on its own", "app/autopilot.go autopilotUsable, autopilotAgents, autopilotTarget; app/leadkeep.go leadRows; app/close.go closeCheck, closeAfterPollOne; agentsview/agents_lead.go SetProjectLead"),
	},
}

// openCode is the OpenCode CLI. It always runs with --standalone (a bare
// command starts a shared background service that outlives the pane), and it
// does not ask before it acts. In the first version only a person starts it,
// from the picker, with the warning shown.
var openCode = Kind{
	ID: IDOpenCode, Runtime: "opencode", Program: "opencode", Name: "OpenCode",
	AsksByDefault: false,
	Warning:       "OpenCode does not ask before it edits files or runs commands",
	Tracking:      TrackByRowKey,
	FirstPrompt:   PromptTyped,
	State:         StateNone,
	modelsArgs:    []string{"models", "--standalone"},
	rules: map[Action]Rule{
		StartPicker:   {Allowed: true, Note: "a person starts it, with the warning shown", Ref: "agentsview/agents_picker.go agentOptions; agentsview/agents_picker_program.go programProblem, cycleProgram"},
		StartIdentity: {Reason: "An identity, a lead or the autopilot can't start an OpenCode agent: it does not ask before it acts, so only you start one, from the picker"},
		Reply:         notYet("OpenCode", "tell when to type into"),
		Notify:        notYet("OpenCode", "read the state of"),
		Usage:         notYet("OpenCode", "read the usage of"),
		Pause:         {Reason: "Arbor doesn't stop OpenCode agents yet; quit it in its pane"},
		Branch:        notYet("OpenCode", "branch"),
		Close:         {Reason: "Arbor doesn't close OpenCode agents yet; quit it in its pane"},
		Restart:       {Reason: "Arbor doesn't restart OpenCode agents yet; quit it in its pane"},
		BringBack:     notYet("OpenCode", "bring back"),
		Delete:        {Reason: "Arbor doesn't stop OpenCode agents yet; quit it in its pane"},
		ReviewManual:  {Reason: "Reviews on OpenCode come later"},
		AutoReview:    {Reason: "OpenCode's tools can change files, so it never posts a review with nobody watching"},
		OutsideCheck:  {Reason: "OpenCode's tools can change files, so it never posts a review with nobody watching"},
		Headless:      {Reason: "Arbor's own small jobs run on Claude Code or Codex, not OpenCode"},
		Drive:         {Reason: "Arbor never types into an OpenCode agent on its own"},
	},
	modelCheck: openCodeModelProblem,
}

// unknown is the row of every program Arbor does not know: it refuses all.
var unknown = Kind{Name: "unknown program"}

// ---- row keys ----

// The Agents view's row key of an agent of some program is "<word>:<id>":
// "claude:<list id>" for Claude Code, "codex:<tmux name>" for Codex, the
// program's runtime word for every other known program, and "unknown:<id>"
// for a record of a program Arbor does not know. These are the only
// encoder and decoder of that shape (docs/reference/agent-tracking.md, "Row
// keys"): a key of no program ("tmux:", "node:", "worker:", ...) is read by
// none of them, and a record of an unknown program can never get a Claude
// key, or the "tmux:" key a started Claude agent waits under, so it can't
// be taken for one. Keys live in memory only (tree.Node.LiveKey is not
// saved), so a change of shape needs no migration.

// unknownKeyWord is the key word of the unknown row.
const unknownKeyWord = "unknown"

func (k Kind) keyWord() string {
	if !k.Known() {
		return unknownKeyWord
	}
	return k.Runtime
}

// RowKey is the row key of an agent of k known by id.
func (k Kind) RowKey(id string) string { return k.keyWord() + ":" + id }

// KeyID is the id in key when key is a row key of k.
func (k Kind) KeyID(key string) (string, bool) { return strings.CutPrefix(key, k.keyWord()+":") }

// OfKey is the program a row key names, and the id in it; ok is false for
// a key of no program.
func OfKey(key string) (k Kind, id string, ok bool) {
	for _, k := range append(All(), unknown) {
		if id, ok := k.KeyID(key); ok {
			return k, id, true
		}
	}
	return unknown, "", false
}

// ClaudeKey is the row key of the Claude Code session listed as id, and
// ClaudeKeyID the list id in a Claude Code row key.
func ClaudeKey(id string) string            { return claudeCode.RowKey(id) }
func ClaudeKeyID(key string) (string, bool) { return claudeCode.KeyID(key) }

// CodexKey is the row key of the Codex agent in tmux session name, and
// CodexKeyID the tmux name in a Codex row key.
func CodexKey(name string) string          { return codex.RowKey(name) }
func CodexKeyID(key string) (string, bool) { return codex.KeyID(key) }

// ClaudeKeyIDOf and CodexKeyIDOf are the id in key, or key itself when it is
// not a row key of that program (as strings.TrimPrefix).
func ClaudeKeyIDOf(key string) string { id, _ := ClaudeKeyID(key); return id }
func CodexKeyIDOf(key string) string  { id, _ := CodexKeyID(key); return id }

// IsClaudeKey and IsCodexKey report whether key is a row key of that program.
func IsClaudeKey(key string) bool { _, ok := ClaudeKeyID(key); return ok }
func IsCodexKey(key string) bool  { _, ok := CodexKeyID(key); return ok }

// IsClaudeCode and IsCodex name the two programs whose agents Arbor has run
// from the start, for the code that still treats them one by one.
func (k Kind) IsClaudeCode() bool { return k.ID == IDClaudeCode }
func (k Kind) IsCodex() bool      { return k.ID == IDCodex }
func (k Kind) IsOpenCode() bool   { return k.ID == IDOpenCode }

// kinds is every known program, in the order a list shows them.
var kinds = []Kind{claudeCode, codex, openCode}

// All is every known program, in the order a list shows them (copies).
func All() []Kind { return slices.Clone(kinds) }

// ByID is the program with this ID (as roles and settings write it), or the
// unknown row. The match is exact: "" is unknown here.
func ByID(id string) Kind {
	for _, k := range kinds {
		if k.ID == id {
			return k
		}
	}
	return unknown
}

func ByProgram(program string) Kind {
	for _, k := range kinds {
		if program != "" && k.Program == program {
			return k
		}
	}
	return unknown
}

// ByRuntime is the program a saved agent's runtime word names, or the
// unknown row. The match is exact, with one rule: "" is Claude Code. An
// agent saved before the word existed has none (tree's loader fills in
// "claude"), and Arbor treats "" as Claude in memory too
// (agentops/ship.go startResume, agentsview/agents_branch.go where a started
// agent is added), so every runtime check today reads "" as Claude.
func ByRuntime(runtime string) Kind {
	if runtime == "" {
		return claudeCode
	}
	for _, k := range kinds {
		if k.Runtime == runtime {
			return k
		}
	}
	return unknown
}

// ---- models ----

// MaxModelName is the longest model name Arbor accepts.
const MaxModelName = 120

// MaxModels is the most names ParseModels keeps.
const MaxModels = 500

// MaxModelsOutput is the most of a models command's output ParseModels
// reads; the rest is ignored without being copied.
const MaxModelsOutput = 1 << 20

// maxModelLines is the most different lines ParseModels looks at.
const maxModelLines = 10 * MaxModels

// maxModelLine is the longest line ParseModels cleans; a longer one can't be
// a name, even with colour codes around it.
const maxModelLine = 1024

// CheckModel says why name can't be used as a model of k, "" when it can. A
// program with no model rule here refuses every name: Claude Code and Codex
// model names are checked where they are used (keys.ValidAgentModelName,
// the Codex start).
func (k Kind) CheckModel(name string) string {
	if k.modelCheck == nil {
		return "Arbor has no model rule for " + k.Name + " here"
	}
	return k.modelCheck(name)
}

// openCodeModel is OpenCode's "provider/model" name, with an optional
// "#variant" (an effort level such as #high). The provider is one word; the
// model may have more parts ("openrouter/qwen/qwen3-coder") and the marks
// Ollama names use ("ollama/gpt-oss:20b"). Every part starts with a letter or
// digit, so no part can read as a flag. ASCII only.
var openCodeModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(/[A-Za-z0-9][A-Za-z0-9._:@+-]*)+(#[A-Za-z0-9][A-Za-z0-9._-]*)?$`)

// otherMakers are the makers whose models run on their own programs (Claude
// Code, Codex), which Arbor starts directly.
var otherMakers = []string{"anthropic", "openai"}

// RefusedMakerReason is the reason a Claude or OpenAI model is refused inside
// OpenCode.
const RefusedMakerReason = "Anthropic and OpenAI models have their own programs (Claude Code and Codex), and Arbor starts those directly, so it won't run them inside OpenCode"

// openCodeModelProblem is OpenCode's model rule.
func openCodeModelProblem(name string) string {
	switch {
	case name == "":
		return "No model name"
	case len(name) > MaxModelName:
		return "That model name is too long"
	case !openCodeModel.MatchString(name):
		return "An OpenCode model is written provider/model, such as opencode/big-pickle (letters, digits and . _ - : @ + only, with #variant at the end)"
	case refusedMaker(name):
		return RefusedMakerReason
	}
	return ""
}

// refusedMaker reports whether any part of name, split at every mark that is
// not a letter or digit, is "anthropic" or "openai" in any case: so
// openrouter/anthropic/..., amazon-bedrock/anthropic.claude-... and
// azure-openai/... are refused, and no guess is made from words like "claude".
func refusedMaker(name string) bool {
	parts := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	for _, p := range parts {
		if slices.Contains(otherMakers, p) {
			return true
		}
	}
	return false
}

// ansiCode is a terminal colour or control sequence (CSI, or OSC such as a
// title, which ends at BEL, ESC \ or the end of its line).
var ansiCode = regexp.MustCompile(`\x1b(\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b\n]*(\x07|\x1b\\)?)`)

// ParseModels reads what k's models command printed (ModelsArgs): one name
// per line. Only the first MaxModelsOutput bytes are read (a line cut there
// is dropped), and at most maxModelLines different lines. Colour codes and
// spaces around a line are dropped; a line that is not a usable name is
// skipped, and a name the rule refuses for its maker is counted in refused
// instead of listed. Names come back in the program's order, each once, at
// most MaxModels.
func (k Kind) ParseModels(output string) (names []string, refused int) {
	if k.modelCheck == nil {
		return nil, 0
	}
	if len(output) > MaxModelsOutput {
		output = output[:MaxModelsOutput] // no copy
		if i := strings.LastIndexByte(output, '\n'); i >= 0 {
			output = output[:i]
		} else {
			output = ""
		}
	}
	seen := map[string]bool{}
	for output != "" && len(seen) < maxModelLines {
		var line string
		line, output, _ = strings.Cut(output, "\n")
		if len(line) > maxModelLine {
			continue
		}
		name := strings.TrimSpace(ansiCode.ReplaceAllString(line, ""))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		switch why := k.CheckModel(name); {
		case why == RefusedMakerReason:
			refused++
		case why != "":
		case len(names) < MaxModels:
			names = append(names, name)
		}
	}
	return names, refused
}

// Shown is a saved runtime word as Arbor shows it or hands it out (a row's
// mark, list --json, the hook payload): a known program's own word ("" is
// Claude Code's "claude"); another word as saved when it is only letters,
// digits, dashes and underscores, cut to 20 characters; "unknown" for
// anything else. The word comes from a file a person or an agent could edit,
// so it is never shown as written.
func Shown(saved string) string {
	if k := ByRuntime(saved); k.Known() {
		return k.Runtime
	}
	for _, r := range saved {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
		if !ok {
			return "unknown"
		}
	}
	if len(saved) > 20 {
		return saved[:20]
	}
	return saved
}
