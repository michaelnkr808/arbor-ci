# Branches, ship and pause

Branching an agent into its own worktree, folding the branch back, shipping it as a pull request, pausing and resuming it, and looking at its diff. These keys (`b`, `u`, `P`, `w`, `D`) work on the agent under the cursor.

## Agent branches

The idea in plain words: an agent branch is a second copy of an agent working
on a copy of the code. It remembers everything the parent did, but it has its
own folder and its own git branch, so the two can't step on each other.

The parent can also be a Claude session you started yourself in tmux (marked
`outside`, see [Sessions you started yourself](agents.md#sessions-you-started-yourself)).
`b` then works while that session is idle; `u` and `P` on the session itself
only say to branch it first, since the folding and shipping are of the copy.

`b` on an agent. Arbor asks what the copy should do first (that becomes its
first message). The right pane's header says in full what Enter will do, for
example "Branch calm-fern into a new worktree from arbor/calm-fern; uncommitted
work is included. Enter starts, Esc cancels." When Arbor can read the parent's
real context size from its session file (see [Agents](agents.md), token
figures), the header adds "Its context is about 38k tokens, and the branch
replays all of it" (a percentage for Codex); when the size is unknown it says
nothing about size, never an estimate. Enter then does, with no second
question:

1. **Snapshot.** It builds a commit of the parent's code as it is right now,
   uncommitted edits and new files included, `.gitignore` respected, without
   touching the parent's files, index, stash or HEAD (a branch from the project
   folder reads your checkout and writes only git objects). It refuses if a new,
   unignored file looks like a secret (`.env`, keys, credentials) and warns if
   the new files are over 50 MB. The snapshot is taken at Enter, and the notice
   after the start gives its time ("Started calm-fern from the snapshot at
   15:04:05"), followed by any size warning (an agent that is still writing can
   change things a moment later). Esc before Enter makes nothing.
2. **Folder.** A worktree `<home>/worktrees/<project id>/<name>` and a
   branch `arbor/<name>` are made from the snapshot.
3. **Start.** The agent starts in that folder in tmux, forking the parent's
   conversation: `claude --model <the parent's model> --resume <id>
   --fork-session '<instruction>'`, or `codex fork <thread id> -C <folder>
   --no-daemon '<instruction>'`. The child gets the child-session environment
   (no `CLAUDECODE`, `CLAUDE_CODE_*` plumbing or `CODEX_COMPANION_*`) on top of
   the usual key stripping. The parent keeps running untouched.

**Large new files.** Before anything is written (before the snapshot), Arbor
adds up the new, unignored files the snapshot would carry (with a read-only check that runs git with the same hardening as every other git call:
fsmonitor off, hooks and filter programs blanked, a cleaned environment). Normally that is small and Enter goes straight on. Over 50 MB the
question stays open with a warning in its header, "the new, untracked files add
up to about 80 MB, and the branch would carry them. Enter again starts anyway,
Esc cancels", and a second Enter (or Esc) decides; nothing has been written
until then. A size that can't be read goes on (the snapshot refuses what it
must).

If a step fails the later ones do not run (a folder made for a start that failed
is taken back). A trust dialog or Codex's update screen can appear the first
time an agent runs in a repo: the status line says "stuck? Enter shows it"; Arbor
never answers those for you.

The child is listed under its parent. It is an ordinary agent (it follows the
live agent), and Arbor saves its folder, branch, base branch, fork point (the
snapshot commit), parent and paused flag. A worker that a Claude Code lead
started can't be forked. Arbor also records the tmux session, pane id and
process id it started the child in; that record is what lets a fold or a pause
stop the child later (see below).

## Folding an agent branch

The idea in plain words: folding brings a child agent's work home. Its code is
merged into the parent's branch and the parent is told, in a few lines, what the
child did and why. Nothing lands until you press `y`, and if the code can't land
cleanly, no code changes at all: Arbor offers to ask the parent to do the merge
itself.

`u` on an agent branch (or on a top-level agent started in its own worktree):

1. **Commit.** The child's uncommitted changes become a commit on its own
   `arbor/<name>` branch ("arbor: fold <title>"). New files are included,
   `.gitignore` is respected, and a new file that looks like a secret stops the
   fold. This is the only write before you answer.
