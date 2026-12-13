# Using hiss

The details behind the [README](../README.md): working with Claude, editing,
and running tests, queries and requests.

## Working with Claude

hiss is optional, and MCP only. Claude edits files with its own tools whether
hiss is open or not; hiss rereads files on screen when they change (about once
a second, on focus, and when you switch to them).

Several hiss can be open in one project, one for each Claude session. A session
stays with the hiss that first heard from it. A new one pairs with the newest
hiss that has no session yet, or else shares the oldest, so open the hiss before
starting its Claude.

- **Get asked to look.** When a change deserves a look (auth, deletions,
  migrations, public APIs, changes beyond what you asked, real choices), Claude
  sends a review like a trail, narrowed to what matters and with notes on what
  to check, on a line or a range of lines; `:review` (`:rv`) starts one
  yourself: uncommitted changes, else the last commit, or a revision or range
  (`:rv HEAD~2`, `:rv main..fix`). `]s` walks the hunks, with what was removed
  under the new lines. `+` accepts a hunk. `-` rejects it, asking for an optional
  reason: the old text goes back in your working tree, unsaved edits stay
  unsaved, and history isn't touched. If the text has changed since, it stays
  and Claude hears that. `#` comments, and Claude answers as you go, while it
  waits on the review with `await_review`. The review finishes when every hunk
  is decided, or with `:rf [word for Claude]`, and Claude gets a report.
  The summary and `space t` flag deleted files and, for the default
  review, untracked files in scope. Their contents are omitted.
  Explicit revisions only cover changes in Git.
- **Get a tour.** Ask "walk me through the auth flow": Claude shares a trail of
  steps with notes, which you follow with `]s` and can comment on with `#`.
- **Ask on any line.** Press `#` on a line or selection. Outside an existing
  step, hiss adds a question anchored to those lines. It travels with the
  trail and doesn't count as a hunk. The agent gets the file and line range.
  The `pending` label disappears when the agent collects the comment.
- **One trail at a time.** An agent can't replace an unfinished review or
  unread comments. `:tc` clears the trail. Both `:tc` and `:rv` ask before
  discarding unfinished work. Press `y` to confirm or Esc to keep it.
- **Comments reach Claude while it waits.** Nothing wakes Claude after its turn
  ends: comments you leave then wait until you tell it to look, and it collects
  them with `await_review`.
- **Keep outside changes.** Files without unsaved edits reload when they change
  on disk. If a file with unsaved edits
  changed, `:w` refuses: `:w!` overwrites, `:e!` reloads (`u` brings your
  version back).
- **Close what you're done with.** `:bc` (`:buffer-close`) closes the file on
  screen unless it has unsaved changes or trail steps.
- **Point at code.** Select something in hiss, then ask Claude about "this"
  ("what does this do?"): it can read your selection.

| Keys | |
| --- | --- |
| `]s` / `[s` | next / previous trail step or review hunk |
| `+` / `-` / `#` | accept / reject / comment |
| `space f` `b` `t` | pick a file, buffer or step |
| `space m` | open the trail map with code preview on wide screens |
| `n` in the map | toggle the selected step’s note in the preview |
| `Tab` / `p` in the map | focus the other pane / toggle preview |
| `:rf [word]` | finish the review |

## Editing

- Keys follow Helix, with one selection: besides the basics, `A` / `I` insert
  at the line's end / first non-blank, `gs` goes there, `%` selects the file,
  `f` `t` `F` `T` select to a character on the line, `r` replaces the
  selection's characters, `>` / `<` indent and `J` joins lines.
- `]f` / `[f` go to the next / previous function. `]e` / `[e` go to the next /
  previous line indented like the cursor's, within its block: the next element
  of a JSON array, the next statement, or at the top of a Go file the next
  declaration. `mm` goes to the matching bracket.
