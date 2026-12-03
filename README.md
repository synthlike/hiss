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
- **Review on request.** Claude edits with its own tools and hiss rereads the
  files. When a change matters (auth, deletions, migrations, public APIs, real
  choices), Claude sends it as a review: the hunks worth a look, with notes,
  to accept, reject or discuss inline. You can also review a commit, a range
  or a GitHub PR yourself.

hiss is optional. When it's open, Claude uses it; when it isn't, Claude works
as usual with its own tools and never waits for it.

Editing follows Helix and Kakoune: select first, then act. Language servers on
your PATH provide diagnostics and navigation for Go, Rust, TypeScript, Python,
C, Zig, Solidity, and more.

## Get started

Requires Go 1.27 or later. PR review needs [`gh`](https://cli.github.com),
signed in; language servers are used when they're on your PATH.

```sh
go install github.com/synthlike/hiss/cmd/hiss@latest
claude mcp add --scope user hiss -- hiss mcp
hiss setup --write   # in your project: allows hiss's tools in .claude/settings.json
```

hiss is MCP only: no hooks. `hiss setup --write` also removes the hooks older
versions added. Then run `hiss` in your project and Claude Code next to it, in
either order, or just Claude Code. For a second Claude session in the same
project, open another hiss first, then start Claude: each new session pairs
with the newest hiss that doesn't have one yet.

## In action

Ask Claude to walk you through code: it shares a trail of steps anchored to the
lines, and you discuss each step with it in place.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/code-tour-dark.png">
  <img alt="A trail in hiss: Claude explains how a request becomes a response in four steps across two files. Under step 3 the user asks about HTML in names and Claude answers; under step 4 they agree on a JSON response that keeps plain text for curl users." src="docs/screenshots/code-tour-light.png" width="600">
</picture>

Go through a change Claude sent for review hunk by hunk, and discuss it inline.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/review-dark.png">
  <img alt="An inline review in hiss: Claude sends its switch to JSON responses as a review with notes; the first hunk is accepted, and a comment thread under the next asks about errors." src="docs/screenshots/review-light.png" width="600">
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
  <img alt="A question popup in hiss: Claude asks whether to keep the plain-text greeting, offering three answers." src="docs/screenshots/ask-light.png" width="600">
</picture>

Find files with the fuzzy picker (`space f`).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/fuzzy-finder-dark.png">
  <img alt="The fuzzy file picker in hiss: typing hello narrows the project's five files to two." src="docs/screenshots/fuzzy-finder-light.png" width="600">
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
`share = true`; Claude gets them when it next waits on hiss. Claude can also
hand you a request or query as a file. See the
[running guide](docs/guide.md#running) for environments, saved runs, and more
rule examples, and the [environments guide](docs/environments.md) for local and
staging setup, 1Password secrets, request IDs and idempotency keys.

## Review

Claude edits files with its own tools; hiss rereads files on screen when they
change. When a change deserves a look, Claude sends a review narrowed to what
matters, with notes on what to check, on a line or a range of lines. `]s` walks
the hunks, with the removed lines under the new ones. `+` accepts a hunk, `-`
rejects it with an optional reason and puts the old text back in the working
tree, and `#` discusses it; Claude answers in place while it waits on the
review. `:review` starts one yourself, for uncommitted changes, the last
commit, or a revision or range. If Claude needs a decision, it asks in a popup
in the editor.

 For a GitHub PR, `:pr 123` checks it out on a
clean tree. There, `+` marks a hunk viewed and `-` flags it. Draft GitHub comments
with `:gc <text>`, accept Claude's drafts with `:gca`, and send them together with
`:prs [approve|changes] [text]`. hiss asks before sending. `:prd` returns to your
previous branch.

## Keys

| Keys | Action |
| --- | --- |
| `]s` / `[s` | next / previous trail step or review hunk |
| `enter` | run what's under the cursor |
| `gd` / `gf` | go to definition / file under the cursor |
| `+` / `-` / `#` | accept / reject / comment |
| `space f` `b` `t` `r` | pick a file, buffer, step or saved run |
| `:pr <n>` / `:prs` | review GitHub PR n / send your review |

The [guide](docs/guide.md) covers the rest: editing, PR review, language
servers, run output and `.hissrun` with environments.

## Status

Early and small. hiss works with any agent that speaks MCP; `hiss setup` is for
Claude Code. Your comments reach the agent while it waits with `await_review`;
nothing wakes it after its turn ends, so tell it when you've left comments.

## License

MIT, see [LICENSE](LICENSE).
