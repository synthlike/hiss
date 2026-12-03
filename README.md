# hiss

A small modal terminal editor to keep next to Claude Code: follow its
walkthroughs, run requests, queries and tests, and review the changes that
matter.

- **Trails.** Ask Claude to walk you through a flow and it shares a trail of
  steps anchored to lines of code. Follow it with `]s` and discuss any step in
  place.
- **Runs.** Press `enter` on a test, an HTTP request, a SQL query or a script
  and read the output below the code, in the environment you pick. Requests
  can be [growl](https://github.com/synthlike/growl) files: plain-text HTTP
  with checks on the response. You choose which results Claude sees.
- **Review on request.** Routine edits just land, marked in the gutter and
  undoable a turn at a time. Claude asks you to look at what matters (auth,
  deletions, migrations, public APIs, real choices) as inline hunks you can
  accept, reject, tweak or comment on. It can also send a finished change, or
  a GitHub PR, as a review to go through together.

hiss is optional. When it's open, Claude uses it; when it isn't, Claude works
as usual with its own tools and never waits for it.

Editing follows Helix and Kakoune: select first, then act. Language servers on
your PATH provide diagnostics and navigation for Go, Rust, TypeScript, Python,
C, Zig, Solidity, and more, even for lines still waiting for review.

## Get started

Requires Go 1.27 or later. PR review needs [`gh`](https://cli.github.com),
signed in; language servers are used when they're on your PATH.

```sh
go install github.com/synthlike/hiss/cmd/hiss@latest
claude mcp add --scope user hiss -- hiss mcp
hiss setup --write   # in your project: adds hiss's hooks to .claude/settings.json
```

`hiss setup` without `--write` prints the settings for you to check first. They
allow hiss's MCP tools and add hooks so hiss knows what Claude is doing and can
wake it when you comment. Claude keeps its own Edit and Write tools: on its first
prompt with hiss open, it's told to edit through hiss; with hiss closed, the
hooks stay silent and hiss's tools say it isn't open.

Then run `hiss` in your project and Claude Code next to it, in either order, or
just Claude Code. For a second Claude session in the same project, open another
hiss first, then start Claude: each new session pairs with the newest hiss that
doesn't have one yet. Only the first hiss keeps pending proposals across
restarts.

## In action

Ask Claude to walk you through code: it shares a trail of steps anchored to the
lines, and you discuss each step with it in place.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/code-tour-dark.png">
  <img alt="A trail in hiss: Claude explains how a request becomes a response in four steps across two files. Under step 3 the user asks about HTML in names and Claude answers; under step 4 they agree on a JSON response that keeps plain text for curl users." src="docs/screenshots/code-tour-light.png" width="600">
</picture>

Review a change set hunk by hunk, and discuss it inline.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/review-dark.png">
  <img alt="An inline review in hiss: Claude proposes a JSON response as a set of three hunks; one is accepted, and a comment thread under the next asks about errors." src="docs/screenshots/review-light.png" width="600">
</picture>

Send the HTTP request under the cursor with `enter`, in the environment you
pick; environments configured with `confirm = true` ask first.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/run-http-dark.png">
  <img alt="An HTTP run in hiss: a file of saved curl requests, with the staging environment active; enter on the greeting request shows its response headers and JSON body in a panel below." src="docs/screenshots/run-http-light.png" width="600">
</picture>

Run a SQL query against the active environment's database. Share the result
with Claude so it can help interpret the output or revise the query.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/run-sql-dark.png">
  <img alt="A SQL run in hiss: a file of saved queries on the dev environment; enter on the second query shows the five most frequent visitors as a table in the panel." src="docs/screenshots/run-sql-light.png" width="600">
</picture>

Run the test under the cursor with `enter` and read its output below the code.
Test results are shared with Claude by default.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/run-test-dark.png">
  <img alt="A Go test run in hiss: enter on TestGreet runs that test and shows its passing output in a panel below the code." src="docs/screenshots/run-test-light.png" width="600">
</picture>

Answer Claude's questions without leaving the editor.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/ask-dark.png">
  <img alt="A question popup in hiss: Claude asks whether to keep the plain-text greeting, offering three answers over the pending hunks." src="docs/screenshots/ask-light.png" width="600">
</picture>

Find the change you want to review with the fuzzy hunk picker (`space h`).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/fuzzy-finder-dark.png">
  <img alt="The fuzzy hunk picker in hiss: typing json filters five pending hunks to the four that match, across three files." src="docs/screenshots/fuzzy-finder-light.png" width="600">
</picture>

Click a screenshot for full size.

## Trails

Ask Claude to "walk me through the auth flow", "show me where this is called",
or "what would this change touch". It shares a trail: steps anchored to a line
or a range of lines (marked in the gutter), each with a one-line note. `]s` / `[s` step through it and `space t` picks a
step. `#` on a step starts a discussion there, and Claude answers in place, so
questions stay next to the code they're about. Trails can be saved and loaded
with `:ts` / `:tl`.

## Runs

Press `enter` on a Go or Foundry test to run it. For requests, queries and
scripts, add rules to `.hissrun` in the project root:

```ini
[hurl]
match = *.hurl
input = file
cmd   = growl -stdin -line "$line" "$file"

[sql]
match = *.sql
cmd   = psql "$DATABASE_URL" -X -f -
share = true

[http]
match = *.http
cmd   = sh
```

With [growl](https://github.com/synthlike/growl), a `.hurl` file holds the
request (method, URL, headers, body) and what the response should look like.
`enter` runs the request under the cursor, unsaved edits included; a failed
check names its line. For SQL, the paragraph under the cursor (or your
selection) goes to the command's stdin; a `.http` file can hold plain curl
commands. Output streams into a panel below the text. `C-c` cancels; `:rerun`
runs the last shown run again.

Use `:env` to choose an environment defined in `.hissrun`, with its own setup
script and optional confirmation before running, so `:env staging` points
every request at staging. Keep useful queries and requests in `.hiss/runs/` and
find them with `space r`.

Test results are shared with Claude by default; other rules share output when
`share = true`. Claude can also hand you a request or query as a file, or
propose one that runs when you accept its hunk. See the
[running guide](docs/guide.md#running) for environments, saved runs, and more
rule examples, and the [environments guide](docs/environments.md) for local and
staging setup, 1Password secrets, request IDs and idempotency keys.

## Review

Claude's routine edits save immediately. `space g` lists what it changed, and
`:su` undoes a turn's applied changes. When something deserves a look, Claude
holds the edit for review and says what to check. Edits also wait when a file
has your unsaved changes, is outside the project, or matches a `[review]` rule
in `.hissrun`; changes to `.hissrun` itself always wait.

Pending hunks show old lines in red and proposed lines in green. `+` accepts and
saves; `-` rejects with an optional reason. Edit the green lines before accepting,
or use `#` to discuss a hunk. The language server checks the proposed code before
you accept it. Pending hunks and their discussions survive a restart. If Claude
needs a decision, it asks in a popup in the editor.

For changes already on disk, Claude sends a review narrowed to what matters,
with notes on what to check; `:review` starts one yourself, for uncommitted
changes, the last commit, or a revision or range. Accept, reject (which reverts
the hunk), or comment as you go. For a GitHub PR, `:pr 123` checks it out on a
clean tree. There, `+` marks a hunk viewed and `-` flags it. Draft GitHub comments
with `:gc <text>`, accept Claude's drafts with `:gca`, and send them together with
`:prs [approve|changes] [text]`. hiss asks before sending. `:prd` returns to your
previous branch.

## Keys

| Keys | Action |
| --- | --- |
| `]s` / `[s` | next / previous trail step |
| `enter` | run what's under the cursor |
| `gd` / `gf` | go to definition / file under the cursor |
| `]h` / `[h` | next / previous pending hunk |
| `+` / `-` / `#` | accept / reject / comment |
| `space f` `b` `h` `t` `r` | pick a file, buffer, hunk, trail step or saved run |
| `:pr <n>` / `:prs` | review GitHub PR n / send your review |

The [guide](docs/guide.md) covers the rest: editing, PR review, language
servers, run output and `.hissrun` with environments.

## Status

Early and small. Claude Code has the full integration: setup, status updates,
and hooks that wake it when you comment. Other agents can use hiss's MCP tools,
without the status updates and wake-ups provided by those hooks; they find out
hiss is open when a call succeeds.

## License

MIT, see [LICENSE](LICENSE).
