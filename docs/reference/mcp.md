# MCP servers

Arbor can give every Claude agent it starts the same MCP servers, from one list in its own home. You keep the list once, and each agent of a project gets the servers that are on for that project, whether you started it, resumed it, restarted it, branched it or moved it in. Arbor never writes into Claude Code's own files (`~/.claude.json`, a project's `.mcp.json`, your settings): the servers are handed to each agent on its command line, by file.

## Adding a server

```
arbor mcp add github --all < github.json
```

The definition comes on standard input, never as an argument, so a key in it never shows in the process list or your shell's history. It is one server written the way Claude Code takes it; any of these forms works:

- `{"type": "http", "url": "https://...", "headers": {"Authorization": "Bearer ${GITHUB_TOKEN}"}}` (a bare definition: the name is the one you give)
- `{"github": {...}}` or `"github": {...}`
- a whole `{"mcpServers": {"github": {...}}}` block, as Claude Code's docs show one (with several servers in it, the one you name is taken)

Where it is on:

- `--all`: every project, and agents in no project.
- `--project NAME` (again for more): those projects only. A name or a project id.
- Neither: a new server starts off. Given again for a server that is there already, it replaces the definition and keeps where it was on, off included (the y/n and the done line then say it stays off). When the server is changed elsewhere while its y/n is open (the MCP tab, another `arbor mcp`), nothing is saved and it says so: run it again to see it as it is now.

Before anything is written, `arbor mcp add` shows on your terminal what the server will run (the command and its arguments, or its address, with secrets masked as below; `s` shows everything), the names of its environment variables and headers, every other field Claude will get (`oauth`, with the metadata address Claude will contact, the tool `timeout`, `alwaysLoad`), any field it leaves out, and where it will be on, and asks y/n. What it shows is the definition as Arbor checked it, and that is exactly what is kept and what Claude gets (see below). It asks on the terminal itself, not on standard input. The y/n is a guard against accidents and unattended pipes (a script with no terminal is refused), not protection against an agent: a program running in a tmux pane can answer its own pane's question (`tmux send-keys -t "$TMUX_PANE" y Enter`), and anything running as you can edit `mcp.json` by hand anyway (see [Safety](safety.md#mcp-servers)).

`arbor mcp` lists the servers, masked the same way (it has no `s`), with where each is on. When the whole file is refused it says only that, and why; an entry that is left out is named with the reason. A field Arbor left out of a server is named under that server, as in the y/n, a field inside `oauth` too (`oauth.extra`). A server whose name Claude Code's own files use too is marked "also in Claude Code", with where, for as long as both do (see [A name Claude already uses](#a-name-claude-already-uses)). Like a start, it makes a list others can read private and says so. `arbor mcp remove NAME` takes one out (no question: removing gives nothing new to run).