2. **Summary.** The Fold role writes a short note from a throwaway copy of the
   child's session (`--resume <id> --fork-session`, or `codex exec fork`); the
   child itself is never resumed or typed into. If the role is on another
   program, the copy runs on the child's own program with the role's model when
   it can; with no session to copy, it works from the end of the transcript.
   The copy gets your Code Mode setting (`CLAUDE_CODE_EXPERIMENTAL_CODE_MODE`
   from Arbor's environment, else from the `env` block of your
   `~/.claude/settings.json`) as `--settings '{"env":{...}}'` holding only that
   key, and nothing else from your settings, since Claude Code won't resume a
   session started in Code Mode with Code Mode off. (Code Mode is an experimental
   Claude Code feature; if you don't use it, nothing changes.)
   When the copy still fails, it works from the end of the transcript; the pane says
   why in a few words, and Claude Code's own message goes to the log.
   **The shape of every summary** (fold, finish and ship):
   the prompt asks for two or three sentences on what changed and why, with no
   questions and no list of worries; whatever comes back is cut to 500
   characters at the end of a sentence. The
   pull request body (`P`, or `p` in a fold) is that same text, so there is one
   short note to read. Before the title and body go to GitHub, Arbor puts an
   invisible zero-width space right after the `@` of every `@name`, the `#`
   of every `#123` or `owner/repo#123`, the `-` of `GH-123`, the first
   letter of every closing word ("fixes", "closes", "resolved" and the like), the
   `&` of anything that could be an HTML entity, and the character after a
   backslash escape, so nobody is notified and nothing is linked or closed
   (email addresses stay as they are, and an entity shows as its letters). The
   text looks the same, but a name, number or word copied from it carries that
   hidden character, except inside a fenced code block that is certainly code
   (three or more backticks or tildes at the start of a line after a blank line,
   closed the same way, with no unclosed fence or HTML block before it), which
   is left exactly as written. The commit message (P and the fold merge) gets the
   same hidden character in front of a name after `@`, a number after `#` and
   `gh-`, with no exception for code blocks (a commit closes an issue wherever the
   words stand). A closing word gets it only when an issue or pull request link
   follows (after an optional colon and a space), so "fix: login crash" and
   "Fixes the crash" stay whole and searchable; `&` and backslashes are left alone.
   The summary runs on the smaller model of the Summary
   model setting (haiku by default on Claude Code, see [Settings](settings.md)),
   unless a Fold role names its own model.
3. **The pane** shows the summary (`e` edits it), the files changed since the
   fork point with +/- counts, the result of a dry merge into the parent's
   branch (`git merge-tree`, which changes nothing), whether the parent's folder
   is clean and on its branch, and the ignored files (`node_modules`, `.env`,
   logs) that removing the child's folder would delete.

Then:

- **`y` when the merge is clean:** the question names exactly what changes,
  for example "Merge arbor/x into main? y/n (in ~/code/app, ...)"; the pane
  shows the whole question. Arbor merges the
  exact commit the pane showed (it refuses if the branch moved meanwhile) into
  the parent's branch in the parent's folder, with `--no-ff` and the title and
  summary as the message. The notice gives the merge commit and an exact undo
  that names the commit the branch was on just before (for example "undo: git
  reset --merge 1a2b3c..."); Arbor only shows it and never runs it. It then
  types the summary into the parent through the usual answering path, starting
  "Folded from <child>: ", saying the code is now merged and which files
  changed under it. Only after the merge worked does it stop the child (only
  the tmux pane it recorded starting, see
  [Safety](safety.md#other-sessions-and-other-programs)), remove its folder and
  delete its merged branch. The child is then finished.
  - If the child can't be confirmed as the agent Arbor started, nothing is
    stopped and its folder and branch stay. The code is merged, but the child
    is not shown as folded: it stays a live agent marked "merged, still
    running".
  - If any other tmux pane is still working inside the child's folder (a
    shell, another agent), the folder and the branch stay; the notice names the
    pane, and the row says "folded, folder kept".
- **`y` when the parent's folder has uncommitted changes, or the merge would
  conflict:** no code changes. The pane says plainly, in its first lines, why the direct merge was
  refused ("Because parent's worktree has uncommitted changes (2 files)" or
  "Because the merge would conflict"). Arbor types the summary into the parent
  followed by "Please merge branch arbor/<name> into your branch and resolve
  conflicts." The child keeps running and keeps its folder and branch, and its
  row says "merge asked" (saved, so it survives a restart). The same offer
  appears if the parent's folder changes between the pane and `y`.
  - **Finishing it.** After each poll Arbor checks, off the screen thread and
    with read-only git, whether the child's branch is now part of the parent's
    branch. When the parent has merged it the row says "merged by parent" and
    the status line tells you. Press `u` on it again for one confirm: "Stop
    <child> and remove its worktree and branch arbor/<name>? y/n (folder
    <folder>)". On `y`
    Arbor checks again that the branch is merged and that the child's folder
    has nothing uncommitted, then uses the same guards as a fold's cleanup:
    only the tmux pane it recorded starting is stopped, the folder stays while
    any pane is in it, the branch is deleted only once merged, and the saved
    folder and branch are re-checked as Arbor's own. If a guard refuses, the
    notice says why and nothing more changes. `n` cancels. A finished child
    is then done, with the summary that was sent.
- **`n` or Esc** cancels: nothing is merged, sent or stopped (the commit of step
  1 stays on the child's own branch).

The parent's folder is its own worktree when it has one, or the project folder
for a parent that works there (which must then be on the branch the child
started from). A merge into the project folder under a live parent is the
explicit fold-into-base step, with two more guards: Arbor merges only while the
parent is at rest, meaning idle at its input prompt or done. Working, or
waiting at a permission prompt mid-turn, gives "The parent is busy; fold when
it stops"; a state not known yet (right after a restart, before the first
poll) gives "The parent's state isn't known yet; try again in a moment". This
is checked when you press `u` and again right before the merge, and the question names that folder
and branch. Every saved folder and branch is checked again before git
writes anything: the child's (and an agent parent's) folder must be exactly
`<home>/worktrees/<project id>/<name>` on the branch `arbor/<name>`, and the
child's folder must still be on that branch. A session file edited to point
elsewhere is refused.

**A top-level worktree agent** has no parent agent, so the pane offers two
endings instead: `y` merges into the base branch in the project folder (only
when that folder is clean, on the base branch, and the dry merge is clean; then
the child is stopped and cleaned up as above), or `p` pushes `arbor/<name>` to
`origin` and opens a pull request against the base branch with the summary as
its body (`gh pr create`; the agent, folder and branch stay).

## Shipping and pausing an agent

The idea in plain words: `P` sends an agent's work upstream (commit, push, pull
request) and `w` puts an agent down and picks it up later. Neither merges
anything, and neither removes anything: the folder and the branch stay put.
`P` works on an agent that has its own worktree (an agent branch, or a top-level
agent started in a worktree). `w` works on those, and on an agent Arbor started
in the project folder itself (see the end of the `w` section).

### `P`: commit, push, pull request

The pane shows the branch and the base branch it would be compared with, how
many files are uncommitted, the commit message (the agent's title, then the Fold
role's summary written from a throwaway copy of the agent's session; `e` edits
it) and the files changed since the fork point with +/- counts. A title that is
only the agent's name (an agent started with `c` is titled by its name) says
nothing about the change, so the commit and pull request title is then the
title Claude Code gave the session, or else the summary's first sentence made
into a title ("I created x" becomes "Created x"; kept whole when it fits in
72 characters, else cut at the last word break that fits). An agent started from the base branch has no saved fork point; its
fork point is where its branch and the base branch last shared history (the
same base `D` compares with). If no session
can be copied (a paused or ended agent), the message is a plain
"Changes from <name> on <branch>." that you can edit. Nothing is written until
`y`. Then, one step at a time:

1. Commit everything pending on the agent's `arbor/<name>` branch (new files
   included, `.gitignore` respected; a new file that looks like a secret stops
   it).
