# Using hiss

## Connecting an agent

Register hiss once with your agent:

| Agent | Command |
| --- | --- |
| [Antigravity CLI](https://antigravity.google/docs/mcp/) | `agy mcp add hiss hiss mcp` |
| [Claude Code](https://code.claude.com/docs/en/mcp) | `claude mcp add --scope user hiss -- hiss mcp` |
| [Codex CLI](https://developers.openai.com/codex/mcp/) | `codex mcp add hiss -- hiss mcp` |
| [Pi](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/mcp.md) | `pi mcp add hiss -- hiss mcp` |

For other MCP clients, configure a local **stdio** server named `hiss`
with command `hiss` and arguments `["mcp"]`.

Start both the editor and the agent in the same project. The client runs
`hiss mcp` over stdio. The bridge looks for an editor in the nearest Git
root, falling back to the working directory outside Git.

To check the connection, select a few lines in hiss and ask your agent
to use `get_selection` to explain them. If it reports that hiss is closed,
check the bridge's working directory and make sure the editor is running.

**Multiple sessions.** Use one editor per project when the client provides
no session ID. Calls go to the oldest open editor in that project. The
bridge currently reads `CLAUDE_CODE_SESSION_ID` for Claude Code. Each new
session pairs with the newest unpaired editor, or the oldest editor if
all are paired. Open another hiss before starting a second session.

**Claude Code permissions.** Optionally run `hiss setup --write` in the
project to allow hiss tools in `.claude/settings.json`. Other clients
manage permissions through their own settings.

## Working with an agent

Your agent edits files with its own tools. hiss checks the visible
file for changes about once a second, on focus and when you switch files.

- **Get a tour.** Ask your agent to walk you through the auth flow in hiss.
  Follow the steps with `]s` and leave questions with `#`.
- **Review a change.** Your agent can send a review with notes on specific
  lines. To start one yourself, use `:review` (`:rv`) for uncommitted changes
  or the last commit on a clean tree. You can also specify a revision or
  range (`:rv HEAD~2`, `:rv main..fix`). Use `]s` to move between steps.
  `+` accepts a hunk. `-` asks for an optional reason before restoring the
  old text in your working tree. Unsaved edits stay unsaved. Git history
  stays intact. If the hunk has changed since, hiss doesn't restore it and
  tells the agent. Decide every hunk or finish early with `:rf [note]`.
  The agent can collect the final report with `await_review`.
  The summary and `space t` flag omitted deleted files and, in the default
  review, untracked files. Explicit revisions only cover changes in Git.
- **Explore a trail.** `space t` searches the steps and `space m` maps them.
  In the map, use `j` and `k` to move, `h` and `l` to fold or expand,
  and `enter` to open the selected location. `tab` moves focus to the preview
  for scrolling, and `<` / `>` narrow or widen the map beside it. On narrow screens the diff appears below the map.
- **Review in the map.** A step can show code or the original Git diff.
  `+` accepts a hunk, `-` opens a rejection prompt and `#` starts a comment.
  `enter` submits the prompt and `esc` cancels it. Only changes take a verdict.
  The next pending hunk opens automatically, even inside a folded group.
  The map keeps the original patch visible after a decision.
- **Organize a review over MCP.** In `show_review`, a note can give a hunk
  a `title` and a `group` such as `Response/Encoding`. Set `context: true`
  on a note to add a code location instead. With groups or context, steps
  follow note order. The first matching note determines a hunk's position,
  overlapping notes share one hunk, and remaining hunks follow in Git order.
  Ungrouped steps appear under their file paths.
- **Ask on any line.** Press `#` on a line or selection. Outside an existing
  step, hiss adds a question anchored to those lines. It travels with the
  trail and doesn't count as a hunk. The agent gets the file and line range.
  The `pending` label disappears when the agent collects the comment.
- **One trail at a time.** An agent can't replace an unfinished review or
  unread comments. `:tc` clears the trail. Both `:tc` and `:rv` ask before
  discarding unfinished work. Press `y` to confirm or `esc` to keep it.
- **Follow up.** Agents waiting with `await_review` receive comments as you
  leave them. If the turn has ended, tell your agent to check hiss for new
  comments. It can respond inline with `reply`.
- **Keep outside changes.** Files without unsaved edits reload when they change
  on disk. If a file with unsaved edits
  changed, `:w` refuses: `:w!` overwrites, `:e!` reloads (`u` undoes the
  reload).
- **Close what you're done with.** `:bc` (`:buffer-close`) closes the file on
  screen unless it has unsaved changes or trail steps.
- **Point at code.** Select a block of code in hiss and ask your agent
  “What does this do?” It can read the selection with `get_selection`.

| Keys | |
| --- | --- |
| `]s` / `[s` | next / previous trail step or review hunk |
| `+` / `-` / `#` | accept / reject / comment |
| `space f` `b` `t` | pick a file, buffer or step |
| `space m` | open the trail map with code preview on wide screens |
| `n` in the map | toggle the selected step’s note and comments in the preview |
| `tab` / `p` in the map | focus the other pane / toggle preview |
| `:rf [note]` | finish the review |

## Editing

- Keys follow Helix, with one selection: besides the basics, `A` / `I` insert
  at the line's end / first non-blank, `gs` goes there, `%` selects the file,
  `f` `t` `F` `T` select to a character on the line, `r` replaces the
  selection's characters, `>` / `<` indent and `J` joins lines.
- `]f` / `[f` go to the next / previous function. `]e` / `[e` go to the next /
  previous sibling, a line indented like the cursor's, within its block: the next element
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
  again. `:rerun` (`:rr`) repeats the last run from anywhere.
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
