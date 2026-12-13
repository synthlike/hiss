# hiss

A small modal terminal editor to keep open next to Claude Code.

Claude edits files with its own tools. hiss follows the changes on disk.
You can ask about a line, review a change and check it against a running
service without leaving the code.

- **Understand the code.** Ask Claude to walk you through the auth flow,
  or select a few lines and press `#` to ask why a lock is needed.
- **Review what matters.** Step through the changes Claude flagged.
  Keep a change with `+`, put the old code back with `-`, or discuss it inline.
- **Try it yourself.** Press Enter on a Go test, SQL query or HTTP request.
  The result appears below the code and the cursor stays put.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/code-tour-dark.png">
  <img alt="A trail in hiss: Claude explains how a request becomes a response in four steps across two files, with a short discussion under two of the steps." src="docs/screenshots/code-tour-light.png" width="600">
</picture>

## Install

You need Go 1.27 or later.

```sh
go install github.com/synthlike/hiss/cmd/hiss@latest
claude mcp add --scope user hiss -- hiss mcp
```

Then, in your project:

```sh
hiss setup --write   # lets Claude use hiss's tools without asking each time
hiss
```

Use `hiss --no-splash` to start with a blank buffer and skip the welcome screen.

Start Claude Code in another pane and you're set. Running two Claude sessions
in one project? Open a second hiss before starting the second Claude, and each
pairs with its own editor.

## Ask about code

Ask Claude to “walk me through the auth flow”. It leaves a trail of notes
on the relevant lines across files. Use `]s` and `[s` to follow the trail.

Press `space t` for a searchable list of steps or `space m` for the map.
A flat trail draws a single path in reading order. Ask the agent to map a
flow with branches to see paths side by side in the tree. Use `j` and `k`
to move, `h` and `l` to fold and unfold, and `s` to toggle subtitles.

At 96 columns or wider, the map previews code as you move. Press `n` to
hide or show the agent’s note above the highlighted code. Press Tab to
scroll the preview with `j` and `k`, then Tab to return to the map. Press
`p` to hide or show the preview. Enter opens the step in the editor.
Esc closes the map without jumping.

Press `#` on any line or selection to ask a question. On a trail step, this
continues the discussion there. **Pending** means the agent hasn't collected
your comment yet. If Claude has finished its turn, tell it “I left a question
in hiss”. Its reply appears under the code.

## Review a change

Claude can send just the changes that deserve a second look, with notes on
what to check. To start your own review, type `:review` for uncommitted changes
(or the last commit on a clean tree), or `:review main..HEAD` for a branch.

`+` keeps the change and moves to the next undecided hunk. `-` asks for an
optional reason and restores the old text in your working tree if the hunk
still matches. The review summary flags untracked and deleted files left out
of the walkthrough. Open `space t` to see the steps again.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/review-dark.png">
  <img alt="An inline review in hiss: Claude's switch to JSON responses, with notes; the first hunk is accepted and a comment thread sits under the next." src="docs/screenshots/review-light.png" width="600">
</picture>

## Run tests, SQL and HTTP

Press Enter inside a Go test to run it. No configuration needed.

For SQL and HTTP, add a `.hissrun` file at the project root. This example
uses `psql` and runs curl commands through the shell. Only run blocks you
trust.

```ini
[sql]
match = *.sql
cmd   = psql "$DATABASE_URL" -X -f -

[http]
match = *.http
cmd   = sh
```

With `DATABASE_URL` and `API_URL` set in your shell, you can check what an
endpoint returns and compare it with the row in the database.

```sh
# orders.http
curl -sS -i "$API_URL/orders/42"
```

```sql
-- orders.sql
SELECT id, status FROM orders WHERE id = 42;
```

Separate requests or queries with blank lines. Enter runs the paragraph
under the cursor, or the selected text. `esc` hides the result, `space o`
opens the full output and `:rr` repeats the last run.

**Hurl requests with growl.** If you keep requests in `.hurl` files, add
this rule to `.hissrun`. In normal mode, Enter sends the whole buffer to
`growl`, including unsaved edits, and runs only the request under the cursor.

```ini
[hurl]
match = *.hurl
input = file
cmd   = growl -stdin -line "$line" "$file"
```

**Check the target before you run.** The status line previews the test or
rule and its environment, including any environment pinned by the rule.
Add these sections to `.hissrun` to start in dev and use `:env` to switch.
Each script sets the variables for that environment.

```ini
[env]
name   = dev
source = scripts/env-dev.sh

[env]
name    = staging
source  = scripts/env-staging.sh
confirm = true
```

On staging, hiss asks before every run. Put requests and queries worth
keeping in `.hiss/runs/` and open them with `space r`.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/run-http-dark.png">
  <img alt="An HTTP run in hiss: enter on a saved request, with the staging environment active, shows the response below the code." src="docs/screenshots/run-http-light.png" width="600">
</picture>

## A few keys

Editing follows Helix: select first, then act.

| Keys | |
| --- | --- |
| `]s` / `[s` | next / previous step |
| `+` / `-` / `#` | accept / reject / comment |
| `enter` | run what's under the cursor |
| `space f` | find a file |
| `gd` | go to definition |
| `:` | commands, with hints as you type |

Language servers on your PATH light up diagnostics and go-to-definition for
Go, Rust, TypeScript, Python, C and Zig. No config needed.

## More

- [The guide](docs/guide.md): every key and command, run rules.
- [Environments](docs/environments.md): dev and staging setups, secrets, safe
  defaults.

hiss is small on purpose. It speaks MCP, so other agents can use it
too; `hiss setup` is just for Claude Code.

MIT licensed, see [LICENSE](LICENSE).