2. Push that branch to `origin`: a plain push of that one branch, never forced,
   nothing else. Arbor refuses if the repository's own settings name a program
   to run for pushing.
3. Run `gh pr create --base <base branch> --head <branch> --title <title>
   --body <summary>`. `git` and `gh` run with the stripped environment (no
   API-key variables, no `GIT_*` variables).

With no remote called `origin` it says so and stops after the commit. With no
`gh` installed, or `gh` not logged in, it says so and stops after the push. Any
other failure (a rejected push, a `gh` error) keeps the pane open so `y` can try
again; the commit is not made twice. `n` or Esc cancels with nothing changed.
On success the notice gives the pull request's address; the agent keeps running.

### `w`: pause and resume

`w` on a running agent asks "Pause <name>? y/n (commits its changes; the folder
and branch stay)". On `y`:

1. Arbor commits what is pending on the agent's branch with the message
   "arbor: pause".
2. Arbor stops the agent through the same recorded-identity check a fold uses:
   only the tmux pane and process Arbor recorded when it started the agent. If
   the check fails (Arbor did not start it, the pane now runs something else),
   nothing is stopped, the agent is not paused, and the notice says why (the
   commit stays on the branch).

A resumed agent is started under its own name (`--name` is its tmux session name), so the row keeps that name.