- `/` searches as you type, `n` / `N` repeat, `*` searches for the selection.
- `:<line>` goes to a line; `C-o` / `C-i` jump back and forward.
- `:` shows the commands as you type; `tab` completes them. `↑` / `↓` step
  through the commands you ran this session, among those starting with what
  you've typed.
- `gf` opens the file named under the cursor, or by the selection, at its
  `:line:col` if it has one, trying the buffer's directory, then the project
  root. `C-o` comes back.
- Lines are numbered, and long lines wrap at the edge of the window; `j` / `k`
  still move by line.
- Files get a language server from a built-in table, the first one on your
  PATH; no config. Install one later and restart hiss to use it.

  | Files | Server |
  | --- | --- |
  | Go | gopls |
  | Rust | rust-analyzer |
  | TypeScript, JavaScript | typescript-language-server |
  | Python | pylsp |
  | C, C++ | clangd |
  | Zig | zls |

  Without one, `gd` says what to install. Servers start in the project root.
- With a language server,
  diagnostics are marked in the gutter and underlined; the cursor line's message
  shows below, and `]d` / `[d` go to the next / previous.
  `gd` goes to a definition and `gr` lists references;
  `space s` lists the file's symbols.
- Light highlighting for Go, JS/TS and other C-like languages, shell
  (also dotfiles and `#!` scripts), Python, Ruby, YAML, TOML, JSON, SQL, `.http`,
  Terraform, Dockerfiles and Markdown.
- Colours follow the terminal background when it reports one. Set
  `HISS_THEME=light` or `HISS_THEME=dark` to choose a palette explicitly.
  Terminals that do not report a background use the dark palette.

## Running

`enter` runs what's under the cursor and streams the output into a panel below
the text, so the cursor stays put. `esc` hides the panel and `C-c` cancels.

- **Go tests.** In a test, `enter` runs it with `go test -run` on the files as
  saved.
- **Queries, requests, scripts.** `.hissrun` says what to run in other files
  (see below). In Markdown, a fenced block runs with the rule for its language.
- **Output.** `space o` opens the whole output as `*out*`, where `enter` on a
  `file:line` goes to it and on a `--- FAIL: TestX/case` line runs that test
  again. `:rerun` (`:rr`) runs the last command again from anywhere.
- **Saved runs.** Queries and requests worth keeping go in `.hiss/runs/`;
  `space r` lists the ones a rule matches.

### .hissrun

`.hissrun` at the project root holds the rules. Each `[name]` section matches
files by glob and gives a command, which runs with `sh -c` in the project root
with `$file`, `$dir`, `$line` and `$root` set. The paragraph under the cursor
(or the selection, or with `input = file` the whole file) goes to its stdin;
with `find`, a regexp searched upward from the cursor gives it `$1`….

```ini
[sql]
match = *.sql
cmd   = psql "$DATABASE_URL" -X -f -

# requests.http holds curl commands; secrets stay in your shell's env
[http]
match = *.http
cmd   = sh
```

`[env]` sections name environments. Runs source the active one's script (with
`set -a`, fresh each time) and get its name as `$env`. The first is active at
start; `:env <name>` switches (`:env` alone picks), and the status line previews the
rule or Go test alongside its effective environment in teal. `confirm = true` asks before each run there and shows the
name in red. A rule's `env = <name>` always runs in that one. `[go]` sets
the built-in test runner's `env`; a rule matching `*.go` replaces the runner
instead.

For a complete setup with secrets from 1Password, request IDs, idempotency
keys, and database workflows, see [Environments for everyday development](environments.md).

```ini
[env]
name   = dev
source = scripts/env-dev.sh

[env]
name    = staging
source  = scripts/env-staging.sh
confirm = true

[go]
env = dev
```

To run Foundry tests with the project's own compiler:

```ini
[tests]
match = *.t.sol
find  = function ((?:test|invariant|table)\w*)
cmd   = cd "$(dirname "$file")" && forge test --match-test "^$1\(" -vvv
```
