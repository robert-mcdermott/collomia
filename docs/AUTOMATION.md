# Automation and JSONL contract

Collomia's headless interface is designed for CI jobs, editor integrations,
shell scripts, and other programs that need a stable result rather than a
terminal UI:

```sh
collo run --jsonl --plan "Inspect the repository and summarize its architecture"

# A non-Git document or analysis task:
collo run --jsonl --mode work --autopilot "Create and validate status.md"
```

This document describes schema version 1. Print the exact schema embedded in
the installed binary at any time:

```sh
collo schema events
collo schema events > collomia-events-v1.schema.json
```

The same schema is published in the repository at
`internal/event/schema/events-v1.schema.json`. The binary and its schema
therefore cannot drift when Collomia is distributed as a single executable.

Headless runs use the same command policy as the TUI. The OS command sandbox
defaults to capability-aware `auto`, command networking and broad macOS/Linux
reads remain enabled, and sandboxed commands receive the filtered environment
(the parent's, without variables that look like secrets) unless configuration
selects `command_env: "minimal"` or `"full"`. A CI secret a command needs,
such as `NPM_TOKEN`, is therefore not passed by default: set it inline in the
command or select `full` for that job. CI builds may
need narrow `sandbox_readable_roots` or `sandbox_writable_roots` entries for
dependency stores and caches. Use `sandbox: "require"` when an unavailable
backend must fail the job rather than emit a degradation warning, or an
explicit `off` only when the job deliberately requires unsandboxed behavior.

## Stream guarantees

With `--jsonl`:

- stdout contains JSONL events only: one complete JSON object per line;
- progress and human-readable diagnostics go to stderr;
- every line has `schema`, UTC `time`, and `kind` fields;
- secrets known from configuration and common credential shapes are redacted
  before a line is written;
- for an actual run whose arguments parsed successfully, exactly one
  `run.result` is written last for success, startup/configuration failure,
  provider failure, timeout, permission failure, or cancellation.

`--help` and `--version` are informational requests rather than runs, so they
print their normal text and do not emit a terminal verdict.

An uncatchable process termination (`SIGKILL`, power loss, runtime crash, or an
unwritable/broken stdout) cannot produce a final record. Invalid command-line
syntax can fail before JSONL mode itself is established; use the process exit
code and stderr for that case.

The event `schema` number changes only for a breaking wire-format change.
Collomia may add optional fields to schema v1. Consumers should validate known
fields and tolerate new optional fields as described by their chosen JSON
decoder. For that reason, the published schema permits additional properties
while still validating all known fields and kind-specific required payloads.
New event kinds require an explicit compatibility decision because existing
strict replay consumers reject unknown kinds. The repository's
[compatibility and migration policy](COMPATIBILITY.md) defines the complete
versioning contract.

## Event kinds

The current runtime event model defines these kinds. One-shot runs emit the
applicable public subset; rows below identify internal or TUI-only events:

| Kind | Payload | Meaning |
|---|---|---|
| `turn.start`, `turn.end` | `text` on `turn.end` (optional) | Agent-turn boundaries. Under the `trust` and `nudge` completion policies, `turn.end.text` is the runtime's one-line summary of the turn, such as ``2 files changed · `go test ./...` passed``. It is absent when there is nothing to report and under `strict`. Treat it as display text, not as a contract to parse. |
| `text.delta` | `text` | Incremental visible answer text. |
| `reasoning.delta` | `text` | Provider-exposed reasoning text, when supported. |
| `tool.call.delta` | `tool_call` | Incomplete provider tool-call fragments; never execute these directly. |
| `tool.start` | `tool` | A validated, permitted tool started. |
| `tool.output` | `tool` | Live bounded tool output. |
| `tool.result` | `tool` | Completed tool result and error flag; evidence-producing tools may attach a narrow typed `evidence` receipt. |
| `permission.decision` | `permission` | Allow/deny decision, source, matched rule, and resources. |
| `goal.graph.update` | `goal_graph` | Bounded runtime-owned graph transition: graph/generation identity, optional node/attempt, state, reason, ready node IDs, and terminal outcome. The TUI workflow reports automatic-read selection as `delegated_read` and cooperative controls as `pause_requested`, `paused`, `resumed`, or `retry_requested`. Emitted by internal evaluations and the explicit TUI-only Orchestrated Goal workflow; Standard-mode and headless runs do not emit it. |
| `usage` | `usage` | Provider-reported input/output/cached/cache-write/reasoning tokens plus optional user-priced `cost_usd`, `cost_available`, and `cost_estimated`. `input_tokens` counts the whole prompt including cached tokens; see [final result](#final-result). |
| `context.compaction` | `text` | Context was compacted. |
| `warning` | `text` | Non-fatal runtime/provider warning. |
| `error` | `error`, optional `provider`, optional `failure_id` | A failure observed during the run. |
| `run.result` | `result`, optional `usage`, optional `failure_id` | Exactly one terminal verdict. |

Schema v1 also reserves `session.start`, `permission.request`, `file.change`,
`plan.update`, `goal.graph.update`, and `delegate.update` for consumers sharing
the runtime event model. `goal.graph.update` is emitted by the explicit
TUI-only `/orchestrate` workflow and internal evaluations; there is no
headless or configuration switch for it. `delegate.update` carries the latest
bounded manual or graph-selected child status used by durable interactive sessions; one-shot
JSONL runs do not currently promise either internal lifecycle kind.
Do not assume every reserved kind appears in every current CLI stream.

Work mode's `validate_artifact` can add `tool.evidence` with kind
`artifact_validated`, the validated path as `subject`, a `sha256:` digest, and
a bounded structural `detail`. Recognized Developer or Work build/lint/test
commands can similarly report kind `verification`. Explicit Standard scoped
checks report `scoped_verification`: `subject` is the command, `detail` is the
model-selected purpose, and optional `files` maps up to 16 paths to SHA-256
digests. `checks.execution` and `checks.file_freshness` are `passed`, while
`checks.coverage` is `not_assessed`. Consumers must not interpret the purpose as
certified test coverage. See [Completion](COMPLETION.md). These receipts claim only
what the originating tool observed. `file.change` is a durable path manifest
for tracked file tools and `/undo`; replay never repeats the mutation.

OG-2 aggregate accounting and enforcement are internal graph-snapshot and TUI
status contracts, not new schema-v1 event contracts. The existing
`goal.graph.update` payload remains a bounded transition notification and does
not include aggregate or per-lane usage/budget fields. The completed
OG-2B2b2 decision is to add no event kind or optional payload without a
headless activation design and a concrete automation consumer. A future
headless mode must revisit compatibility explicitly; current internal status
presentation does not justify expanding the public wire contract.

When present, its `delegate` object includes stable identity/profile/provider,
`plan_step`, lifecycle state/current action, bounded `recent_output`, steering
history plus `pending_guidance`, declared `write_scopes`, any
`scope_violations`, evidence and changed/integrated file lists, optional
`integration_status`/`integration_error`, usage plus token/cost budgets, and retained
worktree/branch/base metadata. A writer without explicit paths records `["*"]`.
Scope violations make the task an error and block guarded integration; the
worktree remains available. Integration status describes a user/primary
reviewed-copy disposition (`reviewed`, `reviewed_with_conflicts`, `integrated`,
`partial`, `blocked`, or `rejected`), not a Git branch merge. A reviewed file
may be a freshness-bound clean three-way composition; overlapping diff3
content is observational and never published automatically.

Delegated write records may also include `verification_status`,
`verification_error`, `verification_token`, `verification_required`, and
bounded `verification_results`. Each result carries the detected purpose,
exact command, observed status, bounded output/error, state token, and
timestamps. Aggregate status can be `running`, `partial`, `passed`, `failed`,
`cancelled`, `timed_out`, `blocked`, `rejected`, `stale`, or `unavailable`.
This is child-worktree evidence only; it grants no permission and says nothing
about the combined parent workspace.

These fields are observations only: replay never restarts a child, runs a
stored verification command, delivers stored guidance, or integrates stored
changes. Consumers must tolerate additive fields.

Failed, cancelled, timed-out, budget-exhausted, or recovery-interrupted child
records may also carry `delegate.failure_id`. It is the same opaque ID shown in
that child's interactive diagnostic; it is not a task ID and grants no access.

Costs are local estimates, not provider invoices. They appear only when the
selected provider has explicit `pricing`; Collomia ships no price catalog.
Headless runs using a named primary profile can enforce its durable
`cost_budget_usd` with `--agent <name>`. A missing/invalid price configuration
is a configuration failure; exhaustion is reported as failure kind `usage`.

`tool.call.delta.arguments_delta` can be incomplete JSON until `done` is true.
It is an observation stream, not an execution request. Collomia itself waits
for the provider's complete call, validates it, applies policy, and only then
emits tool lifecycle events.

## Final result

A successful terminal record looks like this (timestamps omitted here only for
readability):

```json
{
  "schema": 1,
  "kind": "run.result",
  "result": {
    "status": "ok",
    "mode": "work",
    "outcome": "done",
    "answer": "...",
    "session_id": "20260721-120000-a1b2c3",
    "changed_files": ["main.go"],
    "duration_ms": 8412
  },
  "usage": {
    "input_tokens": 5210,
    "cached_tokens": 3410,
    "cache_write_tokens": 0,
    "output_tokens": 644,
    "cost_usd": 0.0121,
    "cost_estimated": true
  }
}
```

`result` fields:

| Field | Meaning |
|---|---|
| `status` | Stable schema-v1 status: `ok`, `error`, or `cancelled`. |
| `mode` | Additive task profile: `developer` or `work`. New runs emit it; old schema-v1 traces may omit it. It is independent of permission autonomy and Standard/Orchestrated execution. |
| `outcome` | Additive goal-level state: `done`, `blocked`, `needs_verification`, `cancelled`, or `budget_exhausted`. New Collomia runs always emit it; old schema-v1 traces may omit it. |
| `answer` | Final answer, or provider-streamed partial text when a failed stream produced some. |
| `error` | Human-readable failure message. Do not parse it for control flow. |
| `failure` | Stable structured failure classification for non-`ok` results. |
| `partial` | The failed/cancelled run emitted meaningful text/tool activity or changed files before stopping. |
| `refused` | At least one requested action was denied. This may coexist with `status: ok` if the agent recovered and explained the refusal. |
| `ephemeral` | The run deliberately skipped durable conversation/session persistence. |
| `session_id` | Durable session ID. Omitted for ephemeral or pre-session startup failures. |
| `changed_files` | Workspace files changed through Collomia's tracked write tools. |
| `duration_ms` | Wall-clock duration measured by the headless runner. |

`status` remains the process contract used by existing schema-v1 consumers:
`done` pairs with `ok`, `cancelled` with `cancelled`, and `blocked`,
`needs_verification`, and `budget_exhausted` pair with `error`. Use `outcome`
to distinguish unfinished work, apparently complete work still missing
accepted proof, and work stopped by its configured iteration, token, or cost
ceiling. `needs_verification`, and `blocked` for a turn the model ended itself,
are produced only by the `strict` completion policy and by an Orchestrated
Goal. Under the default policies the model decides when a turn is finished, so
such a turn reports `done` and says in its answer what it could not do; pass
`--completion-policy strict` when automation depends on the runtime's verdict. Unexpected provider/runtime failures report `blocked` at the goal
level while `failure.kind` preserves the specific cause.

`usage` fields:

| Field | Meaning |
|---|---|
| `input_tokens` | The whole prompt: uncached tokens plus cache reads plus cache writes. |
| `cached_tokens` | Portion of `input_tokens` served from the provider's prompt cache. |
| `cache_write_tokens` | Portion of `input_tokens` written to the cache by this request. |
| `output_tokens` | Tokens generated. |
| `reasoning_tokens` | Reasoning tokens, where the provider reports them separately. |
| `cost_usd` | User-priced estimate covering all four rates. Present only when `cost_available` is true. |
| `cost_available` | Configured pricing was sufficient to produce an estimate. |
| `cost_estimated` | The figure is Collomia's own arithmetic over configured prices, never a provider bill. |

**`input_tokens` changed meaning in v0.2.0 on the Anthropic routes.** It now
includes the cached portion, where it previously excluded it, because the
Anthropic Messages API reports that field net of both cache counters and
Collomia now requests caching. A consumer comparing the field across the
upgrade will see an apparent increase that is a correction rather than new
consumption. Cache reads bill below ordinary input and writes above it, so
recompute spend from `cost_usd` rather than from a token count and a single
rate. `cache_write_tokens` is new and optional; readers tolerating unknown
fields need no change. See the [compatibility
note](COMPATIBILITY.md#reported-prompt-token-counts).

For a failed or cancelled run, the event-level `failure_id` and
`result.failure.id` contain the same value, for example
`err-0123456789abcdef`. The value is random per failure occurrence and contains
no error text, path, session, provider, prompt, or credential material. Treat
its format as stable but its value as opaque: use it only to correlate the
terminal verdict with a preceding `error` event, debug log, TUI report, or
reviewed support bundle. A repeated root cause receives a new ID.

Failure kinds are stable and provider-neutral:

| `failure.kind` | Meaning |
|---|---|
| `usage` | Missing prompt or invalid run invocation. |
| `configuration` | Validated configuration is unusable. |
| `permission` | A permission failure terminated the run. Non-fatal denied tool requests use `refused`. |
| `provider` | Provider failure; `failure.provider` contains its normalized kind/status/retry metadata. |
| `timeout` | Deadline, request timeout, or provider timeout. |
| `cancelled` | User/signal cancellation. The top-level status is also `cancelled`. |
| `runtime` | Other local runtime failure. |

Provider detail can classify `authentication`, `permission`, `rate_limit`,
`invalid_request`, `not_found`, `timeout`, `unavailable`, `protocol`,
`cancelled`, or `unknown`, and can include HTTP status, retryability,
`retry_after_ms`, operation, and request ID.

## Exit codes

| Code | Meaning |
|---:|---|
| `0` | Run completed. Inspect `refused` if denied actions matter to the caller. |
| `1` | Runtime, provider, permission, timeout, or other execution failure. |
| `2` | Command usage or validated configuration failure. |
| `130` | Cancelled, normally by Ctrl+C/SIGINT. |

The JSONL verdict is authoritative for run details; the exit code is the compact
shell-level outcome. With a pipeline, enable `pipefail` or the shell normally
reports only the last program's status:

```sh
set -o pipefail
collo run --jsonl --autopilot "Run tests" |
  tee run.jsonl |
  jq -c 'select(.kind == "run.result")'
```

In PowerShell, preserve `$LASTEXITCODE` immediately after Collomia if another
command will run before it is checked:

```powershell
collo run --jsonl --plan "Summarize this repository" | Tee-Object run.jsonl
$ColloExit = $LASTEXITCODE
$Result = Get-Content run.jsonl | Select-Object -Last 1 | ConvertFrom-Json
if ($ColloExit -ne 0) { exit $ColloExit }
```

## Ephemeral runs

Use `--ephemeral` when a CI or one-shot task should not appear in session
history:

```sh
collo run --jsonl --ephemeral --plan "Check whether this change needs docs"
```

Ephemeral means only that Collomia does not create, resume, or append a durable
conversation session under `~/.collomia/sessions` (or
`%USERPROFILE%\.collomia\sessions` on Windows). Consequently the final result
has `ephemeral: true` and no `session_id`.

It does **not** make the run read-only or untracked:

- workspace mutations still happen when policy allows them;
- permission decisions and execution outcomes still go to the audit ledger,
  which is how you reconstruct an ephemeral run afterwards: its entries carry
  no `session` field, so `collo audit --since <window>` is the way to find
  them;
- `--debug` still writes its explicitly requested redacted diagnostic log;
- provider, MCP, hook, and command behavior is otherwise unchanged.

`--ephemeral` is available only on `collo run` and cannot be combined with
`--resume` or `--continue`. Use `--plan` as well when you want a read-only tool
surface.

## Publishing and deploying from an unattended run

A headless run has no one to approve anything, so every prompt is a failure.
That matters most for `permissions.publication`, which defaults to `prompt` and
covers the operations a release or deploy job exists to perform: package and
container registries, source remotes, code-forge writes, infrastructure
applies, and commands run on another host. An unconfigured job that publishes
will fail closed, and the refusal appears in `refused` on the final
`run.result`.

Note the exit code that comes with it. A denied tool request is *not* fatal on
its own: the agent normally explains the refusal and finishes, so the run exits
`0` with `status: "ok"` and `refused: true`. A release job that only checks the
exit code will look like it succeeded while having published nothing. Check
`refused` explicitly, as the examples below do:

```sh
jq -e '.result.refused != true' <<<"$result"
```

Ordinary CI work is unaffected. `npm install`, `go test`, `docker build`,
`docker pull`, `terraform plan`, `kubectl get`, and `gh pr view` are not
publications and need nothing configured.

### The configuration has to be global, not in the repository

`publication` is a monotonically clamped containment field, so a checked-in
`.collomia.json` **cannot** turn it off. A repository may raise it to `deny`;
lowering it is refused and reported:

```
permissions.publication: project asked for off; kept prompt
  (a repository can tighten containment but never weaken it)
```

That is deliberate — cloning a repository must not be enough to disarm the
control — so the setting belongs in the runner's own user-level configuration
at `$HOME/.collomia/config.json` (`%USERPROFILE%\.collomia\config.json` on
Windows), written as a setup step.

Ordered `rules`, unlike containment settings, are *not* clamped, so a trusted
project file may carry operation-scoped `allow` rules. That is the one part of
this a repository can own.

### Recommended: name the operations the job needs

Prefer this to switching the control off. It keeps the job's authority
enumerated, reviewable in the runner configuration, and narrow enough that an
unrelated publish still fails:

```bash
mkdir -p "$HOME/.collomia"
cat > "$HOME/.collomia/config.json" <<'JSON'
{
  "schema_version": 1,
  "permissions": {
    "mode": "autopilot",
    "rules": [
      { "action": "allow", "command": "npm publish", "reason": "release workflow" },
      { "action": "allow", "command": "git push",    "reason": "release workflow" }
    ]
  }
}
JSON
collo config validate --strict
```

A `command` pattern containing a space matches an **operation**; one without
matches an executable name. `{"command": "npm"}` allows the package manager and
deliberately does *not* cover publishing with it. Run `collo config validate
--strict` in the setup step: it rejects a pattern that could match neither
form, which is otherwise a rule that reads as configuration and does nothing.

### The blunt alternative

For a dedicated release runner where enumerating operations is not worth it:

```json
{ "schema_version": 1, "permissions": { "publication": "off" } }
```

This restores the behavior of releases before publication protection existed,
for that environment only. It is a whole-environment decision, so prefer it on
an isolated runner rather than on a shared one.

### Verify before the job depends on it

`collo policy check` evaluates a command against the effective configuration
without executing it:

```sh
collo policy check --autonomy autopilot 'npm publish'
```

Expect `allow (source: rule; …)`. A `prompt (source: publication; …)` means no
rule matched, and the `operations:` line in the same output names the exact
string a rule has to carry:

```
executables:  npm
operations:   npm publish
publishes:    package registry: npm publish
```

Run it in the setup step against each operation the job performs. It is the
difference between a misconfiguration surfacing in seconds and surfacing after
the build, at the publish step, in a scheduled run nobody is watching.

### Cron: confirm `HOME` explicitly

Configuration resolves through `$HOME`, and cron starts with a minimal
environment. A job whose `HOME` is not what the author assumed silently gets
a provider-free configuration, which headless startup reports as a hard
configuration failure pointing to `collo setup`. Set it explicitly, as the [cron example](#cron-scheduled-repository-maintenance-report)
below does, and confirm the resolved layers with:

```sh
collo config show | head -n 40
```

## Validating and replaying saved traces

Use the offline replay command to verify that a retained JSONL stream is a
complete, internally consistent Collomia run:

```sh
collo replay --check run.jsonl
```

A valid check prints a compact summary and exits 0. A malformed line,
unsupported schema or event kind, missing required payload, impossible
turn/tool ordering, inconsistent final result, event after `run.result`, or
missing final result exits 1 with the source line number. Missing or extra
command arguments exit 2.

Without `--check`, the same validation runs first and then Collomia renders a
readable transcript:

```sh
collo replay run.jsonl
cat run.jsonl | collo replay -
```

Replay is intentionally side-effect-free. It does not load user or project
configuration, establish repository trust, create or resume a session, contact
a provider or MCP server, or execute a recorded tool. The human renderer strips
terminal control characters, forces identifiers onto one line, visibly frames
untrusted payload text, normalizes CRLF output, limits an individual rendered
payload to 64 Ki characters, and applies the common credential-shape redactor
again. The source file is never rewritten.

JSONL produced by `collo run --jsonl` was already scrubbed with both configured
secrets and common credential patterns before being written. Because offline
replay deliberately does not load configuration, its second pass cannot know
arbitrary custom secrets. Review traces before sharing them and treat redaction
as defense in depth rather than a proof that a file contains no sensitive
data.

Replay accepts additive fields within schema v1, matching the consumer
compatibility rule. A binary rejects newer schema numbers or unknown event
kinds it cannot interpret; use a matching or newer Collomia binary for those
traces. Failed and cancelled traces may end with an interrupted turn or tool,
while a successful result requires clean `turn.end` and tool completion.

`collo replay` consumes completed headless run streams. Durable session JSONL
and permission audit ledgers have different record envelopes and are not valid
replay inputs — the audit ledger has its own reader, `collo audit`, documented
in the [user guide](USER_GUIDE.md#audit-ledger). Replay verifies recorded
structure; it does not prove that an upstream provider response was factually
correct or that an external action actually had the claimed effect.

The two answer different questions, and an automated pipeline usually wants
both. A run trace is one run's narrative, produced only when you asked for
`--jsonl` and only as complete as that stream. The ledger is the durable
per-workspace record of what was permitted, written whether or not anyone was
capturing output, spanning every run and every delegated agent — and it states
its own completeness, which a captured stream cannot. For a CI job that must
prove what an agent was allowed to do, `collo audit --since <window> --jsonl`
is the artifact to retain, after checking that
`collo audit --since <window>` reports the record as complete.

## Complete automation examples

The examples below use `jq` to inspect the terminal `run.result`. They are
read-only by default: `--plan` removes mutating tools, while `--ephemeral`
keeps the run out of durable conversation history. Each example either creates
or explicitly identifies the required user-level provider configuration.

### GitHub Actions: read-only pull-request review

Add `scripts/collomia-ci.sh` to the repository:

```bash
#!/usr/bin/env bash
set -u

workspace="${GITHUB_WORKSPACE:-$(pwd)}"
base_ref="origin/${GITHUB_BASE_REF:-main}"
run_log="${RUNNER_TEMP:-/tmp}/collomia-run.jsonl"
error_log="${RUNNER_TEMP:-/tmp}/collomia-run.stderr"

if collo run \
    --cwd "$workspace" \
    --provider openrouter \
    --jsonl \
    --ephemeral \
    --plan \
    "Review the changes relative to $base_ref for correctness, security problems, missing tests, and stale documentation. Return a concise CI verdict." \
    >"$run_log" 2>"$error_log"
then
    collo_exit=0
else
    collo_exit=$?
fi

result="$(tail -n 1 "$run_log" 2>/dev/null || true)"
if ! jq -e '.kind == "run.result"' >/dev/null 2>&1 <<<"$result"; then
    echo "Collomia did not produce a final result" >&2
    cat "$error_log" >&2
    exit 1
fi

echo "### Collomia review"
jq -r '.result.answer // "(no answer)"' <<<"$result"

status="$(jq -r '.result.status' <<<"$result")"
refused="$(jq -r '.result.refused // false' <<<"$result")"
partial="$(jq -r '.result.partial // false' <<<"$result")"

if (( collo_exit != 0 )); then
    echo "Collomia failed:" >&2
    jq '.result | {status, failure, error, partial, refused}' <<<"$result" >&2
    cat "$error_log" >&2
    exit "$collo_exit"
fi

if [[ "$status" != "ok" || "$refused" == "true" || "$partial" == "true" ]]; then
    echo "Collomia did not complete the entire requested review" >&2
    jq '.result | {status, failure, error, partial, refused}' <<<"$result" >&2
    exit 1
fi
```

Make it executable, then add `.github/workflows/collomia-review.yml`:

```yaml
name: Collomia review

on:
  pull_request:

jobs:
  review:
    runs-on: ubuntu-latest
    # Fork pull requests do not receive repository secrets. Skip them instead
    # of turning a missing provider credential into a confusing CI failure.
    if: github.event.pull_request.head.repo.full_name == github.repository
    permissions:
      contents: read

    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - name: Install Collomia
        run: |
          curl --proto '=https' --tlsv1.2 -fsSL \
            https://raw.githubusercontent.com/robert-mcdermott/collomia/main/install.sh | sh
          echo "$HOME/.local/bin" >> "$GITHUB_PATH"

      - name: Configure the OpenRouter provider
        run: |
          mkdir -p "$HOME/.collomia"
          cat > "$HOME/.collomia/config.json" <<'JSON'
          {
            "schema_version": 1,
            "default_provider": "openrouter",
            "providers": {
              "openrouter": {
                "type": "openai",
                "base_url": "https://openrouter.ai/api/v1",
                "api_key_env": "OPENROUTER_API_KEY",
                "model": "z-ai/glm-5.2",
                "max_tokens": 128000,
                "context_window": 500000
              }
            }
          }
          JSON

      - name: Run Collomia review
        env:
          OPENROUTER_API_KEY: ${{ secrets.OPENROUTER_API_KEY }}
        run: bash scripts/collomia-ci.sh
```

This example uses a provider named `openrouter` and `OPENROUTER_API_KEY`; the workflow
creates that non-secret provider definition on the ephemeral runner. Change the
definition and secret name to match the selected provider. GitHub-hosted Ubuntu
runners include `jq`; a self-hosted runner must provide it separately. The
workflow grants only read access to repository contents and does not post a
review or comment back to GitHub.

Never expose a long-lived provider credential to untrusted pull-request code;
use an approved trusted environment or a short-lived, narrowly scoped gateway
credential if third-party changes must be analyzed.

To let an automated job edit its isolated checkout, replace `--plan` with an
explicitly chosen writable autonomy mode such as `--autopilot`. Do that only
with narrow permission rules, a disposable checkout, retained JSONL/audit
artifacts, and a later human review of `git diff`. `--ephemeral` does not make
workspace mutations temporary.

### Cron: scheduled repository maintenance report

On a Linux or macOS host, create a private script directory and then create
`$HOME/bin/collomia-weekly-report.sh`:

```sh
mkdir -p "$HOME/bin"
chmod 700 "$HOME/bin"
```

The scheduled account must already have a working user-level provider in
`$HOME/.collomia/config.json`; configure and test it interactively before
installing the cron entry.

```bash
#!/usr/bin/env bash
set -u

# Cron starts with a minimal environment. Use explicit, real paths for this
# account instead of relying on an interactive shell profile.
export HOME="/home/alice"
export PATH="$HOME/.local/bin:/usr/local/bin:/usr/bin:/bin"

workspace="/srv/my-project"
report_dir="$HOME/.collomia/reports"
timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
jsonl="$report_dir/weekly-$timestamp.jsonl"
errors="$report_dir/weekly-$timestamp.stderr"
report="$report_dir/weekly-$timestamp.md"

mkdir -p "$report_dir"
cd "$workspace" || exit 1

# This file must be readable only by this account.
if [[ ! -r "$HOME/.collomia/cron.env" ]]; then
    echo "Missing $HOME/.collomia/cron.env" >&2
    exit 1
fi
source "$HOME/.collomia/cron.env"

if collo run \
    --cwd "$workspace" \
    --provider openrouter \
    --jsonl \
    --ephemeral \
    --plan \
    "Inspect the repository. Summarize recent Git changes, failing or missing tests, TODOs, dependency concerns, and the three highest-priority maintenance tasks. Do not modify files." \
    >"$jsonl" 2>"$errors"
then
    collo_exit=0
else
    collo_exit=$?
fi

result="$(tail -n 1 "$jsonl" 2>/dev/null || true)"
if ! jq -e '.kind == "run.result"' >/dev/null 2>&1 <<<"$result"; then
    {
        echo "# Weekly Collomia report"
        echo
        echo "Collomia produced no final result."
        echo
        cat "$errors"
    } >"$report"
    exit 1
fi

{
    echo "# Weekly Collomia report"
    echo
    echo "Generated: $(date -u)"
    echo
    jq -r '.result.answer // "(no answer produced)"' <<<"$result"
    echo
    echo "## Execution metadata"
    echo
    jq '.result | {
        status,
        refused: (.refused // false),
        partial: (.partial // false),
        failure
    }' <<<"$result"
} >"$report"

exit "$collo_exit"
```

Replace `/home/alice` and `/srv/my-project` with absolute paths for the account
running the job. On macOS, a typical home is `/Users/alice`. Create the
credential environment file without checking it into a repository:

```sh
mkdir -p "$HOME/.collomia"
touch "$HOME/.collomia/cron.env"
chmod 600 "$HOME/.collomia/cron.env"
${EDITOR:-vi} "$HOME/.collomia/cron.env"
```

For the OpenRouter example, its content is:

```sh
export OPENROUTER_API_KEY='replace-with-the-real-key'
```

Make the report script executable and schedule it for 07:00 every Monday:

```sh
chmod 700 "$HOME/bin/collomia-weekly-report.sh"
crontab -e
```

```cron
0 7 * * 1 /home/alice/bin/collomia-weekly-report.sh
```

Cron uses the host's local timezone. The script preserves the complete JSONL
stream and stderr diagnostics beside the Markdown report, making failures
inspectable. Ensure overlapping runs are impossible for the expected task
duration, or add the host's normal job-locking mechanism.

## Resume and retention

Without `--ephemeral`, every run creates a durable session. Continue it later:

```sh
collo run --jsonl "Inspect the failing tests" > first.jsonl
SESSION_ID=$(tail -n 1 first.jsonl | jq -r '.result.session_id')
collo run --jsonl --resume "$SESSION_ID" "Implement the fix"
```

`--continue` selects the most recently updated non-archived session. Use an
explicit ID in unattended automation to avoid ambiguity.

## Recommended consumer pattern

1. Start `collo run --jsonl` and parse stdout line by line; do not wait for the
   whole stream if live progress matters.
2. Select behavior by `kind`, not by which optional payload happens to exist.
3. Treat tool-call deltas as display data only.
4. Retain the last `run.result` and the process exit code.
5. Fail the surrounding job on non-`ok`, on `partial: true` if partial work is
   unacceptable, or on `refused: true` if every requested action is mandatory.
6. Show stderr and provider request IDs to operators, but never depend on
   human-readable error wording.
7. Pin a Collomia release and validate its embedded schema during integration
   testing.