Changes reach an agent when it starts. An agent that is running keeps the servers it started with until it is restarted (`:restart`, or `w` twice); its conversation is kept. Arbor tells which running agents keep an old list, and offers to restart them (see [Agents with an old list](#agents-with-an-old-list)).

## The file

The list is `mcp.json` in Arbor's home (see [Data files](data-files.md)), mode 0600. `arbor mcp` writes it, under `mcp.lock` and atomically, and you can edit it by hand too:

```json
{
  "version": 1,
  "servers": {
    "github": {
      "all": true,
      "projects": {"p-3f2a": false},
      "server": {"type": "http", "url": "https://api.example.com/mcp", "headers": {"Authorization": "Bearer ${GITHUB_TOKEN}"}}
    },
    "files": {
      "projects": {"p-91bc": true},
      "server": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "/Users/me/notes"]}
    }
  }
}
```

- `server` is the definition, in the form Claude Code takes in `mcpServers`. Arbor reads it strictly and hands Claude its own writing of what it checked, never your text, so what you confirmed is exactly what Claude gets, and a definition Claude would reject never reaches it (Claude Code stops at startup on an `--mcp-config` file it can't take). The fields Arbor knows, from [Claude Code's MCP page](https://code.claude.com/docs/en/mcp.md):
  - a stdio server (no `type`, or `"stdio"`): `command` (text, needed), `args` (a list of text), `env` (an object of text);
  - an `http` or `sse` server: `url` (an `http://` or `https://` address, needed), `headers` (an object of text), `headersHelper` (a command, text), `oauth` (an object of `clientId` text, `callbackPort` a port number, `authServerMetadataUrl` an `https://` address, as Claude's page asks, `scopes` text);
  - either: `timeout` (a whole number of milliseconds) and `alwaysLoad` (`true` or `false`).

  A field Arbor does not know (a README's `cwd`, Cline's `disabled` and `autoApprove`) is left out: the y/n and `arbor mcp` name it ("left out, Claude Code does not document it: cwd"), `mcp.json` keeps it so the list can still name it, and the file handed to Claude never holds it. A relative `command` then runs in the agent's folder, whatever `cwd` said. It is used once Arbor learns it. These still refuse the server, with the field named: a known field with a value of the wrong type, a key given twice, a key that differs from a known one only by case (`"Command"` is not `"command"`), and a field of another type of server (`url` on a stdio server). Other types (`ws`, `sdk`) are refused too for now.
- `all` turns it on everywhere. `projects` says, by project id, where it is on (`true`) or off (`false`); a project named there wins over `all`. An agent in no project gets only the `all` servers. A project id that is no longer on the list is ignored. A name given twice (or `servers` given twice) is said by `arbor mcp` and on the tab; Arbor then uses the last copy and changes the file no more until one copy is removed by hand. `off` (true) turns it off wherever `all` and `projects` put it, and keeps them for when it is turned on again; an Arbor from before `off` leaves such an entry out (so it is not passed on either).
- A name is letters, digits, `_` and `-`, at most 64, Claude Code's own rule.

## What Arbor checks

`mcp.json` makes Claude run programs (a stdio server is a command), so Arbor takes it the way it takes [hooks.json](hooks.md):

- Not when it belongs to another user, or when others can change it (group- or world-writable; `chmod go-w mcp.json` fixes that), or when it is not a plain file (a named pipe or a device is never even opened). A symlinked `mcp.json` is read and judged by the file it points to, but `arbor mcp add` and `remove` refuse to change it: writing would replace the link with a plain file and leave the file it points to behind. Change that file by hand, or put the file itself in the link's place.
- Not when it is damaged JSON, or of another `version`.
- When others can read it, Arbor makes it private (0600) the moment it reads it, and says so once: its entries hold secrets.
- An entry with a bad name or a definition Arbor can't pass on is left out; the others still work.

A refused file is never a reason not to start an agent: the agent starts with none of Arbor's servers, and the status bar says why once (`arbor mcp` lists it too). When only some entries are left out, the status bar says how many and `arbor mcp` names each with its reason; once they are fixed, that notice goes. The note that Arbor made a readable list private is shown in the status bar until it has stayed there for a moment (a start's own notice can replace it at once), and then not again. `arbor mcp add` and `remove` refuse to change a file Arbor refuses, and leave it as it is.

## How an agent gets them

For each start Arbor writes the servers that are on for the agent's project into a file of its own, `mcp/<hash>.json` in its home (mode 0600 in a 0700 folder, in the form `{"mcpServers": {...}}`), and starts claude with `--mcp-config` and that file's path. The file is written by Arbor from the checked definitions only. Before naming a file that is already there, Arbor checks it is a plain file of yours (a link is not followed), mode 0600, holding exactly what its name says; anything else is replaced. The `mcp` folder must be a real folder of yours and is made 0700 again when it is not. Never the JSON itself: that would put the secrets in the process list. The file is named after what is in it and never changed afterwards, so agents of projects with the same servers share one, and a running agent's file never changes under it. With no server on for the project, no flag is passed.

Every Claude agent Arbor starts gets it: a new agent from `c`, a lead or a specialist, `w` on a paused agent, `R` after a reboot, `:restart` and its project forms, `:close`'s new conversation, a branch (`b`), and a session `arbor setup` moves in. One place in Arbor builds every Claude command line, and a test holds that line. An agent you started with an `--mcp-config` of your own (the picker's Command line, or a session Arbor restarts) keeps yours and gets Arbor's as well: Claude adds them up. Arbor's own file is never carried over from an agent's old command line: a restart gets the file that is current then.

The agent's project is the one Arbor started it for; when a start does not say, the agent's folder decides, as for everything else per project.

Not covered:

- Codex agents. Codex keeps its own list of servers, so a Codex agent is never said to have an old list either.
- Arbor's own one-shot calls to Claude (summaries, reviews, the team file's lines, the usage refresh). They run with no tools at all (`--strict-mcp-config`, `--tools ""`), so a server would only start a program for nothing.
- A Claude session you started yourself outside Arbor gets the servers once Arbor restarts it (a session Arbor can't restart never gets them).
- Agents on another computer get that computer's own list.
- Teammates a Claude Code agent team starts by itself: whether they inherit the servers is up to Claude Code.

Old files are removed when Arbor starts and after `arbor mcp add` or `remove`: a file that no project's agents would get now, that no running process names on its command line, and that was not handed to a start in the last 10 minutes. When the process list can't be read, nothing is removed.

## The MCP tab in Arbor

Settings has an MCP tab (`:mcp` opens Settings on it). It lists Arbor's servers in the same lines `arbor mcp` prints, masked the same way, each with where it goes and whether it is on, and under them Claude Code's own servers, marked as Claude's and read only. Each of Claude's servers says where it is defined: "your settings, every folder", "your local settings for FOLDER", or "FOLDER/.mcp.json, a file in the repository", with the Arbor project it belongs to. The left pane has one row per server; the right pane shows the selected server's lines. On a narrow window a row keeps where the server is on and the "also in Claude Code" mark: the name is cut first, with "…". A list longer than the pane says how many lines are above and below.

The tab reads Arbor's own list at once. Claude Code's files are read in the background, with a time limit of a few seconds in all (`git worktree list` for each project included); meanwhile the tab says "Reading Claude Code's servers…" and Arbor's list works. A read that fails says what could not be read, and the rest of the tab works. A read past its time limit makes the tab say Claude Code's files are not answering; the read goes on, and when it ends its answer replaces that message by itself. A file that stops answering (a dead network mount) can't be stopped from outside, so only one read runs at a time: coming back to the tab while one runs waits for that one instead of starting another. A change made elsewhere (`arbor mcp`, another window) shows on the tab's next look.

On one of Arbor's servers:

- `Space` or `Enter` turns it off at once. When it is off, it asks y/n before turning it on again, naming where it will run and showing what it runs (masked), with a warning when Claude Code's files use the name too, or when they could not be read yet. A server that goes nowhere opens the picker first.
- Off keeps where it goes: the projects, an "all but" exception, all of it (`"off": true` in mcp.json). Turning it on again puts it back exactly there; the row says "off (on for P when turned on)".
- `w` chooses where it goes: every agent (all projects), or the agents of one project, or, for a place the picker can't make, "As it was". The highlighted choice is the place it has. A y/n follows the pick.
- `d` takes it out of the list, after a y/n.

On one of Claude Code's servers, `t` takes it over: Arbor checks its name and definition as strictly as `arbor mcp add` does (a server it can't keep says why on its row, before any question), shows it masked with how many values are hidden, takes `s` to show the whole definition once, and copies it into Arbor's list only on `y` (any other key leaves it). It keeps the name and is saved off, and the confirm and the notice say why: Claude Code still has its own copy, and with both an agent gets one of the two, and which one is not known. To make Arbor's the only one, remove Claude's copy (`claude mcp remove NAME`) and then turn it on here. A name Arbor's list has already is not taken over. It goes where Claude uses it once turned on: a server of your settings to every agent, one of a project's local settings or `.mcp.json` to that project only.

A project's `.mcp.json` comes with the repository, and Claude Code asks before it runs a server from it. The tab says "Claude Code asks before it runs this one" and does not claim either way whether someone said yes (Claude keeps that answer in more than one of its files). Taking such a server over says so in the warning: it comes from a file in the repository, Claude Code would ask before running it, and once it is in Arbor's list Arbor's agents get it without that question. The y/n before its first turn-on is that question, and while Claude Code's copy is there, a y/n that puts it wider than that project says it again.

A question is answered only while it is on screen. It is pinned to the bottom of the right pane; the lines above it scroll with `j` and `k`, with marks for the lines above and below (after `s` too). When the pane is too small for the question, it says to make the window taller, and `y` is not taken. A `y` counts only once the question has been on screen for a moment (300 ms), so Space followed at once by `y` answers nothing; `s` starts the moment again, since it changes what is above the question. A question keeps what it showed: when what it showed changes under it (that server's entry in Arbor's list, the names Claude Code's files use for it, or the Claude server being taken over), it closes and says to look again, saving nothing, and a `y` whose server changed in the file meanwhile is refused the same way.

Every change goes through the same functions `arbor mcp` uses, under the same lock, and says what `arbor mcp` says: Claude agents Arbor starts or restarts from now on get it (or don't), and running ones keep what they have until they are restarted. The tab edits this computer's list, also while you look at another machine's desk.

`a` (on any row, or `Enter` on the last row, "Add a server: press a") adds a new server by pasting its JSON, in any of the forms `arbor mcp add` takes (see [Adding a server](#adding-a-server)). `/` and `:` are letters in the box (the settings search and the palette stay shut). What you paste is never drawn, only counted ("pasted: 10 lines, 340 characters", with the 256 KiB limit counted in bytes as on standard input), so a key in it never shows. `Enter` checks it with the very reader `arbor mcp add` uses (`mcpview.ParseEntry`, which checks the definition as strictly as `mcp.json` is read), and `Ctrl+U` clears it. Text that is not a server definition, one that defines several servers, a field or value Arbor can't pass on, a name Arbor can't keep, or one that is too large is refused in one sentence of fixed words ("Not added: ... Nothing was saved."): no sentence ever quotes what was pasted, and it names the kind of fault, not the field. The box empties for a fresh paste.

How the paste arrives. With bracketed paste (most terminals, tmux `paste-buffer -p`) a multi-line paste arrives whole, as text, never as keys. Without it (tmux `paste-buffer` with no `-p`, some ssh clients, `send-keys`) every line arrives as keys. Then an `Enter` is taken as "check it" only when no other key follows it within a moment (25 ms); an `Enter` with a key right behind it is a line break in the text, so a multi-line definition still arrives whole, and a `y` or a space inside it is text. Keys that follow the question within its first moment (300 ms) are not taken and do not close it. After the box or question closes, every key of the Settings page and of the app (`:` included) that comes within 25 ms of the last one is dropped, and each dropped key restarts that wait, so a tail that keeps arriving is dropped until it goes quiet. What is left: a paste whose reads are split by more than 25 ms can still reach the list, where the worst it can do is turn one server off (turning one on always asks y/n). If that happens, press `Ctrl+U` and paste again.

A definition with no name in it (a bare one) asks for a name next. The name box takes only letters, digits, `_` and `-`, at most 64: anything else, a paste included, is not drawn and not kept, and the box says so in the same words.

Then a y/n shows what the server would run (the command and its arguments, or its address), the names of its environment variables and headers and every other field Claude would get, masked as under [Secrets](#secrets), with how many values are hidden (for a replace, in both the old and the new definition). Until you press `s` everything stays masked; `s` shows the whole new definition as Claude gets it (as the take-over question does) and the y/n then asks again. A server is added **off**, as `arbor mcp add` does with no `--all` or `--project`; `w` then chooses where it goes, and the notice says so. A name Arbor's list has already is said ("Arbor's list has a server called NAME already"), the server it has now is shown next to the new one, and `y` replaces it keeping where it was on (off included). Like the other questions, the y/n is answered only while it is on screen, `y` counts after a moment, any other key (`n`, `Esc`) saves nothing, and it closes without saving when the entry changes under it; `mcp.json` is changed under the lock, and refused if the entry is not the one shown.

The same refusals as `arbor mcp add` hold: a name Claude Code's own files already use is refused (see [A name Claude already uses](#a-name-claude-already-uses)), and so is a name whose check can't be made yet (Claude's files are still being read, or one can't be read; press `Enter` again once they are), and a list Arbor refuses or one that gives a name twice.

## Agents with an old list

A running Claude agent keeps the servers it was started with. So at every start (a new agent, a resume, a restart, a branch, a move-in), Arbor records on the agent's tmux pane which list it handed over: a short fingerprint, the hash that names the handed-out file (`mcp/<hash>.json`), or "none", with the project the start was made for. Never the servers themselves: they hold secrets. The record is the pane option `@arbor-mcp`, and its value names the pane it was written for, so it belongs to the pane Arbor started and to nothing else: a `claude` you run by hand in another pane of that session has no record. A restart in the same pane replaces the record in the same tmux step as the restart.

An agent has an old list when it is a running Claude agent whose fingerprint differs from the one it would get if it were started now (the same project choice as a start: the project the start was made for, else its folder's). Each poll works that out, reading `mcp.json` once. An agent with no record (started before Arbor kept one, or not started by Arbor in that pane) is unknown, and never said to have an old list. A Codex agent is never one either (Codex keeps its own list), nor a crew worker (it runs inside its lead). While `mcp.json` can't be read or is refused, nobody is said to have an old list (the tab says what is wrong with the file, as always, and `R` says the list can't be read); only a list that was read and gives an agent no servers counts as "none". Once the file is mended, the agents the status bar named before it broke are not named again.

- After a change, the notice says how many running agents keep the old list until they are restarted, and names them: at once for a change made in the MCP tab, and for a change made with `arbor mcp` the next time the tab is drawn (it reads the list again when `mcp.json` changes) or the next poll of the agent list (the status bar says it once for each new set of agents, with `:mcp` to go on). While the status bar still shows it, it follows the agents, and it goes once none keeps an old list.
- The MCP tab's first line, under "Running agents", says how many agents have an old list and which. `R` (on any row of the tab) offers to restart them: a y/n that names the agents `:restart`'s own plan would restart now, and the ones it leaves alone with the reason (working, waiting for you, on a startup question, a lead whose crew workers still run, a command running in the background, no saved transcript), drawn before it takes a key like the tab's other questions (a `y` counts only once it has been on screen a moment). `y` restarts only the agents the question named for a restart, one after another, each keeping its conversation; an agent the question left alone stays alone even if it is free by then (press `R` again). One of the named agents that can't be restarted any more at `y` (it started working, or it no longer has an old list) is left alone, and the run's last line names it with the reason. One that another window stops and starts at about the same moment (its own offer, `:restart`, or a `w`, `R` or `:close` there) is started once, by that window: this one's last line says so ("NAME is being brought back in another window", or "NAME was already brought back in another window") and does not count it as not restarted. Arbor then shows the agent list, where the `:restart` pane follows the run. When none of them can be restarted now, or another pane is open, no question opens and the status bar says why. A change to the list while the question is open closes it ("look again").
- On the agent list, an agent with an old list has a dim `↻` after its name.

Arbor never restarts an agent by itself for this: only `R` and `y` in the tab, or your own `:restart`, do.

## When your organization deploys managed-mcp.json

Claude Code exits at startup when it is given `--mcp-config` while a `managed-mcp.json` is in place (`/Library/Application Support/ClaudeCode/managed-mcp.json` on macOS, `/etc/claude-code/managed-mcp.json` on Linux). Arbor looks before every start, and while one is there it passes no servers at all; the status bar and `arbor mcp` say why.

## A name Claude already uses

`arbor mcp add` refuses a name that Claude Code's own files already use: your user settings, the local settings of one of your projects' folders or of their worktrees (`git worktree list`), or the `.mcp.json` in any of those folders. Two definitions under one name make Claude keep one of them without saying which, and their tools would have the same names. Which of the two Claude Code keeps is not known. When one of those files can't be read (damaged, say), `arbor mcp add` refuses too, since a server of that name could be in it. Arbor reads those files to check (`.claude.json` in `CLAUDE_CONFIG_DIR` when that is set, else in your home folder) and never writes them. It opens only a plain file: a `.mcp.json` that is a link to a device or a named pipe (git keeps links, so a repository can hold one) is refused, not opened. It never runs `claude mcp list`, which starts every server to check it.

The MCP tab's take-over is the one way a name Claude uses gets into Arbor's list, and it is saved off. Every turn-on in the tab is a y/n, and while Claude Code's own files still use the name (or can't be read) it carries the same warning, so the off state is never skipped by accident. Arbor never edits Claude Code's files: removing Claude's copy is yours to do.

## Secrets

Hiding is a courtesy against someone looking over your shoulder, not a safety boundary. The order of duty: first, never hide anything that could be code or that says what runs; second, hide what is plainly a secret; when the two pull apart, Arbor shows. It can still hide something that runs, and counts it on the y/n when it does (the `arbor mcp` list and the tab's list show no count): a long key-shaped string inside a path or a script, a program name after a secret-sounding flag (`--auth ./evil`), a plain word after `-H` or after `Bearer`, `Basic` or `Token`, and a value joined to a secret-sounding name in an argument that is not a script. Before you say y to a definition you did not write, press `s`.

- Environment values, header values, and an address's user, password, query values and `#` part are never shown; the names are. An address is otherwise shown exactly as written (`%3F` stays `%3F`, the host as written): the hidden parts are cut out of the written text. A `file://` address, and one that can't be split safely (a backslash, a space or an odd character in it, or one Go's reader splits differently), is shown whole with nothing hidden. An address with nothing between `://` and the next `/`, `?` or `#` (`postgresql:///db?password=...`, `https:///host/x`: a browser reads what follows as the host) is shown as written up to its `?`, so nothing that decides where it connects is hidden; its query values and `#` part are still hidden and counted. A host written with `%` escapes is shown as written and counted as one odd character.
- The `command` is never masked.
- A `headersHelper` is a program, so it is shown as written; only something shaped like a key (a known key format, or a long run of mixed letters and digits) is masked in it. Do not write a secret into it: have it read one from a variable or a file.
- Each argument is one word, as Claude hands it over: never split on spaces, and a line break in it is just a character. Something shaped like a key is masked in every argument. Besides that, an argument is changed only by these, and only where the hidden part is one plain word (no space and none of `$` `` ` `` `(` `)` `;` `|` `&` `<` `>` or quotes):
  - in one argument, a value joined to a secret-sounding name by `=` or `:`: `--api-key=••••`, `API_KEY=••••`, `X-Api-Key:••••`, `{"apiKey":"••••"}`, `-e GH_TOKEN=••••`;
  - the argument right after a flag (it starts with `-`) whose name sounds secret, when it does not itself start with `-`: `--api-key ••••`, `--auth ••••`. When that argument is an `http`, `https`, `ws` or `wss` address with a host, only its scheme and host are shown, so you see where it connects; its user, path, query and `#` part are hidden and counted (`--auth https://hooks.example/••••`), because a webhook address holds its secret in the path. Anything else there (`x://word`, a `file://` address, an address with no host) is hidden whole;
  - the argument right after `-H` or `--header` shaped `Name: value`: the name stays and the rest is hidden (`-H 'Authorization: ••••'`);
  - the word after `Bearer`, `Basic` or `Token` in the same argument (`'Authorization:Bearer ••••'`);
  - an address as an argument, as above.
  A name sounds secret by its last word, a trailing version (`V2`, `2`) left aside (`GIT_CONFIG_KEY_0`, git's numbered setting name, is not a secret and is shown): token, key, apikey, secret, password, passwd, passphrase, pass, pwd, pat, credential(s), bearer, cookie, auth, authorization. `--auth-url`, `--key-file`, `--token-path`, `--max-tokens` and `--key-id` don't sound secret. The argument after `-c`, `-e` (`docker` and `podman`'s `-e` aside), `-E`, `--eval`, `-p`, `--print` or `-r` is a script, and so is the one after a group of short flags ending in `c` or `e` for `sh`, `bash`, `zsh`, `perl`, `ruby`, `node` or `python` (`bash -lc`, `perl -le`): only key shapes are masked in it. A value with an odd character in it (below) is never hidden.
- Shown, by rule: everything in a `headersHelper`; a secret written as a plain argument, a path or a package-like name; after a flag whose name doesn't sound secret, short flags included (`-k abc123`, `curl -u user:pw`); after `Bearer` in the next argument (`Bearer` `abc123`); a header attached to its flag (`-HX-Key:abc123`, `--header=X-Key:abc123`); in JSON given as an argument under a name that doesn't sound secret, or when the value is not one plain word; a value given across two arguments (`env TOKEN= abc123`, `docker -e TOKEN abc123` is a name and an image); the default in `${TOKEN:-value}` outside an address's hidden parts (it can be what runs); and anything inside a script but key shapes. Put secrets in `env` or `headers`, or in a variable (`${TOKEN}`), and they are never shown.
- The y/n always takes a third answer, `s`, and says how many values are hidden ("Nothing is hidden above" when none: written text can copy Arbor's own dots or escapes, and only the whole definition tells them apart). `s` prints the whole definition as Claude gets it, nothing hidden, once, on the terminal only, and asks y/n again. The MCP tab's take-over does the same in its right pane. `arbor mcp` (the list) and the tab's list stay masked.
- Control characters, line breaks, tabs, invisible format characters (a zero-width space, a right-to-left mark), blanks that look like a space but are not one (a no-break space, any other Unicode space, the Hangul fillers, the blank Braille pattern), characters Unicode marks as ignorable by default (the combining grapheme joiner), variation selectors and code points Unicode has not assigned (by Go's Unicode tables) are shown as visible escapes (`\n`, `\t`, `\u200b`), in the masked view and in `s`, so a definition can't redraw your terminal and nothing is replaced silently. When there are any, the y/n says how many ("2 odd characters are shown as escapes").
- A reference such as `${GITHUB_TOKEN}` is shown as written. Claude Code fills it in from the agent's environment when it starts the server, so the key itself need not be in the file at all. Arbor keeps the AI API keys out of its agents' environment (see [Safety](safety.md#keys-and-billing)); other variables reach them as they are in Arbor's.
- `mcp.json` and the handed-out files are mode 0600. Nothing of a server's definition goes into the daily log.
