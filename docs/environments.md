# Environments for everyday development

Use the same saved requests and queries against different services by choosing
an environment with `:env`. This guide starts with local development, then adds
1Password secrets, request IDs, retryable writes, and database queries. For
selection, output, and test controls, see the [running guide](guide.md#running).

## Start with local and staging

Put this in `.hissrun` at the project root:

```ini
[env]
name = dev
source = scripts/env-dev.sh

[env]
name = staging
source = scripts/env-staging.sh
confirm = true

[http]
match = *.http
cmd = sh

[sql]
match = *.sql
cmd = psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -f -

[go]
env = dev
```

Create `scripts/env-dev.sh`:

```sh
API_URL=http://localhost:8080
DATABASE_URL=postgres://localhost:5432/app_dev
```

Create `scripts/env-staging.sh`, initially without authentication:

```sh
# Replace with your team's staging endpoint and database.
API_URL=https://api.staging.example.com
DATABASE_URL=postgres://localhost:5433/app_staging
```

Save this as `.hiss/runs/health.http` and press `enter` on the command:

```sh
curl --fail-with-body --silent --show-error --max-time 15 "$API_URL/health"
```

Use `:env staging` and run it again. Hiss asks before running there. `:env`
opens a picker; the status line shows the active environment. `space r` finds
saved requests and queries that match a rule.

These `.http` files contain shell commands sent to `sh`, including variable
expansion. They aren't a separate HTTP request syntax. `--fail-with-body`
requires curl 7.76.0 or later.

## What a run inherits

| Setting | Behavior |
| --- | --- |
| Initial environment | The first `[env]` section, each time Hiss starts. Put `dev` first. |
| Active environment | Selected with `:env`; applies to rules without an `env` pin. |
| Pinned environment | `env = dev` on a rule always chooses dev, even when staging is active. The example pins built-in Go tests. |
| Source script | Optional; relative paths start at the project root. Hiss sources it from that root with `sh` and `set -a`, exporting assignments. |
| Inherited variables | Runs inherit the environment of the Hiss process, with the source script's assignments applied afterward. |
| Lifetime | The source script runs fresh for each execution. Its assignments don't change Hiss or your terminal shell. |
| Working directory | Custom rules run in the project root. Built-in test runners use their package or project directory after sourcing. |
| `$env` | The selected environment's name, available to the command and source script. |
| Confirmation | `confirm = true` asks on each execution, including reruns. It doesn't restrict what the command can do. |

Source scripts must use POSIX `sh` syntax: a Bash shebang doesn't change how
they're sourced. They don't need executable permission. Keep setup quiet and
quick: it runs for tests and queries too, not just HTTP requests.

`:rerun` repeats the shown run's command and captured input; it doesn't reread
the edited request. It reloads environment configuration and uses the current
active environment unless the original run was pinned. Press `enter` in the
file to run revised input.

## Load secrets from 1Password

Install and authenticate [1Password CLI](https://developer.1password.com/docs/cli/get-started/)
in the terminal where you launch Hiss. Check access with `op whoami`. Replace
the vault, item, and field names below with your own secret references.

Extend `scripts/env-staging.sh`:

```sh
API_URL=https://api.staging.example.com
API_TOKEN=$(op read 'op://Development/staging-api/token') || {
    printf '%s\n' 'Could not load staging API token' >&2
    exit 1
}
DATABASE_URL=$(op read 'op://Development/staging-db/url') || {
    printf '%s\n' 'Could not load staging database URL' >&2
    exit 1
}
```

Hiss exports these assignments automatically. The explicit `exit 1` matters:
Hiss's wrapper doesn't enable `set -e` or otherwise stop on every failed command
in a sourced script. Don't combine fetching and `export` in one statement;
check the fetch's exit status directly.

Save an authenticated request as `.hiss/runs/me.http`:

```sh
: "${API_TOKEN:?API_TOKEN is required}"
curl --fail-with-body --silent --show-error --max-time 15 \
  -H "Authorization: Bearer $API_TOKEN" \
  "$API_URL/me"
```

Keep the lines together, without blank lines: the default input is the paragraph
under the cursor. You can also select the complete request.

The repository stores references, not credential values. Fetching happens on
each run, so newly rotated credentials are picked up without restarting Hiss.
An authentication prompt may be needed; if unlocking from the editor fails,
authenticate in the adjacent terminal and retry. See 1Password's
[script integration guide](https://developer.1password.com/docs/cli/secrets-scripts/).

If HTTP is the only command needing a token, fetch it in the HTTP request or a
wrapper instead of the environment script; otherwise every test in staging
will fetch it too.

### Alternatively, resolve references only for a rule

Instead of fetching values with `op read`, the staging source script can assign:

```sh
API_URL=https://api.staging.example.com
API_TOKEN=op://Development/staging-api/token
```

Change the HTTP rule's command to:

```ini
[http]
match = *.http
cmd = op run -- sh
```

`op run` resolves exported secret references for its child shell, where the
request expands `$API_TOKEN`. Hiss doesn't resolve `op://` references itself.
Commands outside this wrapper receive the reference string, not the secret.
This is an alternative to the `op read` script above. See the
[`op run` reference](https://developer.1password.com/docs/cli/reference/commands/run/)
for environment files and output masking.

### Keep credentials out of output

Avoid `set -x`,
`curl --verbose`, `printenv`, or echoing tokens. Hiss doesn't redact output;
`op read` doesn't mask later commands' output. `op run` masks recognized secrets
in its child's output by default, but that isn't a general response-data filter.
Responses can also contain personal data or credentials.

Run output stays in hiss: Claude doesn't see it unless you paste it. That
doesn't hide files from the agent or prevent its tools from reading them.

For a local credentials file, ignore it in Git and source it explicitly with a
failure check, for example `. ./scripts/env-private.sh || exit 1`. Hiss doesn't
automatically load `.env` files. Environment variables reach child processes;
they aren't a secret store or an isolation boundary.

## Request IDs and idempotency keys

A request ID identifies an attempt for log lookup. An idempotency key identifies
one logical write across attempts. These need different lifetimes.

For a fresh correlation ID on every run, add this to a source script (requires
`uuidgen` on your PATH):

```sh
REQUEST_ID=$(uuidgen) || exit 1
```

Use it in a request as `-H "X-Request-ID: $REQUEST_ID"`, if your service supports
that header. `:rerun` sources the script again and generates a new ID.

For a retryable write, generate a key **once** in your terminal:

```sh
uuidgen
```

Paste that value into a saved request for this one operation, replacing the
example UUID below. Assume your development API implements `Idempotency-Key`
for `POST /orders`:

```sh
: "${API_TOKEN:?API_TOKEN is required}"
curl --fail-with-body --silent --show-error --max-time 30 \
  -H "Authorization: Bearer $API_TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: 8d86c9b4-e813-48e9-a416-f2a63a516d2b' \
  --data '{"sku":"demo-widget","quantity":1}' \
  "$API_URL/orders"
```

After a timeout, keep the same key, payload, endpoint, account, and environment
when retrying. For a new logical order, generate another key. Don't generate
the idempotency key in the source script: each rerun would become a new write.
Don't commit a reusable write fixture with a key everyone will share; keep your
operation-specific copy local or replace its key before first use.

The server must implement deduplication; adding a header alone doesn't provide
it. Check your API's header name, retention window, parameter matching, and
failure behavior. [Stripe's idempotency documentation](https://docs.stripe.com/api/idempotent_requests)
is one concrete example of such a contract. A client timeout or `C-c` doesn't
establish whether a write committed; inspect server state before starting a
new operation.

## Other everyday workflows

**Query a database.** Save this as `.hiss/runs/recent-orders.sql` and press
`enter`, assuming your application has this table:

```sql
SELECT id, status FROM orders ORDER BY id DESC LIMIT 10;
```

The SQL rule uses the active environment's database URL. For manual investigation,
prefer a database account with read-only permissions. A confirmation prompt
doesn't make a write query read-only. `ON_ERROR_STOP` makes SQL errors fail the
run instead of letting psql continue silently.

**Use a local tunnel.** Start the tunnel in another terminal, then put its local
database URL in the staging script. Sourcing runs per execution, so avoid
starting a background tunnel there. A fixed port and a bounded connection
timeout, such as `PGCONNECT_TIMEOUT=5`, make failures easier to diagnose.

**Choose a tenant or feature flag.** Assign `TENANT_ID=demo` or
`FEATURE_PREVIEW=true` in the source script, and reference it explicitly in
the request or test process. Hiss doesn't turn variables into headers;
add `-H "X-Tenant-ID: $TENANT_ID"` when your API requires it.

**Sign or encrypt Hurl requests.** With the `[hurl]` rule from the README,
growl fills `{{API_URL}}` and friends from the environment, so the source
script's assignments reach `.hurl` files too. For an API that wants signed or
encrypted requests, set `GROWL_SIGNER` or `GROWL_ENCRYPT` in that
environment's script to a command (growl's README describes both, with
examples); every request run there is then signed or encrypted, and growl's
output says so on a `# signed by …` or `# encrypted by …` line. Load the
signing key like any other secret, such as `HMAC_SECRET=$(op read …)`.

**Pin a workflow.** Add `env = dev` to a migrations rule, or create a separate
rule matching staging-only files and pin it to staging. Pins override `:env`.
Keep `confirm = true` on staging so those pinned runs still ask first.

## When something goes wrong

| Symptom | Check |
| --- | --- |
| `op` or `psql` not found | The PATH inherited when Hiss started. Restart it from the configured terminal; aliases aren't executables. |
| Secret lookup fails | Authenticate with `op` in the terminal and check the reference. Keep explicit failure exits in the source script. |
| Command receives `op://…` | Use `op read` during sourcing or wrap that rule with `op run -- sh`. |
| Request hits the wrong service | Check the output's environment header, the rule's `env` pin, and `API_URL` in the source script. |
| Retry creates another object | Check whether the key changed, the request changed, or the server's deduplication window expired. |
| Edited request doesn't run on `:rerun` | Press `enter` in the file to capture the new input. |

Return to the [running guide](guide.md#running) for output navigation,
cancellation, and saved runs.
