# hiss

A small terminal editor to keep open next to Claude Code.

Claude does the editing with its own tools, as usual. hiss is where you follow
along: Claude walks you through code, sends you the changes worth a second
look, and you run your tests, queries and requests without leaving the editor.

- **Get a tour.** Ask "walk me through the auth flow" and Claude leaves a trail
  of notes right on the code. Step through it and ask questions in place.
- **Review what matters.** For the changes that deserve a look (auth,
  deletions, migrations, real choices), Claude sends a review. Accept, reject
  or discuss each hunk inline. You can review a commit or a GitHub PR the same
  way.
- **Run things.** Press `enter` on a test, a SQL query or an HTTP request and
  the output shows up below the code.

hiss is optional: if it isn't open, Claude just carries on without it.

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

Start Claude Code in another pane and you're set. Running two Claude sessions
in one project? Open a second hiss before starting the second Claude, and each
pairs with its own editor.

## Trails and reviews

A trail is a list of steps, each a line or a few lines with a short note.
`]s` and `[s` move between steps; `#` asks a question there and Claude answers
under it.

A review works the same way, but each step is a change: `+` accepts it, `-`
rejects it (and puts the old code back), and `#` starts a discussion. Type
`:review` to review your own uncommitted changes or a commit, or `:pr 123` for
a GitHub PR (that one needs [`gh`](https://cli.github.com)).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/review-dark.png">
  <img alt="An inline review in hiss: Claude's switch to JSON responses, with notes; the first hunk is accepted and a comment thread sits under the next." src="docs/screenshots/review-light.png" width="600">
</picture>

Claude reads your comments while it's waiting on the review. If it has
already finished its turn, tell it you've left some.

## Running things

Put the cursor on something and press `enter`. What runs is set in
`.hissrun` at the root of your project. A typical one covers tests, SQL and
HTTP:

```ini
# Environments: each script sets DATABASE_URL and friends. The first is
# active; :env switches. Staging asks before every run.
[env]
name   = dev
source = scripts/env-dev.sh

[env]
name    = staging
source  = scripts/env-staging.sh
confirm = true

# Tests: enter in a Go or Foundry test runs it, no rule needed.
# This just makes them always run against dev.
[go]
env = dev

# SQL: the query under the cursor goes to psql.
[sql]
match = *.sql
cmd   = psql "$DATABASE_URL" -X -f -

# HTTP: the request under the cursor, run by growl.
[hurl]
match = *.hurl
input = file
cmd   = growl -stdin -line "$line" "$file"
```

Output shows up in a panel below the code; `esc` hides it. Plain curl
commands in a `.http` file work too, with `cmd = sh`.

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
Go, Rust, TypeScript, Python, C, Zig and Solidity. No config needed.

## More

- [The guide](docs/guide.md): every key and command, PR review, run rules.
- [Environments](docs/environments.md): dev and staging setups, secrets, safe
  defaults.

hiss is small on purpose. It speaks MCP, so other agents can use it
too; `hiss setup` is just for Claude Code.

MIT licensed, see [LICENSE](LICENSE).
