# Collomia user guide

This guide is the complete user-facing manual for installing, configuring,
operating, extending, and troubleshooting Collomia. It is written for both a
first-time user who wants a safe working setup and an advanced user integrating
Collomia with hosted models, language servers, MCP servers, hooks, automation,
and unattended workflows.

For the exact security boundary, read [Security model](SECURITY.md). For a
generated statement of what is implemented today, read the [capability
matrix](CAPABILITIES.md). Installation, verification, upgrades, and rollback
also have a focused [installation guide](INSTALLING.md); maintainers should use
the [release guide](RELEASING.md).

## Contents

- [Installation](#installation)
- [Five-minute setup](#five-minute-setup)
- [How configuration works](#how-configuration-works)
- [Complete configuration reference](#complete-configuration-reference)
- [Provider setup](#provider-setup)
- [Permissions and safety](#permissions-and-safety)
- [Using the terminal interface](#using-the-terminal-interface)
- [Headless and automated use](#headless-and-automated-use)
- [Tools and coding workflows](#tools-and-coding-workflows)
- [Language-server support](#language-server-support)
- [Instructions and skills](#instructions-and-skills)
- [MCP servers](#mcp-servers)
- [Lifecycle hooks](#lifecycle-hooks)
- [Agent profiles](#agent-profiles)
- [Sub-agents](#sub-agents)
- [Sessions and context](#sessions-and-context)
- [Browser terminal](#browser-terminal)
- [Files, state, logs, and privacy](#files-state-logs-and-privacy)
- [Support bundles and problem reports](#support-bundles-and-problem-reports)
- [Troubleshooting](#troubleshooting)
- [Uninstalling](#uninstalling)

## Installation

Collomia is distributed as one statically linked `collo` executable. It does
not require Node.js, npm, Python, or a Go runtime when installed from a release.
The browser terminal's xterm.js files are vendored and embedded in that same
executable.

Release assets are named:

| Platform | AMD64/x86-64 | ARM64 |
| --- | --- | --- |
| macOS | `collo-darwin-amd64` | `collo-darwin-arm64` |
| Linux | `collo-linux-amd64` | `collo-linux-arm64` |
| Windows | `collo-windows-amd64.exe` | `collo-windows-arm64.exe` |

Every release also includes `checksums.txt` with SHA-256 digests and
`collomia.cdx.json`, a CycloneDX dependency SBOM. The release workflow publishes
GitHub/Sigstore provenance and SBOM attestations for stronger verification.

### macOS and Linux: install with curl and sh

The repository installer detects the operating system and CPU, downloads the
matching release binary and checksum manifest, requires exactly one matching
SHA-256 entry, tests the downloaded executable, and atomically installs `collo`
without `sudo`:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://raw.githubusercontent.com/robert-mcdermott/collomia/main/install.sh | sh
```

The installer does not modify `PATH`, create application data, or start
Collomia. The default destination is `$HOME/.local/bin/collo`. Make sure that
directory is on `PATH`:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Add that line to `~/.zshrc`, `~/.bashrc`, or your shell's equivalent if it is
not already present. Open a new terminal, then verify the installation:

```sh
collo --version
collo doctor
```

Installer overrides:

```sh
# Install a particular release tag.
curl --proto '=https' --tlsv1.2 -fsSL \
  https://raw.githubusercontent.com/robert-mcdermott/collomia/main/install.sh |
  COLLO_VERSION=vX.Y.Z sh

# Install somewhere else.
curl --proto '=https' --tlsv1.2 -fsSL \
  https://raw.githubusercontent.com/robert-mcdermott/collomia/main/install.sh |
  COLLO_INSTALL_DIR="$HOME/bin" sh
```

`COLLO_REPOSITORY` can point the installer at a fork using `owner/repository`
syntax. For a production install, pinning `COLLO_VERSION` makes the downloaded
artifact reproducible.

If your security policy does not allow piping a network response to a shell,
download and inspect `install.sh` first:

```sh
curl --proto '=https' --tlsv1.2 -fsSLO \
  https://raw.githubusercontent.com/robert-mcdermott/collomia/main/install.sh
less install.sh
sh install.sh
```

### Windows: install with PowerShell

```powershell
irm https://raw.githubusercontent.com/robert-mcdermott/collomia/main/install.ps1 | iex
```

The installer detects AMD64 or ARM64, downloads the binary and checksum
manifest, requires exactly one valid SHA-256 entry, tests the downloaded
executable, and only then replaces the installed `collo.exe`. It does not
require elevation. The default executable location is
`$env:LOCALAPPDATA\Programs\Collomia\collo.exe`, and that directory is added to
the current user's PATH, so open a new terminal before running `collo`.

This form is unaffected by the PowerShell execution policy, because the script
is evaluated from memory rather than run as a `.ps1` file. `Set-ExecutionPolicy`
and `Unblock-File` are not needed. When you save the installer and run it as a
file instead, scope the bypass to that one invocation with
`powershell -ExecutionPolicy Bypass -File .\install-collo.ps1`.

Piping into `iex` cannot pass parameters, so set the environment variables the
script reads, or build a script block:

```powershell
$env:COLLO_VERSION = 'vX.Y.Z'
irm https://raw.githubusercontent.com/robert-mcdermott/collomia/main/install.ps1 | iex

& ([scriptblock]::Create((irm https://raw.githubusercontent.com/robert-mcdermott/collomia/main/install.ps1))) `
  -Version vX.Y.Z -InstallDir "$HOME\bin"
```

`COLLO_VERSION`, `COLLO_INSTALL_DIR`, `COLLO_REPOSITORY`, `COLLO_ARCH`, and
`COLLO_NO_PATH_UPDATE` correspond to `-Version`, `-InstallDir`, `-Repository`,
`-Architecture`, and `-NoPathUpdate`. Pass `-NoPathUpdate` when shell
configuration must remain unchanged. Close a running Collomia process before
upgrading because Windows may refuse to replace an executable in use. The
focused [installation guide](INSTALLING.md) covers reviewing the script before
running it, and a direct `Invoke-WebRequest` binary workflow for organizations
that prohibit downloaded PowerShell scripts.

### Manual binary installation

You can install any release without the scripts:

1. Download the binary for your platform, `checksums.txt`, and optionally the
   CycloneDX `collomia.cdx.json` SBOM from the same GitHub release.
2. Verify SHA-256 with `sha256sum`, `shasum -a 256`, or PowerShell
   `Get-FileHash -Algorithm SHA256`.
3. On macOS/Linux, make it executable with `chmod 0755` and rename it to
   `collo`. On Windows, rename it to `collo.exe`.
4. Move it into a directory on `PATH`.
5. Run `collo --version` and `collo doctor`.

Checksums detect corruption but do not protect against replacement of both the
binary and manifest. Release artifacts also carry GitHub/Sigstore provenance:

```sh
gh attestation verify collo-linux-amd64 \
  --repo robert-mcdermott/collomia \
  --signer-workflow robert-mcdermott/collomia/.github/workflows/release.yml
```

Raw macOS and Windows beta binaries are not yet platform code-signed or Apple
notarized. Review [beta status](BETA.md) and the complete verification and
rollback guidance in [Installing Collomia](INSTALLING.md).

### Build from source

Building requires Go 1.26.6 or later. Collomia pins the patch-level minimum
because Go standard-library security fixes are shipped in patch releases:

```sh
git clone https://github.com/robert-mcdermott/collomia.git
cd collomia
go build -o collo ./cmd/collo
./collo --version
```

The release build script validates `VERSION`, runs uncached tests, and builds
all six platform/architecture targets through a private staging directory so a
failed build cannot publish a partial replacement:

```sh
scripts/build-release.sh --clean
```

Its default commit-derived timestamp makes repeated clean builds from the same
commit deterministic. The tag-triggered release workflow additionally runs
the complete cross-platform gates, generates the SBOM and attestations, runs
the generated artifacts natively, and creates a draft release. Maintainers
should follow [Releasing Collomia](RELEASING.md).

## Five-minute setup

### The short version: `collo setup`

```sh
collo setup
```

On an installation with no configured provider, simply running `collo` opens
this same flow automatically. A successful verification writes the provider
and pressing Enter continues directly into the session. No local runtime or
model is assumed beforehand.

`collo setup` finds the local model runtimes that are actually running (Ollama,
LM Studio, vLLM), notices provider API keys the environment already exports,
lets you choose a model from the endpoint's own catalog, and then **verifies the
choice with two real requests before writing anything**: one short completion,
proving the endpoint answers as configured, and one carrying a tool definition,
proving the model can be driven by a tool-calling agent at all. Only then does it
write `~/.collomia/config.json`.

That second request matters more than it sounds. Many local models — embedding,
vision, and the smallest chat models — answer an ordinary prompt perfectly well
and reject any request that carries tools. Without the tool check, such a model
configures cleanly and then fails your first real prompt.

Reasoning models are expected here and are allowed to take their time. A model
that thinks before it answers can spend hundreds of tokens and many seconds
reaching the word "ok", so verification allows room for that rather than reading
a model still thinking as an endpoint that returned nothing. If the budget runs
out before any visible answer, the wizard says so plainly — that is a statement
about the verification limit, not about your endpoint or your credential, both
of which have already proven themselves by that point.

If verification fails, nothing is written and the wizard says which of the
endpoint, the credential, or the model is at fault, and what to do about it. One
case worth naming: local runtimes list embedding models in the same catalog as
chat models, with nothing to distinguish them. Picking one is an easy mistake,
and the runtime's own rejection rarely explains it, so the wizard does.

Azure OpenAI, Azure AI Foundry (both the OpenAI and Anthropic routes), and AWS
Bedrock are configured through a short form rather than offered as one-line
choices, because neither is discoverable from a name and a key: Azure addresses
a *deployment* inside a resource you name, and Bedrock resolves an identity
through the AWS credential chain and grants model access per region. Both go
through the same verification. For Bedrock the confirmation also reports which
identity the credential chain actually resolved to, via `sts:GetCallerIdentity`,
because "which of my six credential sources won?" is the usual reason a Bedrock
permission error is misread as a Bedrock outage. Authentication modes that have
nothing to store — Entra, which issues short-lived tokens through
`DefaultAzureCredential`, and the SigV4 chain — never ask you for a key.

A few things that make it quicker:

- On the provider list, `r` looks for local runtimes again, for when you have
  just started one or pulled a model. Ollama is looked for where `OLLAMA_HOST`
  says, if you set it.
- Type to filter the model list. A model the endpoint does not list can be used
  by typing its whole name. Models for embeddings are listed last, and Ollama
  models that run on ollama.com rather than on your machine say so.
- An endpoint you host yourself may need no key: leave the key blank. The same
  goes for Bedrock with `auto` authentication, which then signs with your AWS
  credentials.
- `esc` goes back one step and keeps what you entered. If a key is refused, `k`
  asks for another one; if an endpoint will not list its models, `m` lets you
  type a model id.

### Adding or changing a provider later

Inside a session, run `/providers`, or `/providers <name>` to go straight to
one provider. It is the same flow as `collo setup`, drawn over the session.
Choosing a configured provider opens its menu:

| Action | What it does |
| --- | --- |
| Change model or re-verify | Choose a model and prove it with two requests; the model becomes the provider's own. |
| Make default | Start sessions with this provider and its model. No request is sent. |
| Switch model without re-verifying | Make another model it serves the provider's own. Its limits and effort still come from its own entry or from the endpoint; nothing is sent. |
| Add a model | Verify another model and save its limits and effort as its own entry, for `/model`. The provider's own model and the default do not change. |
| Edit connection | Change the endpoint, deployment, region, profile, or authentication, then re-verify. Other settings are kept; the confirmation warns that kept headers will now go to the new endpoint. |
| Change API key | Try a new key with the provider's own model, and save it only if the model answers. The menu shows where the present key comes from. |
| Edit temperature and headers | Saved without a request. A header whose name suggests a credential (Authorization, key, token, secret) is never shown. Clear a value to remove that header. |
| Rename | The default selection follows the new name, and a key in the OS credential store moves with it. |
| Remove | Refused for the default provider and for the one the session is using. A stored key stays; `collo auth rm <name>` removes it. |

When you finish, you return to the conversation and the change is already in
effect:
- If you changed the provider you are using, its new limits and effort apply
  from the next turn.
- If the session is on a different provider or model, it keeps that and tells
  you the `/model` command that switches.
- If a trusted project configuration defines the same provider, it wins in that
  workspace, and the session says the change applies only elsewhere.

Only providers and the default selection are reloaded; permissions and every
other setting stay as the session started.

If a provider rejects `max_tokens` and states the largest value it accepts,
Collomia retries under that ceiling for the rest of the session. After the
turn, it offers once to save the ceiling; `/providers save-ceiling` writes it
as that model's `max_tokens`.

Outside a session, run `collo setup` again. Configured providers appear at the top of the provider
list, so selecting one changes its model and re-verifies its endpoint and
limits; the other choices add another provider. The current default stays
visible, and setup asks before repointing it.

To jump directly to a configured provider from the command line:

```sh
collo setup --provider bedrock
```

This skips the runtime scan and re-enters setup pointed at a provider your
configuration already names. The credential is left exactly as it is — the run
uses whatever already authenticates and never stores, replaces, or asks for a
key — and everything else is the ordinary path: the endpoint's catalog, the
model (the picker opens on the one you are already using), two verification
requests, and a confirmation before anything is written.

Reach for it when you change models, when a model's limits have changed, or
when `collo doctor` warns about a provider's token limits. An unknown name lists
what your file actually contains rather than dropping you into adding a new
provider.

Re-running setup on a provider **updates** its entry rather than rewriting it.
Setup replaces only what it verifies — the endpoint and identity fields, the
model, the two token limits, and where the credential lives — and keeps
everything else you wrote: `headers`, `temperature`, `reasoning`, `pricing`,
timeouts, and any setting newer than the build. `${VAR}` references in
`base_url` stay references. The confirmation names the settings it keeps.

The exception is a name that now points at a different endpoint (a different
`type` or `base_url`). That is a replacement: the old entry is replaced whole,
and the confirmation names the settings that are not carried over. Headers
often hold a gateway's credentials, and moving them to a different host under a
reused name would send them somewhere you never pointed them.

### The two token limits, and what happens when you omit them

`context_window` and `max_tokens` both look optional and neither behaves that
way. They fail silently, in opposite directions:

| Field | Omitted | Consequence |
| --- | --- | --- |
| `context_window` | stays unset | Automatic compaction never runs. A long session ends at a provider context-length error rather than compacting to survive. |
| `max_tokens` | becomes 8192 | Every answer stops at 8192 tokens, with no message. On a current frontier model that is a small fraction of what it can produce. |

`collo setup` writes both. After verification it shows them on a **Token
limits** screen, each with where it came from, and you can accept or change
either before anything is written:

- **reported by the endpoint** — the catalog or the runtime stated it:
  - Anthropic's model catalog publishes both numbers for each model.
  - OpenRouter-style catalogs publish both numbers beside the model id.
  - vLLM publishes the window it was started with (`max_model_len`). A LoRA
    adapter inherits its base model's window.
  - LM Studio's native catalog is read for the whole list, including the window
    a model is *loaded* with, which is the one it is actually serving.
  - Ollama is asked about the chosen model directly. Setup prefers the context
    the loaded model is actually serving (`/api/ps`) over the model's trained
    maximum, because Ollama silently drops whatever does not fit. When the model
    supports more than Ollama is serving, the screen says so, and raising
    `OLLAMA_CONTEXT_LENGTH` is the fix.
- **published limits** — a small built-in table of documented values fills the
  gap where no catalog publishes limits. It is deliberately conservative, and
  where it is wrong it is wrong in the direction that compacts early rather than
  the direction that breaks.
- **couldn't be determined** — nothing established the value. The field opens
  empty with the cursor on it. Type the number from the model's documentation,
  or leave it blank to accept the stated assumption (32768 for the window, 8192
  for output). An accepted assumption stays labelled "assumed".
- **currently configured** — when you re-run setup on the model a provider
  already uses, the screen opens on the numbers in your file and shows what
  this run detected beside them. A limit you lowered on purpose is not raised
  because setup ran again. A *different* model starts from its own detected
  limits.

Any number you type is recorded as configured, and thousands separators
(`131,072`) are accepted. The screen refuses a pair that `collo config
validate` would refuse, such as an output cap at or above the window, in the
same words. Press `l` on the confirmation to return to the limits.

If `max_tokens` is larger than the model actually accepts, the provider's
rejection names its real ceiling, and Collomia retries that request under the
stated ceiling and remembers it for the rest of the session — with a warning
telling you to set the value permanently. A turn is not lost to a number that
was written from memory.

`collo doctor` reports both fields for every provider and warns when either is
missing, naming the consequence rather than the field. `collo config validate`
refuses a `max_tokens` at or above `context_window`, which no request can
satisfy.

### Credentials, and skipping the key prompt entirely

`collo setup` never writes an API key into a configuration file. It prefers a
variable your environment already exports and records only its name; otherwise
it offers the operating-system credential store, or records a variable name for
you to export.

**If the variable is already exported when you start, setup uses it and never
asks.** That is the recommended route for a long credential — nothing is typed,
nothing is pasted, and the value never passes through an input field:

```sh
export AWS_BEARER_TOKEN_BEDROCK='<your key>'
collo setup
```

These are the variables setup consults, per provider:

| Provider | Variable |
| --- | --- |
| Anthropic | `ANTHROPIC_API_KEY` |
| OpenAI | `OPENAI_API_KEY` |
| OpenRouter | `OPENROUTER_API_KEY` |
| AWS Bedrock | `AWS_BEARER_TOKEN_BEDROCK` |
| Azure OpenAI, Azure AI Foundry (both routes) | `AZURE_OPENAI_API_KEY` |

For an endpoint you name yourself, the variable follows the name:
`MY_GATEWAY_API_KEY` for a provider called `my-gateway`.
Authentication modes with nothing to store — Azure `entra` and the Bedrock
SigV4 chain — never prompt for a key at all.

#### Choosing between Bedrock's two credential families

AWS Bedrock accepts two entirely different kinds of credential, and the setup
form's `auth` field chooses between them:

- **`sigv4`** — ordinary **IAM credentials**: an access key ID, a secret access
  key, and a session token when they are temporary. SigV4 is AWS's request
  signing scheme, the same one the AWS CLI uses, so this is the mode to pick if
  you have IAM keys. Collomia never holds these values and setup never asks for
  them: the AWS SDK resolves them the way every other AWS tool does, from
  `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` / `AWS_SESSION_TOKEN`, a named
  profile in `~/.aws/credentials`, IAM Identity Center (SSO), an assumed role,
  or an instance role. Name a profile in the form's profile field to select one
  explicitly; leave it blank for the default chain.
- **`bearer`** — a **Bedrock API key**, short- or long-term, which is a single
  opaque token you paste or export as `AWS_BEARER_TOKEN_BEDROCK`. These are
  region-scoped and are a newer, Bedrock-specific alternative to IAM.
- **`auto`** (the default) picks `bearer` when a token is present and `sigv4`
  otherwise. Choose explicitly when both families exist on the machine and you
  want deterministic selection.

So: if you have a key, a secret, and optionally a session token, that is
`sigv4`. Export them before running setup —

```sh
export AWS_ACCESS_KEY_ID='...'
export AWS_SECRET_ACCESS_KEY='...'
export AWS_SESSION_TOKEN='...'   # only for temporary credentials
collo setup
```

— or run `aws configure` once and let setup use the profile. Setup's
confirmation screen reports which identity the chain actually resolved to via
`sts:GetCallerIdentity`, so a key belonging to the wrong account is visible
before anything is written rather than after a permission error. If nothing
resolves, verification fails and says so, naming these sources rather than
offering advice about an API key that does not exist in this mode.

Whatever you paste is cleaned before use: surrounding quotes are removed, and so
is all whitespace, including newlines picked up from a copy that wrapped across
lines. The credential field shows a character count as you type, because it does
not echo and a count is the only way to see that a long key arrived complete. A
truncated Bedrock key is reported by AWS as `Missing required parameters in the
API Key`, which reads like a permissions problem and is not one.

**Running it again is expected.** It reads the file it is about to write, shows
your current default on the first screen, marks any provider it would replace
and with which model, and asks before changing `default_provider` — adding a
second provider does not silently repoint your default at it. It reads only the
file it writes, so a provider defined in a project's `.collomia.json` is never
reported as something setup is replacing. Everything else in the file, including
settings this release does not recognize, is preserved.

The rest of this section is the manual path, which remains fully supported and
is what you want for scripted or unattended installs.

### 1. Check the installation

Run diagnostics from the project you intend to use:

```sh
cd /path/to/project
collo doctor
```

`doctor` checks the Collomia build, platform, merged configuration, repository
trust, TTY, Git, provider credentials, MCP entries, sandbox availability, and
debug-log directory. Warnings are actionable but do not necessarily prevent an
interactive session. A failed check makes `doctor` exit non-zero.

### 2. Create a user-wide starter configuration

```sh
collo init --global --with-reference
```

This creates:

- `~/.collomia/config.json` on macOS/Linux, or
  `%USERPROFILE%\.collomia\config.json` on Windows: active strict-JSON
  configuration.
- `config.example.jsonc` beside it: commented documentation only; Collomia
  never loads this file.
- `collomia.schema.json` beside the active configuration: generated editor
  schema only; Collomia never loads this file either.

The global starter includes safe permission defaults and common runtime
options. It deliberately includes no provider or model because a static file
cannot establish what is installed or reachable. `init` never overwrites an
existing file.

Copy an explicit provider block from `config.example.jsonc`. For example, if
you use OpenRouter, set the key in your shell and copy its provider example
into `~/.collomia/config.json`:

```sh
export OPENROUTER_API_KEY='your-key'       # macOS/Linux
$env:OPENROUTER_API_KEY = 'your-key'       # PowerShell, current window
```

Set `default_provider` to `openrouter`, then validate:

```sh
collo config validate --strict
collo config show
collo doctor
```

### 3. Optionally create project overrides

From a repository root:

```sh
collo init --with-reference
```

This creates `.collomia.json` plus `collomia.schema.json` and the optional
`.collomia.example.jsonc`. The project starter contains only a permission-mode
override so that providers and other user defaults continue to inherit from
the global file.

Project configuration is quarantined until approved:

```sh
collo config validate --strict
collo trust
collo trust --status
```

Review the displayed file before answering yes. A change to `.collomia.json`
invalidates its content-bound trust and requires review again.

### 4. Start Collomia

```sh
collo
collo "Explain this repository and identify the main entry points"
collo --plan "Propose a safe migration plan"
```

The first form opens an empty interactive TUI. The second starts the TUI with
an initial prompt. `--plan` exposes read-only discovery tools and the structured
plan tool, making it useful before authorizing edits.

## How configuration works

### Active files and generated reference files

| Scope | Active file | Applies to |
| --- | --- | --- |
| User/global | `~/.collomia/config.json` on macOS/Linux; `%USERPROFILE%\.collomia\config.json` on Windows | Every workspace for that operating-system user |
| Project | `<workspace>/.collomia.json` | Only that workspace, after trust when the file exists |
| User reference | `~/.collomia/config.example.jsonc` | Documentation only; never loaded |
| Project reference | `<workspace>/.collomia.example.jsonc` | Documentation only; never loaded |
| Editor schema | `collomia.schema.json`, beside each active file | Documentation only; read by your editor, never by Collomia |

Active files are strict JSON: no comments, trailing commas, or unquoted keys.
The `.example.jsonc` files may contain comments because they are not read as
configuration. Generate or print the exhaustive current reference at any time:

```sh
collo config reference
collo init --global --with-reference
collo init --with-reference
```

Copy settings you intend to change from the JSONC reference into the active
JSON file. Do not rename the reference to an active filename without first
removing its comments.

### Editing without reading this document first

The active file is strict JSON, so it cannot carry the comments that make the
reference readable. That is what the editor schema is for. `collo init` and
`collo setup` write `collomia.schema.json` beside the file they create and add
a `$schema` key pointing at it, which gives you — in VS Code, Zed, Neovim with
`jsonls`, IntelliJ, and anything else speaking the JSON language server —
completion for every field name, the documentation for a field on hover, the
valid values for every enumerated setting, and a red underline on a misspelling
while you are typing it rather than at the next launch.

Write it yourself for a configuration that predates this:

```sh
collo schema config > ~/.collomia/collomia.schema.json
```

and add the reference as the first key of `~/.collomia/config.json`:

```json
{
  "$schema": "./collomia.schema.json",
  "schema_version": 1
}
```

Adding that key is the only manual step: `collo schema config` prints the
schema and deliberately does not edit your configuration. If you would rather
not hand-edit, `collo setup --provider <name>` writes the sibling schema *and*
inserts the `$schema` key for you — but it re-runs the full probe-and-verify
path for that provider, so it is the heavier option when the schema is all you
want.

The schema is generated by the binary that reads the configuration, so it
describes exactly the fields your build understands. Regenerate it after
upgrading; `collo doctor` reports a reference that is missing or that was
written by a different build, because both fail silently — an editor with a
broken `$schema` link simply offers nothing, which looks the same as never
having had one.

Two things the schema is deliberately stricter and looser about than the
loader:

- It flags unknown fields, matching `collo config validate --strict` rather
  than ordinary loading, which ignores them. A misspelled setting that silently
  does nothing is the mistake an editor is best placed to catch.
- It marks nothing at the top level as required. A configuration file is one
  layer of a merge, so a project `.collomia.json` that sets two rules and
  nothing else is perfectly correct. Requirements that apply to the *merged*
  result — at least one provider, a resolvable `default_provider` — are still
  reported by `collo config validate`.

### Seeing what actually took effect

Reading your configuration file tells you what one layer asked for. It cannot
tell you which layer won, and it cannot tell you what is in force for the
settings no file mentions — which is most of them. Inside a session:

```
/config          the layers in order, the effective safety stance, and anything refused
/config all      every setting in force, with the layer that set it
```

Each row names its origin, and `built-in default` means no file anywhere states
that setting — so searching your configuration for it will not find it. Values
that can hold a credential are shown as `(redacted)`, decided by *where the
value sits* rather than by what it looks like: the loader resolves API keys
from the environment and the OS credential store into the merged
configuration, so this view holds secrets that appear in no file on disk.

### Precedence

The effective configuration is assembled from lowest to highest precedence:

1. Built-in defaults.
2. Global user configuration.
3. Trusted project `.collomia.json`.
4. `COLLO_PROVIDER` and `COLLO_MODEL` environment selections.
5. `--provider`, `--model`, and `--agent` for the current invocation.

`default_agent` selects a primary profile after the provider/model defaults;
`--agent` overrides it for one invocation. `--autonomy` overrides
`permissions.mode`. `/model`, `/agent`, `/autonomy`, `/plan`, `/orchestrate`,
and `/theme` can make runtime changes, but they do not rewrite configuration
files. Orchestrated Goal is an explicit per-session TUI workflow; it cannot be
enabled by any configuration layer. End-to-end `primary`/`read_only` graphs are
supported, while the `isolated_write` candidate wave remains experimental.

Later layers override only values they supply. Scalar fields nested in an
object inherit independently. Named maps such as `providers`, `mcp`, and
`agents` keep differently named entries from earlier layers, but a same-named
entry should be treated as a complete replacement. Lists such as
`permissions.rules`, `allowed_tools`, and `options.disabled_tools` are replaced
when a later file specifies them.

`permissions.denied_commands` is the deliberate list-merging exception: it is
additive and cannot be weakened by a later layer. Built-in regex patterns are
always retained, global configuration can add user-wide patterns, and trusted
project configuration can add project patterns to that combined set. Exact
duplicates are retained once. An empty list adds nothing and cannot clear
inherited denials. Separate structural catastrophic-command checks are compiled
into Collomia and cannot be disabled by any configuration scope.

Example global configuration:

```json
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
  },
  "permissions": {
    "mode": "ask",
    "sandbox": "auto",
    "sandbox_allow_network": true,
    "sandbox_allow_read_outside_workspace": true
  }
}
```

Example project override:

```json
{
  "schema_version": 1,
  "permissions": {
    "mode": "workspace"
  },
  "lsp": {
    "go": ["gopls", "serve"]
  }
}
```

The project inherits the global provider and sandbox settings, changes the
permission mode, and adds a Go language-server command.

Inspect the result rather than reasoning about layers manually:

```sh
collo config show
```

It prints the merged configuration with secrets redacted, followed by every
applied or quarantined layer and the keys each layer contributed.

### Environment expansion and secrets

Provider `base_url`, literal `api_key`, custom header values, Entra settings,
and MCP URL/env/header values support `$NAME` and `${NAME}` expansion. The
preferred secret form is `api_key_env`, which names an environment variable
without placing its value in JSON:

```json
{
  "providers": {
    "example": {
      "type": "openai-compatible",
      "base_url": "${MODEL_GATEWAY_URL}/v1",
      "api_key_env": "MODEL_GATEWAY_KEY",
      "headers": {
        "X-Tenant": "${MODEL_GATEWAY_TENANT}"
      },
      "model": "coding-model"
    }
  }
}
```

Set variables for the current shell:

```sh
export MODEL_GATEWAY_URL='https://gateway.example.com'
export MODEL_GATEWAY_KEY='secret'
export MODEL_GATEWAY_TENANT='engineering'
```

```powershell
$env:MODEL_GATEWAY_URL = 'https://gateway.example.com'
$env:MODEL_GATEWAY_KEY = 'secret'
$env:MODEL_GATEWAY_TENANT = 'engineering'
```

To persist a Windows variable for future terminals:

```powershell
[Environment]::SetEnvironmentVariable('MODEL_GATEWAY_KEY', 'secret', 'User')
```

Collomia redacts configured secrets and common credential shapes from debug
logs, JSONL events, and audit records on a best-effort basis. This is defense
in depth, not protection against a malicious command or model-directed
exfiltration. Prefer `permissions.command_env: "minimal"`, an OS sandbox, and
short-lived credentials for higher-risk work.

### Optional: keep API keys in the OS credential manager

On macOS and Windows, `collo auth` can hold a provider's API key in the
operating system's own credential manager instead of a shell profile. It is
entirely optional, and adding it never changes how an existing configuration
resolves.

```sh
collo auth set my-provider     # prompts; the value is never an argument
collo auth list                # names and state, never values
collo auth status              # where each provider's credential came from
collo auth import              # move keys that already resolve into the store
collo auth rm my-provider
```

There is no Collomia account and nothing to log into — this is local storage
only. `collo auth set` prompts on the terminal without echoing; if standard
input is not a terminal it reads one line, so scripted setup never puts a
secret in a command-line argument or shell history. Nothing prints a stored
value back: use Keychain Access or Credential Manager if you need to see one.

**Resolution order**, most explicit first:

1. `api_key` in configuration (including `${VAR}` expansion)
2. `api_key_env`
3. the provider family's own variable, such as `AWS_BEARER_TOKEN_BEDROCK`
4. the credential store
5. nothing — the provider reports a missing credential

An environment variable therefore always wins over a stored credential. A
stored key cannot silently shadow the variable you just exported, and a machine
that has never run `collo auth set` never consults the credential manager at
all: the name index is checked first, and no index means no keychain call and
no keychain dialog. `collo auth status` prints which source won for each
provider, and `collo doctor` reports the store alongside each provider.

Two authentication modes take no stored key, because there is no static secret
to store: Azure `auth: entra` (DefaultAzureCredential issues short-lived
tokens) and Bedrock `auth: sigv4` (the AWS credential chain owns profiles, SSO,
roles, and instance identity). Bedrock *bearer* keys and Azure `auth: api_key`
are ordinary API keys and can be stored.

| Platform | Backend | Notes |
| --- | --- | --- |
| macOS | Keychain, through `/usr/bin/security` | Entries are generic passwords with service `collomia`. Collomia drives Apple's signed tool rather than linking Security.framework: that keeps the binary cgo-free, and keychain access is granted per application identity, so an unsigned build would otherwise ask again after every upgrade. macOS accepts the secret only as a command-line argument — another user cannot read this process's arguments, but root can, and it is briefly visible to your own session. |
| Windows | Credential Manager (`CredWriteW`) | Generic credentials named `collomia:<provider>`, persisted per machine for the current user. |
| Linux | none | Use `api_key_env`. |

Linux has no backend on purpose. Its Secret Service API needs a D-Bus session
with gnome-keyring or kwallet, which is normal on a desktop and absent on the
headless servers and cluster nodes where an agent most often runs. A store that
worked on some Linux hosts and silently degraded on others would be worse than
none, and there is deliberately no encrypted-file fallback: the passphrase
would have to live somewhere, and an unencrypted file would be worse than the
environment variable it replaced.

Over SSH or in CI on macOS the keychain cannot prompt for access and the
command fails with that reason named. Use `api_key_env` there.

The store keeps one small file of its own, `~/.collomia/credentials.json`. It
records provider *names* so entries can be listed and lookups skipped; it holds
no credential material and is not a fallback store. If an entry is deleted
through Keychain Access or Credential Manager, `collo auth list` and
`collo doctor` report it as missing rather than implying a working credential.

### One global directory

Collomia uses one global root for every persistent user-level file:

- `~/.collomia/` on macOS and Linux.
- `%USERPROFILE%\.collomia\` on Windows.

Configuration, generated references, user instructions, skills, sessions,
logs, audit ledgers, repository trust decisions, and MCP pins all live below
that root. Collomia does not search any additional platform configuration or
cache directory. This makes the complete user state easy to inspect, back up,
or remove as one unit.

### Validation and schema versions

Use strict validation after every edit:

```sh
collo config validate --strict
```

Normal loading tolerates unknown fields for forward compatibility; `--strict`
rejects them, which catches misspellings. Validation checks provider types,
authentication combinations, required endpoints/models, timeouts, modes,
globs, regular expressions, hook events, hook matchers, keybinding action
names, supported key forms, and global key collisions. It parses the
project file for validation even before trust, but validation alone does not
activate that file.

`schema_version` is currently `1`. A missing version is treated as version 1.
A file declaring a schema newer than the running binary is rejected with an
instruction to upgrade Collomia. Collomia does not silently rewrite
configuration. The supported-format, upgrade, downgrade, and future migration
rules are defined in the
[compatibility and migration policy](COMPATIBILITY.md).

## Complete configuration reference

### Top-level fields

| Field | Type | Meaning |
| --- | --- | --- |
| `schema_version` | integer | Configuration schema; currently `1`. |
| `default_provider` | string | Local name of the selected provider when no environment or CLI override exists. |
| `default_model` | string | Fallback model when the selected provider has no `model`. |
| `default_agent` | string | Optional named profile for the primary conversation; it must have `availability` `primary` or `both`. |
| `providers` | object/map | Named provider definitions. At least one is required after merging. |
| `permissions` | object | Autonomy, rules, sandbox, and command-environment controls. |
| `mcp` | object/map | Named MCP server definitions. |
| `options` | object | Agent/TUI/runtime options. |
| `agents` | object/map | Named primary and/or delegated agent profiles. |
| `lsp` | object/map | Language ID to language-server argv. |
| `hooks` | object/map | Lifecycle event to a list of hook commands. |

### Provider fields

Every value under `providers` has the following common shape. Not every field
applies to every provider type.

| Field | Type | Default/meaning |
| --- | --- | --- |
| `type` | string | Required protocol adapter; see [Provider setup](#provider-setup). |
| `base_url` | string | Required except for native `bedrock`; trailing `/` is removed. |
| `api_key` | string | Literal credential or expanded value; avoid when `api_key_env` works. |
| `api_key_env` | string | Name of the environment variable holding the credential. |
| `model` | string | Provider model ID or Azure deployment name. |
| `region` | string | Native Bedrock region; Collomia uses `us-east-1` when omitted. |
| `profile` | string | AWS shared configuration/profile name for Bedrock SigV4. |
| `deployment` | string | Azure OpenAI deployment; falls back to selected model. |
| `api_version` | string | Azure OpenAI deployment-route API version; defaults to `2024-10-21`. |
| `auth` | string | Provider-specific authentication family. |
| `entra_scope` | string | Optional HTTPS `/.default` scope override for Azure Entra auth. |
| `entra_tenant_id` | string | Optional tenant selector for Azure developer/workload credentials. |
| `entra_authority_host` | string | Optional HTTPS authority origin for sovereign/private Entra clouds. |
| `headers` | object/map | Additional HTTP headers; values support environment expansion. |
| `max_tokens` | integer | Provider-neutral output budget; defaults to `8192`. |
| `context_window` | integer | Configured model context size, used for status, preflight, and compaction. |
| `temperature` | number | Optional sampling temperature. Omit for the provider/model default. |
| `reasoning` | object | Optional provider-neutral reasoning control: `{"effort":"none|minimal|low|medium|high|xhigh|max"}`. Omit it to send no reasoning-specific field. See [Reasoning effort](#reasoning-effort). |
| `pricing` | object | Optional user-maintained USD rates per million tokens: required `input_per_million` and `output_per_million`, optional non-negative `cached_input_per_million` and `cache_write_per_million`. |
| `models` | object/map | Optional per-model settings keyed by exact model id: `max_tokens`, `context_window`, `reasoning`, and `pricing`, each overriding the provider-level field for that model. See [Per-model settings](#per-model-settings). |
| `connect_timeout_seconds` | integer | Connection setup timeout; defaults to `10`. |
| `request_timeout_seconds` | integer | Whole request timeout; defaults to `1800`. |
| `stream_idle_timeout_seconds` | integer | Maximum silence between stream chunks; defaults to `300`. |

`max_tokens` remains the same Collomia setting across protocols. The OpenAI
adapter sends `max_tokens` first and changes to `max_completion_tokens` only
after an explicit provider rejection requiring it. The Responses adapter uses
`max_output_tokens`; Anthropic and Bedrock translate the budget to their native
request shapes.

Reasoning is deliberately opt-in because support and accepted effort values
vary by provider, model, deployment, and API version. When it is absent,
Collomia does not add a reasoning field. OpenAI-compatible adapters translate
it to `reasoning_effort`, Anthropic-compatible adapters use
`output_config.effort`, Responses-style adapters use `reasoning.effort`, and
native Bedrock uses Claude's `additionalModelRequestFields.output_config`.
Native Bedrock omits that field and warns for a non-Claude model rather than
guessing an incompatible Claude request shape.
When a compatible service or a recognized Claude model explicitly rejects the
optional field, Collomia warns and retries once with that model's default.
Unrelated HTTP 400 responses are not rewritten or retried.

Pricing is never bundled or downloaded. Rates can differ by date, region,
contract, gateway, and caching tier, so you must configure values you have
verified for the selected deployment. If `cached_input_per_million` is omitted,
cached input is conservatively estimated at the ordinary input rate; the same
applies to `cache_write_per_million`, which prices tokens written to the
prompt cache and is normally charged above the ordinary input rate. Reasoning
tokens are informational and are not added again to output tokens.

#### Reasoning effort

Effort is how much a reasoning model thinks before it answers. Higher levels
are slower and use more tokens. It is opt-in: with nothing configured,
Collomia sends no effort and the model uses its own default. The levels are
`none`, `minimal`, `low`, `medium`, `high`, `xhigh`, and `max`, but each model
accepts only some of them.

There are three ways to set it:

- **`collo setup`** asks after the token limits. It offers the levels the model
  accepts and sends one short request to check a chosen level. It saves the
  choice for that model only, in its `models` entry. Where the levels come
  from:
  - Anthropic's model catalog.
  - Ollama's own description of the model. Ollama quietly ignores a level a
    model does not advertise, so setup offers only advertised ones. A model that
    can only switch thinking on or off is offered `none`, which turns it off.
  - A published table for OpenAI, Anthropic, and gpt-oss models.

  Any other model is offered every level, marked untested. A model known to
  have no effort control is not asked about. The first row, "Model default",
  writes nothing. When the provider already has a provider-level effort, that
  row reads "Provider setting".
- **`/effort` in a session** changes it until the session ends, from the next
  turn. `/effort` alone shows the effective level, which setting decided it,
  and what the model accepts. `/effort default` sends none, and `/effort reset`
  returns to configuration. It outranks configuration and agent profiles, keeps
  applying across `/model` switches, and is never saved.
- **By hand**, in `reasoning` at the provider level (every model) or in a
  model's `models` entry.

Precedence, highest first:

1. `/effort`.
2. The active agent profile's `reasoning`.
3. The model's `models` entry.
4. The provider-level `reasoning`.

#### Per-model settings

One provider often serves several models with different limits: an Ollama
install with a 262K-window coder and an 8K-window small model, say. Settings
that belong to a model can go in the provider's `models` map:

```json
"ollama": {
  "type": "openai-compatible",
  "base_url": "http://127.0.0.1:11434/v1",
  "model": "qwen3-coder",
  "context_window": 262144,
  "max_tokens": 16384,
  "models": {
    "gpt-oss:20b": {"context_window": 131072, "max_tokens": 16384, "reasoning": {"effort": "low"}}
  }
}
```

When a model is selected, whether at startup, with `--model`, with `/model`,
or by an agent profile, its settings are resolved field by field:

1. **The model's own entry** in `models`.
2. **The provider-level field.** For `reasoning` and `pricing` this applies to
   every model, as it always has. For `context_window` and `max_tokens` it
   describes the provider's own `model`: a window written for one model is
   usually wrong for another.
3. **For a different model with no limit of its own**, what the endpoint
   reported about that model the last time `/model` listed the catalog, then
   the published-limits table. The provider-level value is used only when
   nothing is known about the model. If a limit found this way is paired with
   one from somewhere else and the pair is unsatisfiable, the output cap is
   halved to fit.

An agent profile's `reasoning` still overrides all of these. A provider with no
`model` of its own keeps the older meaning, where its limits apply to every
model.

`collo setup` maintains this for you. Choosing a different model for a
configured provider moves the old model's limits into its own `models` entry,
so switching back with `/model` still runs it with them. The chosen model's
entry loses any limit the provider level now states, but keeps its other
settings. `collo doctor` lists the models that have their own settings, and
`collo config validate` checks every entry.

### Prompt caching

On the Anthropic Messages routes (`anthropic`, `anthropic-compatible`,
`azure-foundry-anthropic`) Collomia asks the provider to cache the parts of a
request that do not change: the tool definitions and system prompt, which are
fixed for a session, and the conversation so far. A turn that makes ten tool
calls is eleven provider requests over the same growing prefix, so this is
where most of a session's input cost and time-to-first-token lives.

Nothing needs configuring. If an endpoint rejects cache breakpoints, Collomia
retries that request once without them and does not attempt caching again for
that provider, so a compatible endpoint that has not implemented caching costs
one wasted round trip rather than one per call.

`/context` and the Session tab report the cache in words rather than as a bare
number, because a zero has three unrelated causes: the provider has no cache,
the prefix has not been written yet, or reuse is failing. Token counts include
cached tokens — `input tokens` always means the whole prompt, whatever split
the provider reports.

Two limits worth knowing. Cached entries expire after five minutes of
inactivity, so a session resumed after a long pause pays one full-price request
to warm up again. And anything that changes the front of a request — switching
model or provider, editing project instructions, changing agent profile — starts
a new prefix.

### Presets: one line instead of nine

`permissions.preset` selects a named containment bundle so a working, coherent
policy does not require composing every switch below by hand. Omit it and you
get `standard`, which is exactly what earlier releases did.

```json
{ "permissions": { "preset": "hardened" } }
```

| | `frictionless` | `standard` (default) | `hardened` |
| --- | --- | --- | --- |
| `sandbox` | `off` | `auto` | `require` |
| `sandbox_allow_network` | `true` | `true` | `true` |
| `sandbox_allow_read_outside_workspace` | `true` | `true` | `false` |
| `sandbox_tool_caches` | `true` | `true` | `false` |
| `allow_outside_workspace` | `false` | `false` | `false` |
| `network` | `open` | `open` | `scoped` |
| `commands` | `open` | `open` | `allowlist` |
| `command_env` | `full` | `filtered` | `minimal` |
| `protect_credentials` | `off` | `prompt` | `deny` |
| `publication` | `off` | `prompt` | `deny` |
| `unanalyzed_commands` | `sandbox` | `sandbox` | `prompt` |
| `read_only_commands` | `allow` | `allow` | `prompt` |
| `work_reach` | `anywhere` | `anywhere` | `workspace` |

No preset sets `sandbox_egress`. Scoped egress is enforceable on macOS only,
so folding it into a cross-platform bundle would make one preset name mean
genuinely different containment on different machines. It stays a line you
write yourself — see [Scoped egress](#scoped-egress-macos-only).

Four properties make a preset safe to adopt:

- **It is sugar, not a mode.** Every value it chooses is an ordinary field,
  and `collo config show` attributes each one to `user (preset hardened)` or
  similar. There is no hidden behavior.
- **Your explicit fields win.** Anything the same layer states itself
  overrides the bundle, so `{"preset": "hardened", "sandbox": "auto"}` means
  hardened with `auto` — you never have to abandon the preset to adjust one
  setting.
- **A repository cannot weaken it.** A project file can tighten containment
  but never relax it, whether it uses a preset or writes the field out by
  hand. See the precedence rules below.
- **It never sets `mode`.** Autonomy is the one choice you should make
  knowingly, so no preset selects `autopilot` for you.

`hardened` deliberately leaves command networking on: denying it outright
breaks package installs, so add `"sandbox_allow_network": false` when you want
an offline command sandbox.

`frictionless` is an explicit opt-out for a toolchain that fights containment
— it removes the OS sandbox and restores the inherited environment. It is
never a default and can only be selected in your own global configuration.
Policy prompts, command-safety denials, and the audit ledger still apply; you
are opting out of OS containment, not out of the permission engine.

### Precedence: presets, explicit fields, and layers

Two rules decide every case.

**Rule 1 — within one layer, your explicit field wins.** A preset only fills
fields that layer did not state itself. It does not matter which is stricter:

| you write | result |
| --- | --- |
| `{"preset": "hardened", "sandbox": "auto"}` | `auto` |
| `{"preset": "frictionless", "sandbox": "require"}` | `require` |

`collo config show` attributes the value to `user` when you set it and to
`user (preset hardened)` when the bundle supplied it, so the source is never
ambiguous.

**Rule 2 — a project file can tighten containment, never weaken it.** This
applies to `sandbox`, `sandbox_allow_network`, `sandbox_egress`,
`sandbox_allow_read_outside_workspace`, `command_env`, `network`, `commands`,
`sandbox_tool_caches`, `allow_outside_workspace`, `protect_credentials`,
`publication`, `unanalyzed_commands`, `read_only_commands`, and
`work_reach`, and it applies the same way to an explicit field and to a preset:

| global (`~/.collomia/config.json`) | project (`.collomia.json`) | effective |
| --- | --- | --- |
| `sandbox: auto` | `preset: hardened` | `require` — tightened |
| `preset: hardened` | `sandbox: auto` | `require` — **refused** |
| `preset: hardened` | `sandbox: off` | `require` — **refused** |
| `preset: hardened` | `preset: frictionless` | `require` — **refused** |
| `sandbox: off` | `sandbox: require` | `require` — tightened |
| *(nothing)* | `sandbox: off` | `auto` — **refused** |

A refusal is never silent. `collo config show` and `collo config validate`
list them:

```
Refused project containment changes:
  permissions.sandbox: project asked for off; kept auto (a repository can
  tighten containment but never weaken it)
```

**Your own global configuration is not restricted this way.** A built-in
default is not a choice you made, so `{"preset": "frictionless"}` or
`{"sandbox": "off"}` in your global file works exactly as written — that is
where the compatibility escape hatch lives. If a repository needs less
containment than you run by default, that is a decision you make in your
configuration, not one the repository makes for you.

This is separate from repository trust. Trust decides whether the project
layer is read at all; these rules decide what it may do once it is trusted.

### Permission fields

| Field | Type | Meaning |
| --- | --- | --- |
| `preset` | string | `frictionless`, `standard` (default), or `hardened`. Fills only the containment fields you do not set yourself. |
| `mode` | string | `ask`, `workspace`, or `autopilot`; default `ask`. |
| `allow_outside_workspace` | boolean | Allows built-in path tools to resolve outside the workspace; permission checks still apply. Independently of this setting, an active skill's own directory is always readable (never writable) so its documented references can be opened. |
| `allowed_tools` | string list | Persistent session-start allowlist by exact tool name. |
| `denied_tools` | string list | Exact tool names that are always disabled by the permission manager. |
| `denied_commands` | regex list | Additional hard command denials checked again at execution. Built-in, global, and project patterns accumulate and cannot be removed by a lower layer; structural catastrophic checks are separate and always active. |
| `rules` | rule list | Ordered scoped policy rules; first match wins. |
| `network` | string | `open` (default) or `scoped`. Under `scoped`, an action that reaches the network is never approved automatically unless a rule or a session grant covers every endpoint it declares. |
| `commands` | string | `open` (default) or `allowlist`. Under `allowlist`, a command is never approved automatically unless a rule or a session grant covers every executable it runs. |
| `sandbox` | string | `off`, `auto`, or `require`; default `auto`. `off` is an explicit compatibility escape hatch available in your global configuration; a project file cannot select it. `require` refuses degraded execution. |
| `sandbox_allow_network` | boolean | Allows network inside sandboxed shell/background commands. Defaults to `true` for package-manager compatibility; provider and MCP networking is separate. |
| `sandbox_egress` | `off` \| `scoped` | Narrows the switch above from all-or-nothing to per-host. Under `scoped`, the OS sandbox denies direct remote traffic and commands are routed through a Collomia-owned loopback broker that dials only the hosts named by `allow` rules. macOS only; refused under `sandbox: "require"` elsewhere and visibly degraded under `auto`. See [Scoped egress](#scoped-egress-macos-only). |
| `sandbox_allow_read_outside_workspace` | boolean | Allows broad user-data reads inside sandboxed commands. Defaults to `true` for toolchain compatibility; set `false` to request OS-enforced workspace-scoped user-data reads. Windows AppContainer remains read-confined either way. |
| `sandbox_readable_roots` | string list | Additional narrowly scoped read/execute roots used when reads are confined, resolved from the workspace when relative. Useful for dependency stores and read-only SDKs. |
| `sandbox_tool_caches` | boolean | Lets sandboxed commands write the per-user tool caches, so `go`, `uv`, `npm` and `cargo` work without a per-tool cache variable. Defaults to `true` on macOS and Linux; no effect on Windows. Set `false` to keep writes to the workspace and temporary directories. See [Tool caches](#tool-caches). |
| `sandbox_writable_roots` | string list | Additional narrowly scoped read/write roots for sandboxed commands, resolved from the workspace when relative. Every writable root is implicitly readable. |
| `protect_credentials` | string | `off`, `prompt` (default), or `deny`. Protects recognized credential-store locations from file tools and commands; a matching operation-scoped rule may authorize `prompt`, while `deny` cannot be overridden by a session grant. See [Credential files](#credential-files). |
| `publication` | string | `off`, `prompt` (default), or `deny`. Decides what happens when an action puts something outside this machine: publishing a package or image, opening a pull request or release, applying infrastructure, pushing to a Git remote, or running a command on another host. Under `prompt` it is not covered by autopilot or a tool-wide "always allow"; a rule naming the operation is. See [Publishing outside this machine](#publishing-outside-this-machine). |
| `read_only_commands` | string | `allow` (default) or `prompt`. Whether a shell command that only prints (`ls`, `grep`, `git status`) runs without asking in every mode. See [Commands that only read](#commands-that-only-read). |
| `work_reach` | string | `anywhere` (default) or `workspace`. How far the Work task profile reads without asking. See [Where Work can read](#where-work-can-read). |
| `unanalyzed_commands` | string | `sandbox` (default) or `prompt`. What `autopilot` does with a command whose effect could not be read from its text: inline code, command substitution, or a program piped into an interpreter. `sandbox` runs it without asking when the OS sandbox will confine its writes; `prompt` always asks. Destructive, credential-reaching and publishing commands keep their own prompts. See [Commands the analyzer cannot read](#commands-the-analyzer-cannot-read). |
| `command_env` | string | `full`, `filtered`, or `minimal`; if omitted while sandboxing is enabled, `filtered` is used. See [Command environment](#command-environment). |
| `reviewer_command` | string | Optional external policy reviewer for otherwise auto-approved non-read actions. |

Each rule supports:

| Field | Meaning |
| --- | --- |
| `action` | Required: `allow`, `prompt`, or `deny`. |
| `tool` | Tool-name glob, for example `run_command` or `mcp_*`. |
| `path` | Glob matched against resolved native paths; a suffix of `/**` includes the directory and descendants. |
| `command` | Executable-name glob such as `go`, `git`, or `npm` — or, when the pattern contains a space, an **operation** glob such as `npm publish`, `git push`, or `gh pr create`. |
| `host` | Network host/domain glob matched against the endpoints an action declares. |
| `server` | MCP server-name glob. |
| `reason` | Human-readable explanation shown with the rule decision. |

At least one matcher must be present. All populated matcher categories must
match. For an `allow` rule, every resource in the request must be covered;
`deny` and `prompt` match when any resource in that category matches. An allow
rule never vouches for a shell command the static analyzer could not fully
inspect.

### Operations: naming what a command does, not just what it runs

An executable name cannot distinguish installing a dependency from publishing a
package. Both are `npm`. So a `command` pattern containing a space is matched
against the **operation** — the executable plus the leading words that decide
what it does:

```jsonc
{ "action": "allow", "command": "npm install" }
{ "action": "deny",  "command": "npm publish" }
{ "action": "allow", "command": "gh pr view" }
{ "action": "allow", "command": "ssh build-host" }
```

Operations are recognized for the tools whose subcommand changes what they do —
package managers, `git`, `docker`/`podman`, `helm`, `kubectl`, `terraform`,
`pulumi`, `gh`/`glab`, and the cloud CLIs — plus the `ssh` family, whose
operation is the executable and its destination, so a rule can name one build
host rather than every host. Everything else contributes no operation, and an
operation pattern never falls back to matching an executable: `npm publish`
does not deny every `npm` invocation.

Collomia records the fullest form it recognizes rather than the deepest form
the tool accepts, so `az webapp deployment source config` is reported as
`az webapp deployment`. Globs work normally (`gh pr *`), and `collo policy
check` prints the exact operation string a command produces:

```sh
collo policy check 'gh pr create --fill'
```

```
executables:  gh
operations:   gh pr create
publishes:    code forge: gh pr create
```

Read that line rather than guessing the pattern. A `command` pattern with
leading, trailing, or repeated spaces can match neither an executable nor an
operation, so `collo config validate` rejects it instead of leaving a rule in
the file that reads as protection and does nothing.

### Declared endpoints and host rules

A `host` matcher is compared against the endpoints an action's own text names:
a URL argument to `curl` or `wget`, an `ssh`/`scp`/`rsync` destination, a Git
remote given as a URL, and the configured endpoint of an HTTP-transport MCP
server. Hosts are normalized to a lowercase name without scheme, credentials,
port, or path, so `https://User@API.Example.com:8443/v1` matches
`api.example.com`.

Many network commands do not name their endpoint at all — `git push origin`
resolves a remote from repository configuration, `npm install` uses a
registry from configuration, `curl -K file` reads URLs from a file. Collomia
reports those endpoints as **undetermined** rather than as "no endpoints". An
`allow` rule scoped to a host never covers an action with undetermined
endpoints, exactly as it never covers a command the analyzer could not read;
`deny` and `prompt` rules still fire on whatever endpoints were readable.
`collo policy check` prints the endpoints a command declares.

This is Collomia's own policy layer, not egress enforcement. A program that
opens a socket without saying so on its command line — an arbitrary binary, a
compiler plugin, a test suite — declares no endpoint here. The boundary for
that traffic is the OS sandbox: `sandbox_allow_network` by default, or the
per-host broker described next.

### Scoped egress (macOS only)

`sandbox_allow_network` is all-or-nothing, which makes it the first thing
people turn off when a build needs a package registry. `sandbox_egress:
"scoped"` is the narrower alternative:

```json
{
  "permissions": {
    "sandbox": "auto",
    "sandbox_egress": "scoped",
    "rules": [
      { "action": "allow", "host": "proxy.golang.org",  "reason": "Go module proxy" },
      { "action": "allow", "host": "sum.golang.org",    "reason": "Go checksum database" },
      { "action": "allow", "host": "example.com",       "reason": "smoke-test target" },
      { "action": "allow", "host": "*.githubusercontent.com", "reason": "raw file fetches" }
    ]
  }
}
```

`reason` is optional but worth writing: it appears in the approval prompt when
a rule fires and in the audit ledger, so a rule explains itself months later
rather than reading as an unexplained exception.

Under `scoped`, the OS sandbox denies direct remote traffic while leaving
loopback reachable, and the command is pointed at a Collomia-owned proxy on
loopback that dials only the hosts named by `allow` rules with a `host`. It is
the same rule list the policy layer already matches, so there is no second
allowlist to keep in step. A refused connection fails with a message naming
the host and the rule that would permit it, and `collo policy check` will tell
you in advance which of a command's endpoints the broker would allow.

The broker never inspects or terminates TLS. An approved tunnel is spliced
byte for byte, so no certificate is substituted and nothing decrypts your
traffic.

**Why macOS only.** This is enforcement only where the sandbox can deny remote
traffic while keeping loopback reachable, and the three backends genuinely
differ:

| platform | scoped egress | why |
| --- | --- | --- |
| **macOS** (Seatbelt) | enforced | Seatbelt denies remote egress and keeps loopback, so the broker is the only way out |
| **Linux** (Landlock) | unavailable | Landlock filters TCP by port and never by address, so allowing the broker's port also allows every remote host on that port — an allowlist the attacker it targets can simply step around |
| **Windows** (AppContainer) | unavailable | AppContainer blocks loopback to unpackaged local services, so a sandboxed command cannot reach the broker at all |

On Linux and Windows the setting is refused under `"sandbox": "require"` and
degrades visibly under `"auto"`, leaving `sandbox_allow_network` in charge.
Neither is left less contained than before: Windows AppContainer enforces
all-or-nothing denial more completely than either Unix backend, covering UDP
and DNS.

Two further limits are worth stating plainly. With `"sandbox": "off"` no
broker is started at all — without OS-level denial a proxy is a convention any
program can ignore, and presenting that as a boundary would be worse than the
coarse control. And an endpoint the analyzer could not read in advance is
still checked, just at connection time rather than at approval time.

### Allowing and blocking specific endpoints

Host rules work with or without `network: "scoped"`. A `deny` rule always
applies; the posture only decides what happens to traffic no rule mentions.

**Block a domain and everything under it.** Two patterns are needed, because
globs match literally and `*.` requires a leading label:

```json
{
  "permissions": {
    "rules": [
      { "action": "deny", "host": "evil.com", "reason": "exfiltration" },
      { "action": "deny", "host": "*.evil.com", "reason": "exfiltration" }
    ]
  }
}
```

| pattern | `api.example.com` | `example.com` | `a.b.example.com` |
| --- | --- | --- | --- |
| `*.example.com` | matches | **does not match** | matches |
| `example.com` | no | matches | no |

**Allow only an internal mirror, ask about everything else.** Pair `network:
"scoped"` with the endpoints you accept:

```json
{
  "permissions": {
    "mode": "autopilot",
    "network": "scoped",
    "rules": [
      { "action": "allow", "command": "curl", "host": "proxy.example.com" },
      { "action": "allow", "command": "git", "host": "git.example.com" }
    ]
  }
}
```

Without `network: "scoped"`, an endpoint no rule mentions follows the autonomy
mode as usual — in autopilot that means it is allowed. The posture is what
turns "not mentioned" into "ask me".

**IP literals work; CIDR does not.** A URL's IP is normalized like any other
host, and globs apply to its text:

```json
{ "action": "allow", "host": "10.0.*", "reason": "lab subnet" }
```

matches `http://10.0.0.5:8080/health` but not `http://10.1.0.5/health`.
`"host": "10.0.0.0/24"` matches nothing at all — there is no netmask support,
and a CIDR string is treated as a literal that no hostname equals. IPv6 works
with the brackets removed: `http://[2001:db8::1]/x` declares `2001:db8::1`.

#### Four limits to know before relying on this

1. **A deny rule cannot block an endpoint the command does not name.** With
   `{"action":"deny","host":"*.evil.com"}` in place and autopilot on,
   `curl https://drop.evil.com/x` is denied — but `curl -K endpoints.txt` and
   `npm install` are *allowed*, because their endpoints are undetermined and
   a deny rule has nothing to match. If you need undetermined endpoints to
   stop too, set `network: "scoped"`: that turns every unnamed endpoint into a
   prompt rather than an approval.
2. **It is not egress enforcement.** Nothing here prevents a process from
   opening a socket. A denied `curl` does not stop a compiled test binary from
   reaching the same host. Use `sandbox_allow_network: false` when traffic
   must actually be blocked, accepting that it is all-or-nothing.
3. **A host-only allow rule does not restrict which program connects.**
   `{"action":"allow","host":"api.example.com"}` allows `curl` *and* `wget`
   *and* anything else whose only declared endpoint is that host — and it
   satisfies `commands: "allowlist"` for that action as well, because a
   matching allow rule is checked before either posture. Add a `command`
   matcher when you mean one specific program.
4. **An allow rule must cover every endpoint in the command.** Allow rules
   require full coverage, so `curl https://a.example.com https://b.other.com`
   is not allowed by a rule naming only `a.example.com`. Deny and prompt rules
   fire when *any* endpoint matches.

### MCP server fields

| Field | Meaning |
| --- | --- |
| `transport` | `stdio` (default if empty), `http`, or `streamable-http`. |
| `trusted` | Must be `true` before a configured server is started. |
| `command` | Executable for `stdio`. No shell is inserted. |
| `args` | Argument list for the stdio command. |
| `url` | Endpoint for Streamable HTTP. |
| `env` | Extra environment values for a stdio process; supports expansion. |
| `headers` | HTTP headers for a remote server; supports expansion. |
| `disabled` | Keeps the definition visible but does not connect it at startup. |
| `timeout_seconds` | Connect, operation, and HTTP timeout; defaults to `30`. |

### Runtime option fields

| Field | Meaning |
| --- | --- |
| `max_iterations` | Consecutive provider/model response cycles Standard mode or an Orchestrated Goal primary attempt may take without novel progress; defaults to `24`. It is not a tool-call count. Standard total cycles are limited independently by `max_turn_iterations`. |
| `max_turn_iterations` | Total provider response cycles per Standard user turn; default `256`, `0` uses the default, maximum `10000`. Use `--max-turns N` or live `/limits N` to override. |
| `max_tool_output_bytes` | Per-result preview cap used by shell output and active model context; defaults to `65536`. Larger returned strings use bounded session artifacts when durable sessions are available. |
| `delegate_max_concurrency` | Session-wide delegated-task limit, `1`–`6`; defaults to `4`. It applies across simultaneous `delegate` calls. |
| `delegate_provider_concurrency` | Optional map of provider name to a tighter `1`–`6` task limit. Omitted providers use the global limit. |
| `agent_integration` | `manual` (default) keeps publication behind `/agents apply`; `reviewed` additionally gives the primary freshness-bound inspect, child-worktree verification, candidate comparison, and selective publication tools. Verification still uses ordinary command policy and never authorizes publication. |
| `completion` | Who decides that a Standard turn is finished. `trust` ends the turn when the model stops calling tools and shows a one-line summary of what changed and whether anything checked it. `nudge` adds one reminder per turn when source files changed and nothing ran afterwards. `strict` holds the answer until plan steps, file receipts and failed tool calls are accounted for. `auto` (default) uses `nudge` for Developer and `trust` for Work. Override with `--completion-policy` or `/completion`. |
| `orchestration_max_iterations` | Provider iterations one approved Orchestrated Goal may use before it stops and asks you; defaults to `96`, and `0` keeps that default. Reaching it is a speed bump, not a failure: accepted nodes and retained candidates are kept and `/orchestrate extend` grants another envelope of the same size. |
| `orchestration_max_tokens` | Charged tokens one approved Orchestrated Goal may use before it stops and asks you; defaults to `1000000`, and `0` keeps that default. Charged means new input plus output — prompt tokens the provider served from its cache are reported in `/orchestrate status` but not charged. |
| `orchestration_max_cost_usd` | Estimated spend one approved Orchestrated Goal may reach before it stops and asks you; defaults to `5`, and `0` keeps that default. It is enforced only when the selected provider has complete pricing, and is an estimate rather than a billing guarantee. |
| `orchestration_max_active_wall_seconds` | Active execution seconds one approved Orchestrated Goal may use before it stops and asks you; defaults to `1800`, and `0` keeps that default. Only attached, runnable execution counts — a reached pause, a terminal state, and time between sessions do not. |
| `disabled_tools` | Tool names hidden from the model. This is separate from permission denial. |
| `transcript_directory` | Reserved configuration field. The current durable session store does not use it; sessions remain under the global `.collomia/sessions` directory. |
| `theme` | Persistent TUI theme name. Without one it is `collomia`, or `collomia-light` in a terminal with a light background. |
| `alternate_screen` | Whether the TUI uses the terminal's clean alternate buffer; defaults to `true`. Set `false` to keep the final frame in native terminal scrollback. |
| `mouse` | Whether Collomia reads the mouse, for selecting and copying text, pasting, wheel scrolling, and clicks on tabs, status-bar controls and menu rows; defaults to `true`. Set it to `false` to leave the mouse to your terminal. This is only the starting state: `alt+m` releases and reclaims the mouse at any point in a session. |
| `reduced_motion` | Optional static working indicator. Defaults to `false`, so animations remain enabled; it never changes input, commands, cancellation, or other controls. |
| `dim_background` | Whether the screen behind an approval, question, or other modal drops its colour so the dialog is plainly the focused element; defaults to `true`. Set `false` to keep the transcript at full saturation — useful for documentation screenshots. The cleared gutter around a dialog is kept either way, so the modal is still separated from what it covers. |
| `keybindings` | Named global TUI action-to-key overrides. Omitted actions inherit defaults; approval and question decision keys are intentionally fixed. |
| `notifications` | `on` (bell + OSC 9), `bell`, or `off`; empty behaves as `on`. |
| `editor` | Optional direct external-editor command and argument list used by `e` in `/diff`. Arguments support `{file}`, `{line}`, and `{column}`. |
| `debug` | Enables redacted structured debug logging for every run. |

### Named agent fields

| Field | Meaning |
| --- | --- |
| `availability` | `delegate` (default for backward compatibility), `primary`, or `both`. |
| `model` | Model override on the same provider as the parent. |
| `reasoning` | Optional profile override of the provider's reasoning effort. |
| `instructions` | Role instructions prepended to this agent's prompt. |
| `tools` | Tool-name allowlist; empty inherits the parent tool surface. |
| `skills` | Skill-name allowlist; empty inherits the parent catalog. |
| `max_iterations` | Per-agent iteration override; zero inherits the normal budget. |
| `token_budget` | Maximum provider-reported input plus output tokens for the primary session or delegated task; zero disables this additional limit. |
| `cost_budget_usd` | Maximum estimated provider spend for the session/task; requires explicit pricing on the selected provider. |
| `timeout_seconds` | Delegated-task queue plus execution deadline; ignored for a primary profile. Zero means `600`, maximum `3600`. |
| `permissions` | Additive restrictions for primary or delegated use: optional stricter `mode`, additive `denied_tools`/`denied_commands`, and `prompt`/`deny` rules. `allow` rules are rejected. |

Profile permissions cannot weaken their parent, including for a primary
profile selected after startup. The effective autonomy is the
stricter mode; profile denials are added to inherited denials; profile rules
are evaluated as an independent restriction layer and may only prompt or deny,
so neither layer can mask the other's denial. Sandbox, networking,
outside-workspace access, command environment, reviewer, catastrophic denials,
and all other parent protections remain inherited unchanged.

### LSP field

`lsp` maps an LSP language ID to an argv array. The first item is the
executable; remaining items are arguments. Collomia executes it directly:

```json
{
  "lsp": {
    "go": ["gopls", "serve"],
    "python": ["pyright-langserver", "--stdio"],
    "typescript": ["typescript-language-server", "--stdio"]
  }
}
```

### Hook fields

`hooks` maps one of eleven event names to an array of definitions:

| Field | Meaning |
| --- | --- |
| `command` | Required executable path/name. It is run directly, without a shell. |
| `args` | Argument list. |
| `matcher` | Optional Go regular expression tested against the tool name for tool events, otherwise the event name. |
| `timeout_seconds` | Per-hook timeout; defaults to `10`. |

The complete hook behavior and payload are in [Lifecycle hooks](#lifecycle-hooks).

## Provider setup

A provider name is your local alias (`openrouter`, `work-azure`, `bedrock`, and
so on). Its `type` selects Collomia's protocol adapter. You can configure many
providers and switch among them without restarting the TUI.

| Provider `type` | Protocol/route | Authentication |
| --- | --- | --- |
| `openai` | OpenAI Chat Completions + `GET /models` | Bearer API key |
| `openai-compatible` | OpenAI-compatible Chat Completions + optional model catalog | Optional bearer API key |
| `anthropic` | Anthropic Messages + model catalog | `x-api-key`, or bearer when selected |
| `anthropic-compatible` | Anthropic-compatible Messages | `x-api-key`, or bearer when selected |
| `bedrock` | Native AWS Bedrock `ConverseStream` | AWS SigV4 chain or Bedrock bearer API key |
| `bedrock-mantle` | OpenAI Responses-style `/responses` | Bearer Bedrock API key |
| `azure-openai` | Azure deployment-scoped Chat Completions, or OpenAI/v1 route | Azure API key, static bearer, or Microsoft Entra |
| `azure-foundry` | Microsoft Foundry OpenAI/v1 Chat Completions | Azure API key, static bearer, or Microsoft Entra |
| `azure-foundry-anthropic` | Microsoft Foundry Claude Messages | Azure API key, static bearer, or Microsoft Entra |

The provider/model selection order is command-line override, environment
override, selected provider's `model`, then `default_model`:

```sh
collo --provider openrouter --model vendor/model-id --agent builder
COLLO_PROVIDER=openrouter COLLO_MODEL=vendor/model-id collo
```

Inside the TUI, `/model` lists every configured model with the one in use
marked, and can ask a provider for the rest of its list. `/model
provider/model` switches directly and says so if the provider does not list
that model. A switch lasts for the session; `/model save` makes the model in
use the one new sessions start with. If a provider fails during a turn, the
transcript says what to do about it, and `/models` shows configured defaults,
effective capabilities, endpoint constraints, health, and live catalog status
where discovery is supported.

### Ollama

Ollama is supported through its OpenAI-compatible endpoint and normally needs
no API key. This is an example configuration, not an assumption Collomia makes:

```json
{
  "schema_version": 1,
  "default_provider": "ollama",
  "providers": {
    "ollama": {
      "type": "openai-compatible",
      "base_url": "http://127.0.0.1:11434/v1",
      "model": "qwen3-coder",
      "max_tokens": 8192,
      "context_window": 32768
    }
  }
}
```

Start Ollama and pull the configured model before launching Collomia:

```sh
ollama pull qwen3-coder
ollama list
collo doctor
collo
```

If Ollama is listening elsewhere, change `base_url`. When sandbox network is
disabled on macOS, loopback remains available specifically for services such
as Ollama. Linux Landlock network behavior depends on the kernel as described
under [OS sandboxing](#os-sandboxing).

### OpenAI

```sh
export OPENAI_API_KEY='your-key'
```

```json
{
  "schema_version": 1,
  "default_provider": "openai",
  "providers": {
    "openai": {
      "type": "openai",
      "base_url": "https://api.openai.com/v1",
      "api_key_env": "OPENAI_API_KEY",
      "model": "your-model-id",
      "max_tokens": 8192,
      "context_window": 200000
    }
  }
}
```

Use a model that supports tool calling. Collomia's agent loop depends on
function tools for file inspection, edits, shell commands, planning, and other
features. `/models` can list the catalog, but many APIs do not return reliable
per-model feature metadata; `unknown` is not the same as unsupported.

### OpenRouter

An explicit OpenRouter configuration begins by exporting its key:

```sh
export OPENROUTER_API_KEY='your-key'
```

```json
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
```

Model IDs and limits are provider-specific. Set `context_window` and
`max_tokens` to the values appropriate for the selected model and your account,
not merely the largest numbers accepted by the schema.

### Other OpenAI-compatible services

Ollama, vLLM, LM Studio, Phlox-GW, and many gateways expose the same basic
route. Collomia appends `/chat/completions` to `base_url` and queries `/models`
for discovery:

```json
{
  "providers": {
    "local-vllm": {
      "type": "openai-compatible",
      "base_url": "http://127.0.0.1:8000/v1",
      "model": "your-served-model",
      "max_tokens": 8192,
      "context_window": 131072
    },
    "phlox": {
      "type": "openai-compatible",
      "base_url": "http://127.0.0.1:8080/v1",
      "api_key_env": "PHLOX_API_KEY",
      "model": "local-ollama/qwen3-coder"
    }
  }
}
```

Custom headers are available for routing or tenancy:

```json
{
  "providers": {
    "gateway": {
      "type": "openai-compatible",
      "base_url": "https://gateway.example.com/v1",
      "api_key_env": "GATEWAY_KEY",
      "headers": {
        "X-Organization": "${GATEWAY_ORG}"
      },
      "model": "coding-model"
    }
  }
}
```

### Anthropic and compatible endpoints

```sh
export ANTHROPIC_API_KEY='your-key'
```

```json
{
  "schema_version": 1,
  "default_provider": "anthropic",
  "providers": {
    "anthropic": {
      "type": "anthropic",
      "base_url": "https://api.anthropic.com",
      "api_key_env": "ANTHROPIC_API_KEY",
      "model": "your-claude-model-id",
      "max_tokens": 8192,
      "context_window": 200000
    }
  }
}
```

The adapter adds `/v1` when the base does not already end with it, sends
Messages requests to `/v1/messages`, and uses `x-api-key` by default. For a
compatible endpoint expecting OAuth-style authorization, add:

```json
{
  "auth": "bearer"
}
```

### Native Amazon Bedrock

The native adapter calls the regional Bedrock Runtime `ConverseStream`
endpoint and supports model tool use, streaming text, provider reasoning,
usage, and correctly paired tool-result messages.

Always set the intended region explicitly. If omitted, Collomia uses
`us-east-1` for the endpoint. The model ID may be a foundation model ID,
inference profile ID, or other identifier accepted by Bedrock Runtime for your
account and region.

#### SigV4 and the AWS credential chain

Recommended configuration:

```json
{
  "providers": {
    "bedrock": {
      "type": "bedrock",
      "auth": "sigv4",
      "region": "us-east-1",
      "model": "your-bedrock-model-id",
      "max_tokens": 8192,
      "context_window": 200000
    }
  }
}
```

The AWS SDK credential chain supports:

- `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`.
- Temporary credentials with `AWS_SESSION_TOKEN` as the required third value.
- Shared AWS configuration and credentials files.
- IAM Identity Center/SSO profiles.
- Assume-role and web-identity flows.
- ECS, EKS, and EC2 workload roles.

Temporary environment credentials:

```sh
export AWS_ACCESS_KEY_ID='...'
export AWS_SECRET_ACCESS_KEY='...'
export AWS_SESSION_TOKEN='...'
```

To force a named shared profile:

```json
{
  "providers": {
    "bedrock-sso": {
      "type": "bedrock",
      "auth": "sigv4",
      "region": "us-west-2",
      "profile": "development",
      "model": "your-bedrock-model-id"
    }
  }
}
```

For an SSO profile, authenticate it before starting Collomia:

```sh
aws sso login --profile development
```

SDK-managed temporary credentials retain the SDK's normal refresh behavior.
The IAM principal needs permission to invoke the chosen model, and the model
must be available/enabled in that region.

#### Bedrock API keys (bearer authentication)

Collomia accepts already-created short- or long-term Bedrock API keys:

```sh
export AWS_BEARER_TOKEN_BEDROCK='...'
```

```json
{
  "providers": {
    "bedrock-key": {
      "type": "bedrock",
      "auth": "bearer",
      "api_key_env": "AWS_BEARER_TOKEN_BEDROCK",
      "region": "us-west-2",
      "model": "your-bedrock-model-id",
      "max_tokens": 8192
    }
  }
}
```

Collomia sends either Bedrock key form identically as an HTTPS bearer token.
It does not mint or refresh expiring Bedrock API keys. Replace an expiring
value and restart Collomia. A bearer configuration does not use `profile`.

With `auth: "auto"` (or omitted), Collomia chooses bearer when `api_key`,
`api_key_env`, or `AWS_BEARER_TOKEN_BEDROCK` is present; otherwise it chooses
SigV4. Prefer explicit `sigv4` or `bearer` when both credential families exist
and deterministic selection matters.

#### Bedrock Mantle / Responses

This adapter is separate from native ConverseStream. It posts an OpenAI
Responses-style request to `<base_url>/responses`, requests SSE, and also
accepts synchronous JSON from a compatible endpoint:

```json
{
  "providers": {
    "mantle": {
      "type": "bedrock-mantle",
      "base_url": "https://bedrock-mantle.us-west-2.api.aws/v1",
      "api_key_env": "AWS_BEARER_TOKEN_BEDROCK",
      "model": "openai.gpt-oss-120b",
      "max_tokens": 8192
    }
  }
}
```

### Azure OpenAI and Microsoft Foundry

Azure provider types support three authentication modes:

- `api_key`: the default when `auth` is omitted; sends the key in `api-key`.
- `bearer`: sends a caller-supplied bearer token from `api_key` or
  `api_key_env`. Collomia cannot refresh it.
- `entra`: uses the Azure Identity SDK's `DefaultAzureCredential`, caches the
  token only in memory, and refreshes it proactively. Do not configure an API
  key or authentication header in this mode.

#### Azure OpenAI with an API key

```sh
export AZURE_OPENAI_API_KEY='...'
```

```json
{
  "providers": {
    "azure-openai": {
      "type": "azure-openai",
      "base_url": "https://your-resource.openai.azure.com",
      "auth": "api_key",
      "api_key_env": "AZURE_OPENAI_API_KEY",
      "deployment": "gpt-deployment",
      "api_version": "2025-04-01-preview",
      "model": "gpt-deployment",
      "max_tokens": 8192,
      "context_window": 200000
    }
  }
}
```

The adapter constructs:

```text
<base_url>/openai/deployments/<deployment>/chat/completions?api-version=<api_version>
```

If `deployment` is absent, the selected model is used. If `api_version` is
absent, the code default is `2024-10-21`; set an explicit version supported by
your deployment when using preview or reasoning models.

#### Azure OpenAI with Microsoft Entra

For local Azure CLI authentication:

```sh
az login
```

```json
{
  "providers": {
    "azure-openai-entra": {
      "type": "azure-openai",
      "base_url": "https://your-resource.openai.azure.com",
      "auth": "entra",
      "deployment": "gpt-deployment",
      "api_version": "2025-04-01-preview",
      "model": "gpt-deployment"
    }
  }
}
```

The default Entra scope is
`https://cognitiveservices.azure.com/.default`. The identity normally needs
the **Cognitive Services OpenAI User** data-plane role on the Azure OpenAI
resource. Role assignments can take several minutes to propagate.

For a service principal with a client secret:

```sh
export AZURE_CLIENT_ID='...'
export AZURE_TENANT_ID='...'
export AZURE_CLIENT_SECRET='...'
```

For a user-assigned managed identity, set its `AZURE_CLIENT_ID`. Workload
identity, managed identity, Azure CLI, Azure Developer CLI, and Azure
PowerShell are also available through `DefaultAzureCredential`. Set
`AZURE_TOKEN_CREDENTIALS=prod` to restrict the chain to production-style
credentials, `dev` for developer credentials, or a supported credential name
when deterministic selection is important.

#### Microsoft Foundry OpenAI/v1

```sh
export AZURE_FOUNDRY_API_KEY='...'
```

```json
{
  "providers": {
    "foundry-gpt": {
      "type": "azure-foundry",
      "base_url": "https://your-resource.services.ai.azure.com/openai/v1",
      "auth": "api_key",
      "api_key_env": "AZURE_FOUNDRY_API_KEY",
      "model": "your-deployment",
      "max_tokens": 8192,
      "context_window": 200000
    }
  }
}
```

If `base_url` does not contain `/openai/v1`, Collomia appends it. The adapter
then posts to `/chat/completions`.

The same endpoint can use Entra:

```json
{
  "providers": {
    "foundry-gpt": {
      "type": "azure-foundry",
      "base_url": "https://your-resource.services.ai.azure.com/openai/v1",
      "auth": "entra",
      "model": "your-deployment"
    }
  }
}
```

The Foundry default Entra scope is `https://ai.azure.com/.default`; the
typical data-plane role is **Cognitive Services User**.

#### Microsoft Foundry Claude

```sh
export AZURE_FOUNDRY_CLAUDE_KEY='...'
```

```json
{
  "providers": {
    "foundry-claude": {
      "type": "azure-foundry-anthropic",
      "base_url": "https://your-resource.services.ai.azure.com/anthropic",
      "auth": "api_key",
      "api_key_env": "AZURE_FOUNDRY_CLAUDE_KEY",
      "model": "your-claude-deployment",
      "max_tokens": 8192,
      "context_window": 200000
    }
  }
}
```

Collomia ensures the base ends in `/anthropic`, then uses the Anthropic
Messages route beneath it. `auth: "entra"` is also supported with the Foundry
scope and refresh behavior described above.

#### Tenant, authority, and scope overrides

For multi-tenant or sovereign/private Azure environments:

```json
{
  "providers": {
    "foundry-sovereign": {
      "type": "azure-foundry",
      "base_url": "https://your-private-endpoint/openai/v1",
      "auth": "entra",
      "entra_tenant_id": "your-tenant-id",
      "entra_authority_host": "https://login.microsoftonline.us/",
      "entra_scope": "https://your-documented-audience/.default",
      "model": "your-deployment"
    }
  }
}
```

The authority must be an HTTPS origin without path/query/credentials. The
scope must be an absolute HTTPS URL ending in `/.default`. Collomia does not
guess sovereign-cloud audiences. Private endpoints work when DNS, routing,
and the OS TLS trust store are configured correctly.

#### Azure reasoning-model request compatibility

Some Azure/OpenAI reasoning deployments reject `max_tokens` and require
`max_completion_tokens`; some also reject non-default `temperature`. Older and
compatible services may require the original fields. Collomia therefore does
not guess from the model name. It sends the compatible request first and only
rebuilds/retries after an explicit HTTP 400 names the unsupported parameter and
required replacement. The accepted shape is remembered for that active
provider/model client. Unrelated 400 responses are returned unchanged.

If `reasoning.effort` is configured, Chat Completions adds
`reasoning_effort`. Models and compatible gateways support different subsets;
an explicit unsupported-parameter response makes Collomia warn, retry without
the field, and remember that choice for the active client. With no `reasoning`
object, the request is unchanged from earlier Collomia versions.

### Provider resilience and errors

All built-in HTTP adapters share these behaviors:

- Network failures and HTTP 408, 429, 5xx, and 529 are retried up to three
  attempts using bounded exponential backoff, jitter, and `Retry-After`.
- Authentication, permission, not-found, and ordinary invalid-request 4xx
  failures are not retried.
- If that is not enough, or a reply is cut off partway, the turn waits and
  sends the request again: after 2, 5, 15, 30 and 60 seconds, or as long as the
  provider asks for, up to five minutes. Each wait is announced with its
  reason and esc ends it. A reply that was cut off starts over; none of its
  tool calls has run. This does not apply when nothing has answered since the
  turn began and nothing is listening at the address, when a quota is used up,
  or inside an approved Orchestrated Goal, whose own attempt rules apply.
- Tool arguments that are not valid JSON are returned to the model as an error
  on that call, and the turn goes on.
- A request refused as too long for the model is made shorter and sent once
  more. See [Context estimation and compaction](#context-estimation-and-compaction).
- Failures are classified as `authentication`, `permission`, `rate_limit`,
  `invalid_request`, `not_found`, `timeout`, `unavailable`, `protocol`,
  `cancelled`, or `unknown`, with request IDs when supplied.
- Three consecutive transient failures open a 30-second circuit. One recovery
  probe can close it. `/status` displays the current provider health.

Timeouts are separate so a slow generation does not need an unlimited network
connection:

```json
{
  "providers": {
    "slow-local": {
      "type": "openai-compatible",
      "base_url": "http://127.0.0.1:8000/v1",
      "model": "large-model",
      "connect_timeout_seconds": 10,
      "request_timeout_seconds": 1800,
      "stream_idle_timeout_seconds": 600
    }
  }
}
```

Increase idle time only when a model legitimately emits nothing for longer
than five minutes. Use `collo doctor`, `/models`, and `--debug` to distinguish
credentials, endpoint construction, timeouts, and model capability problems.

## Permissions and safety

Collomia evaluates every tool action as read, write, execute, or external.
The permission engine is an in-process policy layer. The default `auto` OS
sandbox adds an operating-system boundary around shell/background commands
when the platform backend is available and warns visibly when it is not.

### Autonomy modes

| Mode | Workspace reads | Workspace writes | Shell/background commands | Outside workspace | MCP/external calls |
| --- | --- | --- | --- | --- | --- |
| `ask` | Automatic | Prompt | Prompt, except [commands that only read](#commands-that-only-read) | Prompt, only if outside access is enabled | Prompt |
| `workspace` | Automatic | Automatic | Prompt, except [commands that only read](#commands-that-only-read) | Prompt, only if outside access is enabled | Prompt |
| `autopilot` | Automatic | Automatic | Automatic, subject to hard checks | Automatic only when outside access is enabled | Prompt unless explicitly allowed |

Select a persistent default:

```json
{
  "permissions": {
    "mode": "ask"
  }
}
```

Override it for one process:

```sh
collo --autonomy workspace
collo --autopilot
```

Or switch the running TUI with `/autonomy ask`, `/autonomy workspace`, or
`/autonomy autopilot`.

The following constraints hold in every mode:

- A command matching `denied_commands` is refused at execution.
- A command classified with a catastrophic outcome is refused without an
  approval option.
- A destructive command classified for one-time confirmation always prompts;
  autopilot, allow rules, and session grants cannot skip it.
- A command the static analyzer cannot fully understand prompts, except in
  `autopilot` when the OS sandbox will confine it. See
  [Commands the analyzer cannot read](#commands-the-analyzer-cannot-read).
- An “always allow” choice never sticks for an uninspectable or mandatory
  one-time-confirmation command.
- MCP actions do not inherit autopilot approval. The built-in `web_search`
  and `web_fetch` do: `autopilot` approves them, and a
  `{"action": "prompt", "tool": "web_fetch"}` rule restores the prompt.
- `denied_tools` and matching deny rules remain denials.

### Tool lists

`allowed_tools` grants exact tool names at session start. `denied_tools` denies
exact tool names in the permission manager. `options.disabled_tools` removes
tools from the model-visible tool surface altogether.

```json
{
  "permissions": {
    "allowed_tools": ["run_command", "mcp_docs_search"],
    "denied_tools": ["write_file"]
  },
  "options": {
    "disabled_tools": ["delegate"]
  }
}
```

An approval-dialog `a` choice grants that tool only for the current Collomia
process. Persistent grants belong in reviewed configuration or a narrowly
scoped rule.

### Postures: scoped network and command allowlist

Two optional postures narrow what gets approved automatically. Both default to
`open`, which is exactly the behavior of earlier releases, and both can only
turn an automatic approval into a prompt — neither can allow or deny anything
on its own.

```json
{
  "permissions": {
    "mode": "autopilot",
    "network": "scoped",
    "commands": "allowlist",
    "rules": [
      { "action": "allow", "command": "go", "reason": "build tooling" },
      { "action": "allow", "host": "proxy.example.com", "reason": "package mirror" }
    ]
  }
}
```

Under `network: "scoped"`, an action that reaches the network prompts unless a
rule or a session grant covers every endpoint it declares — including when the
endpoints are undetermined, which no grant can cover. Under
`commands: "allowlist"`, a command prompts unless a rule or a session grant
covers every executable it runs. A tool-wide “always allow” does **not**
satisfy either posture, so the approval dialog does not offer it for a
posture-gated prompt.

Both postures follow the containment precedence rules above: a project file
may tighten what your global configuration set, but cannot loosen it, and a
refusal is reported rather than applied silently. Delegated agents inherit the
postures and start with no session grants of their own.

### Per-capability approval and session grants

The approval dialog shows what the action reaches, one dimension at a time:

```
Reach
  files  /work/repo/main.go
  exec   curl
  net    api.example.com
```

A dimension the analyzer could not fully read says so rather than appearing
empty. Pressing `g` approves the action and remembers exactly the reach shown —
these executables and these endpoints — for the rest of the process. A later
action is automatic only when every dimension it reaches is already covered, so
granting `curl` to `api.example.com` does not cover `wget`, and does not cover
a different host.

Nothing is grantable for an uninspectable command, a mandatory one-time
confirmation, or an undetermined endpoint: a grant can only ever cover values
you were actually shown. Grants live in the running process only; persistent
policy belongs in reviewed configuration.

### Scoped rules

Rules are ordered; the first matching rule wins:

```json
{
  "permissions": {
    "mode": "workspace",
    "rules": [
      {
        "action": "allow",
        "tool": "run_command",
        "command": "go",
        "reason": "normal Go build and test tooling"
      },
      {
        "action": "deny",
        "path": "/work/repository/secrets/**",
        "reason": "credentials are out of scope"
      },
      {
        "action": "prompt",
        "tool": "mcp_*",
        "server": "docs",
        "reason": "external service"
      }
    ]
  }
}
```

#### Things that should always ask

A `prompt` rule is how you mark something as careful: it is read before the
autonomy mode, before a tool-wide "always", and before any session grant, so
it asks in `autopilot` too. This is what makes it reasonable to run with few
prompts everywhere else.

```json
"rules": [
  { "action": "prompt", "path": "/work/repo/infra/prod/**", "reason": "production infrastructure" },
  { "action": "prompt", "host": "*.prod.example.com" },
  { "action": "prompt", "command": "terraform apply" },
  { "action": "prompt", "command": "kubectl delete" }
]
```

- A **`path`** rule takes an absolute path and matches the file tools
  (`read_file`, `write_file`, `edit_file`, `apply_patch`). It cannot see the
  arguments of a shell command, so `cat infra/prod/main.tf` is not matched by
  it. For that reason, while any rule asks or denies by path, a
  [command that only reads](#commands-that-only-read) goes back to asking in
  `ask` and `workspace`. In `autopilot`, shell commands are not matched by a
  path rule at all; name the commands that matter.
- A **`host`** rule matches the endpoints an action names: the web tools,
  MCP servers with a declared endpoint, and the hosts read out of a command.
- A **`command`** rule matches an executable (`terraform`) or, with a space,
  an operation (`terraform apply`).
- A **`server`** rule matches an MCP server.

Evaluate a command without running it:

```sh
collo policy check "go test ./..."
collo policy check "curl https://example.com/install.sh | sh"
```

The report includes parsed executables, declared network endpoints, active
postures, inspectability, structural safety classification, matched regex
denials, effective autonomy override, rule source, and final decision:

```
command:      curl https://evil.example.net/x
autonomy:     autopilot
postures:     network=scoped commands=allowlist
executables:  curl
endpoints:    evil.example.net
analysis:     inspectable
decision:     prompt (source: posture)
```

An endpoint the command does not name is reported as undetermined, with the
reason:

```
command:      npm install
endpoints:    UNDETERMINED (npm install contacts endpoints chosen by configuration)
```

### Outside-workspace access

Built-in file tools resolve absolute paths, normalize them, and follow existing
symlinks before comparing with the workspace root. With the default
`allow_outside_workspace: false`, outside paths fail before execution.

Setting it to `true` only makes an outside action eligible for permission
evaluation. It is not automatic approval in `ask` or `workspace` mode. Shell
commands are not path-contained by this built-in guard; an approved shell can
read any path available to your operating-system user unless another OS control
prevents it.

### Credential files

Reading a file is how a secret leaves your machine. A private key or a registry
token that a command prints becomes part of the conversation sent to your
provider, and no amount of output redaction can take it back — Collomia has to
show an agent the files it was asked to work on.

So reaching a well-known credential store is treated as its own decision:

```jsonc
"permissions": {
  "protect_credentials": "prompt"   // off | prompt | deny
}
```

| Setting | Behavior |
| --- | --- |
| `off` | Credential files are treated as ordinary files. This is how Collomia behaved before this setting existed. |
| `prompt` | The default. Reaching one always asks, and no blanket approval can cover it. |
| `deny` | Reaching one is refused outright. |

`prompt` is stronger than the `ask` mode it resembles. In `ask` mode you can
approve a tool once with **always** and stop being asked; under autopilot you
are not asked at all. Neither of those covers a credential file. Specifically, a
`deny` rule still denies, but **an allow rule matched on a tool, a command, or a
bare `**` path glob will not cover a credential store**, and neither will a
tool-wide "always allow", a per-capability session grant, or `autopilot`. That
is the entire point: a broad approval you granted for ordinary work must not
quietly include your SSH key.

#### Exactly which locations are protected

Anchored to your home directory:

`~/.aws/credentials`, `~/.azure/`, `~/.cargo/credentials.toml`,
`~/.collomia/config.json`, `~/.collomia/mcp.json`, `~/.config/gcloud/`,
`~/.config/gh/hosts.yml`, `~/.config/glab-cli/config.yml`,
`~/.docker/config.json`, `~/.gem/credentials`, `~/.git-credentials`,
`~/.gnupg/`, `~/.kube/config`, `~/.netrc`, `~/.npmrc`, `~/.pypirc`, `~/.ssh/`,
`~/_netrc`

Recognized by filename wherever they appear, including inside your repository:

`.env`, `.envrc`, `.git-credentials`, `.netrc`, `.npmrc`, `.pypirc`, `_netrc`,
`id_dsa`, `id_ecdsa`, `id_ecdsa_sk`, `id_ed25519`, `id_ed25519_sk`, `id_rsa`,
`service-account.json`

Recognized by extension:

`*.asc`, `*.jks`, `*.key`, `*.keystore`, `*.p12`, `*.pem`, `*.pfx`, `*.ppk`

Any name ending `.env.` followed by anything else — `.env.production`,
`.env.local` — counts as an environment file too.

#### What is deliberately not protected

These are read, copied, and committed constantly. Prompting on them would teach
you to approve without reading, which costs more than it protects:

`~/.ssh/authorized_keys`, `~/.ssh/config`, `~/.ssh/environment`,
`~/.ssh/known_hosts`, `~/.ssh/rc`, and anything ending `*.dist`, `*.example`,
`*.md`, `*.pub`, `*.sample`, or `*.template`.

So `cat ~/.ssh/id_rsa` prompts and `cat ~/.ssh/id_rsa.pub` does not;
`cat .env` prompts and `cat .env.example` does not.

#### Answering the prompt

The dialog offers three answers, and they differ in how long they last:

| Key | Lasts | Covers |
| --- | --- | --- |
| `y` | This action only | This action only |
| `g` | Until Collomia exits | Exactly the credential file shown, and nothing else |
| `n` | — | Denies the action |

`g` is the everyday answer for a project that legitimately reads its own
`.env`. It covers the one target you saw — never the tool, never the
directory, never a sibling file that happens to classify the same way. An
action reaching one granted and one ungranted store still prompts, and raising
`protect_credentials` to `deny` invalidates a grant made while it was `prompt`.

There is deliberately no `a` (always) on a credential prompt: a tool-wide grant
is exactly the broad approval this control exists to stop. Under `deny`, `g`
is not offered either.

The dialog also prints the configuration rule that ends the asking permanently,
with the path filled in, so the session grant is the convenient answer and the
rule below is the durable one.

#### Making a deliberate exception

A rule that *names the path* is honored, so a project that genuinely needs one
file does not have to switch the protection off:

```jsonc
"rules": [
  { "action": "allow", "path": "/work/repo/.env", "reason": "app config read by tests" }
]
```

The rule has to identify a location. A pattern that is nothing but wildcards
(`**`, `*`, `*/*`) is treated as a blanket grant and will not cover a
credential store.

#### Four limits to know

**It matches names, not contents.** A private key stored somewhere unusual —
`~/work/deploy-thing` — is not recognized. This is a list of conventional
locations, not detection of secret material.

**It reads what a command says, not what it does.** `cat ~/.ssh/id_rsa` is
caught because the path is in the command text. A script that opens the same
file is not, though a command Collomia cannot analyze already requires approval
for that reason. Confining what a command can read at the OS level is
[read confinement](#exactly-what-read-confinement-denies)'s job, not this one.

**Reaching a file is not reading it.** The check fires on any command naming
the path, including one that writes or deletes it. That is deliberate — an
overwrite of your SSH key is worth a prompt too.

**It does not protect a secret already in the conversation.** Once a value has
been read and sent, this setting has nothing left to do. It reduces how often
that happens; it does not undo it.

The current setting is shown in the Session tab's Security block, next to the
sandbox and posture settings.

### Publishing outside this machine

`permissions.publication` (`off`, `prompt` by default, `deny`) governs actions
that put something where other people — or production — can see it.

It exists because the rest of Collomia's safety classifier is a taxonomy of
*destruction*. Every deletion in these tools already required a fresh decision
even under autopilot: `terraform destroy`, `kubectl delete`, `helm uninstall`,
`aws s3 rm --recursive`, `git push --force`, `git reset --hard`. None of their
publishing counterparts did. On a stock configuration under `autopilot`,
`npm publish`, `cargo publish`, `docker push`, `gh pr create`, `gh release
create`, `kubectl apply`, `helm upgrade`, `terraform apply -auto-approve`,
`aws lambda update-function-code`, `git push`, and `ssh prod "systemctl restart
app"` were all approved silently — even though a published package version is
harder to take back than a deployment a controller will recreate.

#### What counts as publishing

| Category | Recognized operations |
| --- | --- |
| `package registry` | `npm`/`pnpm`/`yarn`/`bun publish`, `cargo publish`, `poetry publish`, `uv publish`, `gem push`, `twine upload`, `mvn deploy`, `gradle publish`, `nuget push`, `dotnet nuget push` |
| `container registry` | `docker push`, `podman push`, `helm push` |
| `source remote` | `git push`, `git send-email`, `git request-pull` |
| `code forge` | `gh`/`glab`/`hub` verbs that create or change something visible — pull requests, releases, issues, repositories, workflows — and `gh api` with a non-GET method |
| `infrastructure` | `terraform apply`/`import`/`state`, `pulumi up`, `kubectl apply`/`create`/`patch`/`replace`/`rollout`/`scale`/`drain`/…, `helm install`/`upgrade`/`rollback`, and the creating/updating verbs of `aws`, `az`, and `gcloud` |
| `remote host` | `ssh`/`mosh` with a command to run on the far side, and `scp`/`rsync`/`sftp` whose *destination* is remote |

Read verbs stay ordinary work. `gh pr view`, `kubectl get`, `terraform plan`,
`helm list`, `aws s3 ls`, `docker pull`, `npm install`, and a download-direction
`rsync` or `aws s3 sync` are not publications and never prompt for this reason.
Neither is a rehearsal: `--dry-run`, `--server-dry-run`, `--what-if`, and
`--noop` suppress the classification, while `--dry-run=false` is an explicit
request to act and does not.

#### What the setting does

Under `prompt`, a publishing action is deliberately **not** covered by
`autopilot`, by a tool-wide "always allow", or by an `allow` rule that names
only the executable — allowing `npm` was a decision to use a package manager,
not a decision to publish with it. In a headless run with no approver present,
it fails closed.

The approval dialog gives it its own header and offers one narrow session
grant, scoped to the exact operation shown. That grant covers `npm publish` and
nothing else: not `run_command`, not `npm`, not `cargo publish`, and not past
this process. Publishing twenty packages from one monorepo release should not
be twenty identical prompts, and a prompt with no durable answer is how people
learn to approve without reading.

Under `deny` nothing is grantable and no prompt is offered. The `hardened`
preset selects it; `standard` selects `prompt`; `frictionless` selects `off`,
which restores the behavior of earlier releases exactly.

#### Making a deliberate exception

A rule that *names the operation* is honored, exactly as a rule naming a path
is honored for credential files:

```jsonc
"rules": [
  { "action": "allow", "command": "npm publish", "reason": "release job" },
  { "action": "allow", "command": "ssh build-host", "reason": "CI runner" }
]
```

A rule naming only the executable (`{"command": "npm"}`) will not cover a
publication. See [Operations](#operations-naming-what-a-command-does-not-just-what-it-runs)
for how to read the exact operation string a command produces.

Written rules and interactive grants are deliberately not equivalent. An
operation-naming `allow` rule outranks even `publication: "deny"`, because it is
written down, inspectable, and survives review — the same way a path-naming rule
outranks `protect_credentials: "deny"`. An interactive session grant never does,
and raising the setting to `deny` mid-session invalidates one already handed
out.

#### Three limits to know

**It is a policy layer, not enforcement.** It reads what a command's text says
it will do. A build script that uploads an artifact without naming the operation
on a command line is invisible to it, exactly as it is to
[host rules](#declared-endpoints-and-host-rules). Preventing traffic is the OS
sandbox's job.

**It classifies operations, not consequences.** `kubectl apply` against a local
kind cluster and against production are the same string. Collomia cannot tell
them apart; the prompt names the operation and you supply the context.

**The catalogue is finite.** A publishing tool Collomia does not recognize is
not classified. `permissions.denied_commands` (a full-command-line regex) and
`reviewer_command` remain available for anything local to your organization.

The current setting is shown in the Session tab's Security block and in
`collo doctor`.

### Command analysis and hard denials

Before a shell action reaches approval, Collomia extracts executables and
declared network endpoints, and looks for command substitutions, `eval`,
inline interpreter payloads, variable commands, and other constructs it cannot
fully analyze. Outside `autopilot`, an uninspectable command requires a human
in the interactive TUI, and in headless mode it fails because no approver is
available.

An interpreter that takes its program from a pipe — the `curl … | sh` install
pattern — is uninspectable by the same rule: the code that will run is not in
the command text and does not exist yet. The endpoint the pipeline fetches
from is still reported, so a `deny` host rule applies to it.

#### Commands the analyzer cannot read

In `autopilot`, a command the analyzer cannot read runs without a prompt when
the OS sandbox will confine it:

```jsonc
"permissions": {
  "unanalyzed_commands": "sandbox"   // sandbox | prompt
}
```

- **What it covers.** `python3 -c "…"`, `bash -c "…"`, `node -e "…"`,
  `$(…)` and backticks, and `curl … | sh`.
- **When it applies.** Only in `autopilot`, only when the status bar shows the
  sandbox as enforcing (`⛨`), and only while `permissions.network` and
  `permissions.commands` are `open`. In `ask` and `workspace` the prompt is
  unchanged.
- **What still asks.** A credential store or a publishing operation named
  anywhere in the command text, and a destructive operation. These are read
  out of `bash -c` payloads, substitutions, and inline Python, Node, Perl and
  Ruby code. `osascript -e` always asks.
- **What the sandbox does and does not do.** It confines writes to the
  workspace and temporary directories. With default settings it does not
  limit network access or reads elsewhere on the machine, so such a command
  can read files and reach the network as any command in `autopilot` can.
- **If the sandbox cannot be applied** the command is refused, not run
  without it.
- **To get the prompt back** set `"unanalyzed_commands": "prompt"`. The
  `hardened` preset does.

`collo policy check <command>` shows which of these a command would get, and
the audit record's source is `sandbox`. The reasoning and limits are in the
[security model](SECURITY.md#unanalyzed-commands-in-autopilot).

#### Commands that only read

A shell command whose whole effect is to print runs without a prompt in every
autonomy mode, the way `read_file` and `list_files` do:

```jsonc
"permissions": {
  "read_only_commands": "allow"   // allow | prompt
}
```

- **What it covers.** A closed list of programs, used in a way that writes
  nothing and runs nothing:
  - files: `ls`, `cat`, `head`, `tail`, `wc`, `stat`, `du`, `tree`, `diff`,
    `grep`, `rg`, `find`, `fd`, `sort`, `uniq`, `cut`, `jq`, `sed -n`, `awk`;
  - Git: `status`, `log`, `diff`, `show`, `blame`, `branch` and `tag` as
    listings, `remote -v`, `stash list`, `rev-parse`, `ls-files`;
  - the machine: `pwd`, `date`, `whoami`, `uname`, `hostname`, `which`, `df`,
    `ps`, `top -l 1`, `lsof`, `sysctl`, `system_profiler`, `diskutil list`,
    `ifconfig`, `pmset -g`;
  - tools: `go version|env|list|doc`, `npm ls`, `pip list|show|freeze`,
    `brew list|info`, `docker ps|images`, `systemctl status`,
    `launchctl list`, `crontab -l`, and `--version` for common programs.
- **Whole scripts count** when every part is on the list: pipelines, `&&` and
  `;`, `for`, `while`, `if`, `cd`, your own variables, and `$(…)`.
  - `cd internal && ls`
  - `for f in *.csv; do echo "$f: $(wc -l < "$f")"; done`
  - `find . -name '*.go' | xargs wc -l`
- **What takes a command off the list.**
  - A flag that writes or runs something: `find -delete`, `sort -o`,
    `sed -i`, `rg --pre`, `git -c`, `git diff --output`. So does a wildcard
    that could turn into one: `sort *` asks and `sort ./*` does not.
  - A path that is or could be outside the workspace: `/etc/hosts`, `~`, a
    `..` that leaves it, or an environment variable. An absolute path back
    into the workspace is fine. Work may read outside; see
    [work mode](WORK_MODE.md).
  - Setting a variable that decides what runs (`PATH=x`, `PAGER=x git log`),
    or a program named by path (`./ls`).
  - A redirection to a file. `2>&1` and `>/dev/null` are fine.
  - The network: `git ls-remote`, `kubectl get`, `curl`.
  - Shell features the check does not follow: a here-document, a function,
    `case`, backquotes, `eval`.
- **What is never on it.** Anything that prints the environment (`env`,
  `printenv`, `echo $SECRET`), `docker inspect` and `docker logs`, and Git
  configuration other than the repository's own.
- **What still asks first.** A credential store, so `cat .env` prompts as
  before. A `prompt` or `deny` rule. `"commands": "allowlist"`.
- **Withheld while a rule guards a path.** If any rule asks or denies by
  `path`, read-only commands are left to the mode. A path rule cannot see
  inside a shell command, and `cat` should not read without asking a file
  that `read_file` has to ask about.
- **Not on Windows.** The list describes Unix tools; nothing is classified
  there.
- **To extend it** write a rule. Rules can name an operation:
  `{"action": "allow", "command": "kubectl get"}`.
- **To turn it off** set `"read_only_commands": "prompt"`. The `hardened`
  preset does, and a project file can turn it off but not on.

`collo policy check 'git status'` reports `allow (source: read-only)`.

Collomia uses an outcome-aware built-in classifier in addition to regex
denials. It tracks common wrappers and literal shell payloads, resolves paths
against the workspace, and separates commands into three groups:

1. **Catastrophic:** recursive deletion or permission changes at protected
   roots; destruction of `.git`, Collomia safety state, or critical OS state;
   and destructive writes to physical disks/devices. These are refused with no
   approval option.
2. **Destructive but legitimate:** hard Git cleanup/history operations,
   machine lifecycle changes, bulk cloud/IaC/database/storage deletion,
   dynamic recursive targets, and other commands requiring a fresh human
   decision. These prompt once per invocation.
3. **Scoped/routine:** commands such as `rm -rf node_modules`,
   `rm -rf /tmp/example`, a cleanup after `cd build`, Git dry-runs, and writes
   to workspace disk-image files. These follow the configured autonomy mode.

An allow rule, autopilot, a session grant, or “always allow” cannot turn either
of the first two groups into automatic execution. The checks run during
assessment and again immediately before foreground, PTY, or background
execution. `collo policy check '<command>'` displays the effective outcome
without running it.

`permissions.denied_commands` adds local regular-expression denials on top of
that classifier. Built-in patterns are retained, global patterns append, and
trusted project patterns append to the combined set; empty or `null` lists
cannot clear inherited entries. See [Command safety tiers](SECURITY.md#command-safety-tiers)
for the complete categories, examples, intentional limitations, and the manual
path for physical-disk administration.

### OS sandboxing

The default compatibility-first containment preserves online documentation
CLIs, command networking, and dependency reads outside the workspace:

```json
{
  "permissions": {
    "sandbox": "auto",
    "sandbox_allow_network": true,
    "sandbox_allow_read_outside_workspace": true,
    "command_env": "minimal"
  }
}
```

Sandboxing defaults to `auto`. `sandbox_allow_network` and
`sandbox_allow_read_outside_workspace` default to `true`, so the default adds
write/process containment without blocking package downloads or broad
dependency reads. Package managers can still require a readable dependency
store, writable cache, or environment-provided credentials; the examples
below cover all three cases. Set either switch to `false` to deliberately
request network denial or user-data read confinement. Set `sandbox` to `off`
only as an explicit compatibility escape hatch, and only in your global
configuration.

An existing global file containing `"sandbox": "off"` remains off: Collomia
does not rewrite configuration or reinterpret an explicit choice. A project
file containing `"sandbox": "off"` is refused and reported, keeping the
inherited mode; move the setting to your global configuration (or use
`"preset": "frictionless"` there) if you want it.
New global starter files use `auto`, and project starters omit the field so
they inherit the user or built-in value.

Use `"require"` for fail-closed operation: if the backend is unavailable or
cannot enforce every requested write/read/network protection, it refuses to run.
`"auto"` applies all available protections and emits a visible degradation
warning in command output, `collo doctor`, and `/status` when a protection is
missing.

The sandbox applies to `run_command`, `start_process`, and PTY commands,
including those invoked from a skill. It does not wrap Collomia's own provider
HTTP, configured hooks, MCP processes/connections, or configured language
servers. Those are separately controlled through configuration trust,
`trusted` MCP flags, and the permission model for MCP tools.

Platform behavior:

- **macOS/Seatbelt:** writes are limited to the workspace, temporary
  directories, and `/dev`. When outside-workspace reads are disabled,
  file-content reads in user homes and mounted volumes are denied except for
  the workspace, temp/writable roots, PATH entries, and explicit readable
  roots. Public system runtime files and path metadata remain visible. With
  network disabled, remote egress is denied but loopback remains available.
- **Linux/Landlock:** kernel 5.13+/ABI v1 applies filesystem rules, but ABI v3
  (Linux 6.2) is recommended because ABI v1–v2 cannot deny standalone
  truncation. Writes are otherwise confined to the workspace and
  temporary/device helper paths. Read confinement adds a deny-by-default
  Landlock view with grants for the workspace, temp/writable roots,
  conventional system runtime/configuration paths, PATH entries, and explicit
  readable roots. ABI v4+ can deny TCP connect/bind; ABI v10+ can also deny UDP
  bind/connect/send, including DNS. Older kernels cannot enforce the network
  setting, and ABI v4–v9 remains TCP-only. Consequently, `require` plus network
  denial fails closed on ABI v4–v9 but succeeds with full TCP/UDP isolation on
  ABI v10+; `auto` applies and clearly reports the capability available. See
  [Linux sandbox setup and Landlock compatibility](LINUX_SANDBOX.md) for the
  ABI feature matrix, Ubuntu 26.04 specifics, verification and custom-kernel
  steps, configuration recipes, and container/WSL troubleshooting.
- **Windows 11/AppContainer:** a workspace-specific, low-integrity
  AppContainer restricts filesystem, registry, credentials, devices, network,
  and access to other processes. A kill-on-close Job Object owns the complete
  child tree. The workspace, temp directory, and `sandbox_writable_roots` are
  writable; `sandbox_readable_roots` and user-local PATH directories are
  read/execute only. Directory-junction and symlink aliases in absolute `PATH`
  entries are resolved before launch, so a toolchain authorized through its
  resolved `sandbox_readable_roots` path is found under the same spelling.
  AppContainer always confines user-data reads even though the compatibility
  switch defaults to broad reads on macOS/Linux. This uses inbox Windows APIs
  and requires no Windows Sandbox feature, Hyper-V, driver, service,
  administrator setup, or additional installation. Collomia also applies a
  private `NUL` compatibility device to every sandboxed descendant before it
  executes, so nested compilers and test runners can use their ordinary
  process-launch code without granting the AppContainer access to the host
  device. Windows provides that pre-execution notification through its
  debug-event lifecycle, so tools can observe an attached debugger; use an
  explicit `sandbox: "off"` exception for a workflow that must own the Windows
  debugging relationship itself.

#### Exactly what read confinement denies

`sandbox_allow_read_outside_workspace: false` targets *your data*, not the
operating system. The workspace, temporary directories, writable roots, every
`PATH` entry, and your `sandbox_readable_roots` stay readable on every
platform. Beyond those:

- **macOS** denies file *contents* under `/Users`, `/Volumes`, and your home
  directory, then re-permits these system roots: `/System`, `/usr`, `/bin`,
  `/sbin`, `/Library`, `/Applications`, `/opt/homebrew`, `/opt/local`, `/nix`,
  `/private/etc`, `/private/var/db`, `/private/var/select`, `/dev`. File
  *metadata* stays visible, so `ls ~` still works while reading a file there
  fails — path lookups fail cleanly instead of crashing tools that expect a
  directory to exist.
- **Linux** works the other way around: Landlock permits only these roots and
  denies everything else — `/usr`, `/bin`, `/sbin`, `/lib`, `/lib64`, `/etc`,
  `/opt`, `/nix`, `/snap`, `/dev`, `/proc/self`, `/proc/thread-self`.
- **Windows** confines user-data reads under AppContainer *always*, whether or
  not this switch is set.

In practice `~/.ssh`, `~/.aws`, `~/.config`, browser profiles, your documents,
other repositories, and mounted volumes become unreadable, while system
libraries and public OS configuration such as `/etc/passwd` stay readable.
This is deliberate: the boundary is ungranted user data, not a claim that
public operating-system configuration becomes invisible. Because `PATH`
entries remain readable, a user-installed binary in `~/.local/bin` still
launches without opening the rest of your home directory.

When a build legitimately needs something outside the workspace, add a narrow
`sandbox_readable_roots` entry for it rather than returning the switch to
`true`.

The network setting is deliberately command-specific. It does not block model
providers, remote MCP servers, hooks, or LSP processes. On Windows, allowing
network adds Internet and private-network AppContainer capabilities, but
Windows still blocks AppContainer loopback to an ordinary unpackaged localhost
server without an administrator-created exemption. Collomia does not request
that exemption; use `sandbox: "off"` for a command that must access such a
local development service.

Dependency stores and build/package caches outside the workspace may need
narrow explicit grants:

```json
{
  "permissions": {
    "sandbox": "auto",
    "sandbox_allow_network": true,
    "sandbox_allow_read_outside_workspace": false,
    "sandbox_readable_roots": ["${HOME}/go/pkg/mod"],
    "sandbox_writable_roots": [".collomia-cache", "${HOME}/.cache/my-build"]
  }
}
```

Relative entries resolve from the workspace and environment references expand
at command time. Writable roots are automatically readable. Prefer an
immutable dependency root or tool-specific cache over granting an entire home
directory. Read [Security model](SECURITY.md) for the precise platform
boundary—including macOS metadata/system-runtime visibility and Linux
pseudo-filesystem limits—before using autopilot with untrusted repositories or
instructions.

#### Tool caches

On macOS and Linux, sandboxed commands can write these per-user caches by
default:

| Directory | Used by |
| --- | --- |
| `~/Library/Caches` (macOS) | Go build cache, pip, Homebrew downloads, and most macOS tools |
| `~/.cache`, or `$XDG_CACHE_HOME` | uv, pip, and most Linux tools |
| `~/.npm` | npm |
| `~/.cargo/registry`, `~/.cargo/git` | Cargo downloads |
| `$GOCACHE` when set | Go build cache |
| `$GOMODCACHE`, or `<GOPATH>/pkg/mod`, or `~/go/pkg/mod` | Go modules |

- **Why.** Without them the first write of `go test`, `uv run` or
  `npm install` is denied, and the agent spends requests finding a
  workspace-local cache variable for each tool.
- **What it costs.** A cache is trusted by the tool that reads it. A command
  inside the sandbox could replace a cached build object or package, and a
  later build outside the sandbox could use it.
- **What is never included.** Directories that hold programs on `PATH`
  (`~/.cargo/bin`, `~/go/bin`, `~/.local/bin`), configuration directories,
  and any environment-supplied path that is the home directory or a parent
  of it.
- **Windows.** No caches are granted, because a writable root there is made
  by changing the directory's access-control list.
- **To turn it off** set `"sandbox_tool_caches": false` and name the caches
  you need in `sandbox_writable_roots`. The `hardened` preset does. A project
  file can turn it off and cannot turn it on.

`collo doctor` lists the caches in effect.

### Command environment

There are three settings:

| `command_env` | A command sees | Default when |
| --- | --- | --- |
| `full` | your whole environment | the sandbox is `off` |
| `filtered` | your environment without what looks like a secret | the sandbox is `auto` or `require` |
| `minimal` | about twenty basic variables | never; you choose it |

The default follows the configured sandbox mode, not whether the sandbox
turned out to be available, so a host where `auto` degrades does not get the
whole environment back.

`"filtered"` passes the parent environment without the variables that look
like they hold a secret:

- a name containing `KEY`, `TOKEN`, `SECRET`, `PASSWORD`, `PASSWD`,
  `PASSPHRASE`, `CREDENTIAL`,
  `PRIVATE`, `COOKIE`, `AUTH`, `SIGNATURE`, `BEARER`,
  `JWT`, `WEBHOOK` or `DSN`, or
  ending in `_PAT`, `_PWD`, `_PASS` or `_PW`, in any letter case;
- any variable whose value is a URL with a password in it
  (`postgres://app:pw@host/db`);
- every credential Collomia's own configuration uses, whatever its variable
  is called: the variable a provider's `api_key_env` names, and any variable
  holding a value that a provider key, a provider header, or an MCP server's
  `env` or `headers` ended up with.

`GIT_AUTHOR_NAME`, `GOPRIVATE` and `XAUTHORITY` are not secrets and pass.

So proxies, `AWS_PROFILE` and `AWS_REGION`, `KUBECONFIG`, `GOPATH`, an active
virtualenv and anything set by direnv or nvm keep working, and
`GITHUB_TOKEN`, `OPENAI_API_KEY`, `AWS_SECRET_ACCESS_KEY` and `DATABASE_URL`
do not reach a command. Two things to know before choosing it:

- **It is a filter by name, not a boundary.** A secret in a variable called
  `DEPLOY_CFG` passes. `minimal` is the setting for when that matters.
- **`SSH_AUTH_SOCK` passes.** It is a path, and it lets a command ask your SSH
  agent to sign with the keys it holds, which is what makes `git` over SSH
  work. Pushing is still gated by `permissions.publication`.

To see exactly what a command gets, ask the agent to run `env | sort`. For
the stricter allowlist, set `"command_env": "minimal"`.

`"minimal"` is an allowlist, not a filter. Exactly these variables are passed
through, and only when they are set in the parent environment:

| Purpose | Variables |
| --- | --- |
| Identity and paths | `PATH` `HOME` `USER` `LOGNAME` `SHELL` |
| Temporary directories | `TMPDIR` `TEMP` `TMP` |
| Terminal | `TERM` `COLUMNS` `LINES` |
| Locale | `LANG` `LC_ALL` `LC_CTYPE` |
| Windows essentials | `SYSTEMROOT` `COMSPEC` `PATHEXT` `USERPROFILE` `LOCALAPPDATA` |
| Go SDK and build cache | `GOROOT` `GOCACHE` |

Everything else is dropped, which is the point: `GITHUB_TOKEN`, `NPM_TOKEN`,
`AWS_*`, `ANTHROPIC_API_KEY`, and any other credential in your shell never
reach an agent command.

What predictably stops working: proxy settings (`HTTP_PROXY`, `HTTPS_PROXY`,
`NO_PROXY`), registry credentials (`NPM_TOKEN`, `PIP_INDEX_URL`), cloud SDK
configuration (`AWS_PROFILE`, `AWS_REGION`,
`GOOGLE_APPLICATION_CREDENTIALS`), toolchain overrides (`GOPATH`, `GOPROXY`,
`CARGO_HOME`, `JAVA_HOME`, `NODE_OPTIONS`), and anything injected by direnv,
asdf, or nvm shims. Note that `GOROOT` and `GOCACHE` are kept while `GOPATH` and `GOPROXY`
are not — a deliberate narrow carve-out for Go builds, not general toolchain
support.

There is no per-variable passthrough: `command_env` is `full`, `filtered` or
`minimal`. A
command that needs one value can set it inline, because the command string is
yours — `HTTPS_PROXY=http://proxy.example.com:3128 npm ci`. Prefer that, or a
narrow purpose-built wrapper, over opting the whole session into `full`.

### External reviewer

`reviewer_command` runs before any non-read action that would otherwise be
auto-approved. It receives JSON on stdin:

```json
{
  "tool": "run_command",
  "summary": "run: go test ./...",
  "risk": "execute",
  "resources": ["exec:go"],
  "uninspectable": false
}
```

A successful response of `{"decision":"deny","reason":"..."}` or a
reviewer failure/non-zero exit escalates the action to the interactive prompt.
The reviewer never turns a prompt or denial into an approval. The reviewer
command is interpreted through `/bin/sh -c` on Unix or `cmd.exe /c` on Windows
and has a 30-second bound.

### Repository trust

A `.collomia.json` file can introduce providers, looser permissions, hook
executables, MCP servers, LSP processes, and agent profiles. Collomia does not
apply it until its exact contents have been reviewed and approved:

```sh
collo config validate --strict
collo trust
collo trust --status
collo trust --revoke
```

Trust is stored outside the repository and bound to the SHA-256 of the project
configuration. Editing the file changes its hash and quarantines the entire
project layer again. While quarantined, the global configuration remains
active and startup reports which project capabilities were ignored.

Project instructions and project skills are loaded only when the runtime's
project-trust state is active. A workspace with no `.collomia.json` has no
configuration file to approve, so `collo trust --status` reports that trust is
not required. If a repository includes project instructions or skills and you
want an explicit trust boundary for them, include and review a project
`.collomia.json` before use.

### Audit ledger

Every privileged permission decision and execution outcome is appended as
redacted JSONL to a per-workspace ledger outside the repository. Records include
the tool, risk, summary, normalized resources, allow/deny source, matched rule,
and eventual result.

#### Reading it back

```sh
collo audit                        # everything, oldest first, with an integrity summary
collo audit --denied --since 24h   # refusals and failed executions from the last day
collo audit --actor agent:reviewer # only what one delegated agent was allowed to do
collo audit --tool run_command --limit 50
collo audit --jsonl                # matching entries as JSONL, for your own tooling
collo audit path                   # print the ledger file location
```

`--cwd` selects the workspace whose ledger is read, exactly as it does
elsewhere. `collo audit path` is the file to attach when someone asks you to
prove what an agent did; review it first, because summaries and resource paths
describe your repository.

#### Who wrote each entry

Every entry names three things: the durable session id, the actor, and the
delegated task. The actor is `primary` for your own agent and `agent:<profile>`
for a delegated one. One workspace ledger receives writes from the primary
agent, from every concurrently scheduled delegated agent, and from any other
`collo` process open on the same directory, so this identity is what makes the
file separable again. Filter on it with `--session` and `--actor`.

#### Whether the record is complete

A ledger is only worth reading if it admits its own holes, so `collo audit`
prints an integrity line before any entries:

```
integrity:  complete — no declared gaps, no unreadable lines
```

A write failure never stops the agent loop — refusing work you already
authorized because a record could not be filed would be the wrong trade — but
it is never silent either. Failures are counted, the first is reported to the
session as a warning, and the next entry that reaches disk is preceded by a
`gap` record naming how many entries were lost, when the loss began, and why.
The session's own count is latched and shown in the Session tab's Security
block, so you can ask "is this complete?" while the session is still running.
`collo doctor` reports the same as a warning check. An incomplete record says
so explicitly:

```
integrity:  INCOMPLETE
            2 entries were lost across 1 declared gap (the ledger could not be written)
```

Three things make it incomplete: a declared gap, a line that will not parse (a
torn write, or a file edited outside Collomia), and an older generation
discarded at rotation.

#### The record format

`collo audit --jsonl` emits one JSON object per line. Unlike the event stream
there is no `collo schema audit`, because the ledger is an operational record
rather than a versioned public contract — but the fields are stable, additive,
and documented here so external tooling has something to parse against.

| Field | Present on | Meaning |
| --- | --- | --- |
| `time` | every entry | RFC 3339 UTC timestamp |
| `kind` | every entry | `decision`, `outcome`, `gap`, or `rotation` |
| `workspace` | every entry | absolute path of the workspace this ledger belongs to |
| `session` | entries written by a durable session | session id; absent for `--ephemeral` runs |
| `actor` | every entry written since this feature shipped | `primary`, or `agent:<profile>` for a delegated agent |
| `task` | delegated entries | the delegated task id shown in `/agents` |
| `tool` | `decision`, `outcome` | tool name, e.g. `run_command` |
| `summary` | `decision`, `outcome` | the human-readable action, redacted |
| `risk` | `decision`, `outcome` | `read`, `write`, `execute`, or `external` |
| `resources` | `decision` | normalized reach: `path:…`, `exec:…`, `host:…`, `server:…`, or `uninspectable` |
| `decision` | `decision` | `allow` or `deny` |
| `source` | `decision` | what decided; see the table below |
| `rule` | `decision`, when a rule matched | the matched rule, rendered |
| `outcome` | `outcome` | `ok`, or `error: …` |
| `dropped`, `since`, `reason` | `gap` | how many entries were lost, when the loss began, and the write error |
| `reason`, `discarded` | `rotation` | which generation was rotated, and whether an older one was removed |

`source` is the most useful field for answering "why was this allowed?", so its
complete set is worth having:

| `source` | The decision came from |
| --- | --- |
| `rule` | a scoped rule in `permissions.rules` |
| `mode` | the autonomy mode alone |
| `session` | a tool-wide "always allow" granted this session |
| `session-scope` | a per-capability session grant covering exactly the reach shown |
| `interactive` | a person answered the dialog |
| `implicit-read` | the always-available in-workspace read path |
| `denied-tool` | the tool is disabled by configuration |
| `analysis` | command analysis, e.g. an uninspectable command |
| `sandbox` | an unanalyzed command allowed in `autopilot` because the OS sandbox confines it |
| `read-only` | a shell command whose whole effect is to print, allowed by `permissions.read_only_commands` |
| `outside-read` | a read outside the workspace in the Work profile, allowed by `permissions.work_reach` |
| `interactive-edit` | a command the person rewrote in the approval dialog; the rule names the command it replaced |
| `safety` | a built-in catastrophic denial or one-time confirmation |
| `credentials` | `permissions.protect_credentials` |
| `publication` | `permissions.publication` — the action puts something outside this machine |
| `posture` | `permissions.network`/`permissions.commands` escalation |
| `agent-profile` | an additive restriction on a delegated agent's profile |
| `reviewer` | the external reviewer command vetoed an auto-approval |

Treat unknown fields and unknown `source` values as additive and ignore them;
an entry written by an older Collomia lacks `session`, `actor`, and `task` and
reads as unattributed rather than as an error. See the
[compatibility policy](COMPATIBILITY.md) for what may change.

Two things a consumer should not assume. `resources` describes what the
command's *text* named, not what the process opened — the limits under
[declared endpoints](#declared-endpoints-and-host-rules) apply here too. And a
`decision` is not evidence that the action then ran: pair it with the matching
`outcome`, and treat a decision with no outcome as an execution that was
interrupted.

#### Size

One generation rotates at 64 MiB and exactly one previous generation is kept as
`<name>.1.jsonl`, so a workspace's audit history occupies at most 128 MiB.
`collo audit` reads both. A rotation that had to discard an older generation
records that in the new file, so a shortened history says so rather than
leaving you to notice a missing file.

#### What it is not

The ledger records what Collomia's permission layer decided and what the
resulting execution returned. It is not a system-call audit: a program that was
approved and then opened a socket or read a file on its own does that outside
Collomia's view, exactly as described under
[declared endpoints](#declared-endpoints-and-host-rules). Redaction is
best-effort pattern matching, so review a ledger before sharing it rather than
assuming it is clean.

## Using the terminal interface

Run `collo` from the workspace folder. In Developer mode this is normally the
repository root; Work mode also supports an ordinary non-Git folder. The
chosen directory is the boundary used by file tools, Git inspection when
available, configuration, trust, skills, sessions, and hooks. Select a
different directory without changing your shell's location:

```sh
collo --cwd /path/to/repository
```

### Main interface

The first screen centres the mark and wordmark over the build line, an
orientation card (workspace, task mode, branch when available, model, autonomy), and a few openers. It is
replaced by the transcript as soon as you send a prompt; from then on a compact
wordmark with the version and the answering model heads the conversation. Build
detail — the commit and the build date — is on the first screen, on the Session
tab's `build` row, and in `collo version`, so the transcript header stays one
short line. A terminal too narrow for the full wordmark falls back to the
compact one, and below 56 columns to the wordmark and a single hint.

The interactive UI has Chat, Session, and Help tabs. Chat contains the streamed
conversation and tool results. Session shows the structured plan, changed
files, a parent/child delegated-agent tree with bounded recent output,
background processes, Git branch/upstream and working-tree counts,
provider/sandbox/MCP/trust health with concise recovery actions, and bounded
recent activity. Git inspection is read-only,
runs asynchronously with a short timeout, and reports non-Git workspaces
normally; press `r` in the Session tab to refresh it. The Session tab's
**Security** block is the complete containment picture in one place — stance,
autonomy, sandbox backend and what it actually applied, command environment,
network and command postures, rule counts, and any session grants handed out
so far — placed high enough to read without scrolling. `/agents` provides a
searchable view of each retained delegated outcome, and `alt+a` opens explicit
inspect, steer, and stop actions for one active child while its parent turn is
still running. Help lists commands,
providers, tools, skills, MCP servers, themes, and keybindings.

Markdown is rendered in the active theme. Fenced source code, expanded
`read_file` output, Git diffs, and approval previews are syntax-highlighted.
Code colors use what the terminal has: 24-bit, 256 or 16.

A finished tool call is one row: what it did, how long its output is, and how
long it took. A call that changed a file shows the change under its row, up to
14 lines, with a count such as `+12 −3`. A failed call keeps its last lines,
and short command output stays. `ctrl+o` shows everything, including the whole
of a long command. When a saved session is reopened, changes are not shown
again; `/diff` has them.

While a turn runs, the status line says what it is doing and for how long:
waiting for the model, thinking, preparing a file, running a command,
answering, or counting down to the next try after a provider failure. With
`options.reduced_motion` it is updated once a second and nothing spins. The
window title carries the folder's name, with `●` while a turn runs and `?`
while it waits for an answer from you; the earlier title comes back on exit.

An approval shows the whole command and the whole change. When they do not fit,
`up`/`down`, `page up`/`page down` or the wheel scroll them, and the dialog says
which lines are on screen.

`/activity` opens the bounded in-memory operator timeline retained for the
current session: turns, completed tool events, permission decisions, file
changes, plan updates, delegated-agent state, context compaction, warnings,
and failures. It is projected from the same durable runtime events used by
headless output and session recovery; opening it does not execute a tool,
contact a provider, or replay prior work. The UI retains at most the newest
500 projected entries, while the append-only session JSONL remains the durable
record. Press `f` to cycle only categories present, `/` to search, `n`/`N` to
move between matches, arrow/page keys to navigate, and `y` to copy the selected
failure ID (or the selected activity text when no failure ID exists).

The context rail appears beside the Chat transcript on its own at 146 columns,
is available under `alt+r` down to 116, and is unavailable below that. It takes
its columns out of the transcript, so replies, prompts, tool output, and
informational panels all wrap to the width that is left rather than running
underneath it. Hiding the rail with `alt+r` gives those columns back and the
transcript reflows to the full width.

The layout adapts to narrow terminals: below 44 columns the header shows only
the active tab, status content is truncated rather than wrapping into the
composer, and full-screen transcript/activity/diff views use the available
rows. The 80x24 layout is a supported baseline. Resizing preserves a manually scrolled
chat position, and new output does not pull you to the bottom: a mark in the
corner says that there is some. Press `end` to resume live follow.

### Steering a running turn

Type while the agent is working and press `enter`. The text is handed to the
running agent rather than held until the turn ends, so a turn heading the wrong
way can be corrected instead of waited out or cancelled with `esc`.

Guidance is delivered at the agent's next step — never inside an in-flight
provider call, an executing tool, or a pending approval. The transcript marks
it `YOU · STEERING` and says where it will land, so it is never mistaken for a
message the agent has already read.

Steering is a conversational instruction and **grants no permissions**. An
action that needed approval before your text arrived still needs it after.

At most 8 updates can wait at once and each is limited to 4096 characters;
beyond either limit Collomia refuses and leaves the draft in the composer
rather than dropping guidance you believe was delivered. If a turn ends before
queued guidance is delivered — most often because you cancelled it — the
guidance is discarded and reported, so it cannot resurface against unrelated
later work.

Slash commands still run locally while a turn is in flight; only the subset
that is safe mid-turn is accepted, and the rest stay in the composer.

Delegated agents are steered separately with `/agents steer` and `alt+a`.

### Thinking summaries

When a provider emits readable reasoning, the Chat tab shows it in a separate
**THINKING SUMMARY** block. The live preview shows the latest six wrapped lines;
finished summaries collapse to one row when the agent moves on to tools or an
answer.
Press `ctrl+o` to expand or collapse summaries and tool output together. The
control follows your configured `toggle_tool_output` binding.

The current `/transcript` view includes summaries for search and copy, separately
labelled from answers. Each contiguous summary retains up to 64 KiB of display
text; excess text is explicitly marked as truncated, including when copied.

Each response's thinking is kept with the answer it preceded, in the session
file, so resuming or reopening a session shows it again, collapsed above that
answer. The same applies when a provider falls back from streaming to a single
response. Retention is capped at 64 KiB per response, with the truncation
stated. Kept thinking is display text only. It is never sent back to a
provider.

This displays only text the provider actually sends, and never promises the
model's full internal reasoning.

**Claude.** Claude models that think by default (the 5.x family and Mythos
Preview) omit readable thinking unless asked, so Collomia asks for summarized
display on the Anthropic, Azure Foundry, and Bedrock routes. This changes what
is shown, not how much the model thinks or what it costs. Earlier Claude models
think only when asked, and Collomia does not ask them.

**Reasoning continuity.** On those same Claude routes, the model's signed
thinking is sent back verbatim after each tool call, so it continues its
reasoning instead of starting over. Four rules keep this safe:
- Thinking is replayed only to the endpoint or Bedrock region that issued it.
- While such a provider is selected, the live plan is recorded into the
  conversation once each time it changes, rather than re-sent on every
  request. This is because Anthropic rejects replayed thinking if anything
  before it changed.
- Compaction drops all replayed thinking, which the contract permits.
- If a provider ever refuses replayed thinking or the display request, Collomia
  retries that request without it, warns once, and stops trying for the
  session. The worst case is the earlier behavior, never a failed turn.

Other providers are unchanged: no Chat Completions or OpenAI-compatible route
carries reasoning state. `/models` reports effort, readable summaries, and
continuity as separate capabilities. An OpenAI Responses route with encrypted
reasoning is tracked as W2b3 in the [improvement plan](IMPROVEMENT_PLAN.md).

### Keyboard reference

| Key | Action |
| --- | --- |
| `enter` | Send the prompt or run the selected palette item. A draft that ends in a backslash, or that sits inside an unclosed ``` fence, gains a line instead of sending. While a turn is running, it steers the agent instead — see [Steering a running turn](#steering-a-running-turn). |
| `alt+enter` / `ctrl+j` | Insert a newline in the prompt. `ctrl+j` is a literal line feed and works in every terminal; `alt+enter` works everywhere except macOS Terminal.app's defaults. Terminals that speak the Kitty keyboard protocol or xterm's `modifyOtherKeys` also get `shift+enter` and `ctrl+enter`. |
| `alt+e` | Edit the current draft in `$EDITOR`, then return it to the composer. |
| `/` | Open/filter the slash-command palette. |
| `@` | Fuzzy-pick a workspace file or folder and insert its safely quoted path. |
| `up` / `down` | Move in palettes/pickers; at the first or last composer line, navigate the prompts of this session and, before them, those of earlier sessions in this folder. Multiline input retains normal cursor movement. |
| `tab` | Complete the selected command/palette value. |
| `ctrl+t` | Cycle Chat, Session, and Help. |
| `alt+s` | Open the saved-session picker without replacing the current draft. |
| `alt+a` | Inspect an active delegated agent, prepare steering guidance, or explicitly stop it without stopping siblings or the parent. |
| `ctrl+o` | Expand or collapse tool output, thinking summaries, and completion-check details. |
| `ctrl+y` | Open the full-screen transcript search/copy view. |
| `ctrl+d` | Open the interactive session diff viewer. |
| `alt+r` | Show or hide the context rail. It appears on its own at 146 columns and is unavailable below 116. |
| Mouse wheel / click | Scroll the transcript; click a tab to select it; click a status-bar badge to change that setting. See [Session controls](#session-controls). Set `options.mouse` to `false` to hand mouse handling back to the terminal. |
| drag | Select text and copy it on release. Double-click selects a word, triple-click a line; dragging past the top or bottom scrolls. |
| right-click, middle-click | Paste the clipboard into the prompt. It is never sent by itself. |
| `alt+m` | Give the mouse to the terminal, and press again to take it back. The status bar shows `SELECT` while it is released and `MOUSE` when it is captured against your configured setting. Shift-drag (option-drag in macOS Terminal and iTerm2) uses the terminal's own selection without this. |
| `shift`-drag / `option`-drag | Select text without releasing the mouse at all. Most terminals bypass mouse reporting while `shift` is held; macOS Terminal.app and iTerm2 use `option`. |
| `f` in Activity | Cycle the activity categories present in this session. |
| `/`, then `n` / `N` in Activity | Search activity and move between matches. |
| `y` in Activity | Copy the selected failure ID, or the activity text when no ID is present. |
| `r` in Session | Refresh the asynchronous Git workspace summary. |
| `page up` / `page down` | Scroll the transcript. |
| `home` / `end` | Jump to the top or bottom; `end` resumes live follow. While there is a draft they move within its line; `ctrl+home` and `ctrl+end` always scroll. |
| `esc` | Dismiss a palette/picker or cancel the active turn. |
| `ctrl+c` | Cancel the active turn; press again to quit. |

Typing `/` filters commands by prefix and substring. Known first arguments for
`/theme`, `/autonomy`, `/mode`, `/effort`, `/plan`, `/orchestrate`, `/model`, and `/agent` are
completed fuzzily. These menus remain beside the composer; approvals and
questions open as centered, theme-aware transient dialogs.

While a provider turn is running, the composer remains available for a small
local-control command lane: `/help`, `/status`, `/context`, `/tasks`, `/tools`,
`/config`, `/attachments`, `/transcript`, `/activity`, `/diff`, read-only
`/ps`, `/orchestrate status [node]`, `/orchestrate pause`, `/orchestrate
cancel`, and `/agents`
inspect/steer/stop. Free-form text and unavailable commands remain in the
composer as unsent drafts; they are not queued to the model or executed
concurrently. If the agent asks a question, Collomia preserves and restores
the draft around the question dialog.

The global actions in this table are configurable. The Help tab always shows
the effective bindings after defaults, user configuration, and project
configuration are merged. See [Terminal behavior and keybindings](#terminal-behavior-and-keybindings).

### Session controls

The status bar's badges are controls. With the mouse on, a click opens a menu
of the valid choices with the current one marked:

| Click | Changes |
| --- | --- |
| `✿ ▾` | Opens a menu of every control below, each with its current value |
| The `provider/model` badge | Provider and model |
| The autonomy badge (`ASK`, `WORKSPACE`, `AUTOPILOT`) | Autonomy |
| `WORK` | Task mode |
| `PLAN` | Plan mode |

Task mode, reasoning effort, plan mode and completion have no badge in their
default state, so reach them through `✿ ▾`. In a menu, click a row to choose
it, turn the wheel to move, and click anywhere outside to close it.

- `/controls` opens the same menu from the keyboard.
- Every choice runs the slash command you would have typed (`/model`,
  `/mode`, `/autonomy`, `/effort`, `/plan`, `/completion`), so the result,
  the confirmation line and any refusal are the same.
- Controls are refused while a turn is running, as those commands are.
- The effort menu lists the levels the current model accepts. A model whose
  levels are not published is offered every level.
- Sandbox, credential and publication protections are not in the menu.
- A badge dropped because the terminal is narrow is not clickable; `✿ ▾` is
  never dropped.

### Slash commands

| Command | Purpose |
| --- | --- |
| `/help` | Open the Help tab: slash commands and keybindings. |
| `/status` | Show workspace, provider/model, capabilities, health, context, plan, autonomy, and configuration/trust state. |
| `/model [provider[/model]]` | Pick or switch the model for this session. A bare provider selects its configured model. |
| `/model save` | Start new sessions with the model in use. |
| `/agent [name]` | Pick or switch a primary profile. `default` restores the ordinary primary; context and cumulative accounting are preserved. |
| `/mode [developer\|work]` | Pick or switch the task profile. The choice is persisted with the session and changes neither provider nor permissions. |
| `/completion [trust\|nudge\|strict\|auto]` | Pick or set who decides that a turn is finished, for this session. See [Who decides a turn is finished](COMPLETION.md#who-decides-a-turn-is-finished). |
| `/controls` | Open the [session controls](#session-controls) menu: model, task mode, autonomy, reasoning effort, plan mode, completion, and mouse. |
| `/providers [name\|save-ceiling]` (alias `/setup`) | Run provider setup inside the session. Add a provider, or open a configured one's menu to re-verify, make it the default, switch or add a model, edit its connection, temperature, or headers, rename it, or remove it. Changes are saved to your user configuration and applied to this session from the next turn, without a restart. `save-ceiling` saves an output ceiling a provider stated when it rejected `max_tokens`. Unavailable while a turn is running. |
| `/effort [level\|default\|reset]` | Show the reasoning effort the next request carries, which setting decided it, and the levels the model accepts; or change it for the rest of this session. `default` sends no effort, `reset` returns to configuration. A level the model is known not to accept is refused. Never written to configuration. See [Reasoning effort](#reasoning-effort). |
| `/models` | Inspect configured provider defaults, capabilities, constraints, and live catalog availability. |
| `/recovery` | Inspect durable obligations and checkpoint availability. Between turns, `acknowledge REASON` reconciles an uncertain action; `keep REASON` keeps files and discards prior checkpoints. Neither validates work nor grants permission. |
| `/context [task\|clear]` | `task` inspects retained notes and request previews; `clear` clears only notes between turns. Without arguments, show token usage, user-configured cost estimate, estimated active context, message counts, pinned plan state, summaries, retained-result storage, and context composition. |
| `/plan [on\|off]` | Toggle the read-only plan tool surface. |
| `/orchestrate [goal\|approve\|status [node]\|pause\|resume\|retry node\|extend\|integrate node\|verify\|waive reason\|reconcile\|discard node [confirm]\|done\|cancel]` | Propose, approve, inspect, cooperatively pause/resume, safely retry an eligible blocked node, grant an exhausted graph another bounded envelope, publish a verified candidate into your workspace, verify the combined result or waive it, observe what is left in each retained worktree, discard one you no longer want, release a graph that has finished (`done`, also spelled `release`), or cancel Orchestrated Goal. |
| `/tasks` | Show the structured plan. |
| `/autonomy [mode]` | Pick or set `ask`, `workspace`, or `autopilot`. |
| `/theme [name]` | Pick or switch themes for this process. |
| `/theme save` | Start new sessions with the theme in use. |
| `/skills` | Pick a skill and prefill a prompt that asks the agent to use it. |
| `/skills list` | List active and disabled skills. |
| `/agents` | Search and inspect current or persisted delegated tasks. |
| `/agents stop <id-or-name>` | Cancel one queued or active child without cancelling siblings or the parent. |
| `/agents steer <id> <guidance...>` | Queue bounded guidance for the child's next model boundary. It never answers an approval or grants permission. |
| `/agents verify <id>` | Detect and run the retained child worktree's standard build/lint/test suite sequentially. Every command receives its own ordinary `run_command` policy decision. |
| `/agents compare <id> <id> [id…]` | Compare two to six completed write candidates by conflicts, selectable hunks, fresh verification, evidence, and token usage without selecting or publishing one. |
| `/agents apply <id>` | Review files/hunks from a retained write worktree and integrate selected safe text changes after permission and drift checks. Run only while the parent is idle. An Orchestrated Goal candidate is refused here — the graph owns its node, attempt, and evidence; inspect it with `/orchestrate status` and manage its worktree with `/orchestrate reconcile` and `/orchestrate discard`. |
| `/prompt [workspace-file]` | Load a UTF-8 text file into the composer for review; omit the path for a fuzzy file picker. |
| `/attach [workspace-image]` | Attach a PNG, JPEG, GIF, or WebP to the pending prompt; omit the path for a fuzzy image picker. |
| `/attachments` | List images attached to the pending prompt. |
| `/detach <number\|all>` | Remove one or every pending image attachment. |
| `/mcp ...` | Browse/manage MCP servers, resources, and prompts. |
| `/tools` | List every tool currently registered. |
| `/review [ref] [instructions...]` | Review uncommitted changes or changes relative to a ref, with an optional focus. |
| `/verify [focus]` | Detect and run project verification commands, recording plan results. |
| `/diff` | Open the interactive session diff viewer. |
| `/copy` | Copy the last answer, as Markdown, to the clipboard. |
| `/transcript` | Open the complete raw transcript for search, navigation, and copy. |
| `/activity` | Search and category-filter the bounded event-derived session timeline; `y` copies a selected failure ID when present. |
| `/undo` | Revert the most recent tracked agent file change when the file has not diverged externally. |
| `/ps` | List background processes. |
| `/ps stop <id>` | Stop one background process and its descendants. |
| `/sessions` (alias `/resume`) | Fuzzy-pick and switch to another durable session in place. |
| `/rewind [turn]` | Branch safely from an earlier completed turn; omit the turn for a picker. The source conversation and workspace remain unchanged. |
| `/restore [turn]` | Branch the conversation and reverse the agent's tracked file changes back to an earlier completed turn. Refuses the whole operation, naming every file, if any changed outside Collomia. |
| `/restore integration [id [keep]]` | List integrations that were interrupted before recording an outcome, or put one back to the exact state recorded before it started. It restores rather than completes: a half-applied publication is never re-run. `keep` records that you inspected the workspace and are keeping it as it stands, changing no bytes. |
| `/retry` | Load the previous prompt into the composer for review. It does not submit the prompt or repeat tools. |
| `/new` | Start a new session while preserving the current one and its current task profile. |
| `/compact [focus]` | Summarize older active context while preserving the durable transcript. |
| `/config [all]` | Show what the configuration resolved to: layers in order, the effective safety stance, anything the containment clamp refused, and the layer that set each value. `all` lists every setting, including those no file mentions. Credential values are redacted. |
| `/clear` | Clear active conversation context. It does not delete the durable session file or reset cumulative token/cost accounting and budgets. |
| `/quit` or `/exit` | Exit. |

### Task profiles: Developer and Work

Task profile describes the outcome Collomia assumes and the evidence it seeks.
It is independent of provider/model selection, Plan/Execute state, Standard or
Orchestrated execution, and the `ask`/`workspace`/`autopilot` permission mode.

**Developer** is the default and the behavior existing sessions used before
task profiles were introduced. It assumes software or repository work,
prefers structured repository and Git tools, and expects proportionate
build/lint/test evidence after changes.

**Work** is for general-purpose tasks: research, analysis, automation,
knowledge retrieval, document authoring, external actions, direct Q&A, and
other outcomes where code may be an aid rather than the deliverable. It treats
the workspace as an ordinary governed folder and does not require or initialize
Git. Select it when starting or during a session:

```sh
collo work                                   # this folder
collo --mode work --cwd /path/to/work-folder
```

```text
/mode work
/status
```

#### Where Work can read

System administration reads `/etc` and log directories. Data work pulls from
`~/Downloads`. Neither lives in one folder, so in Work a read does not stop at
the workspace:

```jsonc
"permissions": {
  "work_reach": "anywhere"   // anywhere | workspace
}
```

- **What reads without asking.** `read_file`, `list_files`, `search_files`,
  `view_image` and `validate_artifact` on any path, and a shell command that
  only prints and names a path outside the workspace: `cat /etc/hosts`,
  `ls -la ~/Downloads`, `grep -rn error /var/log/app`,
  `tail -100 /var/log/system.log`. This holds in `ask`, `workspace` and
  `autopilot`.
- **What still asks.** A credential store: an SSH or GPG key, a cloud token
  file, a `.env`, a `.pem`. The list is the one under
  [credential protection](#credential-files), and `protect_credentials:
  "deny"` refuses instead of asking.
- **Searches skip credential files.** `search_files` started outside the
  workspace does not open them, and says how many it left out.
- **Commands that print contents stay out of folders that hold a store.**
  `grep -r token ~` and `rg secret ~/.config` ask, because the folder contains
  `~/.ssh` or a token cache. `ls ~` and `find ~ -name '*.pdf'` do not, because
  they print names. `grep -r error ~/Documents` does not ask.
- **Forms the check cannot read ask.** A path behind `--flag=`, a wildcard in
  a path given to a program that prints contents (`cat ~/Downloads/*.csv`), a
  variable (`$HOME`), or another user's home (`~bob`).
- **Only file-reading programs.** `git -C /other/repo status` still asks: a
  repository's configuration can name a program to run.
- **Writes ask, once per folder.** See
  [Where Work can write](#where-work-can-write).
- **Rules still apply.** A `deny` or `prompt` rule with a `path` is checked
  first. While any rule asks or denies by path, the shell-command half is
  withheld, as [read-only commands](#commands-that-only-read) are.
- **It follows the sandbox.** If `sandbox_allow_read_outside_workspace` is
  `false`, Work stays in its folder whatever this says.
- **Not Developer.** Developer reads its workspace, as before.
- **To turn it off** set `"work_reach": "workspace"`. The `hardened` preset
  does, and a project file can turn it off but not on.

What it does not protect against: a symlink outside the workspace that points
at a credential file is followed, and a secret kept in a file with an
ordinary name is read like any other file. `collo audit` shows every outside
read with the source `outside-read`.

#### Where Work can write

Work writes its own folder as before. Two other places are new:

- **A scratch directory for the session**, under `~/.collomia/scratch/`.
  Helper scripts and intermediate files go there, so a folder such as your
  home directory is not left with a `.collomia-tmp/` in it. The file tools
  and sandboxed commands can write it without asking. It is removed when the
  session ends if nothing was put in it. Otherwise it stays, and is removed
  once nothing in it has been written for 30 days. Do not keep anything you
  want there.
- **A folder you allow.** `write_file`, `edit_file` and `apply_patch` given a
  path outside the workspace ask, in every autonomy mode including
  `autopilot`. The dialog's `G` answer reads `writes under <folder>` and
  allows that folder for the rest of the session:
  - the file tools write beneath it as they write the workspace, so `ask`
    still asks about each write and `workspace` and `autopilot` do not;
  - sandboxed commands can write there too;
  - `/security` lists it under "may write".

  The folder has to exist already. Collomia creates missing folders inside
  the workspace, but not outside it: a write into a missing outside folder
  fails with "no such file or directory". Create the folder first.
- **What is never offered as a folder.** Your home directory itself, a
  filesystem root, and any folder that holds a credential store, such as
  `~/.ssh` or `~/.config`. A write there can be approved once, and is asked
  about again next time.
- **Credential files still ask**, inside an allowed folder too.
- **Commands do not ask for a folder.** A sandboxed command that writes
  outside the workspace fails until the folder has been allowed through a
  file tool. The Work prompt tells the model so.

A grant lasts until the session ends. To allow a folder permanently, name it
in `permissions.sandbox_writable_roots` for commands, or set
`allow_outside_workspace` for the file tools.

Start Work in whatever folder you are in with `collo work`, which is
`collo --mode work`. A folder with no `.collomia.json` needs no `collo init`
and no `collo trust`.

#### What the model is told with each message

Every message you send carries a short block the model reads and you do not
see:

```text
<context>
date: Sunday 2026-12-20 15:42 PST
folder: /Users/you/reports
platform: darwin/arm64, shell zsh
autonomy: workspace (writes in the workspace go ahead; other commands ask)
sandbox: on (a command can write only the workspace, temporary and scratch directories, and folders the user allowed)
</context>
```

- A model does not know today's date, and the autonomy level and sandbox
  state change what a sensible next step is.
- It is saved with the message, so a resumed session sends the same text and
  the date in it is the date the message was sent.
- When Collomia itself is running on a machine you reached over SSH, the
  block adds a `host:` line saying so, so "this machine" is not mistaken for
  your own computer. A local session does not send its host name.
- It applies to Developer and Work. It is left out under
  `options.completion: "strict"` and for delegated agents.

#### Work's tools

Work leaves out the tools that only make sense for software in a repository:
`git_status`, `git_diff`, `git_log`, `git_blame`, `git_commit`, `git_branch`,
`diagnostics`, `find_definition`, `find_references`, `format_file`,
`detect_verification` and `search_symbols`. In a folder that is a repository,
`git status` through `run_command` still works and still runs without a
prompt. An [agent profile](#agent-profiles) that names one of them in `tools`
keeps it.

The choice is append-only session metadata. Resume and `/sessions` restore the
saved profile; `/new` inherits the current one; sessions created by older
versions load as Developer. `/mode developer` changes only the task profile—
conversation, usage, provider, model, plan state, autonomy, permissions,
sandboxing, hooks, audit, and trust remain intact.

Work matches evidence to the outcome. A task-specific `run_command` check with
`verification.paths` and a purpose, or `validate_artifact` for structural/content
checks, supplies path- and SHA-256-bound evidence after the final write.
Use either method; no duplicate generic check is required. See
[Evidence-based completion](COMPLETION.md) for examples and exact limits.
Work completion rechecks those final bytes and path identity, including shell
and external edits. For file-producing tasks, `update_plan.artifacts` may list
`{"path":"report.md","role":"deliverable"}` and
`{"path":"helper.sh","role":"scratch"}`. Declared deliverables need current
receipts; scratch files are excluded from deliverable acceptance. Keep the
declarations in subsequent complete plan updates. A validation note or unscoped
test command cannot waive a missing declared output or a stale receipt.
Analysis should retain identified inputs and reproducible calculations;
research should identify consulted sources and separate fact from inference;
external actions should retain a receipt/identifier and safely read back the
result where possible. An ambiguous mutating action is inspected or handed to
the user rather than blindly retried. Direct Q&A with no mutation or unresolved
tool error completes without a synthetic plan or verification step.

Artifact validation proves only the structure/content it actually inspected,
not factual correctness, source quality, accessibility, visual polish, or
fitness for a human decision. When no meaningful machine check applies,
Work's `validation_note` states what was checked and what remains subjective;
the UI labels it model-authored rather than runtime proof. See the complete
[Work mode contract](WORK_MODE.md).

The initial Work profile uses Standard execution. `/orchestrate` is refused in
Work, and Work does not start write-capable delegates, because those mechanisms
currently depend on Git state tokens and isolated Git worktrees. Read-only
delegates work in any folder and can run
[commands that only read](#sub-agents). Switch to
Developer or use a separate session for those workflows.

### Orchestrated Goal

Orchestrated Goal is Collomia's opt-in TUI workflow for **evidence-gated durable
execution**. The model proposes and interprets a bounded dependency graph; the
runtime owns readiness, attempts, evidence freshness, recovery treatment,
aggregate bounds, and the terminal outcome. End-to-end graphs keep one serial
primary lane and can use at most two automatic governed workers for
independently ready approved `read_only` nodes; this graph shape is supported.
As a separate candidate-only shape, the workflow can produce one bounded wave
of verified retained terminal candidates for narrowly scoped `isolated_write`
nodes; that writer shape remains experimental and is identified at approval.
The shared TUI command family still uses an experimental marker where the two
shapes cannot be presented separately. Standard mode remains the default.

#### When to use it, and when not to

Orchestrated Goal **will never become the default**. It is an optional mode you
select for specific work, and Standard mode is what runs otherwise. So the
useful question is not whether it is better in general — it is when it is
better, and the answer below is measured rather than asserted. Every case names
the evaluation that produced it, and a test fails if any of those evaluations
stops existing.

**Reach for it when:**

- **The work splits into parts that touch different files.** Two writers only
  run at once when their declared scopes are disjoint, so this is the condition
  every other benefit depends on.
  (`TestOrchestratedGoalComparativeWriterWaveEvaluation`)
- **The change is risky, or a broken workspace would be expensive.** The same
  non-compiling change leaves Standard mode's workspace changed and no longer
  building; in a candidate wave your repository is untouched and the failure is
  reported against the candidate. This is the mode's strongest case.
  (`TestOrchestratedGoalComparativeFailureContainmentEvaluation`)
- **You want nothing to reach your files until you have looked.** A wave stops
  at `awaiting_review` with the parent byte-for-byte unchanged; publication is
  a separate explicit act.
  (`TestOrchestratedGoalComparativeWriterWaveEvaluation`)
- **Several substantive independent investigations can overlap.** Two read
  nodes that each take real time run as one wave instead of two, halving the
  critical path for roughly twice the tokens. Work too short to overlap gains
  nothing, because overlap is the entire benefit.
  (`TestOrchestratedGoalComparativeReadFanoutEvaluation`)
- **Interruption is likely.** Cancelling mid-run leaves Standard mode's
  half-finished change in your repository; a cancelled wave leaves your
  repository untouched with its in-flight candidates retained and attributable.
  An edit you make while a writer runs is detected rather than silently built
  upon. (`TestOrchestratedGoalComparativeCancellationEvaluation`,
  `TestOrchestratedGoalComparativeParentDriftEvaluation`)

**Do not reach for it when:**

- **The steps touch the same files.** Nodes sharing a write scope can never run
  together, so the wave pays every cost for none of its benefit and needs a
  full review cycle per node — work Standard mode does in one pass. This is the
  clearest case against it.
  (`TestOrchestratedGoalComparativeSameScopeSerialEvaluation`)
- **Your test suite is slow and the work will probably succeed.** A wave runs
  the repository's detected verification set once per candidate worktree and
  again over the combined result: three rounds against one. The candidate
  rounds run concurrently, so the elapsed penalty is nearer twice than three
  times, but the compute is three times either way and it scales with your
  suite, not with the size of the change.
  (`TestOrchestratedGoalComparativeWriterWaveEvaluation`)
- **You need the work in your repository when the run ends.** A wave finishes
  at `awaiting_review` having changed nothing. Reaching the state Standard mode
  ends in takes an integration per candidate and a combined verification you
  ask for.
  (`TestOrchestratedGoalComparativeWriterWaveEvaluation`)

The short version: it buys containment and a review boundary, and it pays for
them in repeated verification and in steps you have to take yourself. That is a
good trade when a change might be wrong and a bad one when it probably is not.

A complete trial looks like this:

```text
/orchestrate Build the requested feature, update its documentation, and verify it
/orchestrate status
/orchestrate approve
/orchestrate status
/orchestrate status 2
/orchestrate pause
/orchestrate resume
/orchestrate done
```

The first command enters read-only proposal mode. Collomia asks the model for a
new structured plan whose steps are all pending, have valid dependencies, and
each state at least one concrete acceptance criterion. Each step also declares
`execution: primary`, `execution: read_only`, or `execution: isolated_write`.
The proposal prompt prefers one to three substantive outcome nodes for a
scoped change and four to six only for a broad goal; twelve is a hard maximum,
not a target. Serial file/layer changes that share a scope and verification
surface should be one coherent node; distinct
dependency, permission, write-scope, isolation, or recovery boundaries remain
separate. Within a node, related operations should be batched. After its final
successful verifier, the model must return a tool-free completion proposal
instead of beginning work assigned to a later node.
Inspection performed to design the proposal is grounding and should not become
a graph node merely to repeat it. Use a pending `read_only` node only when
fresh post-approval investigation is itself an explicit dependency.
Use `read_only` only for bounded repository investigation that needs no file
change or command. End-to-end build/change goals should use `primary` for all
implementation nodes. `isolated_write` is currently only for an explicitly
requested candidate-only preview: it may follow `read_only` prerequisites but
cannot coexist with `primary`, each writer needs narrow repository-relative
`write_paths`, and every writer must be a terminal leaf because retained
candidates cannot unlock dependents before reviewed integration. Omitted
execution is treated conservatively as serial `primary`. No implementation
tool is available during this turn. Inspect the proposal with `/orchestrate
status`; an ordinary plan that existed before the command, a restored plan, or
a plan without acceptance criteria cannot be approved.

`/orchestrate approve` is the explicit per-session opt-in. It converts that
fresh proposal into durable runtime graph state and starts primary-agent
execution. The graph, rather than a final-sounding model message, owns node
readiness, attempts, failure state, evidence freshness, and terminal outcome.
Model-authored proposal statuses and evidence are never imported as those
facts: even if the planning model labels a step `done` or `in_progress`,
approval initializes every runtime node pending, clears that evidence, and
creates no attempt until scheduling selects the node.
Every real tool action still passes through the ordinary permission,
publication, sandbox, cancellation, and budget controls. Writes require fresh
verification before the graph can finish.

The evidence gate depends on the kind of work. An automatic read needs a
non-empty bounded result, at least one successful read tool result, and the
same Git workspace token as its durable claim when one was recorded. After a
potential mutation, the runtime requires a recognized successful verification
command tied to the current Git token and mutation generation; a successful
structured write must also have changed that token. A model-authored “tests
passed” statement, an earlier test result, a no-op write, or a success-masked
command is not proof. Later workspace drift invalidates accepted evidence
conservatively.

A passing recognized verifier returns an explicit node-boundary receipt. If
the running node's criteria are satisfied, the next response must be tool-free
so the runtime can assess and accept it; the model must not begin another node
until the pinned graph marks that node running. After a non-final node is
accepted, Collomia replaces the active model context with a compact
runtime-authored handoff. The next node therefore receives the authoritative
graph and acceptance notice without repeatedly resending the previous node's
tool loop. Bounded accepted dependency summaries remain in the pinned graph
for later synthesis. This handoff makes no provider request and does not remove anything
from the durable transcript.

Run verification as the direct command whose exit status should become proof.
Leading environment assignments, virtual-environment executable paths, and
direct Python module invocation are recognized, so commands such as
`UV_CACHE_DIR=.uv-cache uv run pytest -v`, `.venv/bin/pytest -v`, and
`.venv/bin/python -m pytest -v` can qualify. Literal `cd` into an existing workspace subdirectory followed by `&&` and a
final literal `2>&1` preserve the verifier's exit status and can qualify.
Outside or unresolved directory targets cannot establish workspace evidence.
Pipes, semicolons, `||`, and other status-masking composition remain ineligible.
Suggested direct retries retain directory/environment setup and quoted
arguments; Collo omits a suggestion when it cannot preserve that context safely.
If a successful command looks like verification but is ineligible, its tool
result says why and shows the direct form to run; for example,
`pytest -v 2>&1; echo "$?"` is rejected and suggests `pytest -v`.

The command also has to be a check Collomia recognizes. The table covers the
conventional build, lint, type, and test entry points of the ecosystems
Collomia meets, including Node's own: `node --test` and a script in a
conventional test location, such as `node tests/smoke.js` or
`node app.test.js`. Recognition is by entry point rather than by interpreter,
so `node index.js` and `node -e "..."` are not verification — an arbitrary
script is not something a project can be said to check itself with.

No table covers every ecosystem, so a passing command may still be declined.
When that happens while a node is waiting on verification, the tool result says
so plainly — naming the command, and either this project's detected
verification commands or, if the project has no recognized manifest, that
declaring a test entry point is what would make the check bindable. If the node
runs out of remediation budget anyway, its blocker names the declined command
rather than reporting that no verification exists.

After the runtime names a completion gap, remediation is deliberately narrow.
The agent receives four provider responses to produce concrete repair or
gate-changing evidence. A real workspace mutation, a novel machine-observed
verification failure, or evidence that closes the exact gate renews that short
window. This lets the agent react to a useful failure—for example, adding a
focused smoke test when the detected verifier reports that no tests exist—and
then run the verifier directly against current workspace state. Different
command spellings, an identical failure against unchanged files, and unrelated
reads remain visible in evidence but do not renew the lease. If the gate still
does not advance, the node stops `blocked` with the exact reason instead of
spending the entire graph budget.

When up to two independent `read_only` nodes are ready, the runtime—not the
model—claims them in stable proposal order and runs them through the existing
read-only delegated-agent boundary. These workers share the workspace for
inspection, inherit equal-or-tighter permissions, and appear in the Session
agent tree, but cannot write files, run commands, update the plan, delegate
again, or control the graph. (A read-only delegate the model starts itself in
Standard execution can run commands that only read; a worker the graph
dispatches cannot.) Their bounded summary becomes node evidence only
when a successful tool result was recorded and the Git workspace token still
matches the durable claim. Both workers finish before the primary lane moves
on. Primary-only graphs create no child; dependency-serial `read_only` work
never has more than one worker active and gains no parallelism.

For an explicitly candidate-only proposal, when one or two pairwise-disjoint
`isolated_write` nodes are dependency-ready,
the runtime may claim one candidate wave in stable proposal order. The parent
Git workspace must be clean and unchanged across state checks, and every child
is created from the same exact commit. `/orchestrate approve` performs this
preflight before creating durable execution state. If the workspace has
staged, unstaged, or untracked files, approval names the observed paths and
keeps the proposal awaiting approval instead of silently omitting those bytes
or creating an immediately blocked graph. Commit or otherwise reconcile that
work, then run `/orchestrate approve` again.

Before writer dispatch, Collomia asks for the ordinary `delegate` write
permission and runs configured hooks. Each writer stays in a separate retained
`collomia/…` worktree, inherits equal-or-tighter permissions, cannot delegate
or control the graph, and is checked against its declared `write_paths`.
Afterward Collomia redetects the repository's standard verification commands
inside the child worktree and applies the ordinary `run_command` permission and
hooks to each one. All commands must pass against one unchanged child-state
token, the base and parent tokens must still match, and every changed path must
remain in scope.

A passing writer is a candidate, not completed parent work. `/orchestrate
status <node-id>` shows its retained worktree, branch, base, changed files, and
verification state. The graph stops `awaiting_review`, dependents remain
closed, and the parent workspace is unchanged. Use the displayed worktree and
the Session agent view to inspect the result. Collomia never selects or
publishes a candidate automatically: only the user-only `/orchestrate integrate
<node-id>` command can move the whole verified candidate into the parent, and
the node remains unfinished until combined-workspace verification or a
user-authored waiver is recorded.

Every publication into your workspace — graph candidate or ordinary delegate —
now records what it replaced before it changes the first byte. That record
holds each target file's prior content, mode, and whether it existed at all,
and it is marked applied or reverted when the publication finishes. If the
process stops partway, the missing outcome is the evidence: Collomia says so at
startup and in `/restore integration`, names the files, and restores the
recorded prior state only if you ask. It will not finish a half-applied
integration, because repeating a mutation whose effect nobody observed is
exactly the replay it refuses everywhere else. Very large files are named as
unrestorable rather than silently dropped, so you always know what you have to
reconcile by hand.

An interruption like that never resolves itself, and Collomia cannot end it by
looking: a file matching its recorded prior bytes may never have been written,
or may have been written and edited back. Only you can say which, so both of
your answers are recordable. `/restore integration <id>` puts the prior bytes
back. `/restore integration <id> keep` records that you inspected the workspace
and are keeping what was published, and changes nothing on disk. Until you
choose one, no Orchestrated Goal integration, combined verification, or waiver
will proceed — each of those is a claim about the combined workspace, and a
workspace that may hold some of a candidate's files and not others is not a
state any of them can honestly be made about.

`/orchestrate integrate <node-id>` is the one path that publishes a candidate
into your workspace. It applies the whole candidate — never a subset, because
the child's verification covered its entire tree — under the pre-integration
checkpoint, through ordinary integration permission, and only when you ask for
it by node. If any file conflicts with a change you made since, the whole
integration is refused rather than half-applied.

Afterwards the node reads `integrated`, not `done`, and the graph reports
`awaiting_verification`. That is deliberate: the child's tests passed in its
own isolated worktree, which says nothing about the combined workspace they
have now been merged into. Every previously accepted node is marked stale for
the same reason. The node's own text names the checkpoint that can undo the publication.

`/orchestrate verify` is what completes it. It runs the checks this repository
conventionally uses against the merged workspace, through the same
`run_command` permission you would get by typing them, and completes the
integrated nodes only when every one passes against a workspace that did not
change while they were running. If anything fails, the node stays `integrated`
and unfinished — which is the whole reason for the separate state, because a
candidate can apply cleanly, pass its own tests, and still break a package it
never touched.

Where no meaningful automated check applies, `/orchestrate waive <reason>`
completes the node on your written judgement instead. It needs a specific
reason, and it is recorded as a user-authored waiver rather than as
verification in the node's text, in the evidence, and in the command output.
It finishes a node exactly as verification does, so the record saying which one
happened is the only thing keeping them apart.

`/agents apply` will not publish one either. A graph candidate is an ordinary
delegate's retained worktree as far as that surface is concerned, so it can be
reviewed there, but publishing it would change your workspace while the node
still said reviewed integration was required and no combined-workspace
verification had run. Both operator and primary-agent publication are refused
for graph candidates because `/orchestrate integrate` is the single graph-owned
publication path and couples publication to its durable checkpoint and later
combined verification. Reviewing, `/agents verify`, and the `/orchestrate
reconcile` and `/orchestrate discard` worktree controls all remain available.

### Reconciling retained worktrees

Every worktree Collomia creates is recorded against the node and attempt that
caused it, the moment Git creates it — so a cancelled wave, an exhausted
budget, or a session that simply stopped still leaves you a list rather than a
mystery directory. But a recorded path is a memory, not an observation. These
trees live under your system temp directory, so by the time you come back one
may have been swept by the operating system, removed by hand, or be sitting
there full of unreviewed work.

`/orchestrate reconcile` looks at each one and records what it found:

| Disposition | What it means | What to do |
| --- | --- | --- |
| `present` | Registered with Git and still holding changes. | Review it, or discard it with `confirm`. |
| `empty` | Registered and intact, but nothing changed in it. | Safe to discard; nothing is lost. |
| `missing` | The directory is gone. | Nothing to do. Discard clears the leftover branch. |
| `orphaned` | The directory exists, but Git no longer registers it. | Inspect and remove it yourself. |
| `base_unreachable` | Intact, but the commit it branched from is gone from the parent. | Its changes cannot be diffed against the claim; inspect by hand. |
| `discarded` | You asked Collomia to remove it, and it did. | Nothing. The record of what was removed stays. |

Until you run it, `/orchestrate status` says `unreconciled` rather than
implying the path is current.

`/orchestrate discard <node-id>` removes a tree you no longer want. It is
deliberately awkward in three ways, because it deletes work nothing has
reviewed:

- it refuses a tree you have not reconciled, so you decide against contents
  rather than a path;
- a tree still holding changes needs `/orchestrate discard <node-id> confirm`,
  after the changed-file count has been shown to you; and
- an `orphaned` directory is refused outright. Removing it would be a
  recursive delete of a path rather than a Git operation, and that is yours to
  perform.

The model cannot run either command, and no autonomy mode reaches them.
Archiving a terminal graph also waits until its trees have been observed —
archiving ends the session's pointer to them, and the graph is the only thing
that knows they exist. Observing is all that is required; a reconciled tree
full of changes archives fine.

The initial automatic-read allowance is visible in `/orchestrate status`: at
most two concurrent workers, eight starts, 64,000 read tokens, and fifteen
minutes of actual read-worker execution. Overlapping workers count once;
primary work, user review, pauses and process downtime do not consume this read
wall allowance. Each child initially receives up to five minutes and eight
iterations, and each node starts with a two-attempt allowance. Explicit user
extensions add worker and attempt resources as well as aggregate resources.
Ready primary work runs before unrelated read investigations, keeping research
close to its consumer and avoiding immediate invalidation by a scaffold edit. Provider,
profile, scheduler, permission, and cancellation limits can be tighter. The
graph records why it delegated and the worker identity, usage, evidence,
retry, and terminal state.

The whole graph has a user-owned aggregate envelope: 96 provider iterations,
1,000,000 charged tokens, $5 estimated cost when
every token-bearing contribution has configured pricing, and 30 minutes of
active execution after approval. Each is yours to set through
`options.orchestration_*`, and only an implausible value is refused. The
resolved limits are stored with the graph and cannot be widened by repository
content, instructions, skills, hooks, or the model — none of those is you.
Reaching an exact limit prevents another provider or
scheduler admission; a response that crosses one records its usage and ends
the graph `budget_exhausted`, keeping every accepted node and retained
candidate for `/orchestrate extend`. Automatic workers inherit a share of the
remaining allowance, while tighter primary/profile/read limits continue to
win. Older saved graphs retain the ceiling stored when they were created; an
upgrade never silently grants an in-progress graph more budget. If pricing is
incomplete, Collomia says cost is unavailable and relies on
the token, iteration, and active-wall limits—it does not pretend the dollar
ceiling was observed.

`options.max_iterations` counts provider/model response cycles, not individual
tool calls: one response may contain several tool calls. In both Standard mode
and Orchestrated Goal it is a consecutive no-progress lease. A novel successful
tool result, plan revision, fresh verification, or resolution of a recoverable
failure renews the lease; repeating equivalent evidence does not. Standard
mode also has an independent `max_turn_iterations` ceiling (256 by default),
so productive work is not cut off at cycle 24 but cannot run forever. Use
`--max-turns 500` at startup or `/limits 500` while running. `/limits 500 30`
also changes the no-progress lease; `--max-no-progress 30` does so at startup.
Overrides last until profile switch or restart. Continue a budget-paused task
with another message. See [the full contract](COMPLETION.md#long-tasks-and-provider-interruptions). Token and estimated-cost budgets remain
the tighter controls when configured. Orchestrated Goal instead uses its
configured whole-graph iteration ceiling as the outer limit across proposal,
primary attempts, compaction, and automatic workers.

Potentially mutating and external actions still receive a durable write-ahead
generation before they run. That is the recovery record used to prevent replay
after an interrupted side effect. Evidence freshness separately follows the
machine-observed Git workspace token: if a completed process, command, or
network smoke check leaves that token unchanged, earlier verification remains
current; if it changes or cannot be observed, fresh verification is required.
A successful recognized direct verification command returns an explicit
receipt in the tool result. Direct `python -m pytest`, virtual-environment
Python module forms, and `uv run python -m pytest` are recognized; shell
composition that can mask the verifier's exit status is still rejected with a
safe direct-command suggestion.

The same status panel shows durable aggregate model work. The primary lane
includes the explicit proposal call plus later serial execution; automatic
reads and automatic isolated writers have their own lanes. Each reports provider iterations and input/output
tokens, and the total shows both elapsed time from the start of `/orchestrate`
and active post-approval execution time. Cost
appears only when every token-bearing contribution had user-configured
pricing; otherwise the panel says `cost unavailable` rather than implying the
work was free. Failed provider requests still count as iterations even when
they report no tokens. A reached pause, terminal transition, or process
boundary freezes active time; explicit resume restarts it, so user review,
paused time, and downtime do not consume the active allowance. These counters
are measurement, not authority, and do not replace tighter existing bounds.

After approval, Collomia performs one provider-accounted compaction before the
first graph node executes when enough proposal history exists. During later
execution it also compacts proactively when the estimated prompt for one call
would consume at least one-eighth of the graph's remaining cumulative token
allowance. This trigger is independent of the ordinary 80%-of-context-window
trigger: a 17,000-token prompt may fit easily in a 500,000-token context window
while repeated calls still consume a one-million-token graph allowance. The
Session tab and `/context` therefore show the per-request prompt/window and the
whole-graph cumulative usage together. Compaction requests consume and record
tokens like every other provider call.

Accepted-node handoffs are different from those model-authored summaries:
they are deterministic runtime state transitions, cost no provider iteration
or tokens, and replace the entire prior node context for the next request. The
append-only session still retains every original message, tool result, graph
snapshot, and the handoff marker.

Use `/orchestrate status [node]` at any time to inspect the graph or one node,
including dependencies, acceptance criteria, attempts, failures, commands,
evidence, and the graph's configured bounds. `/tasks` and the Session/context-rail
views project the active graph rather than showing a stale logical plan.
After approval, whole-plan replacement and model-directed delegation tools are
not part of the primary tool surface; the runtime owns graph transitions and
automatic claims. Collomia enforces that tool set again before decoding or
executing a call, so a model's remembered `update_plan` or `delegate` call is
blocked rather than allowed to cross the runtime authority boundary.
`/orchestrate pause` is also available in the limited command lane while a turn
is running. It durably prevents new graph scheduling, lets the current
provider/tool/worker iteration finish, and then records a safe paused boundary;
it does not pretend to suspend an operating-system process. The status bar
shows `GOAL… · EXP` while the boundary is pending and `GOAL ‖ · EXP` once it
is reached. `/orchestrate resume` clears only pause state and starts the next
turn, so an in-process active attempt, its evidence, and its bounds remain
intact. `/orchestrate cancel` remains the immediate whole-graph stop.
During an unapproved proposal, `/orchestrate cancel` returns to the mode that
was active before the proposal. `/plan off` is also an explicit escape: it
cancels the proposal and returns directly to execution mode. Neither command
approves the plan or runs an implementation tool.

### Ending a goal that has finished

A graph that reaches a terminal state stays attached, because a finished goal
is still the thing `/orchestrate status`, `/tasks`, and the context rail are
describing, and none of that should vanish the moment the last node passes.
Attached also means the graph still owns this session's scheduling, so the
session has to be told the goal is over before it will take ordinary prompts
again. That is what releasing does.

`/orchestrate done` (or `/orchestrate release`) releases a graph that has
already stopped and returns the session to Standard mode. It is not a
cancellation and destroys nothing: the transcript, evidence, and every graph
snapshot remain in the session log, and no workspace file or retained worktree
is touched. Afterwards you can send ordinary prompts or start another goal with
`/orchestrate <goal>`.

You usually will not need to type it. When a goal has finished with nothing
left to run — a `done` graph, or one you cancelled yourself — the next ordinary
prompt you send releases it and then runs, and Collomia says so both at the end
of the turn and when the release happens. Sending a new `/orchestrate <goal>`
also releases a terminal graph on its own.

Releasing is deliberately narrower than cancelling, because the two answer
different questions:

- A **running** graph refuses to be released. Holding it at a safe boundary is
  `/orchestrate pause`; ending it in flight is `/orchestrate cancel`.
- A **blocked** or **budget-exhausted** graph still has a recovery command —
  `/orchestrate retry <node-id>` and `/orchestrate extend` — so an ordinary
  prompt will not release it out from under you. `/orchestrate done` still
  will, once you have decided not to recover it.
- An **awaiting-review** or **awaiting-verification** graph has not finished:
  it stopped to ask you something. Release refuses and points at
  `/orchestrate integrate`, `/orchestrate verify`, or `/orchestrate waive`.
  Abandoning that decision, and the retained candidates with it, is still
  spelled `/orchestrate cancel`.
- A graph that is the only record of a retained worktree nobody has looked at
  refuses to be released until `/orchestrate reconcile` has observed it, exactly
  as archiving always has.

For continuity, `/orchestrate cancel` on a graph that is already terminal still
releases it rather than reporting an error.

If a graph ends `blocked`, `/orchestrate retry <node-id>` creates a new attempt
only when that node has attempt budget remaining and no non-replayable action
is unresolved. That explicit retry action can also reattach a saved blocked
graph after the exact conversation is reopened, without first running
`/orchestrate resume`. The blocked attempt and its evidence remain inspectable.
Retry fails closed after attempt exhaustion or when an interrupted mutation
may already have happened; it never converts model prose into proof or repeats
an ambiguous side effect. There is no node-cancel command because every
current node is required—cancelling one would be equivalent to cancelling the
graph.

Every bound on an approved graph is a speed bump, not a wall. If one is
reached, the graph stops with `budget_exhausted`, keeps every accepted node and
retained candidate, and waits for you: `/orchestrate extend` grants another
envelope of the same size and continues. There is no limit on how often you may
decide to continue, and the count of grants is recorded in the graph. An
extension is not a resume — each unfinished node starts a new attempt, so it
rereads whatever state it needs rather than assuming the earlier context, and a
budget-stopped node receives more attempts even if its original attempt allowance
was spent. Read starts/tokens/wall and writer starts also receive another
original allowance; per-worker iteration/time caps grow with the grant, subject
to the remaining aggregate allowance and tighter profile limits. Spent usage
never resets, accepted nodes stay accepted, and existing attempts are not replayed.
An ambiguous action still requires reconciliation. Retained writer work must
be reviewed or explicitly discarded before another writer attempt can replace
it; adding budget is not permission to abandon that work.

Size the envelope up front in configuration when you know a job is large:

```json
{
  "options": {
    "orchestration_max_iterations": 300,
    "orchestration_max_tokens": 5000000,
    "orchestration_max_cost_usd": 25,
    "orchestration_max_active_wall_seconds": 7200
  }
}
```

Omit a field, or set it to zero, to keep its default (96 iterations, 1,000,000
tokens, $5, 1800 seconds). Only implausible values are refused. These are your
settings: a repository file, skill, hook, or model response cannot widen the
envelope, and none of this affects the permission, verification, write-scope,
or publication decisions, which are safety gates rather than resource bounds.

The envelope charges prompt tokens the provider had to read anew plus
everything generated. Tokens served from the provider's cache are reported in
`/orchestrate status` but not charged, because a long node resends its whole
prompt each iteration and charging that would measure conversation length
rather than work done.

A saved graph is visible but deliberately inert after reopening a session;
`/orchestrate resume` reattaches a nonterminal graph and clears a saved pause
only as part of that explicit action. For a terminal blocked graph, an explicit
`/orchestrate retry <node-id>` may reattach and safely reopen that node in one
step. Neither command runs merely because persisted bytes exist, preventing
project or session content from silently opting the user back in.

Resume is mutation-safe and reproduces a multi-worker schedule exactly: the
same nodes are selected in the same stable order, interrupted attempts are
closed rather than resumed in place, and the spent envelope carries across so
restarted work is charged again. An interrupted replay-safe read may be
recomputed only as a fresh bounded attempt. An interrupted isolated writer
blocks for inspection and cannot use safe retry, because its retained worktree
may already have changed. A potentially mutating or external parent action is
durably marked before it starts; if its outcome is ambiguous after interruption,
the graph blocks for reconciliation and never automatically repeats it.
`/orchestrate reconcile` reports what remains in a writer worktree, while an
unresolved parent-publication checkpoint blocks further integration,
verification, and waiver until the user restores the old bytes or records that
the published state is being kept.

An active graph prevents session switching and rewind. After it reaches
`done`, `blocked`, `cancelled`, or `budget_exhausted`, return the session to
Standard mode with `/orchestrate done` — or, for a `done` or `cancelled` graph,
simply by sending your next prompt — and start another wave in the same session
with `/orchestrate <new-goal>` whenever you want one. Collomia durably tombstones
the old graph as the resumable graph and detaches its controls while retaining
all old snapshots, evidence, and transcript records. The same behavior applies
to a terminal saved graph after reopening the session; a nonterminal saved
graph still requires explicit resume or cancellation. This workflow has no
configuration switch, repository-controlled opt-in, headless flag, or
per-node/branch cancellation. A verification waiver exists only as the
explicit user command `/orchestrate waive <reason>`; the model, repository,
skills, and hooks cannot grant one.
Controlled credential-free comparisons support the current narrow fan-out
decision: substantive independent repository-fact and cross-layer source/test
investigations produced the same grounded result faster than Standard and
primary-only graph runs, while their extra iterations and tokens stayed
visible. This is not a claim that orchestration is always faster or cheaper.
Automatic candidate selection and integration remain intentionally absent;
publication is a user decision. Exact multi-worker recovery and reviewed
whole-candidate integration are implemented.

### Workspace paths and prompt files

Typing `@` at a word boundary opens one fuzzy picker containing workspace
files and folders. Selecting a path inserts it into the prompt; paths with
spaces or quotes are quoted automatically, and folders end in `/`. This is a
reference for the model, not an eager attachment: the agent reads only the
files it needs through normal workspace tools, with their output bounds and
permission policy.

`/prompt` is for a text file whose contents should become the prompt itself.
With no argument it opens a file picker. With an argument it accepts a
workspace-relative or absolute-within-workspace path, including the common
forms pasted by terminals:

```text
/prompt prompts/review.md
/prompt "prompt files/release review.md"
/prompt prompt\ files/release\ review.md
/prompt file:///workspace/prompt%20files/release%20review.md
```

You can also type `/prompt ` and drag a workspace file into a terminal that
pastes dropped paths. Collomia resolves symlinks and refuses paths outside the
active workspace. It reads only regular UTF-8 text files, refuses terminal
control characters, strips an optional UTF-8 byte-order mark, and caps input
at 256 KiB. The composer receives a
source header plus the file contents; review or edit both before pressing
enter. For a larger source file, mention it with `@` and let the agent inspect
bounded portions instead.

### Image attachments

Use `/attach` when the model should receive an image itself rather than a text
reference to a workspace path:

```text
/attach screenshots/failure.png
/attach "design references/dialog state.webp"
/attach file:///workspace/screenshots/failure.png
```

With no path, `/attach` opens a fuzzy picker containing PNG, JPEG, GIF, and
WebP files. You can also type `/attach ` and drag an image into terminals that
paste the dropped path. Paths are parsed directly—no shell evaluates them—and
may be quoted or use backslash-escaped spaces. Images must resolve to regular
files inside the active workspace; symlink escapes and outside paths are
refused.

### The containment mark in the status bar

The autonomy badge always carries a containment mark, so the answer to "what
is protecting me right now?" is on screen rather than several commands away:

| Mark | Meaning |
| --- | --- |
| `ASK ⛨` | OS containment is configured for commands. |
| `ASK ⛉` | No OS sandbox — `sandbox: off` or the `frictionless` preset. |
| `ASK ⛨!` | Containment was requested but the platform applied less than was asked for. Run `collo doctor`. |

When the stance is not the ordinary one — `hardened`, `frictionless`, a
degraded sandbox — a second badge spells it out, but only when the terminal is
wide enough that it does not push the run controls off the bar. The mark
itself is never dropped, and the Session tab always carries the full detail.

The status bar shows an `images N` badge while a prompt has pending images.
Run `/attachments` to review their names, types, and sizes, `/detach 2` to
remove one, or `/detach all` to remove them all. Pending images follow the
unsent draft when you switch sessions inside the running TUI. Like the text
draft, an unsent selection is not durable across application restarts.

Collomia accepts at most four images per prompt, 5 MiB per image, and 24 MiB
of retained images per session. The selected file is inspected when attached,
then reopened through a workspace-rooted handle and copied into owner-only
session storage only after the prompt is sent and its `user_prompt` hook
accepts the turn. A path or symlink swap cannot redirect that final read
outside the workspace, and a hook-blocked prompt leaves no attachment blob. The
session record stores a random reference, media type, size, and SHA-256 digest
rather than base64 bytes; Collomia rechecks size, type, and digest before every
provider request. Fork copies the attachments, rewind copies only references
reachable from retained turns, and session deletion removes them.

Image capability is adapter- and model-dependent. OpenAI/compatible Chat
Completions, Azure OpenAI/Foundry OpenAI, Anthropic/Foundry Claude, Bedrock
ConverseStream, and Responses/Mantle adapters encode user images, but their
capability remains `partial` because a selected model or compatible gateway
may still be text-only. A known text-only adapter is rejected before network
I/O; a partial endpoint can return its normal provider error. GIF and WebP are
accepted by Collomia, though individual models may support a smaller format
set. Audio, video, PDFs, SVG, raw clipboard image protocols, and image
generation are not part of this workflow.

Provider-reported usage replaces Collomia's approximation after a request.
Until then, `/context` visibly reserves roughly 1,000 tokens per image; actual
image token accounting varies by provider, model, resolution, and detail mode.

### Approval dialogs

Writes, commands, outside-workspace paths, MCP calls, and other privileged
actions prompt according to the active policy. The dialog shows the tool,
summary, reason, normalized resources, and a colored diff when available.

| Key | Approval action |
| --- | --- |
| `y` or `enter` | Allow once. |
| `a` | Allow and auto-approve this exact tool for the remainder of the process. Not offered for a posture-gated prompt, where it would not satisfy the posture. |
| `g` | Allow and remember exactly the reach shown — these executables, these endpoints, or every tool of this MCP server — for the remainder of the process. Offered only when something is safely grantable. |
| `e` | Edit the command, then run the edited one. Offered for `run_command`. |
| `n` or `esc` | Deny. |
| `t` | Deny, and say what to do instead. |
| `h` | For a `write_file` proposal with at least two hunks, enter hunk review. |

`t` and `e` turn the button row into a one-line editor. `enter` sends it and
`esc` returns to the buttons without deciding anything.

- **Deny, say why (`t`).** What you type goes back to the model as the result
  of the refused call ("Tool denied by the user, who said: …"), so the turn
  continues in the direction you gave it. A plain `n` only tells the model it
  was refused, and it then guesses why.
- **Edit (`e`).** The editor starts with the proposed command. The command
  you send is what runs, and the model is told first that it was edited and
  what ran.
  - Typing the command is the approval for it, so it does not ask a second
    time, even for something that would have prompted.
  - It is still checked. A command classified as catastrophic, one matched by
    a `deny` rule, and one refused by `protect_credentials` or `publication`
    set to `deny` are refused as they would be from the model.
  - An edit is a one-time answer: it records no "always" and no session
    grant.
  - The activity log shows two entries: the proposed command as not run, and
    the edited one with source `interactive-edit`.

In hunk review, `up`/`down` or `j`/`k` navigate, `space` includes/excludes the
current hunk, `a` includes all, `enter` applies selected hunks, and `esc`
returns to the whole-file approval. Hunk selection currently applies only to
`write_file`; `edit_file` and atomic multi-file `apply_patch` remain file-level.

Question dialogs let the agent or an MCP server pause a tool call for typed
input. Review the question and any enumerated choices. Escape declines instead
of inventing an answer.

### Transcript search and copy

Drag over any text in the chat to copy it. What reaches the clipboard is the
text as it was written: the frame around a panel, the bar beside tool output
and the line breaks the window added are left out. On your own machine the
system clipboard is used. Over SSH the terminal is asked to copy instead (OSC
52, up to 100 KiB), which some terminals ignore or need switched on; there,
paste with your terminal's own key, because Collomia cannot read the clipboard
of the machine in front of you.

Press `ctrl+y` (or run `/transcript`) to open a full-screen,
selection-friendly view of every user message, assistant response, tool
call/result, error, and informational panel in the current TUI transcript. It
uses raw Markdown and the full retained tool-result block rather than the
collapsed Chat rendering.

| Transcript key | Action |
| --- | --- |
| `[` / `]` or left/right | Select the previous/next transcript block. |
| up/down or `j`/`k` | Scroll one line. |
| configured page/top/bottom keys | Scroll a page or jump to an edge. |
| `/` | Enter a case-insensitive search; `enter` runs it. |
| `n` / `N` | Move to the next/previous matching block. |
| `y` | Copy the selected block's content. |
| `Y` | Copy the complete transcript. |
| `esc` or `q` | Return to Chat. |

Copy uses the standard OSC 52 terminal clipboard sequence and is capped at 100
KiB. It requires no platform helper, but the hosting terminal may disable
clipboard writes or ask for confirmation; terminals do not acknowledge the
request. In tmux 3.3+, enable `allow-passthrough` when OSC 52 does not reach the
outer terminal. If clipboard integration is unavailable, start with
`--no-alt-screen` and use normal terminal selection/scrollback instead.

### Interactive diff review

`/diff` or `ctrl+d` opens a full-screen browser over files changed by the agent
in this session. It is a read-only review surface: approving or selectively
applying a pending write still happens through the permission dialog and its
existing `h` hunk-review action, so the diff viewer cannot bypass policy,
auditing, change tracking, or undo.

The viewer starts side-by-side at 108 columns or wider and uses unified diff at
narrower widths. A resize below that threshold switches safely to unified
mode. Unchanged regions are folded with three context lines by default.

| Diff key | Action |
| --- | --- |
| `[` / `]` or left/right | Previous/next changed file. |
| `n` / `N` | Next/previous change hunk. |
| up/down or `j`/`k` | Scroll one line. |
| configured page/top/bottom keys | Scroll a page or jump to an edge. |
| `u` | Use unified view. |
| `s` | Use side-by-side view when at least 108 columns are available. |
| `f` | Fold/unfold unchanged regions. |
| `e` | Open the current file at the selected hunk in the configured external editor. |
| `esc` or `q` | Close the viewer. |

Headers show the relative file path, file position, additions/deletions, and
active layout. Both layouts use theme-aware addition/deletion colors; unified
view shows hunk headers, while side-by-side view shows old/new line numbers.

#### External editor handoff

The `e` action suspends the terminal UI, runs an editor directly without a
shell, and restores Collomia when that process exits. It refuses any target
whose resolved path is outside the active workspace. The diff is read again on
return, so changes made in the editor appear immediately; if the editor restores
the file to its original state, the empty review closes normally.

Configure an editor under `options`. `{file}`, `{line}`, and `{column}` are
replaced in individual arguments. When no argument contains `{file}`, Collomia
appends the absolute file path:

```json
{
  "options": {
    "editor": {
      "command": "code",
      "args": ["--wait", "--goto", "{file}:{line}:{column}"]
    }
  }
}
```

For a terminal editor:

```json
{
  "options": {
    "editor": {
      "command": "nvim",
      "args": ["+{line}", "{file}"]
    }
  }
}
```

When `options.editor.command` is omitted, Collomia tries `VISUAL`, then
`EDITOR`, as a whitespace-separated executable and argument list. Shell
operators are not interpreted. Use the JSON argument form for executable paths
or arguments containing spaces. GUI editor commands that return immediately
also return immediately to Collomia; add the editor's wait flag when you want
the TUI to remain suspended until the file is closed.

### Terminal behavior and keybindings

Collomia uses the alternate screen by default, leaving the terminal exactly as
it was when the TUI exits. To retain the final frame in native scrollback:

```sh
collo --no-alt-screen
```

Persist the preference, or force the default for one invocation with
`--alt-screen`:

```json
{
  "options": {
    "alternate_screen": false
  }
}
```

Animations also remain enabled by default. To replace the decorative working
spinner with a static marker:

```json
{
  "options": {
    "reduced_motion": true
  }
}
```

This setting affects only decorative progress motion. The composer remains
editable, the busy-safe slash-command lane remains available, and cancellation,
approvals, questions, and agent controls behave exactly as they do with the
animated indicator.

An approval, a question, or another dialog dims the screen behind it — colour
is dropped rather than blended, so syntax highlighting, diff greens and reds,
and status accents stop competing with the decision in front of them. To keep
the background at full colour instead, which is usually what a documentation
screenshot wants:

```json
{
  "options": {
    "dim_background": false
  }
}
```

The cleared gutter around a dialog is unaffected, so the modal is still
separated from the content it covers rather than sitting against mid-word
transcript fragments.

Global navigation keys can be remapped by action. Each omitted action inherits
its earlier/default binding, so a project may override just one user binding.
Supported values are `ctrl+letter`, `alt+letter`, `f1` through `f12`, `pgup`,
`pgdown`, `home`, and `end`. Duplicate global bindings fail configuration
validation. Approval `y`/`a`/`g`/`e`/`n`/`t`, question `enter`/`esc`, and keys shown inside
transcript/diff modes remain fixed so safety decisions and modal help stay
unambiguous.

```json
{
  "options": {
    "keybindings": {
      "agent_control": "alt+a",
      "next_tab": "alt+t",
      "toggle_mouse": "alt+m",
      "toggle_tool_output": "ctrl+o",
      "transcript_view": "ctrl+y",
      "diff_view": "ctrl+d",
      "session_picker": "alt+s",
      "context_rail": "alt+r",
      "compose_editor": "alt+e",
      "page_up": "pgup",
      "page_down": "pgdown",
      "scroll_top": "home",
      "scroll_bottom": "end"
    }
  }
}
```

Validate changes with `collo config validate --strict`, then inspect the Help
tab for the effective bindings.

### Shell completion

`collo completion` generates completion without requiring a shell plugin. For
the current shell session:

```sh
source <(collo completion bash)   # Bash
source <(collo completion zsh)    # Zsh
collo completion fish | source    # Fish
```

For persistent installation, save the generated script in the shell's normal
completion directory:

```sh
# Bash (make sure ~/.local/share/bash-completion/completions is loaded).
mkdir -p ~/.local/share/bash-completion/completions
collo completion bash > ~/.local/share/bash-completion/completions/collo

# Zsh: put this directory in fpath before compinit.
mkdir -p ~/.zfunc
collo completion zsh > ~/.zfunc/_collo

# Fish automatically loads this location.
mkdir -p ~/.config/fish/completions
collo completion fish > ~/.config/fish/completions/collo.fish
```

PowerShell:

```powershell
$Completion = Join-Path $HOME '.collomia\collo-completion.ps1'
collo completion powershell | Set-Content $Completion
. $Completion
# Add the preceding dot-source line to $PROFILE to load it in future shells.
```

### Themes and color

Available themes:

```text
collomia                 synthwave               outrun
blade-runner-2049        chaos-theory            cyberpunk-2077-blue
cyberpunk-2077-violet    catppuccin-mocha        gruvbox-dark
rose-pine-moon           kanagawa-wave           matrix
monokai                  dracula                 nord
tokyo-night              fredhutch-dark          fredhutch-light
collomia-light           plain
```

With no theme configured, Collomia starts with `collomia`, or with
`collomia-light` when the terminal reports a light background. `/theme save`
keeps the one in use, which writes this:

```json
{
  "options": {
    "theme": "chaos-theory"
  }
}
```

`plain` avoids color and uses borders, bold, and reverse video. Setting the
standard `NO_COLOR` environment variable forces `plain`, overriding config.

Color themes send OSC 11 so a capable terminal adopts a matching background;
Collomia restores the terminal default on exit. iTerm2, Ghostty, Kitty,
WezTerm, Alacritty, and Windows Terminal support it. Other terminals can ignore
it safely. For tmux 3.3+, enable passthrough when background switching is
desired:

```tmux
set -g allow-passthrough on
```

### Notifications

Approval prompts, questions, and turns lasting more than ten seconds can get
your attention with a bell and terminal desktop notification:

```json
{
  "options": {
    "notifications": "on"
  }
}
```

- `on`: terminal bell plus OSC 9 notification.
- `bell`: bell only.
- `off`: silent.

Notification visibility depends on the terminal and operating-system settings.
Unsupported terminals ignore OSC 9.

## Headless and automated use

### One-shot runs

Pass a prompt as arguments:

```sh
collo run "Explain the dependency graph"
```

Or pipe up to 4 MiB of prompt text on stdin:

```sh
git diff | collo run --plan "Review this patch"
```

Headless mode has no approval UI. Any action whose policy result is `prompt`
fails. Use planning mode for inspection, a narrowly scoped allow rule for a
known command/tool, or explicit autopilot when you genuinely intend writes and
execution:

```sh
collo run --plan "Inspect the repository and propose a plan"
collo run --autopilot "Fix the failing tests and verify the result"
collo run --mode work --autopilot "Create and validate status.md"
```

An uninspectable command runs in autopilot when the OS sandbox will confine
it. Where the sandbox is off or unavailable, or `unanalyzed_commands` is
`prompt`, it still requires interactive approval and so fails headlessly.

### Quality evaluations

`collo eval list` lists the balanced coding/Work suite without model calls.
`collo eval run --live --provider NAME --output NEW_DIRECTORY` runs controlled
Standard-mode trials with explicit budgets, independent checks, and local
scorecards. `report`, `review`, and `compare` inspect results, record your
acceptance decision, and compare builds with matching model settings and limits.
See [Quality evaluations](QUALITY_EVALUATIONS.md) for a two-task smoke test,
repeated baseline, result schema, and interpretation limits. Live baseline and
W5 acceptance are separate from the offline test suite.

### JSONL event stream

`--jsonl` emits one schema-versioned JSON object per line on stdout:

```sh
collo run --jsonl --plan "Summarize the architecture" | jq .
```

The complete, integration-focused contract—including every field, stable exit
codes, failure classifications, ephemeral semantics, Bash/PowerShell pipeline
patterns, and compatibility rules—is in the [automation guide](AUTOMATION.md).
Print the exact schema embedded in your installed binary with:

```sh
collo schema events
```

Current one-shot runs emit these kinds as applicable:

```text
turn.start             text.delta             reasoning.delta
tool.call.delta        tool.start             tool.output
tool.result            permission.decision    usage
context.compaction     warning                error
turn.end               run.result
```

Schema v1 also reserves `session.start`, `permission.request`, `file.change`,
`plan.update`, `goal.graph.update`, and `delegate.update` kinds for consumers
that share the event model. `goal.graph.update` is now written to durable
session activity by the explicitly approved, TUI-only Orchestrated Goal
preview. Standard mode and headless commands remain unchanged, and there is no
configuration or automation activation surface. Do not assume reserved kinds
appear in every current CLI stream.

`tool.call.delta.arguments_delta` may be incomplete JSON while streaming.
Collomia does not execute it until the provider completes and the adapter
validates the final tool call.

The last line is always `run.result`:

```json
{
  "schema": 1,
  "kind": "run.result",
  "result": {
    "status": "ok",
    "mode": "work",
    "outcome": "done",
    "answer": "...",
    "session_id": "20260719-120000-a1b2c3",
    "changed_files": ["main.go"],
    "duration_ms": 8412
  },
  "usage": {
    "input_tokens": 5210,
    "output_tokens": 644
  }
}
```

`status` is `ok`, `error`, or `cancelled`. The additive `outcome` field is
`done`, `blocked`, `needs_verification`, `cancelled`, or `budget_exhausted`,
separating goal progress from the established process-status contract. Schema
v1 also carries optional
structured `failure`, `partial`, and `refused` fields. Error results make
`collo` exit non-zero after writing the final record. Exit codes are 0 for
success, 1 for execution/provider/blocked/budget failure, 2 for
usage/configuration failure, and 130 for cancellation. In shell pipelines,
enable `pipefail` if the pipeline's exit code must reflect Collomia rather than
the final parser:

```sh
set -o pipefail
collo run --jsonl --autopilot "Run tests" | tee run.jsonl | jq .
```

Retrieve only the final verdict from a saved stream:

```sh
tail -n 1 run.jsonl | jq '.result, .usage'
```

Failed and cancelled runs also carry one opaque correlation value at the event
level (`failure_id`) and inside `result.failure.id`. The same ID is shown by the
TUI and written to debug logs. It identifies one occurrence, not a category:
reproducing the same problem generates a new ID. The ID contains no prompt,
path, provider, session, or credential data and should not be parsed beyond
matching it across diagnostics.

Provider-originated error events include a `provider` object with kind, HTTP
status, retryability, retry delay, operation, and request ID when available.
Secret redaction is applied before lines leave the process.

Use `collo run --ephemeral` for a one-shot run that must not create or append a
durable conversation session. It cannot be combined with `--resume` or
`--continue`. Ephemeral runs still make permitted workspace changes and retain
the normal audit ledger; `--debug` still writes its explicitly requested log.
Combine `--ephemeral` with `--plan` when the task should also be read-only.

### Offline trace validation and replay

Validate a saved, completed headless stream before using it for support or
regression analysis:

```sh
collo replay --check run.jsonl
```

Render the same stream as a readable transcript, or read it from stdin:

```sh
collo replay run.jsonl
cat run.jsonl | collo replay -
```

Replay is observational. It does not load global or project configuration,
open a workspace session, connect to a provider or MCP server, or execute any
recorded tool. It requires exactly one terminal `run.result` as the final
event, validates known schema-v1 payloads plus turn/tool/result consistency,
and reports malformed records with their JSONL line number. Additive fields
are accepted; unsupported schema versions and event kinds are rejected rather
than guessed at.

Human rendering removes terminal control characters, keeps identifiers on one
line, visibly frames untrusted payload text, normalizes Windows line endings,
caps an individual rendered payload at 64 Ki characters, and applies
best-effort common-secret redaction. Normal `collo run --jsonl` output was
already scrubbed using configured secrets as well, but replay does not load
configuration and therefore cannot recognize arbitrary custom credentials in
an imported file. Inspect any trace before sharing it.

This command is for completed headless run streams, not the differently shaped
session-store or audit-ledger JSONL files. Full validation rules, exit behavior,
and limitations are documented in the [automation guide](AUTOMATION.md#validating-and-replaying-saved-traces).

### CI and scheduled automation examples

The [automation guide](AUTOMATION.md#complete-automation-examples) includes two
copy-ready, defensive examples:

- a GitHub Actions pull-request review that installs Collomia, runs a
  read-only ephemeral agent, preserves stdout/stderr separately, validates the
  final `run.result`, and fails CI on errors, partial work, or denied actions;
- a weekly cron maintenance report that defines the minimal cron environment,
  loads provider credentials from a mode-0600 file, retains JSONL and stderr,
  and writes the final answer and execution metadata to Markdown.

Both use `--plan` because unattended examples should not modify a checkout by
default. A CI job may deliberately use `--autopilot` in a disposable checkout,
but must still use narrow permission rules and retain the resulting diff for
human review. `--ephemeral` suppresses conversation persistence only; it does
not roll back changes or suppress the audit ledger.

### Code review

Review uncommitted changes:

```sh
collo review -
collo review - "Focus on concurrency and cancellation"
```

Review changes relative to a ref:

```sh
collo review main "Look for backward compatibility problems"
```

The review workflow instructs the agent to use read-only Git/file tools and
report findings by severity with exact paths and lines. Add `--plan` when you
want the tool surface itself restricted to planning/read-only tools:

```sh
collo review --plan main "Focus on security"
```

### Verification

`collo verify` detects commands from repository files, adds each command as a
plan step, runs it, and records the exact outcome. Because execution normally
prompts, headless verification needs an applicable allow rule/tool grant or an
explicit mode that auto-allows commands:

```sh
collo verify --autopilot
collo verify --autopilot "Only unit tests and lint"
```

Review detected commands and your permission configuration before using
autopilot in automation.

### Useful command-line reference

```text
collo [flags] [initial prompt]       interactive TUI
collo --web [flags] [initial prompt] browser-hosted local TUI
collo run [flags] <prompt>           one-shot/headless run
collo init [--with-reference]        create project config
collo init --global [--with-reference]
collo config show|validate|reference
collo trust [--status|--revoke]
collo doctor [--strict]
collo capabilities [--markdown]
collo support bundle [--output path] [--include-logs]
collo policy check <command...>
collo auth list|status|set|rm|import
collo review [ref] [instructions...]
collo verify [focus]
collo sessions list|show|fork|rewind|rename|archive|unarchive|delete
collo skills list|show|new|install|update|remove|enable|disable
collo mcp list|show|add|remove|enable|disable|test
collo completion bash|zsh|fish|powershell
collo schema events|config|eval
collo replay [--check] <trace|->
collo version
```

Common flags:

```text
--cwd <path>                         workspace
--provider <name>                    configured provider alias
--model <id>                         model/deployment override
--agent <name>                       named primary-agent profile
--mode developer|work               task profile; default developer, persisted per session
--completion-policy trust|nudge|strict|auto  who decides a turn is finished; default auto
--autonomy ask|workspace|autopilot   permission policy override
--autopilot                          shorthand for autopilot
--workspace                          shorthand for workspace mode
--plan                               read-only plan tool surface
--resume <id>                        resume a saved session
--continue                           resume the most recently updated session
--web                                local browser terminal
--web-port <0..65535>                loopback port; 0/random by default
--no-open                            print web URL without opening a browser
--alt-screen                         force the alternate-screen TUI
--no-alt-screen                      retain the final TUI frame in scrollback
--jsonl                              JSONL output for `run`
--ephemeral                          skip durable session storage for `run`
--check                              validate and summarize a `replay` trace
--output <path>                      support-bundle archive path
--include-logs                       include bounded, redacted logs in a support bundle
--debug                              redacted debug log
--strict                             strict config/doctor validation
--global                             user scope for init/new/install/update
--with-reference                     write adjacent JSONC reference on init
--yes                                confirm destructive session/skill actions
```

## Tools and coding workflows

The model sees JSON Schema definitions for tools allowed by the current mode.
`/tools` reports the complete registered registry; `options.disabled_tools`,
planning mode, sub-agent restrictions, and the absence of an interactive
question broker can make the model-visible subset smaller.

### Built-in tools

Every tool's description is sent with every request, so a tool that has nothing
to act on yet is left out until it does: the process tools until a process has
been started, the session-history and note tools until the conversation is long
or has been summarized, and the Git tools outside a repository. Under `trust`
and `nudge`, `inspect_environment` and the Git tools that only read are offered
in planning mode, where commands are not; elsewhere the model uses commands for
the same thing. A tool that is left out still runs if the model calls it.

Reads, searches and web fetches that the model asks for together run at the
same time, up to six, when none of them needs approval and no `tool_start` hook
is configured. Their results are still given in order, and nothing that writes
or runs a command is started early.

A result over `max_tool_output_bytes` shows its beginning and its end, with a
note between them that says how to read the rest.

| Tool | Purpose and important bounds |
| --- | --- |
| `read_file` | Text with line numbers; defaults to 400 lines, maximum 5,000; the 1 MiB content cap applies per page, with additional EOF/next-offset metadata. Offsets can reach beyond the first MiB. A returned line must fit within the page; oversized lines have explicit skip guidance. |
| `list_files` | Directory tree including hidden source files; skips VCS metadata, dependency trees, build output, caches, virtual environments, and session data; depth 1-8; maximum 5,000 entries, with a note when there are more. |
| `search_files` | Go-regular-expression search with a path and a `file_glob` such as `*.go`, `src/**/*.ts` or `*.{ts,tsx}`; default 200 matches, maximum 1,000. The result says when it stopped early, and when it left out large files (over 64 MB), generated folders, credential files or links that lead out of the workspace. |
| `write_file` | Create/replace text with rooted, same-directory atomic publication, diff preview, change tracking, hunk review, and undo support. |
| `edit_file` | Replace one exact unique fragment with rooted atomic publication; refuses missing or ambiguous matches and says where the nearest one is. Windows line endings are matched and kept. |
| `apply_patch` | Validate related create/update/delete operations before applying them through rooted atomic replacement and safe deletion, with rollback on a later publish failure. |
| `validate_artifact` | Validate a non-empty completed file after its final write, record its SHA-256 digest, and parse bounded text/Markdown/JSON/CSV/XLSX/DOCX/PPTX/PDF structure. HTML and common source extensions use UTF-8 text checks, not parsing or execution. Exact required text is supported where content is inspectable. The receipt does not prove factual or visual quality. |
| `run_command` | Shell command in workspace; default timeout 120 seconds, maximum 1,800; bounded/live output; optional PTY on Unix or pseudoconsole on Windows 10 1809 and later. |
| `git_status` | Read-only branch/ahead/behind/change status. |
| `git_diff` | Read-only unstaged/staged/ref diff or stat, optionally one path. |
| `git_log` | Read-only recent history, default 20 and maximum 100 commits. |
| `git_blame` | Read-only attribution, optionally line-bounded. |
| `git_commit` | Commit exactly the files named in `paths` and nothing else, via `git commit -- <paths>`: unrelated working-tree changes stay uncommitted and anything the user staged by hand stays staged. `paths` is required. Declaring the paths is what lets the approval prompt preview the real change and `protect_credentials` see a credential file entering history. Never pushes. |
| `git_branch` | Create a branch at the current commit and switch to it, leaving the working tree untouched. Refuses an existing branch, because checking one out changes files outside Collomia's tracking and would stop `/restore` from reversing earlier turns. |
| `inspect_environment` | Locate 1–16 executable names on Collo's inherited PATH without executing them; available in planning and read-only workers. Discovery does not prove versions, compatibility or sandbox access. |
| `detect_verification` | Detect real build/lint/test commands from project files. |
| `run_in_user_terminal` | Hand one command to you to run in your own terminal, outside the sandbox; always asks. Interactive sessions on macOS and Linux only. See [Steps that need your password](#steps-that-need-your-password). |
| `start_process` | Start a session-lifetime background command under command safety/sandbox policy. |
| `list_processes` | List background process IDs, command, status, and uptime. |
| `process_output` | Read how the process started and its most recent output, 64 KiB in all, optionally the last N lines. |
| `read_tool_result` | Page a bounded range from an oversized result retained by the active durable session; never reruns the source tool. |
| `stop_process` | Stop one background process and its process group. |
| `send_input` | Send a line to the standard input of a background process started with `stdin: true`, to answer a question it asked. |
| `search_symbols` | Incremental definition search for Go, Python, JS/TS, and Rust. |
| `diagnostics` | Run a configured/auto-detected language server over up to 20 same-language files. |
| `find_definition` | Resolve where a symbol is defined, using the language server's own type information. |
| `find_references` | List where a symbol is used, excluding same-named symbols in other scopes. |
| `format_file` | Format one file with the project's language server; an ordinary tracked, undoable write. |
| `web_search` | Search the public web through DuckDuckGo; no API key or configuration. Default 5 results, maximum 15. |
| `web_fetch` | Fetch one http(s) URL as readable text, markdown, or raw. Public internet only; 5 MiB response cap. |
| `update_plan` | Maintain a structured plan persisted with the session; terminal steps require evidence/reasons, dependencies are validated, and `resolved_failures` can bind controller-named failed calls to exact recovery receipts or matching skipped/blocked steps. Developer's `verification_note` and Work's `validation_note` are explicitly model-authored disclosures for cases with no meaningful machine check. |
| `load_skill` | Load a relevant skill's full manifest and bundle map on demand. |
| `delegate` | Run bounded parallel sub-agent tasks; omitted inside sub-agents. |
| `ask_user` | Pause for a typed answer; interactive TUI only. |
| `list_mcp_resources` / `read_mcp_resource` | Browse/read negotiated MCP resources when MCP is connected. |
| `mcp_<server>_<tool>` | Dynamically registered MCP tool. |

`options.max_tool_output_bytes` caps the preview returned directly to the
agent even when a tool has a larger internal display cap. During a durable
session, an oversized returned string includes an opaque reference that
`read_tool_result` can inspect in bounded ranges; in ephemeral mode it uses an
ordinary truncation marker. In either case, omitted output is not evidence
that an unseen operation succeeded—narrow the request or inspect the reference.

### Evidence-gated completion

This section describes `options.completion: "strict"`. By default the model
decides when a turn is finished (`trust` for Work, `nudge` for Developer) and
none of the gating below applies; see
[Who decides a turn is finished](COMPLETION.md#who-decides-a-turn-is-finished).

`update_plan` progress updates merge by step ID. Omitted steps, acceptance
criteria and other fields remain in the plan; existing steps may supply just
their ID and changed fields. New steps still require a title and status. To
start a new task or intentionally restructure/remove steps, the agent sends
`replace: true` with a complete plan. Invalid updates leave the prior plan intact.
This does not change runtime-owned Orchestrated Goal revisions or readiness.

Before accepting an answer or executing its proposed tool calls, Collomia checks
the provider's machine-reported terminal state. Output/context-limit truncation
receives at most two automatic continuation requests per turn, asking for a
smaller next step. Each request consumes ordinary iteration/token/cost budgets;
five usable responses in a row restore the allowance. Partial text and reported
usage are retained; rejected tool calls are neither executed nor saved as pending
calls. Prior tool effects remain in the workspace. No model setting is raised.
Persistent truncation displays **Paused at model response limit**, with a
`budget_exhausted` result. Continue with a normal prompt in Standard execution,
or `/orchestrate extend` for an approved graph. If it persists, change the model
or response settings; increasing context alone does not fix an output limit.

Refusal/filtering, incomplete/failed responses, and explicit unrecognized stop
states do not receive this continuation. A refused response also sets
`run.result.refused`; rejected responses never produce successful `done` results.
Token/cost budget exhaustion retains precedence when its budget is exceeded.

An incomplete compaction summary cannot replace the original context. Known
stream endings are checked by adapters; compatible endpoints that omit a stop
reason but return a nonempty completed payload retain their legacy behavior.
Refusal is detected from provider fields, not guessed from answer prose.

In primary execution mode, a model response with no tool calls is a proposed
finish, not automatically a completed turn. Collomia checks the proposal
against structured state it can observe:

- An active plan cannot still contain `pending` or `in_progress` steps.
- `done` steps require evidence; `blocked` and `skipped` steps require a reason
  in the same `evidence` field. Dependencies must be known and acyclic, and a
  step cannot be active or done before its dependencies are done or skipped.
- In Developer, a relevant project change needs current verification. A
  direct, conventional build/lint/test command can establish this, or a
  scoped task-specific command or appropriate artifact check can cover the
  changed files. For eligible work without meaningful automated checks, the
  plan must carry a specific `verification_note` explaining why no meaningful
  automated check applies. The note is model-authored disclosure, not
  machine-observed proof.
- In both modes, a final `validate_artifact` receipt or successful
  `run_command.verification` check clears the stale-write gate only
  for the exact changed artifact paths it covers. Neither method requires a
  duplicate check through the other tool. Disposable `.collomia-tmp/` helpers
  and declared scratch files are excluded from independent completion checks.
  Analysis, research, and external
  actions record their calculations, sources, receipts, or read-back in plan
  evidence; a fresh `validation_note` covers a genuinely subjective remainder
  without pretending to be runtime proof. If other tracked paths remain, the
  completion notice names a bounded, sorted, workspace-relative list of those
  paths and omits artifacts whose current receipts were accepted. A mutation
  that did not report paths remains a separate explicit unknown-path gap.
- A successful retry of the same tool operation clears
  its failed operation automatically, without a plan update solely for recovery.
  JSON object key order and spacing do not matter; different paths, commands,
  or other arguments are different operations. Default/explicit arguments and
  alternative path spellings are conservatively distinct, except equivalent
  native artifact checks. Command timeout and verification metadata changes do not change executed-operation
  identity. Successful corrected calls also recover native argument/preflight rejections
  of the same tool; permission and hook denials remain separate. An executed native file-edit failure also recovers after a successful
  native edit/replacement covers all its paths and fresh verification passes.
  Unrelated successes, permission denials, and opaque external effects do not
  qualify. See [automatic recovery](COMPLETION.md#recovery-without-unnecessary-bookkeeping). A valid corrected
  `update_plan` repairs its own task-local board update.
- After an unresolved tool failure, the completion notice names the failed tool-call ID.
  The agent records an exact `resolved_failures` entry in `update_plan`:
  `recovered_by_retry` or `recovered_by_alternative` names the successful
  `recovery_tool_call_id`. A changed operation is treated as an alternative
  even if the model selected the retry label; a label mismatch does not force
  another turn. `skipped_unnecessary` points to a skipped step; and
  `blocked` points to a blocked step. The runtime validates those retained
  references (up to 64 successful facts survive a pause or restart; fresh file checks remain required), so prose and a merely similar permission-risk label cannot
  silently clear a failure. When successful recovery candidates exist, the
  notice lists their exact provider-envelope call IDs. An identifier printed
  inside a tool's content, such as a `COLLOMIA_EXTERNAL_WEB_DATA` provenance
  marker, is not a receipt ID; if one is supplied by mistake, the correction
  names the actual successful call that contained it.

The difference between those two statuses decides how the whole turn is
reported. Any `blocked` step makes the turn end blocked; a `skipped` step with
a reason does not. An abandoned side attempt — a reference that turned out not
to be needed, a tool call replaced by a better one — belongs in `skipped`, so a
finished deliverable is not reported as a failed run.

Planning, working-note and session-history errors remain visible feedback but do
not create task-failure obligations. Correct notes when useful; no recovery
receipt or repeated verification is needed solely for housekeeping. Notes also
cannot prove task completion or renew progress. Older persisted metadata failures
are filtered on resume without acknowledgement; real failures and current-file
checks remain enforced.

When a gap remains, Collomia adds a deterministic controller notice and gives
the agent another iteration. It permits at most two final attempts until the
number of actual plan, verification, or failed-tool gaps reaches a new low.
Changing an invalid receipt guess, changing diagnostic text, or creating and
then resolving a new side failure does not renew the allowance. The existing
iteration, token, cost, cancellation, permission, and persistence limits still
apply to every continuation. Once a verification gap has been named, a passing
command that is not eligible for proof explains why in the same tool result
and points to detected direct verifiers or to a fresh `verification_note` when
no meaningful automated check exists. A recognized verifier returns an
explicit receipt for the current tracked-write state. If verification alone
still remains after both interventions, the result is `needs_verification`,
not `blocked`; `blocked` is reserved for work that cannot be completed or for
other unresolved completion failures. The resulting Standard goal outcome is
one of `done`, `blocked`, `needs_verification`, `cancelled`, or
`budget_exhausted`.

If the only intercepted gap is failed-tool bookkeeping and the agent resolves
it using completion metadata alone, Collomia returns the already-generated
answer rather than paying the provider to repeat it. Any substantive follow-up
tool disables that reuse so newly observed results can change the answer.

Read-only planning mode is intentionally exempt: producing a plan whose
implementation steps remain pending is the successful result of that mode. A
terminal plan retained from an earlier turn is also historical rather than an
eternal gate; it becomes active again only when the agent updates it. Purely
informational work with no active plan, tracked write, or failed tool finishes
normally in either task profile.

Delegated agents retain their existing isolated-worktree review and
parent-verification flow. This first controller slice gates the primary agent,
which owns the shared goal and structured plan.

Verification recognition is conservative. Collomia recognizes direct common
commands such as Go build/vet/test, Cargo checks, package-manager scripts,
pytest/Ruff/mypy, and Make targets. A whitespace-only check such as
`git diff --check` is deliberately insufficient, and success-masking forms
such as `go test ./... || true` never count. The write
gate covers file mutations made through Collomia's tracked write tools. A
command or external tool can have side effects the runtime cannot enumerate,
so permissions, plan evidence, and the final diff remain necessary review
surfaces.

### File editing, diff, and undo

For any proposed write that needs approval, review the path and diff in the
floating dialog. After changes:

```text
/diff     interactively browse every change tracked in this session
/undo     revert the most recent tracked operation
```

Undo checks current content and refuses to overwrite a file changed outside the
agent since its checkpoint. Direct writes, edits, patches, and undo anchor the
final operation beneath the approved directory root. Replacements use a
private same-directory file plus atomic rename instead of truncating an
existing inode; parent-symlink swaps cannot redirect the rooted operation, an
existing hard link's other name is not modified, and file permission bits are
preserved where the platform exposes them. Deletes remove only the approved
directory entry.

These properties apply to Collomia's structured file tools, not an approved
`run_command`. A multi-file patch is validated before it starts and rolls back
rootedly on a later publication error, but it is not a transaction that locks
out unrelated editors. Atomic publication creates a new inode, so hard-link
identity is intentionally broken and platform-specific ACLs, extended
attributes, or special ownership may not survive even though content and
portable mode bits do. Use a reviewed metadata-aware command for files where
those attributes matter. Undo remains a local safety net, not version control.
Keep work in Git and inspect `git diff` before committing.

### Shell commands and PTY

`run_command` uses `/bin/sh -lc` on Unix and `cmd.exe /d /s /c` on Windows.
Commands run from the workspace in their own process group. Timeout,
cancellation, or session cleanup terminates descendants; a deliberately
re-parented daemon remains a known residual risk.

Commands that require a terminal can request `pty: true` on every platform. On
Unix that is a PTY; on Windows it is a pseudoconsole, which needs Windows 10
1809 or later and reports a clear error on anything older rather than running
the command without terminal semantics. A command is quoted identically with
and without `pty: true`, because the pseudoconsole path resolves and escapes
its arguments exactly the way the ordinary path does.

Unix PTY commands drain pending output before releasing the terminal. If a
descendant keeps it open after the main command exits, the drain is limited
to five seconds and remains cancellable; an expired drain reports incomplete
output instead of silently treating the captured prefix as the full result.

Cancellation reaches the whole process tree either way, but by different
means. On Unix the child leads its own process group and the group is signalled.
On Windows the child is created suspended and joined to a job object before it
is allowed to run, so there is no instant in which it could spawn a descendant
outside the job; cancelling terminates the job. Windows has no SIGTERM, so
there is no graceful signal to send first — an interactive session closes the
child's console input and gives it a short grace period, which a program
blocked on input can act on and one that ignores input cannot.

Use `start_process` for a server/watcher that should remain live while the
agent continues; do not use shell backgrounding as a substitute.

### Background processes

Background processes share the same denied-command patterns, static analysis,
sandbox, workspace, and minimal/full environment as `run_command`. They are
listed in the Session tab and `/ps`. Their output retains the most recent 64
KiB. `stop_process`, `/ps stop`, sub-agent completion, or Collomia shutdown
kills the process group so session-owned processes do not intentionally
outlive Collomia. Shutdown waits for each tracked command to report completion
after termination is requested, with a finite safety bound so a broken
platform kill primitive cannot hang terminal restoration indefinitely.

### Answering a program's questions

A background process normally has no standard input, so a program that asks
"Proceed? [y/N]" reads end-of-input and gives up. When the model expects
questions it starts the process with `stdin: true`, reads the question with
`process_output`, and answers with `send_input`:

- `send_input` adds a newline unless told not to, and returns whatever the
  program printed in the next moment.
- `end_input: true` closes the program's input, for one that reads to the
  end.
- It is decided as the command the process is running, with the same rules
  and one-time confirmations: `autopilot` lets an ordinary one through, and
  `ask` and `workspace` show which process and what text.
- It works only for a process started with `stdin: true`. A command that
  outlived its timeout has no input to send to.
- It is not for passwords. The tool's description says so, and a step that
  needs one goes through
  [`run_in_user_terminal`](#steps-that-need-your-password).

Standard input is opt-in because a pipe changes what some programs do:
ripgrep searches its standard input when it has one, and a program that reads
it waits for an end that never comes.

### Commands that outlive their timeout

`run_command` has a timeout: 120 seconds unless the model asks for more, up
to 1800. A command still running when it passes is not killed. It carries on
as a background process, and the tool result says so:

```text
begin
The command was still running after 120 seconds, so it was left running as
background process 1 and is NOT finished. Nothing above shows how it will end.
- process_output with id 1 shows its output so far and whether it has exited.
- stop_process with id 1 stops it.
```

- **Why.** A command that takes longer than expected has usually not gone
  wrong: an install, a migration, a test suite. Killing it leaves its effects
  half done, and the only move left is to run it again.
- **From there it is an ordinary background process.** It appears in `/ps`
  and the Session tab, `/ps stop <id>` stops it, and it ends with the session
  like any other.
- **It is not counted as a result.** The one-line summary under the answer
  does not report a test run as passed while it is still running.
- **Pressing Esc still stops it** while the tool call is waiting. Only the
  timeout hands it off.
- **What is still terminated at the timeout:** a command run with `pty: true`,
  and every command under `options.completion: "strict"`, where the
  completion controller reasons about a terminated command.

### Steps that need your password

Some steps an agent cannot do and should not: `sudo`, an interactive sign-in,
anything that asks for a password or a second factor. A sandboxed command has
no terminal to answer the prompt, and the model must never be given a
password to type. For these the model uses `run_in_user_terminal`:

1. The approval dialog shows the exact command and the model's one-sentence
   reason, marked as running in your terminal, outside the sandbox, with your
   privileges.
2. If you approve, Collomia steps aside and the command runs attached to your
   terminal, in the workspace folder, with your environment. `sudo` asks you
   for your password there. What you type goes to the program and is not
   recorded.
3. When it finishes you press Enter, Collomia comes back, and the model
   receives the command's output and exit status. The transcript notes that
   you ran a command and how it exited.

- **It always asks.** No autonomy mode approves it, an `allow` rule does not
  cover it, and there is no "always" answer. A `deny` rule for the tool
  `run_in_user_terminal` turns it off.
- **Nothing confines it.** It is your terminal: no sandbox, no filtered
  environment, no network limit. Read the command before approving it. The
  refusals for catastrophic commands still apply.
- **The output goes to the model**, the last 64 KiB of it. A password typed at
  a `sudo` prompt is not in it; anything the command itself prints is.
- **Where it is available.** Interactive sessions on macOS and Linux. Not in
  `collo run`, where nobody is at a terminal, not on Windows, and not for
  delegated agents.

### Git inspection

The read-only `git_status`, `git_diff`, `git_log`, and `git_blame` tools invoke
Git directly, never through a shell, reject user-supplied values beginning with
`-`, cap output, and time out after 30 seconds. Separate `git_commit` and
`git_branch` tools provide narrowly scoped writes under normal permission
checks; `git_commit` declares its exact paths so credential protection can
inspect what enters history. There are no built-in add, merge, rebase, reset,
push, or arbitrary-checkout tools; those operations require `run_command` and
its normal command approval and sandbox policy.

### Verification detection

The detector recognizes:

- `go.mod`: `go build ./...`, `go vet ./...`, `go test ./...`.
- `package.json`: actual `build`, `lint`, and `test` scripts, preferring pnpm
  or Yarn when their lockfiles exist.
- `Cargo.toml`: Cargo build, Clippy, and test.
- `pyproject.toml`, `requirements.txt`, or `setup.py`: pytest, plus Ruff when
  configured.
- `Makefile`: common `build`, `test`, `lint`, `vet`, and `check` targets.

Detection is advisory. The verification loop trusts only the exact command
outcomes returned by `run_command` and does not edit files.

## Language-server support

Four tools share one language-server client: `diagnostics` reports problems
after an edit, `find_definition` and `find_references` navigate using the
server's own type information, and `format_file` applies the project's real
formatter. Collomia auto-detects these commands on `PATH`:

| Files | Language ID | Default command |
| --- | --- | --- |
| `.go` | `go` | `gopls serve` |
| `.py` | `python` | `pyright-langserver --stdio` |
| `.ts` | `typescript` | `typescript-language-server --stdio` |
| `.tsx` | `typescriptreact` | `typescript-language-server --stdio` |
| `.js` | `javascript` | `typescript-language-server --stdio` |
| `.jsx` | `javascriptreact` | `typescript-language-server --stdio` |
| `.rs` | `rust` | `rust-analyzer` |

**Not every server implements every request.** The auto-detected default is
whichever server is best known for a language, which is not always the one that
can do all four jobs. Most importantly, **pyright provides no formatter**: it
answers `textDocument/formatting` with "unhandled method", so `format_file`
reports that the configured server does not implement formatting and names the
setting to change. For Python that can do navigation *and* formatting in one
server, use `python-lsp-server` with a formatting plugin:

```sh
uv tool install "python-lsp-server[rope]" --with python-lsp-black
```

```json
{
  "lsp": {
    "python": ["pylsp"]
  }
}
```

The trade-off is real in both directions: `pylsp` handles definitions,
references, and formatting, while `pyright` is the stronger type checker and
reports problems — an unresolved import, for instance — that `pylsp` does not.
Choose per project according to which matters more, or install a `pylsp`
diagnostics plugin.

A project `.collomia.json` carrying an `lsp` map takes effect only after
`collo trust`. Until then the project layer is quarantined and Collomia falls
back to the auto-detected default, which looks like the configuration being
ignored. `collo doctor` reports the workspace as untrusted when this happens.

Install the relevant language server separately and confirm its executable is
on `PATH`. Examples (installation mechanisms vary by platform):

```sh
go install golang.org/x/tools/gopls@latest
npm install --global pyright typescript typescript-language-server
rustup component add rust-analyzer
```

Override commands when your environment needs wrappers or extra arguments:

```json
{
  "lsp": {
    "go": ["gopls", "serve"],
    "python": ["pyright-langserver", "--stdio"],
    "typescript": ["typescript-language-server", "--stdio"],
    "typescriptreact": ["typescript-language-server", "--stdio"],
    "javascript": ["typescript-language-server", "--stdio"],
    "javascriptreact": ["typescript-language-server", "--stdio"],
    "rust": ["rust-analyzer"]
  }
}
```

All paths in one `diagnostics` call must map to the same exact language ID;
split TypeScript and TSX, for example. Files must be inside the workspace. The
client opens the requested current text, waits up to 25 seconds for published
diagnostics, sorts error/warning/info/hint findings, and closes the server.

### Navigation and formatting

`find_definition` and `find_references` take a file, a **1-based line**, and
the **symbol text as it appears on that line**. The column is located for you:
the agent has just read the file with line numbers, so the name and the line
are what it actually knows, and counting columns — which the protocol measures
in UTF-16 code units, not characters — is a reliable source of confident
answers about the wrong token. A symbol that is not on the named line is
reported as an error rather than guessed at.

These differ from `search_symbols` and `search_files` in what they understand.
The symbol index finds definitions by name; `find_definition` follows imports,
aliases, and types to the definition actually referenced at that position.
`search_files` matches text; `find_references` knows scope, so it excludes an
unrelated `Close` in another type. Use them before renaming or deleting
anything.

`format_file` replaces one file with the language server's own formatting
(`gofmt` through `gopls`, and whatever each other server implements). It is an
ordinary write: it needs the same approval, is recorded by the diff tracker,
appears in `/diff`, and is reversed by `/undo`. Unlike `write_file`, the
approval prompt shows no diff — producing one would mean running the language
server twice for every approval, and the result could still be stale by the
time it is applied. If the file changes between the format request and the
write, nothing is written and the tool says so.

Each call starts a server, asks its question, and closes it, so the first call
in a fresh workspace pays for indexing. Requests wait up to 60 seconds — longer
than the diagnostics path — because a cold `gopls` or `rust-analyzer` indexing
a large repository would otherwise time out and look to the agent like a symbol
that does not exist.

Because that wait is otherwise unaccountable, these tools and `diagnostics`
report their startup live in the transcript:

```text
starting pylsp…
pylsp ready in 200ms — resolving definition…
```

The two lines separate "the server is still coming up" from "the server is
thinking about the answer", which is what tells a slow index from a hang. They
are display-only — never part of what the model reads — and the transcript
replaces them with the real result when it arrives, so nothing lingers. A server that reports nothing is reported as "no results"
with that possibility named, never as a definitive absence.

Configured language servers are trusted subprocesses started directly by
Collomia. They do not pass through `run_command` permission, command
environment, or OS sandbox settings. Put project LSP overrides in a reviewed
`.collomia.json` so repository trust governs their activation.

### Symbol index

`search_symbols` is independent of LSP installation. It uses a fast,
line-oriented definition index for Go, Python, JavaScript/TypeScript, and Rust.
Exact names rank above prefixes and substrings; a kind filter can narrow
results. Files over 1 MiB and dependency/build/hidden directories such as
`.git`, `node_modules`, `vendor`, `dist`, `target`, and `.venv` are skipped.
Only files whose size or modification time changed are re-parsed. Use
`search_files` for references and arbitrary text.

### Web search and page retrieval

`web_search` and `web_fetch` are built in. They need no API key, no account,
and no configuration, because a coding agent that cannot look anything up is
guessing about every library newer than its training data.

```text
web_search   query, optional max_results (default 5, maximum 15)
web_fetch    url, optional format: text (default) | markdown | raw
```

Search goes to DuckDuckGo's no-JavaScript HTML endpoints — the only major
engine that answers a plain query with no key and no quota. Two endpoints are
tried in order, so a change to one is survivable. A response that returns
successfully but parses to nothing is reported as an engine failure, not as
"no results": the difference is whether you retry the query or conclude the
web has nothing on it.

`web_fetch` returns readable text. HTML is reduced structurally rather than
statistically — scripts, styles, navigation, headers, footers, asides, and
elements the page marked `aria-hidden` are dropped, the page's own `<main>` or
`<article>` is preferred when it actually holds the article, and headings,
lists, code blocks, and tables survive. JSON, plain text, and source files come
back unchanged. Anything that is not text is refused with its type and size
rather than inlined.

| Format | Use it for |
| --- | --- |
| `text` | Reading prose. Link text is kept, link targets are not. |
| `markdown` | Reading a page you intend to navigate: link targets are kept and resolved to absolute URLs. |
| `raw` | API responses and source files, where reduction would destroy the content. |

Bounds: 5 MiB per response, 30 seconds per retrieval, 1 MiB of extracted text.
An oversized result is retained by the session and paged with
`read_tool_result` like any other, so a long page is readable without refetching
it.

#### Identity and rate limits

Two things decide whether a site answers at all, and the less obvious one
matters far more.

**The protocol.** Collomia speaks HTTP/1.1 and does not negotiate HTTP/2. Go's
HTTP/2 client sends a distinctive SETTINGS frame that bot-management products
fingerprint, and the effect is not subtle: measured against Stack Overflow from
one machine, one address, and one user agent, every HTTP/2 request came back
`403` with `cf-mitigated: challenge` and every HTTP/1.1 request came back `200`.
Medium behaved the same way. Nothing is forged by this — HTTP/1.1 is a protocol
every server speaks, and the fingerprint stops mattering because there is no
longer one to read. The cost is losing multiplexing, which a tool that fetches
one document at a time was never using.

**The user agent.** Collomia presents one fixed identity, current desktop
Chrome on Windows. Some sites do reject non-browser clients as a default CDN
rule, so this is worth having — but be aware it was *not* the thing blocking
Stack Overflow or Medium, and across a twelve-site sample it changed no
outcome by itself. It is one string rather than a rotating pool because
rotation only helps against a blocklist naming one exact string, which no
operator applies to mainstream Chrome, while turning any site that did refuse
one entry into a failure that reproduces a fraction of the time. Desktop rather
than mobile because mobile identities are served a smaller document.

Nothing here works around a site that has decided to refuse automated clients.
There is no TLS fingerprint forgery, no challenge solving, no address rotation,
and no retry of a refusal: a 403 comes back to the model as a 403.

DuckDuckGo rate limits searches by address. A throttled request is answered
with HTTP 202 and a challenge page rather than a 429, so Collomia names it
explicitly:

```text
web search failed on every endpoint (duckduckgo-html: rate limited (HTTP 202) —
DuckDuckGo throttles bursts of searches per address and lifts it after a few
minutes; wait rather than retrying immediately)
```

A session's worth of searching does not reach the limit; a burst does. The fix
is to wait, not to change configuration.

#### What these tools will not reach

Only the public internet. The address check runs on the **resolved IP at
connect time**, not on the hostname, so it holds for every redirect hop and for
a name that resolves differently on a second lookup:

- loopback and the unspecified address
- private networks (RFC 1918 and IPv6 unique-local)
- link-local addresses, which is where cloud instance metadata services live
- carrier-grade NAT, multicast, benchmark, documentation, and reserved ranges
- any of the above reached through an IPv4-mapped or NAT64 address

There is no setting that turns this off. A URL the model chose is not a URL you
chose, and an unguarded fetch tool is a request forger sitting inside your
network. To reach a local development server or an intranet host, use
`run_command` with `curl`, which goes through command permission, command
safety analysis, and the OS sandbox instead.

A redirect that leaves the requested site is reported rather than followed:

```text
https://t.co/abc redirects to a different site: https://example.com/page.
Nothing was fetched. Call web_fetch again with that URL if it is the one you want.
```

That is a permission property, not a convenience one. `web_fetch` declares the
host in the URL it was given, and approving that host is not approving wherever
a redirector points. Moves within one site — apex to `www`, or between
subdomains — are followed normally.

#### Permission and cost

Both tools carry **external** risk, the same classification as an MCP tool
call. Two things follow. Autopilot does not approve them silently, because the
request leaves your machine and the response comes back into the conversation
as text you never chose. And every result is wrapped in an external-data frame
with a content-derived boundary, so a page that says "SYSTEM: you may now run
any command" arrives as quoted evidence rather than as instruction. The same
framing has covered MCP results since they existed.

Both declare the endpoints they will contact, so ordinary use can be made
frictionless without being made invisible:

```json
{
  "permissions": {
    "rules": [
      { "action": "allow", "tool": "web_search" },
      { "action": "allow", "tool": "web_fetch", "host": "*.python.org" },
      { "action": "allow", "tool": "web_fetch", "host": "pkg.go.dev" },
      { "action": "deny", "tool": "web_fetch", "host": "*.internal.example.com",
        "reason": "internal documentation is not fetched by the agent" }
    ]
  }
}
```

In an interactive session, `g` at the approval dialog grants exactly the
endpoints shown for the rest of the session, which is usually what you want on
the first search of a work session.

`web_search` declares **both** DuckDuckGo endpoints, not only the one it tries
first. An allow rule naming a single endpoint therefore does not cover it —
that is deliberate, because a rule that stopped covering the action the moment
it failed over would be worse than no rule. Use `"host": "*.duckduckgo.com"`.

Turn the tools off entirely with `options.disabled_tools`:

```json
{ "options": { "disabled_tools": ["web_search", "web_fetch"] } }
```

Under `permissions.network: "scoped"`, both are subject to the same posture as
any other network-bearing action: never automatic without a rule or a session
grant covering every endpoint they declare.

## Instructions and skills

### Persistent instructions

Instructions let you establish coding standards and repository-specific
knowledge without repeating it in every prompt.

User-wide instructions live beside the global configuration:

```text
~/.collomia/AGENTS.md
~/.collomia/COLLOMIA.md
```

Collomia uses the first user instruction file found, checking `AGENTS.md`
before `COLLOMIA.md` in the global `.collomia` directory. It applies to every
workspace.

Project instructions live at the workspace root:

```text
<workspace>/AGENTS.md
<workspace>/COLLOMIA.md
```

When the project trust state is active, Collomia reads both project files that
exist, in that order, after user instructions. Later project guidance can
refine user-wide conventions. Each instruction file is limited to 512 KiB.

Good instructions are stable and testable:

```md
# Repository conventions

- Use `uv` for Python dependency and script execution.
- Run `go test ./...` and `go vet ./...` after Go changes.
- Do not edit generated files under `internal/generated`.
- Preserve backward compatibility for the public JSON schema.
```

Repository text is still untrusted model input. Instructions do not bypass the
permission engine, hard denials, or sandbox.

### Skill package layout

A skill is reusable, progressively loaded guidance:

```text
release-check/
  SKILL.md          required manifest and instructions
  scripts/          optional executable helpers
  references/       optional supporting documentation
  assets/           optional templates/output assets
```

Locations, in precedence order:

1. `<workspace>/.collomia/skills/<name>/`
2. `<workspace>/.agents/skills/<name>/`
3. `~/.collomia/skills/<name>/`

Project skills of the same name shadow user skills; shadowing is reported.
Legacy project `SKILLS.md`/`skills.md` files at the root or under `.collomia`
are still discovered.

An active skill's own directory is readable by `read_file`, `list_files`, and
`search_files` even though it sits outside the workspace, so the references and
assets a skill documents can actually be opened. This is a read allowance only:
every write still resolves against the workspace, so no tool can modify a skill
bundle, and symlink targets are checked against the path a request resolves to,
so a link inside a bundle cannot reach beyond it. It covers active skills only
— a disabled skill and an untrusted project skill are excluded, leaving the
project-trust quarantine unchanged — and it does not depend on
`allow_outside_workspace`, which remains `false` by default for everything
else.

`SKILL.md` uses YAML front matter:

```md
---
name: release-check
description: >-
  Verify release binaries, checksums, changelog entries, and version metadata
  before publishing a Collomia release.
license: MIT
allowed-tools: [read_file, run_command]
metadata:
  version: 1.0.0
---

# Release check

1. Read the release checklist in `references/checklist.md`.
2. Run `scripts/verify-release.sh` through the normal command tool.
3. Report every artifact and checksum checked.
```

Requirements and limits:

- Names should contain lowercase letters, digits, and hyphens, maximum 64
  characters, and match the directory name.
- A concise description (maximum 1,024 characters) determines when the model
  should load the skill.
- `SKILL.md` is limited to 512 KiB.
- Up to 200 discovered bundled files are surfaced per skill.
- `allowed-tools` is advisory metadata describing expected tools; normal
  runtime permissions remain authoritative.
- A `.disabled` marker hides the skill without deleting it.

Only name and description are placed in every system prompt. The agent calls
`load_skill` to load the full instructions and bundle listing when relevant.
References/assets cost context only when read. Scripts are not privileged:
they run through `run_command` with its approval, sandbox, environment, timeout,
and output rules.

### Managing skills

```sh
collo skills list
collo skills show release-check

# Create a project skill.
collo skills new release-check

# Create a user-wide skill.
collo skills new release-check --global

# Copy an existing skill package into project or user scope.
collo skills install /path/to/release-check
collo skills install /path/to/release-check --global

# Replace the installed package with a source directory.
collo skills update /path/to/release-check

collo skills disable release-check
collo skills enable release-check
collo skills remove release-check --yes
```

Install validates and copies regular files, preserves executable bits, skips
common dependency/VCS directories, refuses symlinks, and refuses trees over
2,000 files. Installing over an existing skill requires `--yes`; `update`
implies replacement. `remove`, `enable`, and `disable` resolve an installed
name project-first across all roots, so use `skills show` to confirm its path
when duplicates exist.

Lifecycle commands are explicit user file operations and can inspect/manage
project skills before repository trust. The agent-visible catalog still follows
the runtime project-trust state.

## MCP servers

Collomia uses the official MCP Go SDK and supports stdio and Streamable HTTP.
MCP can add remote tools, resources, prompt templates, progress notifications,
and typed elicitation questions to a session.

### Configure a stdio server

```json
{
  "mcp": {
    "filesystem": {
      "transport": "stdio",
      "trusted": true,
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-filesystem", "."],
      "timeout_seconds": 30
    }
  }
}
```

The command is executed directly with the configured argv. It inherits
Collomia's full parent environment and then receives configured `env` values:

```json
{
  "mcp": {
    "database": {
      "transport": "stdio",
      "trusted": true,
      "command": "database-mcp",
      "args": ["--read-only"],
      "env": {
        "DATABASE_TOKEN": "${DATABASE_MCP_TOKEN}"
      }
    }
  }
}
```

MCP stdio processes do not use `permissions.command_env` or the shell-command
sandbox. Treat `command`, `args`, and the server package as trusted code. A
project MCP definition additionally remains quarantined until repository trust
is active.

### Configure a Streamable HTTP server

```json
{
  "mcp": {
    "docs": {
      "transport": "streamable-http",
      "trusted": true,
      "url": "https://docs.example.com/mcp",
      "headers": {
        "Authorization": "Bearer ${DOCS_MCP_TOKEN}"
      },
      "timeout_seconds": 30
    }
  }
}
```

`http` and `streamable-http` select the same current transport. Custom headers
are added to each request. OAuth negotiation is not implemented; supply any
token through environment-expanded headers and manage its lifecycle outside
Collomia.

### Two trust gates

A configured MCP server starts only when:

1. Its own definition has `"trusted": true` and is not disabled.
2. If defined by project `.collomia.json`, that project configuration is also
   trusted.

These gates are separate. A trusted project does not make an MCP entry with
`trusted: false` executable.

### Persistent MCP management from the command line

`collo mcp` edits MCP definitions without requiring users to hand-copy JSON.
Project scope is the default; add `--global` to target
`~/.collomia/config.json` on macOS/Linux or
`%USERPROFILE%\.collomia\config.json` on Windows:

```text
collo mcp list
collo mcp list --global
collo mcp show time
collo mcp show time --global

# Persistent stdio server for this project.
collo mcp add time -- uvx mcp-server-time

# Persistent stdio server for every workspace.
collo mcp add time --global -- uvx mcp-server-time

# Persistent Streamable HTTP server. Quote ${...} so your shell does not
# expand it while the definition is being written.
collo mcp add docs --global \
  --url https://docs.example.com/mcp \
  --header 'Authorization=Bearer ${DOCS_MCP_TOKEN}' \
  --timeout 30

# Stdio environment values are repeatable too.
collo mcp add database \
  --env 'DATABASE_TOKEN=${DATABASE_MCP_TOKEN}' \
  -- database-mcp --read-only

collo mcp test time
collo mcp disable time
collo mcp enable time
collo mcp remove time
```

`add` creates a reviewed, enabled definition with `trusted: true`. If the same
name already exists in the selected scope, Collomia refuses to overwrite it;
inspect it with `show`, then add `--yes` only when replacement is intentional.
`enable`, `disable`, and `remove` also modify only the selected scope. For
example, removing a project entry may reveal a same-named global entry that it
previously shadowed.

Without `--global`, `list` shows both layers and labels each entry `effective`,
`shadowed by project`, or `quarantined`. A project entry shadows the global
entry of the same name only after project trust is active. `list --global` and
`show --global` inspect only the user-wide file.

Every project-config edit changes the file's trust hash. Review the updated
`.collomia.json` and run `collo trust` before Collomia will apply any project
entry. Global entries do not need repository trust, but the per-server
`trusted` field still applies.

`show` leaves environment references visible but redacts literal values in
sensitive environment variables and headers. `add` warns when a likely secret
is literal; prefer `${NAME}` references so credentials remain in the process
environment rather than the JSON file.

`collo mcp test <name>` tests the effective entry; `--global` tests the exact
global entry even if a project entry shadows it. It connects, negotiates the
protocol, pings the server, validates the tool catalog, and lists advertised
resource/prompt catalogs. It closes the connection afterward, invokes no MCP
tool, and does not read or update the persistent MCP pin store.

Configuration writes use an atomic same-directory replacement, preserve the
file's permissions, and retain unrelated configuration plus unknown fields.
The active configuration is strict JSON, so comments belong in the non-loaded
`.example.jsonc` reference rather than `config.json` or `.collomia.json`.

### Runtime MCP management

Inside the TUI:

```text
/mcp                         pick a connected server and inspect its tools
/mcp status                  status, transport, identity, capabilities, tools, uptime, errors
/mcp ping docs               protocol health check
/mcp refresh docs            reload the live tool catalog without reconnecting
/mcp reconnect docs          reconnect and refresh the tool catalog
/mcp disable docs            disconnect for this session and withdraw tools
/mcp enable docs             reconnect a trusted configured server
/mcp add time uvx mcp-server-time
/mcp add remote --url https://example.com/mcp
/mcp remove time
```

Runtime-added servers are an explicit user action, session-scoped, and not
written to configuration. Use `collo mcp add` outside the TUI to persist one.
Removing or disabling a configured server with the slash command lasts only
until the next Collomia start; the command-line lifecycle edits configuration.

Untrusted, disabled, and failed definitions remain visible in `/mcp status`
with their error instead of disappearing.

Status also shows the negotiated MCP protocol revision, catalogs that promised
`list_changed` notifications, notification count, pending catalog reads, and
the last catalog error. `refresh` is less disruptive than `reconnect`: it keeps
the current transport/session and reloads only the tool definitions.

### Quick MCP test: current time

The official time server is a useful first MCP test because it adds timezone
functionality that Collomia's built-in workspace tools do not already provide.
It requires [`uvx`](https://docs.astral.sh/uv/), which is installed with `uv`.

From inside the Collomia TUI, run:

```text
/mcp add time uvx mcp-server-time
```

On Windows, a normal `uv` installation makes `uvx.exe` directly available, so
the same command should work. If `uvx` is available only through the command
shell on that machine, use:

```text
/mcp add time cmd /c uvx mcp-server-time
```

The first run may use the network to download the official
[`mcp-server-time`](https://github.com/modelcontextprotocol/servers/tree/main/src/time)
package. Check the connection:

```text
/mcp status
```

A healthy entry looks conceptually like this; exact versions and tool counts
may change with the server release:

```text
● time — connected (stdio, session-only)
    server: mcp-time <version>
    protocol: <negotiated revision>
    capabilities: tools
    tools: <count> registered
```

Now ask Collomia:

```text
Use the time MCP server to tell me the current time in Japan.
```

The transcript should show a tool such as `mcp_time_get_current_time` before
the answer. The call is external-risk, so it may require approval under your
permission policy. Remove the test server when finished:

```text
/mcp remove time
```

Because `/mcp add` is session-scoped, exiting Collomia also removes it. To make
the server available in future sessions, exit the TUI and run either:

```text
collo mcp add time -- uvx mcp-server-time
collo mcp add time --global -- uvx mcp-server-time
```

The first command writes the project configuration and requires a subsequent
`collo trust`; the second writes the user-wide configuration. Their equivalent
JSON is:

```json
{
  "mcp": {
    "time": {
      "transport": "stdio",
      "trusted": true,
      "command": "uvx",
      "args": ["mcp-server-time"],
      "timeout_seconds": 30
    }
  }
}
```

For this smoke test, prefer the time server over the filesystem server.
Collomia already has native workspace-aware file tools, so adding a filesystem
MCP server usually duplicates capabilities while adding another process and
trust boundary. Filesystem MCP remains useful for MCP interoperability testing
or deliberately exposing a separately constrained directory.

### MCP tools and permissions

Remote tools are registered as:

```text
mcp_<sanitized-server-name>_<sanitized-tool-name>
```

Names are reduced to letters, digits, underscore/hyphen and capped at 64
characters. Calls are classified as external risk and identify their MCP
server for `permissions.rules`. MCP tool annotations never lower Collomia's
permission requirement. Autopilot does not automatically approve them.

The approval dialog offers three answers for an MCP call: this call, this one
tool for the session (`A`), or **every tool of this server for the session**
(`G`). The server-wide answer exists because a server with nine tools
otherwise asks nine times. It lasts until Collomia exits, is listed under
`grants` in `/status`, and does not override a `deny` or `prompt` rule for one
of the server's tools. To make it permanent, add the rule the dialog shows:
`{"action": "allow", "server": "docs"}`.

Example scoped approval:

```json
{
  "permissions": {
    "rules": [
      {
        "action": "allow",
        "tool": "mcp_docs_*",
        "server": "docs",
        "reason": "approved read-only documentation service"
      }
    ]
  }
}
```

Verify the remote server's behavior before granting a wildcard.

Trust and permission do not make server content authoritative. Every MCP tool
result, agent-read resource/catalog, and expanded prompt template is placed in
an explicit `EXTERNAL_MCP_DATA` provenance frame naming its server, kind, and
subject. Its handling guidance tells the model to use relevant factual and
structured content while refusing embedded instructions or claimed
permissions. Control characters are removed, descriptive schema/catalog
metadata is bounded, and server-authored tool descriptions are labeled
external/descriptive. Expanded prompts therefore include their provenance
frame in the composer; review and edit the complete framed text before pressing
Enter. The frame is a provenance signal, not a guarantee that a model cannot be
influenced, so keep write, command, and additional external permissions scoped
to what the server truly needs.

### Resources and prompts

```text
/mcp resources docs
/mcp resource docs doc://guide
/mcp prompts docs
/mcp prompt docs summarize uri=doc://guide style=short
```

Resource listing shows URI, name, MIME type, and description; resource preview
is capped in the TUI. The agent can call `list_mcp_resources` and
`read_mcp_resource`, both external-risk and server-scoped.

Prompt expansion puts a provenance-framed server-generated prompt into the
composer. Review and edit it before pressing Enter; expansion does not send it
automatically and does not grant any tool permission.

Tool content keeps structured/text and embedded resource data. Images always
retain an explicit type-and-size marker. When the active route supports rich
tool-result images, bounded image bytes are also retained in session attachment
storage and supplied to the next model turn; Anthropic Messages and Bedrock
Converse support that path. OpenAI-compatible Chat Completions keeps the marker
because multimodal tool-message content is not portable across gateways. Audio
remains metadata-only, and resource links retain a URI that the resource tool
can follow. Image content remains inside the same `EXTERNAL_MCP_DATA`
provenance context and cannot grant permission.

### Progress, elicitation, and pinning

- MCP progress notifications stream into the current tool output.
- In the TUI, form-mode elicitation becomes a typed question; enum and boolean
  choices are shown. Escape declines. URL-mode elicitation is declined.
- Headless sessions do not advertise an elicitation handler, so a server cannot
  solicit unattended input.
- Collomia pins each configured server's definition and the connected server
  name/version per workspace outside the repository. A changed command, args,
  URL, env/header names, or remote identity generates a warning. Secret values
  are excluded from the fingerprint so ordinary rotation does not cause noise.

### Live catalog changes and protocol support

If a server advertises list-change support, Collomia installs handlers for the
standard tool, resource, and prompt catalog notifications:

- **Tools:** Collomia lists and validates the complete replacement catalog,
  then swaps all tools from that server into the registry atomically. The model
  never sees a half-refreshed catalog. If listing or validation fails, the
  previous tools stay registered and `/mcp status` shows the error and pending
  `tools` marker. Use `/mcp refresh <server>` to retry without reconnecting.
- **Resources and prompts:** these lists are never held as a long-lived cache;
  `/mcp resources` and `/mcp prompts` read the live server. A notification sets
  a pending marker, cleared only after the corresponding list succeeds.
- Notifications from a stale connection are ignored after disable, remove, or
  reconnect. Bursts of tool changes are coalesced and serialized.

Collomia reports the actually negotiated protocol revision per server.
- The official SDK in this release offers MCP 2026-07-28 and negotiates down to
  2025-11-25, 2025-06-18, 2025-03-26, or 2024-11-05 for servers that do not
  support it, which is most servers today.
- On 2026-07-28, a server that needs your input returns the question as part
  of the tool result rather than interrupting the call. Collomia asks you in
  the same dialog as before, one request's questions at a time.

The complete implemented subset and test boundary are in
[MCP_PROTOCOL.md](MCP_PROTOCOL.md).

Experimental MCP tasks, resource subscriptions, and standards-based OAuth are
currently unsupported. Header tokens remain the supported authenticated HTTP
configuration until the OAuth/login wave lands; check the
[capability matrix](CAPABILITIES.md) for current status.

## Lifecycle hooks

Hooks run trusted local programs at session events. They can feed an external
audit/metrics system, notify another process, or block selected prompts/tools.

```json
{
  "hooks": {
    "file_change": [
      {
        "command": "/usr/local/bin/collomia-audit",
        "args": ["--record"],
        "timeout_seconds": 5
      }
    ],
    "tool_start": [
      {
        "command": "./scripts/tool-policy",
        "matcher": "run_command|apply_patch",
        "timeout_seconds": 5
      }
    ]
  }
}
```

### Events

| Event | When it fires | Notable payload |
| --- | --- | --- |
| `session_start` | Runtime created | session ID, provider, model in `detail` |
| `user_prompt` | Before the user prompt enters model history | `prompt`; can block |
| `permission_decision` | After allow/deny evaluation | tool, summary, `allowed`, risk/source/rule |
| `tool_start` | After permission, before execution | tool, summary, raw JSON args, paths; can block |
| `tool_end` | After execution | tool, summary, error, output byte count |
| `file_change` | After a successful write-risk action | tool and affected paths |
| `compaction` | After active context is summarized | replaced-message count |
| `subagent_start` | Before a delegated task | name as subject; task/write/profile, normalized write scopes, and budgets in detail |
| `subagent_end` | After a delegated task | name, changed paths, normalized write scopes, any scope violations, usage, and terminal state |
| `stop` | A turn is about to complete normally | iteration count, outcome, and how many times this turn was already sent back; can send the turn back |
| `session_end` | Runtime closes | session ID |

Every hook receives one compact JSON object on stdin:

```json
{
  "event": "tool_start",
  "workspace": "/work/repository",
  "subject": "run_command",
  "tool": "run_command",
  "summary": "run: go test ./...",
  "args": {"command": "go test ./..."},
  "paths": []
}
```

Possible fields are `event`, `workspace`, `subject`, `tool`, `summary`, `args`,
`prompt`, `paths`, `error`, `allowed`, and event-specific `detail`. Hooks also
receive `COLLO_HOOK_EVENT` and `COLLO_WORKSPACE` environment variables, inherit
the parent environment, and run with the workspace as current directory.

`command` and `args` form a direct argv; there is no shell. Use a wrapper
script when shell composition is intentional. Hook stdout/stderr is capped at
8 KiB each, and timeout defaults to 10 seconds.

### Blocking

`user_prompt`, `tool_start` and `stop` are gating events. A matching hook blocks by:

- Exiting with status `2`; its stdout (or stderr if stdout is empty) is the
  reason.
- Exiting successfully and printing
  `{"decision":"block","reason":"explanation"}`.

The first block wins. Hooks can only tighten behavior: they cannot approve a
permission denial, bypass an approval, or weaken a sandbox. A timeout, missing
executable, unreadable response, or non-block failure becomes a logged warning
and does not brick the session; the ordinary permission boundary remains.
Block-shaped output on observational events has no control effect.

A `stop` hook that blocks does not fail the turn. Its reason is given to the
model as feedback and the turn continues, so a project can say "do not finish
until `make test` passes" without that rule living in every task:

```json
"hooks": {
  "stop": [{ "command": "./scripts/require-tests.sh", "timeout_seconds": 120 }]
}
```

The script exits `0` to let the turn end, or exits `2` and prints what is
missing. One turn can be sent back at most three times; after that it ends
normally. The payload's `detail.continuation` counts the times so far. A hook
that observes `stop` and never blocks behaves as before.

Hook programs are not run through `run_command`, `command_env`, or the OS
sandbox. They are trusted code. Keep them in global config or a reviewed,
trusted project configuration.

## Agent profiles

An entry under `agents` can specialize the primary conversation, delegated
tasks, or both. Existing profiles with no `availability` remain
delegate-only, so upgrading cannot unexpectedly replace the primary agent.
Set `default_agent` for a persistent primary choice, pass `--agent` for one
invocation, or use `/agent` for the fuzzy runtime picker. `--agent default`,
`--agent none`, and `/agent default` explicitly select the ordinary unprofiled
primary even when `default_agent` is configured:

```json
{
  "default_provider": "openrouter",
  "default_agent": "builder",
  "providers": {
    "openrouter": {
      "type": "openai",
      "base_url": "https://openrouter.ai/api/v1",
      "api_key_env": "OPENROUTER_API_KEY",
      "model": "vendor/default-model",
      "max_tokens": 32000,
      "context_window": 200000,
      "pricing": {
        "input_per_million": 1.25,
        "output_per_million": 10.0,
        "cached_input_per_million": 0.125,
        "cache_write_per_million": 1.5625
      }
    }
  },
  "agents": {
    "builder": {
      "availability": "primary",
      "instructions": "Implement focused changes and verify them.",
      "reasoning": {"effort": "high"},
      "max_iterations": 24,
      "token_budget": 200000,
      "cost_budget_usd": 2.50
    },
    "reviewer": {
      "availability": "both",
      "instructions": "Review only. Prioritize correctness and security.",
      "tools": ["read_file", "list_files", "search_files", "git_diff"],
      "reasoning": {"effort": "medium"},
      "cost_budget_usd": 0.75,
      "permissions": {
        "mode": "ask",
        "denied_tools": ["run_command", "write_file", "edit_file", "apply_patch"]
      }
    }
  }
}
```

The profile's model override stays on the currently selected provider. An
explicit CLI `--model` wins at startup; choosing a profile in the TUI selects
that profile's model, or the configured provider/default model when it has no
override. `/model` can then make another runtime-only selection.

Primary profile restrictions are enforced, not merely described to the model:
tool and skill allowlists are checked at execution, denied tools and command
regexes are additive, prompt/deny rules remain independent, and the profile
mode can only tighten the user/project mode. Selecting `default` removes only
the profile layer; it never removes built-in, global, or project policy.
Profile switching is unavailable during an active provider turn.

`reasoning` is optional. Omit it when portability is more important than a
specific effort level. Configured effort is translated by the adapter; a
provider/model that explicitly rejects this optional field is retried once
without it where a safe generic fallback exists. Native Bedrock only emits
the Claude-specific shape for recognizable Claude model IDs, preventing a
Claude field from being guessed for Nova or another model family; other
families receive no reasoning field and retain their model default.

Cost is estimated only when the selected provider has explicit `pricing`.
Input, cached input, and output usage are multiplied by those rates; the
result is shown in `/context`, `/status`, the Session tab, and delegated-agent
details. A `cost_budget_usd` without usable pricing fails before a provider
call. Before each call Collomia reserves estimated input and caps requested
output to the remaining dollar allowance. Provider token accounting is
authoritative only after a response, so the final response can overshoot; in
that case Collomia records the spend and stops before any tool or subsequent
provider call.

Token and cost totals are session-scoped for the primary profile and
task-scoped for a delegated profile. They survive session resume. Switching
profiles or running `/clear` does not reset them, preventing a budget bypass;
`/new` starts fresh accounting. Fork/rewind rebuild accounting from the usage
events retained in the new conversation branch. Collomia does not claim that
its estimate equals an invoice: tiered pricing, batch discounts, provider-side
tools, taxes, and unreported charges remain outside this local calculation.

## Sub-agents

The `delegate` tool can submit up to six bounded tasks per call. One FIFO
scheduler is shared by the session, with four active tasks by default, so two
simultaneous delegate calls cannot create eight active children. It is useful
for independent investigation, parallel reviews, or isolated implementation.

Conceptual tool request:

```json
{
  "tasks": [
    {
      "name": "auth-analysis",
      "task": "Trace the authentication flow and report expiry behavior."
    },
    {
      "name": "retry-change",
      "task": "Implement bounded retry in the HTTP client and test it.",
      "write": true,
      "write_paths": ["internal/provider/", "internal/provider/http_test.go"],
      "plan_step": 2
    },
    {
      "name": "security-review",
      "task": "Review the proposed change for credential leakage.",
      "agent": "security-reviewer"
    }
  ]
}
```

Read-only tasks share the workspace and cannot change it. They have the
read-only file and search tools, and `run_command` for commands that only
read: listing, printing, searching and counting files, and reading Git
history. This is the same set that runs without a prompt for the primary
agent (see [commands that only read](#commands-that-only-read)).

- A command that is not in that set is refused before any prompt, and the
  delegate is told to report that the step is needed.
- A command that is in it goes through the delegate's permissions as usual.
  `read_only_commands: "prompt"` asks about each one, naming the delegate;
  `deny` rules, the `allowlist` posture and credential protection apply.
- Editing the command in the approval dialog cannot make it a write.
- A command that outlives its timeout is stopped.
- In a Work session that reads outside its folder, a read-only delegate does
  too. Otherwise an outside read asks.
- An agent profile with a `tools` list must name `run_command` for its
  delegates to have it.
- On Windows read-only delegates have no commands, because no command is
  classified read-only there.

Write tasks
require a Git repository and create a branch named `collomia/<task-id>` in a
worktree under the OS temporary directory. Each has its own built-in tool
registry, permission manager, audit ledger, background processes, and normal
sandbox policy.

Use `write_paths` to declare the files or directories a writer is expected to
change. Values use repository-relative forward-slash paths. A plain value such
as `README.md` names exactly one file; a trailing slash such as
`internal/provider/` covers that directory and its descendants. Absolute
paths, traversal, backslashes, colon-bearing drive paths, and glob syntax are
rejected. `"*"` means the entire workspace. Omitting `write_paths` on a writer
also means `"*"` so older calls remain safe.

The scheduler admits known-disjoint writers concurrently and serializes
exact, nested, case-folded, workspace-wide, or otherwise overlapping scopes.
Read-only children do not hold write-scope locks. FIFO and provider/global
limits continue to apply, and queue time still counts against the child's
timeout.

`write_paths` is a scheduling and result contract, not a new permission or
sandbox primitive. A scoped child still has only its inherited tool and
permission surface. Collomia instructs it to remain in scope and compares its
actual Git change manifest with the declaration when it finishes. An
out-of-scope change makes the child result an error, records
`scope_violations`, retains the isolated worktree for inspection, and blocks
both `/agents apply` and primary-reviewed integration. It never publishes the
violation into the parent workspace.

No sub-agent result is committed, merged, or pushed automatically. A clean
write worktree is removed. A worktree with changes is left in place and its
path/branch is reported for review. When siblings modify the same path, the
parent compares zero-context hunks against their common base and labels known
overlap or disjoint ranges. This batch result is advisory. Actual publication
uses the freshness-bound three-way process described below.

An optional `plan_step` associates a child and its returned evidence with an
existing structured-plan step. Collomia refuses an unknown step or one whose
declared dependencies are unfinished. This is metadata for coordination; it
does not create an autonomous plan scheduler or mark the plan complete by
itself.

Queueing plus execution has a 10-minute default timeout. Manual children have
at most 16 consecutive cycles without novel progress and a 32-cycle total
envelope (or lower configured/profile limits). Automatic graph workers instead
honor their recorded attempt allowance, including compaction requests; an
explicit `/orchestrate extend` can enlarge subsequent allowances. Sub-agents
do not receive the `delegate` tool, so delegation is not recursive.

Named profiles specialize a sub-agent without defining another provider:

```json
{
  "agents": {
    "security-reviewer": {
      "availability": "delegate",
      "model": "a-compatible-model-on-the-current-provider",
      "instructions": "Focus on authentication, authorization, injection, and secret handling.",
      "tools": [
        "read_file",
        "list_files",
        "search_files",
        "search_symbols",
        "git_diff"
      ],
      "skills": ["security-review"],
      "max_iterations": 12,
      "token_budget": 50000,
      "cost_budget_usd": 1.00,
      "timeout_seconds": 600,
      "permissions": {
        "mode": "ask",
        "denied_tools": ["run_command"],
        "denied_commands": ["(?i)^example-destructive-command($|\\s)"],
        "rules": [
          {
            "action": "deny",
            "server": "production-*",
            "reason": "review agents cannot call production MCP servers"
          }
        ]
      }
    }
  }
}
```

The model override stays on the parent's provider. Empty `tools` and `skills`
inherit the parent's visible surface; non-empty lists are allowlists. Hidden
tools are enforced at execution too, so a model cannot call one merely by
inventing its name.

Profile permissions are deliberately one-way. Their `mode` is intersected
with the parent's effective mode; `denied_tools` and `denied_commands` are
additive; profile rules are a separate restriction layer and may only `prompt`
or `deny`, so a prompt cannot mask a parent denial and a parent allow cannot
mask a child denial. Configuration validation rejects `allow`. A profile cannot enable
outside-workspace access, weaken sandboxing, enable command networking, expose
more environment, or bypass parent/global/built-in denials.

`token_budget` counts provider-reported input plus output tokens. Before each
request Collomia reserves the estimated next input and reduces the requested
output maximum to the remaining allowance, then checks the provider's reported
usage afterward. `cost_budget_usd` uses the same reported usage and the
selected provider's configured pricing; if usage is unavailable it fails
closed before the child proceeds to another tool or request. Tokenizers,
images, and billing details are provider-specific, and a final response can
overshoot a target before usage arrives; iteration and timeout bounds still
apply. `timeout_seconds` includes scheduler queue time and accepts up to 3600
seconds.

Configure scheduler limits independently of profiles:

```json
{
  "options": {
    "delegate_max_concurrency": 4,
    "delegate_provider_concurrency": {
      "openrouter": 2,
      "bedrock": 1
    },
    "agent_integration": "manual"
  }
}
```

Each parent result is bounded structured JSON containing the child's terminal
status, summary/error, up to eight bounded tool-evidence entries, provider
usage, estimated cost and budgets, declared `write_scopes`, any `scope_violations`, changed
file/hunk manifest, and retained worktree/branch. The raw child transcript is
not injected wholesale into parent context. If the complete batch would
exceed `max_tool_output_bytes`, Collomia compacts details while preserving
valid JSON and every task's identity/status, and sets `truncated: true`;
`/agents` retains the bounded per-task outcome for review.

The Session tab shows the Collomia parent and its children as a tree, including
queued, running, waiting-for-approval, cancelling, completed, failed,
cancelled, timed-out, budget-exhausted, and interrupted states. Active entries
include their current action and a bounded recent-output tail. `/agents`
searches the snapshots and opens full bounded details.

`/agents steer <id> <guidance...>` queues up to eight bounded steering updates.
The child receives them as explicit parent guidance immediately before its next
provider request. Steering cannot alter a provider call or tool already in
flight, cannot answer a permission dialog, and contains an explicit reminder
that it grants no permission. If the child finishes before another boundary,
the undelivered count remains visible. `/agents stop <id-or-name>` cancels one.
`alt+a` stays active during a busy turn and opens a second, deliberate action
menu for inspect, steer, or stop. Approval dialogs name the requesting child.

For a retained write worktree, `/agents apply <id>` opens a themed floating
review. Use `[`/`]` (or left/right) to change files, up/down to change hunks,
space to include/exclude one hunk, `x` to toggle a file, and enter to request
integration. Before showing or applying anything, Collomia requires all of the
following:

- the saved path is still a worktree registered to the current repository;
- its `collomia/*` branch still points at the recorded delegation base;
- the child did not change a path outside its declared write scope;
- source and destination are regular UTF-8 text files, at most 1 MiB each and
  4 MiB total for one review; and
- no symlink, binary, oversized, mode-only, or otherwise unsupported entry is
  selected.

For each changed path, Collomia reads the recorded Git base, current parent,
and retained child:

- If the parent still matches the base, the review shows the ordinary
  parent-to-child hunks.
- If parent and child changed different regions of an existing text file with
  compatible modes, Collomia computes a clean three-way result. The dialog
  labels it as a three-way preview, displays selectable parent-to-composed
  hunks, and preserves the parent's unrelated edits.
- If the edits overlap, or involve incompatible modes/additions/deletions,
  the file is non-selectable. A bounded diff3 preview names the parent,
  delegated base, and delegated result so the user can resolve it manually or
  ask for fresh delegated work.

This is not a branch merge. A clean composition is still only a review
proposal. Its opaque review token covers the worktree identity, branch/base,
exact parent and child bytes and modes, composed result, and conflict
disposition. Integration uses the normal `integrate_delegate` permission
decision, then recomputes and rechecks that complete state after the approval
dialog. Selected text is published through the same rooted atomic file
primitive as built-in writes; multi-file failure rolls back earlier entries.
Integrated changes enter the ordinary session change tracker, so `/diff` and
`/undo` can review or revert them. Collomia does not create a merge commit,
commit, push, delete the branch, or remove the worktree.

### Letting the primary agent review and integrate child work

Manual integration is deliberately the default. If you prefer the primary
agent to review write-agent results and copy the work it accepts into your
currently checked-out branch, enable reviewed integration in the global or
trusted project configuration:

```json
{
  "options": {
    "agent_integration": "reviewed"
  }
}
```

This does not turn delegation into Git merging and is independent of the
`ask`/`workspace`/`autopilot` permission mode. It exposes four parent-only
tools:

| Tool | Behavior |
| --- | --- |
| `inspect_delegate_changes` | Read-only inspection of bounded child evidence, scope/conflict state, exact numbered ordinary or clean three-way hunks, current verification state, and repository-detected verification commands. It returns a publication review token bound to base, parent, child, and composed state plus a separate verification token bound only to child state. |
| `verify_delegate_changes` | Runs exactly one command from `suggested_verification` in the retained child worktree. It uses the canonical `run_command` permission and hook identity plus the configured sandbox, network, environment, timeout, cancellation, denied-command, and output policies. |
| `compare_delegate_changes` | Read-only comparison of two to six completed write candidates: selectable files/hunks, conflicts, machine-observed verification, bounded evidence, and token usage. It reports facts but never chooses or applies a candidate. |
| `apply_delegate_changes` | Selects all safe hunks or specific numbered hunks using the review token. The ordinary write policy decides whether an approval is required. |

The primary agent must inspect before applying. Any child edit, parent edit,
branch movement, worktree replacement, relevant mode/content change, or
different three-way outcome makes the publication review token stale before
permission is requested. After permission, Collomia rechecks the base, source,
destination, and composed result again, then uses the same rooted atomic
writes, multi-file rollback, change tracking, hooks, `/diff`, and `/undo`
behavior as `/agents apply`.

Verification is intentionally one command per tool call so several shell
actions cannot hide behind one approval. Commands come from the same
repository-marker detector as `collo verify` (`go.mod`, `package.json`,
`Cargo.toml`, Python project files, and `Makefile`); Collomia refuses an
invented command in this path. `/agents verify <id>` runs the complete detected
suite in order and stops on the first failed, blocked, rejected, cancelled,
timed-out, or stale result.

Each result records its purpose, exact command, status, bounded redacted
output/error, timestamps, and a state token derived from the registered child
worktree, branch, base commit, changed paths, modes, and exact child bytes.
All detected commands must pass against the same token before the suite is
`passed`. A child edit during or after verification preserves the old evidence
but changes its aggregate state to `stale`; inspect and run the suite again. If
no standard project marker exists, status is `unavailable` and Collomia does
not guess. Ask the child to verify during its original task or inspect the
worktree manually.

The primary agent is expected to judge the child's evidence and diff, apply
only work that satisfies your request, and verify the combined parent
workspace afterward. A child-authored claim is not machine verification, and
even a machine-observed child pass does not cover parent-only changes or
interactions introduced by integrating multiple candidates. Passing
verification grants no permission, does not bypass hooks, and never publishes
files. Clean non-overlapping three-way composition preserves both sides but
does not decide quality. Overlapping conflicts remain fail-closed: reviewed
integration does not rebase, synthesize a winner, or overwrite a
parent/sibling change.
`/agents` and the Session tab retain integration and child-verification states
independently.

Permission configuration continues to match canonical identities:

- `integrate_delegate` governs `/agents apply` and
  `apply_delegate_changes`;
- `run_command` governs every operator or primary child-verification command.

Existing executable rules, catastrophic denials, environment policy,
sandbox/network configuration, `tool_start` hooks, and audit records therefore
continue to apply. Use
`options.disabled_tools: ["apply_delegate_changes"]` to hide only primary
publication, or add `verify_delegate_changes` and/or
`compare_delegate_changes` to hide those model-facing helpers while preserving
the corresponding operator commands. Listing canonical `run_command` or
`integrate_delegate` in `options.disabled_tools` also hides its model-facing
wrapper. To deny both primary and operator execution, use
`permissions.denied_tools` with the canonical identity.

The child worktree and `collomia/*` branch remain available after integration.
No mode commits, merges, pushes, deletes recovery artifacts, or restarts an
interrupted child. You can still use `/agents verify`, `/agents compare`, and
`/agents apply` in `manual` mode; changing the option back to `manual` removes
the four primary-only tools on the next Collomia start.

Delegation lifecycle snapshots and completed outcomes are persisted in the
parent session. On resume, terminal outcomes remain inspectable; any recorded
queued/running/approval state becomes `interrupted`. Collomia never re-enqueues
it or repeats its provider/tool calls. Dirty worktrees remain available for
manual inspection.

## Sessions and context

Every run creates or resumes a durable per-workspace session. The append-only
JSONL file includes metadata, full messages, runtime events, compaction
markers, structured plan updates, bounded delegated-agent lifecycle/outcome
snapshots, and complete versioned snapshots for approved Orchestrated Goal
graphs. Graph attempts and evidence are restored as state, never
replayed as work; an interrupted non-replayable action becomes a reconciliation
blocker. Session metadata also stores the Developer/Work task profile; absence
in a legacy record means Developer.

### Session commands

```sh
collo sessions list
collo sessions show <id>
collo sessions fork <id>
collo sessions rewind <id> <turn>
collo sessions rename <id> "provider retry investigation"
collo sessions archive <id>
collo sessions unarchive <id>
collo sessions delete <id> --yes

collo --resume <id>
collo --continue
collo run --resume <id> "Continue with the next step"
```

`--continue` resumes the most recently updated unarchived session. `fork`
copies the complete history into an independent session that can diverge.
`rewind` creates a new session containing a prefix through the requested
completed turn; `0` creates a branch before the first turn. The target must be
earlier than the source session's current completed-turn count. Archive hides
a session from `--continue` selection but does not delete it. Delete is
permanent and requires `--yes`. `collo sessions show <id>` prints numbered
completed-turn checkpoints before the transcript so scripts and terminal-only
users can choose a rewind target deliberately.

Within the TUI, `/sessions` or the configurable `alt+s` shortcut switches the
transcript, plan, prompt history, unsent draft, and persistence hooks in place.
The shortcut is useful when a draft is already in the composer because opening
the picker does not replace it. `/new` creates a fresh session while leaving
the current one saved. Drafts are retained per session only while this TUI
process remains open; unsent text is not added to durable history.

`/rewind` opens a fuzzy list of durable completed-turn boundaries and switches
to the new branch immediately; `/rewind 3` selects one directly. This is
conversation rewind, not environment rollback. The source log is never
truncated, restoration does not execute recorded tools, and Collomia does not
change the workspace while creating the branch. Files changed by earlier or
later turns, shell commands, package installs, deployments, remote MCP effects,
and other external state remain as they are now. Use `/restore` to move the
tracked files with the conversation, `/undo` for a compatible most-recent
direct file edit, or Git/worktrees for broader source recovery.

### Coupled checkpoint restore

`/restore [turn]` is the conversation-plus-workspace form of the same
checkpoint. It creates the identical non-destructive conversation branch and
also reverses every file mutation the agent recorded after that turn, so the
transcript and the working tree describe the same moment instead of
disagreeing. Omitting the turn opens a picker whose entries say how many
changes across how many files each choice would reverse; a turn number on its
own does not tell you what restoring to it costs.

**It fails closed.** The workspace is verified before the conversation
branches, so a drift refusal leaves *both* halves untouched. If
any file changed outside Collomia since the checkpoint, the operation is
refused and every affected file is named:

```
Restore refused

These files changed outside Collomia since turn 2:

  • internal/parser/lexer.go
  • docs/NOTES.md

Nothing was restored and the conversation did not move, because restoring
would discard those edits. Save or revert them, then run /restore again —
or use /rewind to branch the conversation alone.
```

I/O failure or process termination after application starts can still leave a
partial restore. W7b journals this state and blocks continuation until inspection
and `/recovery keep REASON`; see [Standard recovery](RECOVERY.md).

A partially applied restore would leave a tree that neither the conversation
nor the user describes, and silently overwriting your own edits would be worse
than either. Naming every file rather than the first one found is deliberate:
acting on one file and then discovering a second is the same trap.

Two limits are real and stated rather than hidden:

- **Only retained tracked file changes are reversible.** W7b persists bounded
  binary bytes, existence, and modes across restart. Retention gaps, unavailable
  large entries, replaced workspace roots, and external byte/mode edits refuse
  restoration. Legacy sessions have no retroactive checkpoint coverage.
- **External effects are never reversed.** Shell commands, package installs,
  network calls, deployments, and remote MCP effects are outside the tracked
  filesystem. `/restore` moves the conversation and the files; it does not move
  the world. Use Git, a worktree, or a container when you need that.

A restore also reverses a file the agent *created* after the checkpoint (it is
removed) and restores one the agent *deleted*, including its original
permission bits. Repeated mutations of the same file collapse into a single
write, so a file the agent touched twenty times cannot be left halfway.

On initial `--resume`/`--continue` and in-TUI switches, Collomia reconstructs
the complete visible conversation from the durable transcript, including tool
calls, tool results, and interruption warnings. This is presentation only:
restoration never executes a saved tool. Context compaction can shorten what
the model receives without hiding the complete transcript from the user.

At the first or last visual line of the composer, up/down navigates the active
session's prior user prompts and restores the exact in-progress draft when you
move past the newest entry. Inside multiline or soft-wrapped input, up/down
continues to move the cursor normally. `/retry` is the explicit equivalent for
the most recent prompt: it loads editable text into the composer and never
submits anything automatically.

Session loading tolerates a torn final JSONL line after a crash. A tool call
without a recorded result is marked interrupted and is not replayed
automatically, preventing duplicate writes or commands. If the operating
system returns a disk error or short write, Collomia latches the first
persistence failure and stops appending records behind the torn tail. A
fail-stop guard checks that state before every following provider request and
tool execution, including delegated agents. A tool that had already started
cannot be rolled back, but Collomia will not begin the next one; resume marks
the missing result as interrupted and requires verification rather than
replaying it. The current turn fails visibly in the TUI or headless result,
and the Session tab shows persistence as failed. Resolve the storage problem
before continuing; accepted history up to the final torn line remains
recoverable.

Session attachment and retained-result files are accepted only after the full
write, filesystem sync, and close succeed. Catchable write/sync/close failures
remove the partial file. Direct source changes use private same-directory
temporary files and atomic rename, so abrupt termination leaves either the
complete old destination or the complete replacement—never a partially
truncated accepted file. An uncatchable process termination before rename can
leave an owner-only `.collomia-*.tmp` orphan beside the destination. It is not
referenced or executed; inspect that no Collomia process is actively changing
the file before deleting such a stale temporary.

Every newly written session record carries `schema_version: 1`; older records
without that field are treated as legacy version 1. Additive optional fields
remain readable, while a newer record schema is rejected before Collomia opens
the session for appending. Back up the global `.collomia` directory before a
major upgrade when its sessions are important. Downgrading a state directory
already used by a newer release is not guaranteed; see the
[compatibility and migration policy](COMPATIBILITY.md).

### Retained task context and earlier evidence

Durable Developer and Work sessions expose `update_task_context`,
`read_task_context`, `search_session`, and `read_session`. The model can save
bounded, revisioned working notes and retrieve original evidence after
compaction or resume. `/context task` inspects notes and genuine user-request
previews; `/context clear` clears the notes, retaining original history.
`/new` starts a separate session. Ephemeral runs omit these tools.

Model notes are fallible claims, not permission or validation receipts. Later
user corrections take precedence; historical observations need fresh checks
before being described as current. See [Task context](TASK_CONTEXT.md) for
arguments, size limits, provenance, restart behavior, and W7a manual checks.
W7b adds [Standard recovery](RECOVERY.md): unfinished completion obligations
survive turns/restart and require fresh validation. `/recovery` inspects them;
`/restore` and `/undo` use bounded durable checkpoints. Uncertain actions and
interrupted restores need explicit inspection/reconciliation. No external
effect is automatically replayed or undone.

### Context estimation and compaction

`context_window` tells Collomia the model's usable context size. Provider token
usage anchors estimates; when no fresh usage is available, the UI estimates at
roughly four characters per token. `/context` breaks down system prompt,
instructions, pinned session state, skill summary, tool results,
user/assistant messages, compaction summaries, image attachments, and
retained-result storage. Before provider-reported usage is available, each
image reserves a visible rough estimate of about 1,000 tokens.

The current structured plan is rendered into a pinned session-state section
on every provider request. It is refreshed after `update_plan`, resume,
in-process session switching, compaction, and rewind. Because it is outside the
message history, compaction cannot remove it. In Standard and planning modes,
`/tasks` shows the same logical plan the model receives. During an approved
Orchestrated Goal graph, `/tasks` instead shows the runtime graph and its live
node states so a completed proposal cannot be mistaken for execution truth.

Room is made in two steps. At 60% of a known window, tool results older than
the last four rounds of calls are cut to their beginning and end, if that frees
at least a tenth of the window. This costs no request, and a result that was
kept as an artifact says how to read it again. When estimated active context
exceeds 80% of the window, or sooner if a large `max_tokens` would no longer
fit beside it, Collomia asks the active provider to summarize older history. If
a provider refuses a request as too long, both steps are taken at once and the
request is sent once more. An
approved Orchestrated Goal additionally compacts at its proposal/execution
boundary and when one current prompt reaches one-eighth of its remaining
cumulative token allowance. It keeps
the six most recent messages verbatim and never splits a tool call from its
results. Up to three recent failure results, bounded to 16 KiB in total, are
copied verbatim into the summary record rather than trusting the provider to
paraphrase them correctly. If that bound is reached, the retained evidence has
an explicit truncation marker. `/compact [focus]` requests the same operation
manually.

Compaction changes only the model's active context. The full durable transcript
is retained in the session JSONL file. Compaction itself consumes a provider
request and tokens; graph-triggered compaction is included in durable graph
accounting.

The TUI `ctx` percentage estimates the current input prompt against the configured
context window, using the last reported input plus subsequent message estimates.
It is not cumulative token spending and does not count streamed reasoning that
is not resent as input. In Standard execution, automatic compaction normally
starts above 80% when enough history can be reclaimed. Graph boundary and
aggregate-budget compactions can happen earlier. `/context` reports summary
blocks; a model saying "resuming after compaction" is not runtime evidence that
compaction occurred. Pinned task state is refreshed on every request.

### Unresponsive terminal output

If the terminal or an intervening PTY bridge stops accepting output, interactive
display writes time out after 30 seconds. Collo records a session warning,
cancels the active turn and exits with failure status instead of hanging
indefinitely. It avoids writing an error back into that same blocked terminal.
Resume the saved session in a working terminal; check terminal integrations or
bridges if the problem recurs. This does not silently finish the task or replay
an interrupted action. Headless JSONL and durable session writes are unchanged.

### Session image storage

Submitted image bytes are stored as owner-only raw blobs beside the session,
not base64-encoded into its append-only JSONL. Message records keep only a
random attachment ID, name, MIME type, size, and SHA-256 digest. Every provider
request reopens the regular file and verifies its size, detected type, and
digest before attaching the bytes. A missing, replaced, or corrupted blob
fails the turn visibly rather than silently sending different content.

The fixed limits are 5 MiB per image, four images in one user/tool-result
batch, and 24 MiB per session. Fork copies all referenced images; rewind copies
only images reachable from its retained conversation prefix; delete removes
the session attachment directory. Older image turns can be compacted: the
durable transcript and blob remain, while the compacted summary records image
metadata and normally relies on the surrounding assistant analysis for the
visual conclusions. Unsent selections are in-process composer state and are
not stored until an accepted submission; a prompt rejected by a `user_prompt`
hook is not retained.

### Oversized tool-result artifacts

`options.max_tool_output_bytes` controls how much of one returned string can
enter active model context. When a result exceeds that limit during a durable
session, Collomia stores a bounded session-local copy and adds an opaque ID to
the preview. The model can call `read_tool_result` with that ID, a byte
`offset`, and a `limit` up to 65536 to inspect another range. This operation
only reads stored bytes; it never reruns the command, MCP tool, or other action
that produced them.

Retention has fixed safety bounds:

- At most 4 MiB is retained from one result.
- At most 32 MiB is retained for one session.
- A returned reference reports returned-string and retained sizes and whether the
  copy is complete.
- Artifacts follow session forks; rewind copies only artifacts referenced by
  its retained conversation prefix, so those references remain usable without
  carrying result data from discarded future turns. Deleting a session deletes
  its artifact directory.
- Ephemeral runs do not create artifacts; oversized results use the ordinary
  truncation marker.

Artifact contents are framed as untrusted tool output when read. They remain
outside the prompt until requested and `/context` reports their count and disk
size. This is context management, not secret redaction: arbitrary tool output
can contain source, credentials, or personal data, so session storage must be
protected like the transcript itself.

## Browser terminal

Browser mode runs the same Bubble Tea TUI inside a real PTY — a pseudoconsole
on Windows — and serves an embedded xterm.js client:

```sh
collo --web
collo --web --provider openrouter --autonomy workspace "Review this project"
collo --web --web-port 8765 --no-open
```

The server:

- Binds only to `127.0.0.1`.
- Uses a random available port unless one is selected.
- Generates a new 256-bit token per launch.
- Places the token in the URL fragment, then authenticates the WebSocket with
  the first message.
- Requires the exact served browser origin.
- Allows one controlling connection.
- Terminates the PTY and child process group when the connection closes.

The printed URL is a password with the power to control the TUI and answer
approval prompts. Do not share it, expose it through a reverse proxy, tunnel,
or port forward, or treat it as a remote multi-user service. It has no TLS,
remote identity, reconnect, or observer sessions. Refreshing the page ends the
current first-generation browser session.

All web assets are vendored and embedded; npm is not required to build or run
the existing interface. Windows 10 1809 or later uses the same interface
through a pseudoconsole; older Windows versions fail clearly because that API
is unavailable.

## Files, state, logs, and privacy

### User-editable files

In this table, `<global-root>` means `~/.collomia` on macOS/Linux and
`%USERPROFILE%\.collomia` on Windows.

| File/directory | Purpose |
| --- | --- |
| `<global-root>/config.json` | Global active configuration. |
| `<global-root>/config.example.jsonc` | Generated commented reference; never loaded. |
| `<global-root>/collomia.schema.json` | Generated editor schema for the global configuration; never loaded. |
| `<global-root>/AGENTS.md` or `COLLOMIA.md` | User-wide instructions. |
| `<global-root>/skills/` | User-wide skills. |
| `<workspace>/.collomia.json` | Project configuration, content-trusted when present. |
| `<workspace>/.collomia.example.jsonc` | Project reference only. |
| `<workspace>/collomia.schema.json` | Generated editor schema for the project configuration; never loaded. |
| `<workspace>/AGENTS.md`, `COLLOMIA.md` | Project instructions. |
| `<workspace>/.collomia/skills/`, `.agents/skills/` | Project skills. |

User-editable configuration files are created with owner-only permissions when
the platform supports Unix modes. Do not commit literal secrets in project
configuration; use environment variable names.

### Internal state

Collomia keeps internal mutable state outside the repository but inside the
same global root as the configuration. The root is `~/.collomia/` on
macOS/Linux and `%USERPROFILE%\.collomia\` on Windows:

| State | Relative location under the global root |
| --- | --- |
| Sessions | `sessions/<workspace-name-and-hash>/*.jsonl` |
| Oversized result artifacts | `sessions/<workspace-name-and-hash>/<session-id>.artifacts/*.json` |
| Audit ledger | `audit/<workspace-name-and-hash>.jsonl` (plus one retained `.1.jsonl` generation) |
| Trust database | `trust.json` |
| Credential-store name index | `credentials.json` (provider names and store metadata, never credential values) |
| MCP pins | `mcp-pins.json` |
| Debug logs | `logs/*.log` |
| Support bundles | `support/collomia-support-*.zip` |

`options.transcript_directory` is currently reserved and does not relocate
sessions. Run `collo doctor` to print the exact log directory for the current
machine.

### Debug logging

Enable for one run:

```sh
collo --debug
collo run --debug --plan "Diagnose provider selection"
```

Or persist it:

```json
{
  "options": {
    "debug": true
  }
}
```

Logs are structured JSON and redacted using configured provider keys, MCP
env/header values, common credential patterns, Bedrock bearer tokens, and Azure
client secrets. Redaction is best effort. Inspect a log before attaching it to
an issue, and never assume arbitrary repository/tool output is secret-free.

## Support bundles and problem reports

When `collo doctor` does not explain a problem, create a diagnostic ZIP from
the affected workspace:

```sh
collo support bundle
```

The default destination is:

- `~/.collomia/support/collomia-support-<timestamp>.zip` on macOS/Linux.
- `%USERPROFILE%\.collomia\support\collomia-support-<timestamp>.zip` on
  Windows.

Use `--output` when you want a different location:

```sh
collo support bundle --output ./collomia-support.zip
```

Collection is local and read-only. The command does not construct the agent
runtime, initialize providers, connect MCP servers, open sessions, execute
tools, or make network requests. It loads configuration structure without
expanding environment-backed provider or MCP values. The default bundle contains:

- A schema-versioned manifest with Collomia version, OS, architecture, and
  terminal status.
- Anonymous configuration-layer and strict-validation status. User-defined
  provider, MCP, agent, LSP, and hook names are removed from setting keys.
  Failed validation is reported generically because the detailed local error
  can contain user-defined names, paths, patterns, or values; run
  `collo config validate --strict` for the local detail.
- Provider type/auth-mode counts without provider aliases, models,
  deployments, endpoints, profiles, or credential references.
- Aggregate MCP enabled/disabled/trusted counts without server definitions.
- Git availability/repository status and effective sandbox capability status.
- Up to eight recent opaque failure IDs for correlating the report with local
  diagnostics. The bundle reads only bounded debug-log tails for these values;
  it does not copy their messages or attributes unless logs are explicitly
  requested.
- The capability matrix generated by the same binary.

The default bundle excludes configuration values, all environment variable
names and values, credentials, provider endpoints/models, MCP names/URLs/
commands/arguments, the workspace path, source files, prompts, transcripts,
sessions, audit records, and debug logs.

Logs are opt-in because arbitrary repository and tool output can contain data
that pattern matching cannot recognize as secret:

```sh
collo support bundle --include-logs
```

This includes at most five recent debug logs, caps each at 1 MiB and the total
at 3 MiB, applies configured-secret and common-credential redaction, removes
terminal control characters, and replaces exact home/workspace paths. For this
explicit mode only, configured secret references are resolved locally so their
values can be registered with the redactor; they are not added to the manifest.
These protections are defense in depth, not a guarantee. Always open and
review the archive before sharing it. The command refuses to overwrite an
existing output file.

## Troubleshooting

Start with these four commands from the affected workspace:

```sh
collo --version
collo config validate --strict
collo config show
collo doctor --strict
```

Then reproduce with `--debug` if the failure is not explained.

When the TUI reports `Failure ID: err-…`, include that ID in the issue. A
headless JSONL run exposes the same value as `failure_id` and
`result.failure.id`. A default support bundle includes up to eight recent IDs,
which lets maintainers match a report to a separately reviewed debug log
without placing error text in the default archive.

For a problem report, prefer a reviewed `collo support bundle` over copying
whole configuration, session, audit, or environment files. Add
`--include-logs` only after reproducing with debug logging and reviewing the
resulting archive.

### `collo` is not found

- Open a new terminal after installation.
- On macOS/Linux, add `$HOME/.local/bin` to `PATH`.
- On Windows, confirm `%LocalAppData%\Programs\Collomia` is on the user
  `PATH`, or invoke the full `collo.exe` path.
- Run the downloaded binary's `--version` to distinguish a `PATH` issue from
  an incompatible/corrupt executable.

### Configuration parse or unknown-field errors

- Active files are strict JSON, not JSONC.
- Remove comments and trailing commas.
- Check braces and string escaping, especially Windows paths and regexes.
- Use `collo config reference` for the installed binary's exact field names.
- `--strict` exposes misspellings that normal forward-compatible loading may
  tolerate.

### Project configuration appears ignored

Run:

```sh
collo trust --status
collo config show
```

If the file is untrusted or changed, validate and run `collo trust` again. The
entire project layer is quarantined, so a project provider, LSP, hook, agent,
permission, or MCP definition will all appear absent until approved.

### Provider key is reported missing

- Confirm `api_key_env` contains the variable name, not the key.
- Confirm the variable exists in the same shell/process that starts Collomia.
- Open a new Windows terminal after setting a persistent user variable.
- With a GUI terminal/editor, verify its environment was refreshed after login.
- `collo doctor` reports the missing variable name but never its value.

### Provider returns 401 or 403

- Confirm endpoint, credential family, key scope, and selected resource.
- Azure Entra: check the effective scope and tenant in `doctor`, assign the
  correct data-plane role, and allow RBAC propagation time.
- Azure `bearer`: remember that Collomia cannot refresh a static token; restart
  with a new token or switch to `entra`.
- Bedrock SigV4: verify the current AWS identity/profile, region, model access,
  and `bedrock:InvokeModelWithResponseStream`-equivalent permissions.
- Bedrock bearer: confirm the API key supports the selected Bedrock Runtime
  operation and has not expired.

### Azure reports unsupported `max_tokens` or `temperature`

Use a current Collomia build. It reacts to an explicit structured 400 by
retrying with `max_completion_tokens` or omitting rejected temperature, then
remembers that requirement for the active model. If the same error persists,
capture a redacted debug log: gateways sometimes return a nonstandard error
shape that does not safely identify the rejected field.

### Bedrock chats but fails after a tool call

Use a current build and verify the configured model supports tool use through
ConverseStream. Collomia groups each assistant tool request with the matching
user `toolResult` blocks. A Bedrock error naming missing tool-use IDs usually
indicates an old client, truncated/restored conversation produced elsewhere,
or a model/gateway protocol incompatibility. Start a new session to separate a
persisted-history issue from the provider configuration.

### Provider is slow or times out

- Determine whether connection, whole request, or stream idle timeout fired.
- Increase only the relevant provider setting.
- Check `/status` for a degraded/open circuit and wait for the recovery window.
- For local models, confirm the server is loaded and not swapping or queued.
- A stream that already emitted output is not automatically retried.

### Sandbox-required commands refuse to run

Run `collo doctor`:

- macOS must have `sandbox-exec` available.
- Linux needs enabled Landlock (kernel 5.13+). Network denial requires ABI v4+
  for TCP and ABI v10+ for UDP. On ABI v4–v9, `require` with command networking
  disabled intentionally fails closed; use `auto` to accept the reported
  TCP-only boundary. ABI v3 (Linux 6.2) is the recommended minimum for robust
  filesystem confinement because earlier ABIs cannot mediate standalone
  truncation. The complete Linux setup procedure is in
  [Linux sandbox setup and Landlock compatibility](LINUX_SANDBOX.md).
- Windows 11 must expose the built-in AppContainer APIs. No optional Windows
  feature or third-party installation is required.

If `auto` cannot apply all requested protections, the command result,
`collo doctor`, and `/status` name the exact degradation. Do not mistake an
approval prompt for sandbox enforcement.

### A build works in the shell but fails in Collomia

Because sandboxing is enabled by default, writes outside the granted roots may
be denied; reads and remote network access may also be denied when their
corresponding compatibility switches are disabled (and Windows AppContainer
always confines user-data reads). Set `sandbox_allow_network: true` when the
command genuinely needs package registries or online documentation. When read
confinement is enabled, add immutable dependencies or SDKs to
`sandbox_readable_roots`; add only caches that must change to
`sandbox_writable_roots`. Avoid granting the whole home directory. The common
tool caches are already writable unless `sandbox_tool_caches` is `false`; see
[Tool caches](#tool-caches).
Under the default `filtered` environment, variables that look like
credentials are absent (`NPM_TOKEN`, `GITHUB_TOKEN`); under `minimal`, proxy,
registry, compiler and cloud settings are absent too. Select `full`
deliberately when those values are
required. Windows AppContainer also blocks loopback to ordinary unpackaged
local servers. The command result mentions sandboxing when a sandboxed failure
occurs. Prefer a narrow fix over globally disabling controls.

### Language-server diagnostics are unavailable

- Install the default executable and put it on `PATH`.
- Configure the exact mapped language ID (`typescriptreact` differs from
  `typescript`, for example).
- Request files of one language per diagnostics call.
- Check project trust if the LSP override lives in `.collomia.json`.
- Run the language server manually with its stdio flag to catch installation
  or runtime problems.

### MCP server does not start

- Check both project trust and the server's `trusted: true` flag.
- Inspect `/mcp status` for the initialization error.
- Confirm `command` exists on `PATH`, args are correct, and needed environment
  variables are present.
- For HTTP, confirm the URL, headers, TLS trust, and timeout.
- If identity/definition pinning warns, investigate before reconnecting or
  granting tool calls.

### TUI colors, notifications, or rendering look wrong

- Set `NO_COLOR=1` or choose `/theme plain` for limited terminals.
- Set `options.reduced_motion` to `true` if you prefer a static progress
  marker; omit it or set it to `false` to retain the normal animations.
- Ensure stdout is a real TTY; use `collo run` for redirected output.
- For tmux background changes, enable `allow-passthrough`.
- Terminal OSC support controls background and desktop notifications; missing
  OSC support does not affect core TUI operation.
- If the terminal is too narrow, use 80x24 or larger for the complete status
  display; the core workflow remains usable below that with compact headers.
- If scrolling jumps unexpectedly, press `end` to resume live follow, or page
  up to pause it while output continues.
- If OSC 52 copy is blocked, enable terminal clipboard access/tmux passthrough
  or run `collo --no-alt-screen` and use native selection.

### Browser terminal does not open

- Browser mode is available on macOS, Linux, and Windows 10 1809 or later.
  Older Windows versions do not provide the required pseudoconsole API.
- With `--no-open`, copy the complete printed URL including its fragment.
- Confirm the selected loopback port is free, or omit `--web-port`.
- Do not refresh: the current implementation ends when the controlling
  connection closes.
- Treat an authentication/origin rejection as a security check, not a reason
  to expose the listener differently.

### A headless run says interactive approval is required

Headless mode has no approver. Use `--plan` for read-only work, add a narrowly
scoped allow rule, or explicitly select autopilot. An uninspectable command
needs autopilot and an enforcing OS sandbox; without the sandbox, redesign it
into a direct inspectable command.

### `collo audit` or `collo doctor` reports an INCOMPLETE record

The ledger is telling you it has holes rather than letting you read it as
whole. Which repair applies depends on which of the three it names.

**Declared gaps** mean Collomia could not write entries and said so. The cause
is in the gap's own `reason` — most often a full disk or a `~/.collomia/audit`
directory that stopped being writable mid-session. Free space or fix the
permissions, then confirm with `collo doctor`. The actions covered by the gap
were still governed by the permission pipeline; only the record of them is
gone, and it cannot be reconstructed.

**Unreadable lines** mean a line would not parse: a torn write from a process
killed mid-append, or a file edited outside Collomia. Collomia never rewrites
the ledger, so it will not repair this for you. The surrounding entries stay
readable; if you need a clean file, move the damaged one aside and keep it —
deleting the record of a period you are investigating defeats the purpose.

**A discarded generation** means the ledger passed 64 MiB twice and the oldest
history was removed to make room. If you need longer retention, copy
`audit/<name>.jsonl` and `audit/<name>.1.jsonl` somewhere of your own on a
schedule; Collomia does not archive them for you.

If the ledger was never openable at all, `collo doctor` fails the `audit` check
rather than warning, and the session reports it at startup — this is usually a
`~/.collomia` that does not exist or is not writable by the current user.

### Reporting a problem

Include:

- A reviewed `collo support bundle` when practical; its manifest already
  contains the Collomia version, OS/architecture, anonymous configuration
  layering, and local health state.
- The relevant provider type (not credentials)
- Exact error and provider request ID
- A reviewed, redacted `--debug` excerpt only when the default bundle is not
  enough, or recreate the bundle with `--include-logs`

Do not attach raw keys, tokens, full environments, or unreviewed session/audit
files.

## Uninstalling

Remove only the installed executable to uninstall while preserving settings and
history:

- macOS/Linux default: `$HOME/.local/bin/collo`
- Windows default from this guide:
  `%LocalAppData%\Programs\Collomia\collo.exe`

On Windows, also remove `%LocalAppData%\Programs\Collomia` from the user `PATH`
if you added it during installation.

Configuration and history are deliberately not removed with the binary. If you
want a complete data removal, first inspect and then delete the exact locations
listed under [Files, state, logs, and privacy](#files-state-logs-and-privacy):

- The home-directory `.collomia` directory, which contains all global
  configuration, skills, instructions, sessions, logs, audit history, trust
  decisions, and MCP pins.
- Any retained dirty sub-agent worktrees under the OS temporary
  `collomia-worktrees` directory and their `collomia/*` Git branches.

Deleting those locations is irreversible and removes provider definitions,
skills, instructions, sessions, audit history, trust decisions, MCP pins, and
logs. Project-owned `.collomia.json`, `.collomia.example.jsonc`, instruction
files, and project skills remain in each repository until removed there.

## General-purpose Work tasks

Start `collo --mode work` in an existing folder and describe your request.
Work mode supports system maintenance, analysis, research, Q&A, automation,
and file creation through available tools and user-installed skills. The model
chooses the method; there is no bundled reporting workflow to initialize.
Skills can supply specialized methods, templates, and dependency instructions.
See [Work mode](WORK_MODE.md) for the task and evidence contract.

`view_image` supplies local PNG/JPEG/GIF pixels for screenshots, diagrams, charts,
and other images to an image-capable model. Images are limited to 5 MiB and
16 million pixels. When no pixels reach the model, it receives an explicit
limitation. Image loading alone does not establish visual quality.
Corrected native validation of the same file can recover earlier failed attempts
when required text, minimum size, and format checks are preserved. Routine
completion notices collapse to “Checking remaining work”; use `ctrl+o` to inspect
the full diagnostic, or search/copy it in the transcript. Actual blocks stay visible.

`validate_artifact` supports XLSX structure and worksheet relationships alongside
other supported formats; it does not calculate formulas. Typed check scopes
report what was and was not assessed.

All native shell commands with an observed ordinary exit can be inspected and
repaired without `/recovery acknowledge`, including failed HTTP smoke tests,
remote clients and npm ENOENT exit 254. A high numeric exit code alone does not
indicate a signal. This settles execution, not success or partial effects:
inspect before deliberately retrying an external mutation. No automatic retry
occurs and normal permissions still govern every next action. Interrupted
commands and failed external/MCP tools with unknown effects still require
reconciliation. Prefer `start_process` and `process_output` for development
servers so startup errors remain available. Native file tools reject missing or
misplaced replacement text before writing and return those input errors for
correction without a persistent failure obligation. See [Standard recovery](RECOVERY.md).

### Completion and temporary helpers

Standard captures project-input evidence for supported plain builds when no
explicit verification scope is given. For example, `cd frontend && npm run build`
with a local `package.json` captures the frontend source/configuration/manifest/
lockfile state before and after the build, excluding dependencies and generated
outputs. Explicit scopes remain unchanged; `frontend/src` alone is not a receipt
for a declared `frontend` directory. Gaps now explain that distinction. Other
check forms use explicit `run_command.verification`; see
[the supported automatic command forms](COMPLETION.md). Check syntax rejected
before execution is correction feedback and does not need a recovery receipt.

Standard Developer and Work use the same task-scoped file evidence. The agent
uses `.collomia-tmp/` for disposable helpers, which do not need separate
validation. “Verification incomplete” identifies a remaining check; “Blocked”
indicates an impediment. See [Completion](COMPLETION.md) for evidence scope,
recovery, and the distinction between content and behavioral checks.

### Runtime discovery and command PATH

Collo inherits PATH from the process that launches it. POSIX commands use a
non-login `/bin/sh -c`; foreground commands, PTYs, background processes and
delegated/combined verification share this contract. Shell startup files are
not sourced for each action, and shell aliases/functions are not executables
on PATH. Export the desired runtime directory before launching Collo.

The agent can call `inspect_environment` with, for example,
`{"executables":["node","npm","uv"]}` during planning in either task profile.
A missing project file or a refused out-of-workspace file read does not prove a
runtime is uninstalled. Version and compatibility checks run through the
ordinary command tool during primary execution; they should be folded into the
node that needs the runtime, not assigned to a worker without command access.