The throwaway copy of an agent's conversation that writes a fold, finish or
ship summary is run by Arbor itself. It is hidden from the list (a session that is a child process of Arbor is never one of your agents).

Pause **never removes the worktree**. The folder, its ignored files (`node_modules`,
`.env`, build output) and the branch stay exactly where they are, because resume
needs the same path. The row shows `paused`. A paused
agent counts as nothing in "needs you", is not marked ended when it stops being
listed, and survives restarts (it is a saved flag on the agent's link, with the session id
the agent's own program knows it by, read at pause time). It can't
be folded until it is resumed; `P` still works on it. Arbor must have started the
agent in tmux (it needs the recorded pane) and, for Claude Code, be able to find
the agent's session id (a few seconds after it starts; otherwise the pause
says so and does nothing).

`w` on a paused agent resumes it, with no question:

1. If the worktree folder is missing (removed by hand, say), Arbor puts it back
   at the same path from the branch (`git worktree add <path> <branch>`).
2. It starts the agent again in that folder in tmux, continuing **its own**
   session, not a fork: `claude --resume <the session id saved at pause>`, or
   `codex resume <thread id> -C <folder> --no-daemon` (the thread is found from
   the folder). The same path keeps Claude Code's lookup of the session working.
   The new agent gets the child-session environment and the usual key stripping,
   and Arbor records its new pane and process so it can later be stopped the
   same way. Until the next poll lists it (and ties it to the same row, as for any
   agent Arbor starts) it shows "starting".

If the start fails the agent stays paused and the notice says why. A resumed Claude Code agent
gets back the model, identity, effort and extra flags Arbor recorded for it,
and skips permission prompts only when it was started that way.

**An agent in the project folder** (started with `^F` on the name question, so
it has no worktree of its own) is paused the same way, minus the git part:
`w` asks "Pause <name>? y/n (stops it and keeps its conversation; nothing is
committed)", and `y` stops only the tmux pane and process Arbor recorded.
Nothing is committed, because other agents may share that folder, and no folder
or branch changes. Its record and conversation stay, and its row shows
`paused`. `w` on it resumes it in the same folder with
`claude --resume <the session id saved at pause>`, under its own name, with its
extra flags, and with permission prompts skipped only when it was started that way. `P`, `u` and `D` still need a worktree of its own.
A Codex agent is paused this way only in a worktree of its own (in a shared
folder Arbor can't tell which of its conversations to continue).

**Right after `:restart`, `R` or a resume** the list still shows the agent's
row from before for a moment, until the next poll lists the new process. `w`
on that row works at once: Arbor's own record of the start (the tmux session,
pane and process it just started, and the conversation it continued) says
which agent it is, and the stop acts only on that process.

## Diffs in the right pane

The idea in plain words: an agent with its own folder and branch has been
changing code, and this is the quick way to look at what it did without leaving
Arbor.

`D` on an agent that has its own worktree (an agent branch, or an agent started
in a worktree) turns the right pane into a diff. Pressing `D` again cycles:

1. the normal pane,
2. **against the fork point**: what this agent itself changed since it was
   forked or started,
3. **against the base branch**: everything this branch would add to the base
   branch, measured from the merge-base (where the two last agreed), so changes
   the base made after the fork are not shown backwards; this is what would land
   when it is folded back,
4. the normal pane again (a step with nothing to compare with, such as a
   missing fork point, is skipped).

The pane lists the changed files with `+` and `-` line counts, then the diff
with added and removed lines colored. Uncommitted changes and new files are
included. Scroll with Shift+Up and Shift+Down or the mouse wheel (the same in
vim mode). The diff is read once when you press `D`; press `D` through the
cycle to read it again. Moving to another agent puts the right pane back to
normal.

Output is capped at 256 KB, and a diff that is longer shows a note saying so at
the bottom (run `git diff` in the worktree for the rest); at most 500 files are
listed. No external diff or textconv program is run, and control characters in
the files are removed, the same hardening as the review.

