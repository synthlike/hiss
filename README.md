# hiss

A small modal terminal editor to keep open next to your coding agent. The
agent edits files with its own tools; hiss shows you its work as a map you
can walk, review and discuss, and runs your HTTP and SQL right from the
buffer.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/review-map-dark.png">
  <img alt="A review map groups hunks by request, response and tests. The selected diff replaces a plain text greeting with JSON, with a discussion below it." src="docs/screenshots/review-map-light.png" width="880">
</picture>

## Install

```sh
go install github.com/synthlike/hiss/cmd/hiss@latest
claude mcp add --scope user hiss -- hiss mcp
```

You need Go 1.27 or later. For Codex, Pi, Antigravity and other MCP clients,
see [connecting an agent](docs/guide.md#connecting-an-agent). Open `hiss` in
your project and start the agent in another pane.

## Trails and reviews

Ask your agent to walk you through code or to send its change for review:

> Review the JSON change in hiss. Start at the route, show the response
> change, then walk me through the tests.

Press `space m` for the map. Steps point at code or at Git hunks, grouped
by the agent; the preview beside the map shows the code or the diff. You
can also start a review yourself with `:review` (uncommitted changes) or
`:review main..HEAD`.

| Key | Action |
| --- | --- |
| `j` / `k`, `h` / `l` | move, fold or unfold |
| `+` / `-` | accept, or reject and restore the old text |
| `#` | comment or ask; the agent replies under the code |
| `enter` | open the step in the editor; `space m` brings the map back |
| `]s` / `[s` | next / previous step without the map |

## Run HTTP and SQL

Add a `.hissrun` at the project root, then press `enter` on a request or
query. The output opens below the code; `esc` hides it, `space o` opens it
in full and `:rr` runs it again.

```ini
[http]
match = *.http
cmd   = sh

[hurl]
match = *.hurl
input = file
cmd   = growl -stdin -line "$line" "$file"

[sql]
match = *.sql
cmd   = psql "$DATABASE_URL" -X -f -
```

`.http` files hold curl commands, separated by blank lines. In `.hurl`
files, [growl](https://github.com/synthlike/growl) runs the request under
the cursor, unsaved edits included. Go tests run with `enter` too, with no
setup.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/run-http-dark.png">
  <img alt="An HTTP run in hiss: enter on a saved request, with the staging environment active, shows the response below the code." src="docs/screenshots/run-http-light.png" width="720">
</picture>

### Environments

Each environment is a script that sets the variables your requests and
queries use, such as `API_URL` and `DATABASE_URL`. Add them to `.hissrun`
and switch with `:env`. The status line shows where the next run goes, and
`confirm = true` makes hiss ask before every run there.

```ini
[env]
name   = dev
source = scripts/env-dev.sh

[env]
name    = staging
source  = scripts/env-staging.sh
confirm = true
```

[Environments](docs/environments.md) covers secrets from 1Password, keeping
credentials out of the output, and request IDs.

## More

- [Guide](docs/guide.md): editing keys (Helix-style), trails, reviews and runs
- [Environments](docs/environments.md): env scripts, 1Password, request IDs

MIT licensed, see [LICENSE](LICENSE).
