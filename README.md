# hiss

A small modal terminal editor to keep open next to your coding agent.

Ask your agent to walk you through any part of your codebase. Press
**`space m`** in hiss to explore the map. As you move between steps, the
preview shows the code and the agent's notes. Press Enter to open the file
at the highlighted lines.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/map-dark.png">
  <img alt="A map of GET /hello branches into two tests. The code preview highlights the fallback to world when the name is missing or empty." src="docs/screenshots/map-light.png" width="880">
</picture>

Your agent edits files with its own tools. hiss follows changes on disk.
Through MCP, you can [explore code](#explore-a-codebase), [ask questions
inline](#ask-about-code) and [review changes](#review-a-change). You can
also [run tests, SQL and HTTP requests](#run-tests-sql-and-http) directly
in the editor.

## Install

You need Go 1.27 or later.

```sh
go install github.com/synthlike/hiss/cmd/hiss@latest
```

## Connect your agent

Register hiss once with your agent. Pick the command for your CLI.

| Agent | Command |
| --- | --- |
| [Antigravity CLI](https://antigravity.google/docs/mcp/) | `agy mcp add hiss hiss mcp` |
| [Claude Code](https://code.claude.com/docs/en/mcp) | `claude mcp add --scope user hiss -- hiss mcp` |
| [Codex CLI](https://developers.openai.com/codex/mcp/) | `codex mcp add hiss -- hiss mcp` |
| [Pi](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/mcp.md) | `pi mcp add hiss -- hiss mcp` |

For other MCP clients, configure a local **stdio** server named `hiss`
with command `hiss` and arguments `["mcp"]`. The client starts the server.
Make sure it runs in the same project as the editor.

Open `hiss` in your project, then start your agent in another pane.
Use `hiss path/to/file.go` to open a file or `hiss --no-splash` to start
with a blank buffer.

See the [connection guide](docs/guide.md#connecting-an-agent) for session
pairing and optional permissions.

## Explore a codebase

To get the map shown above, ask your agent about the example service.

> Map GET /hello in hiss. Show what happens with and without a name.
> Follow each branch to the test that covers it.

A **trail** is an ordered walk through code. Each step points to a code
location or a change in a Git diff. The map and the list show the same steps.
Use `]s` and `[s` to follow the suggested reading order,
`space t` to search the list, or `space m` to explore the map. A trail
without branches appears as a single path.

At 96 columns or wider, the map opens with a code preview. Browsing leaves
your editor cursor in place. Press Esc to return to where you started.

| In the map | Action |
| --- | --- |
| `j` / `k` | Move between steps and preview the code |
| `h` / `l` | Fold or unfold a branch |
| `Tab` | Move focus between the map and preview so `j` / `k` scroll the focused pane |
| `p` | Hide or show the preview |
| `<` / `>` | Narrow or widen the map beside the preview |
| `s` / `n` | Toggle map subtitles or inline notes in the preview |
| `Enter` | Jump to the selected step. Use `space m` to return with folds intact |

## Ask about code

Press `#` on a map step, line or selection to ask a question. On a trail step, this
continues the discussion there. **Pending** means the agent hasn't collected
your comment yet. If the agent has finished its turn, tell it “I left a question
in hiss”. Its reply appears under the code.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/code-tour-dark.png">
  <img alt="A four-step trail follows a request across two files, with inline discussions under two steps." src="docs/screenshots/code-tour-light.png" width="720">
</picture>

## Review a change

Run `:review` for uncommitted changes (the last commit on a clean tree)
or `:review main..HEAD` for a branch. Press `space m` to browse the hunks
by directory and file. Your agent can group related changes across files
and include unchanged code for context.

> Review the JSON change in hiss. Start at the route, show the response
> change, then walk me through the tests. Include the unchanged fallback test.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/review-map-dark.png">
  <img alt="A trail with two code locations and three changes. The selected diff replaces a plain text greeting with JSON. A discussion below asks about existing clients." src="docs/screenshots/review-map-light.png" width="880">
</picture>

Only changes count toward review progress. The map shows the original
diff and your decision. Enter opens the current file.

- Press `+` to keep a change and move to the next undecided hunk.
- Press `-` to reject it. Enter confirms with an optional reason. hiss
  restores the old text in your working tree if the hunk still matches.
- Press `#` to discuss any step, including unchanged code.

You can also review inline with the same keys. The summary and `space t`
flag deleted files and untracked files omitted from the walkthrough.

<details>
<summary>See the inline review</summary>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/review-dark.png">
  <img alt="Inline review of a switch to JSON responses. The first hunk is accepted and the next has a comment thread." src="docs/screenshots/review-light.png" width="720">
</picture>

</details>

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

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/run-http-dark.png">
  <img alt="An HTTP run in hiss: enter on a saved request, with the staging environment active, shows the response below the code." src="docs/screenshots/run-http-light.png" width="720">
</picture>

<details>
<summary>Hurl requests, environments and saved runs</summary>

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

</details>

## A few keys

Editing follows Helix: select first, then act.

| Keys | Action |
| --- | --- |
| `space m` / `space t` | open the trail map or searchable list |
| `]s` / `[s` | next / previous step |
| `+` / `-` / `#` | accept / reject / comment |
| `enter` | run what's under the cursor |
| `space f` | find a file |
| `gd` | go to definition |
| `:` | commands, with hints as you type |

Language servers on your PATH light up diagnostics and go-to-definition for
Go, Rust, TypeScript, Python, C and Zig. No config needed.

## More

- [Editor guide and keybindings](docs/guide.md)
- [Environments, secrets and run confirmations](docs/environments.md)

MIT licensed, see [LICENSE](LICENSE).