On an agent without its own worktree, `D` does nothing but say so.

### Notes on lines of a diff

The idea in plain words: while you read an agent's diff you can leave a note
on a line, or on a few lines, the way you would comment on a pull request, and
then send all of them to the agent at once as one message.

One rule decides where the keys go. `Tab`, whenever a diff is open or opening
for the agent under the cursor and is what the panel shows, gives the diff the
keys at once and is never refused: not while the diff is still read, not before it is drawn (`D` and
`Tab` in one go), not when it has no changes, not when it could not be read.
While the diff has the keys, only `Esc` and `Tab` give them back to the
list; every other key is a notes key or is ignored. When no note can be taken
(the diff is still read, has no changes, or could not be read), the panel's
title says so ("diff · notes (reading)", "diff · notes (no note here)"), every
key but `Esc` and `Tab` is ignored, and the bottom line says why, counts the
keys ignored and says that `Esc` gives the keys back. No pause and no `Enter`
ends that. When the diff shows, the notes are on and the bottom line says so;
keys typed while it was read were ignored, and what you type from then on is
notes keys, which at worst move the line cursor or open the note box.

If the diff loses the keys in a way you did not press (the diff closed, its
row changed under the cursor by a click or a poll, the agent is gone), the
keys do not go to the list either: they are held until `Esc`, and only
`Esc`, which does nothing else (a `:close` waiting for its agent goes on).
The bottom line says what happened and "Esc to use the list" for as long as
it lasts, through polls; anything else said meanwhile stays in front of a
short "Keys held; Esc to use the list". When the hold took a note you were typing (the box closed with text in it), the line that says what happened to that text (kept, or gone with the record) is always shown, first, and anything said in the same moment follows it. A diff note you were writing and no sent notes make the quit question say "The diff note you were writing is not sent ...". The hold takes every key before an
offer or a question on the list could, and an offer to answer the other
agents is dropped, as when a panel opens. `Shift+Up` and `Shift+Down` still scroll the pane
(they are not counted as keys ignored). When another panel or the palette
is open, its own keys work as usual, and the hold applies when it closes.
With something else over the diff (answer mode, a question, a reply box),
`Tab` is what it is without notes. "Notes are on" is only said while the
diff has the keys.

Once the diff has the keys, the panel's title becomes "diff · notes" and its last line lists the
keys. A line cursor `▸` appears
with each line's number beside it (new-file numbers; a removed line shows its
old number).

| Key | What it does |
|---|---|
| `j` `k` (or the arrows) | Move the line cursor; `Ctrl+D` `Ctrl+U` (`PgDn` `PgUp`) ten lines, `g` `G` the first and the last |
| `v` | Start a range at the cursor (`┃` marks it), or drop it. A range stays inside one hunk: moving out of it says so |
| `Enter` | Write a note on the line or the range. On a line that already has a note, change that note |
| `n` `N` | The next or the previous note |
| `Ctrl+S` | Send all of the agent's notes as one message |
| `Ctrl+X` | Drop all of the agent's notes (say, after you sent them by hand from the agent's box). It asks first, on the panel and the bottom line: `y` drops them, `n` or `Esc` keeps them, and another `Ctrl+X` (a key held down) only asks again |
| `Esc` | Drop the range; without one, give the keys back to the list (`Tab` does too) |
| `D` | The other view of the diff (fork point or base branch). The keys stay in the diff: it is read again, keys meanwhile are ignored as while any diff is read, and the cursor is placed again. Only `Tab` and `Esc` give the keys back, so text typed blind in the notes can at worst move the cursor or open the note box |

`Enter` opens a box like the reply box, headed "Note on PATH line 41 (Enter
keeps it, Esc cancels):". `Ctrl+J` or `Alt+Enter` starts a new line, `Enter`
keeps the note, `Esc` cancels, and on a note being changed `Ctrl+X` drops it
(an empty note is dropped too); `Ctrl+X` coming right behind it only asks about dropping all of them. `Ctrl+S` in the box only says to keep the
note with `Enter` first. A noted line shows `•` beside its number, and
the pane's last line counts the notes ("2 notes · ..."), also when the diff
does not have the keys.

The notes belong to the agent's record and live in memory while Arbor runs.
A record is the agent's node together with its worktree, branch and fork
point (for an agent Arbor did not start, its folder and its pane, which stay
the same through `/clear`, `/resume` and a restart in place, so its notes and
an open note box stay too; `w` stopping it, or a restart that puts it in a new
pane, makes it a different record: its notes are dropped at the next poll and the
bottom line and the daily log say so, with how many), so a new agent that is given an old record's id
never sees the old agent's notes. Notes whose
record is gone are dropped at the next poll, with a line saying how many; a record with a worktree moved to
another project takes its notes along. The notes of an agent Arbor did not
start never move to another record: in its folder that could only be another
agent. If two such agents work in one folder and Arbor can't tell them apart
(no pane), `Ctrl+S` sends nothing, says so and keeps the notes. Otherwise:
leaving the diff, moving to another agent or cycling `D` keeps them, and so
does the agent's row changing under you (an agent Arbor just started being
listed, a restart): the diff, the keys and an open note box stay with it. When
the agent's diff really goes away while the note box is open, the box closes
and says so; text typed in it is kept, and `Enter` on that line in its diff
brings it back, with a space after it so what you type next starts a new word.
When the agent's record itself is gone (it was deleted), the box says the note
went with it. Either way the keys are held until `Esc`, as when the diff
loses the keys by itself: keys typed after it never run on the list.

When the diff is read again (each `D`, and right before a send), the line
cursor stays on its line, found by file and line number; a range whose lines
are no longer there, or would now cover two hunks, is dropped and that is said.
When the code under a note is no longer what it was, the note is marked `!`
and counted as changed; it is still sent, with the lines as they were when you
wrote it, and says so. A diff longer than Arbor shows is cut, and a note on a
line past the cut is never marked changed for that: nothing is known there. Notes on lines another view of the diff
shows are counted as "not in this view". Quitting Arbor with `q` or `:quit` while notes are not sent asks first ("2 diff notes (1 agent) are not sent and will be lost if you quit. Quit anyway? y/n"): `y` quits and the notes are lost, any other key keeps Arbor running and the notes. `Ctrl+C` quits at once, as it does with closes under way.

`Ctrl+S` sends one message through the same path as a reply (`r`), with the
same checks and refusals: an agent asking a question or in a menu gets nothing
and the notes stay. While a reply (or a key) is being typed into an agent,
`Ctrl+S` is refused ("A reply to NAME is still being sent"), and so is a send
whose look at the screen comes back while one is; the notes stay. An agent that is working gets the message held, the way
`r` holds one, and Arbor sends it when the agent is at rest ("Held 2 notes for
NAME: they are sent when NAME is at rest"). An agent that already has a held
message is refused ("NAME already has a held message; r on NAME to see it"),
and the notes stay; they are never added to the held one. That is the same when
another window held a message for the agent while the notes were being looked
at or held:
no box opens with the notes' text and nothing is kept for `r`; the notes stay
the one copy. An agent shown beside
Arbor is put back first ("Put NAME back where it came from, so the notes go to
it."), then the notes are sent to it. If the send is then refused, the notice still
says the agent was put back. The diff is read again right before the
send, so the changed marks are up to date. Once sent, the notes go ("Sent 2
notes to NAME"); notes written while the send was under way stay. If the text
may have been left in the agent's input box, the notes stay and the next
`Ctrl+S` asks before sending them again.

The message is plain text. For Claude Code:

```
2 notes on your changes, from the diff against the fork point (abc1234):

1. auth/login.go, line 41
   +     if user == nil {
   Note: check the nil case returns 404, not 500.

2. auth/login.go, lines 61-63, and removed line 61 (old numbering)
         a := 1
   -     b := 2
   +     b := 3
   (1 more line not quoted)
   Note: Use helper() from util.go instead.
```

At most three lines are quoted per note, each cut at 200 characters; the note
itself is never cut. A tab in a quoted line arrives as four spaces, because the
message gets the same cleaning as a reply. Notes from different views of the diff name their view on
each note. Codex gets the same notes on one line (`[1] path line 41: "quote"
-- note`), since a line break would send its message early.

The message has the reply box's limit: 10,000 characters for Claude Code and
2,000 for Codex, counted after the same cleaning a reply gets. A held message
has the same limit. A note that would make the message longer is refused, with
the box left open ("That note would make the message longer than 10,000
characters (N now); shorten it, or send the notes first (Ctrl+S)"), never cut.
