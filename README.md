# Collomia

![Collomia terminal interface](docs/collo-screenshot.png)

Collomia is a local-first, provider-neutral agent for the terminal. Its
Developer profile combines a polished interactive interface with
repository-aware tools and language-server intelligence; its Work profile
supports research, analysis, automation, knowledge retrieval, document
authoring, external actions, and direct questions in ordinary non-Git folders.
Both use the same durable sessions, MCP and skills support, permission boundary,
and headless JSONL interface. It ships as one `collo` binary for macOS, Linux,
and Windows, and works with local models (Ollama, vLLM, LM Studio) and hosted
ones (OpenAI, Anthropic, OpenRouter, Azure, AWS Bedrock) alike.

Collomia is in technical beta. See [beta status](docs/BETA.md) for what it is
suited to today, and the [changelog](CHANGELOG.md) for what each release
changed.

The project is built around an unusually explicit trust boundary. Model-proposed
actions pass through layered permissions, command analysis, OS sandboxing,
network controls, and audit. Standard
execution is the permanent default. For work that benefits from a visible dependency graph,
Orchestrated Goal adds optional evidence-gated durable execution in which the
runtime—not model prose—owns readiness, evidence freshness, recovery, budgets,
and the terminal outcome.

In Standard execution the model decides when a turn is finished, and the
runtime states what it observed in one line under the answer: files changed,
and whether a build or test passed afterwards. The evidence-checking
completion controller of earlier releases is one setting away
(`options.completion: "strict"`). See [completion](docs/COMPLETION.md) and the
[documentation guide](docs/README.md).

## Why Collomia stands out

- **Native containment on every major desktop OS.** Commands can run under
  macOS Seatbelt, Linux Landlock, or Windows AppContainer plus Job Objects.
  Compatibility-first `auto` mode reports degradation; `require` fails closed
  when the requested boundary is unavailable.
- **Monotonic layered policy.** Defaults, user configuration, trusted project
  configuration, and environment overrides compose predictably. A repository
  may tighten containment but cannot weaken the user's security posture, and
  project configuration, instructions, skills, and MCP servers remain
  quarantined until the workspace is trusted.
- **Real network boundaries.** Every sandbox backend can deny command network
  access. macOS also supports host-scoped sandbox egress through a
  Collomia-owned broker; Linux and Windows retain their honest all-or-nothing
  controls where their kernels cannot enforce the same host boundary. Built-in
  web tools independently enforce a non-configurable public-internet-only
  address guard.
- **Security decisions match the action.** Ordered rules can name tools, paths,
  command operations, hosts, and MCP servers. Credential-store access and
  publishing, deploying, or pushing are protected decisions that autonomy mode
  and broad tool grants cannot silently cover.
- **The model decides when it is done; the runtime says what it saw.** A turn
  ends when the model stops calling tools, answers stream as they are written,
  and a failed, denied, or timed-out call is an ordinary tool result that never
  locks the session. A command that outlives its timeout keeps running in the
  background instead of being killed. A one-line summary under each answer reports files
  changed and whether a build or test passed afterwards. When you want a hard
  rule, `options.completion: "strict"` restores the evidence-checking
  controller, and a `stop` hook can send a finished turn back to work.
- **Fewer interruptions.** Commands that only read, whole scripts included, run
  without a prompt in every mode. In `autopilot`, the OS sandbox answers for
  commands the analyzer cannot read. The approval dialog can deny with guidance
  the model receives, run a command you edited, or approve a whole MCP server
  for the session.
  A step that needs your password, such as `sudo`, can be handed to your own
  terminal: you see the exact command and approve it each time.
  Each loosened default can be turned back; the [changelog](CHANGELOG.md)
  lists how.
- **A terminal that works with the mouse.** Drag to select and copy, click with
  the right button to paste, and click the status bar to change the model or
  autonomy. The status line says what the agent is doing and for how long,
  edits show their change in the chat, and there are light and dark themes.
- **Turns that keep going.** An overloaded provider or a dropped connection is
  waited out and tried again, and a conversation too long for the model is
  shortened, where either used to end the turn.
- **General-purpose Work mode.** `collo work`, `--mode work` or `/mode work`
  selects a profile for tasks that are not a code change: system
  administration, data analysis, research, documents. Git becomes optional
  and direct Q&A needs no ceremony. Work reads files anywhere on the machine
  except credential stores, writes outside its folder after asking once per
  folder. `"permissions": {"work_reach": "workspace"}` keeps it in its folder.
  `validate_artifact` gives document and data files a path- and digest-bound
  structural check when you or the model want one.
  Developer remains the default.
- **Orchestrated Goal.** An explicit TUI-only workflow turns a proposed
  dependency graph into durable runtime state. Supported end-to-end graphs can
  fan out up to two governed read-only workers, then return to the serial
  primary lane. Experimental isolated-writer waves use disjoint Git worktrees,
  child verification, explicit user integration, a recoverable publication
  checkpoint, and fresh combined-workspace verification or a clearly recorded
  user waiver.
- **Recoverable, inspectable work.** Sessions survive interruption, completed
  turns are flushed to stable storage, ambiguous mutations are never replayed,
  file changes are reviewable and undoable, and permission decisions and
  outcomes are written to an attributable, bounded audit ledger.
- **Your models, configured without editing JSON.** Setup verifies that a
  model both answers and accepts tool definitions before saving it, shows each
  model's context window and output cap with where the numbers came from, and
  offers only the reasoning-effort levels that model accepts. `/providers`,
  `/model`, and `/effort` change providers, models, limits, and effort inside a
  running session. On Anthropic, Azure Foundry, and Bedrock Claude routes, the
  model's signed thinking is carried across tool calls so it continues its
  reasoning instead of starting over.
- **A complete coding loop in one binary.** Streaming provider support, atomic
  edits and patches, Git inspection and scoped commits, build/test detection,
  LSP diagnostics and navigation, background processes, image input, web
  search/fetch, MCP (protocol 2026-07-28, negotiating down for older servers),
  skills, hooks, and governed multi-agent delegation all use the same
  permission and lifecycle machinery. `collo --web` serves the same interface
  in a local browser tab.

See the [feature overview](docs/FEATURES.md) for the complete list. The exact
generated implementation status is in the
[capability matrix](docs/CAPABILITIES.md); security guarantees and limits are
defined in the [security model](docs/SECURITY.md).

## Install

### macOS and Linux

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://raw.githubusercontent.com/robert-mcdermott/collomia/main/install.sh | sh
```

This installs the latest stable release to `$HOME/.local/bin`, verifies its
SHA-256 checksum, and replaces an existing binary only after the download passes
its version check. It does not use `sudo` or modify `PATH`.

### Windows

Run in PowerShell:

```powershell
irm https://raw.githubusercontent.com/robert-mcdermott/collomia/main/install.ps1 | iex
```

This installs to `%LocalAppData%\Programs\Collomia`, verifies the checksum and
binary, and adds that directory to the current user's `PATH`. It requires
neither elevation nor an execution-policy change; open a new terminal after the
install.

For version pinning, direct downloads, provenance verification, upgrades,
rollback, uninstall, and unsigned-binary guidance, see
[Installing Collomia](docs/INSTALLING.md).

## Configure and start

Run the setup wizard:

```sh
collo setup
```

The wizard finds running local model servers and recognized hosted-provider
credentials, lets you choose from available models, and verifies both ordinary
completion and tool support. It then shows the model's context window and
maximum output, saying whether each came from the endpoint, a published table,
or an assumption, and lets you type your own values; when nothing could
establish a limit it asks rather than guessing. For a model that reasons, it
offers the effort levels that model accepts and checks your choice with one
request. It writes a user-level configuration without storing an API key in
the file. Running `collo` with no configured provider opens the same flow and
continues directly into the first session after verification.

Inside a session, `/providers` runs the same setup and applies the result
immediately. Choosing a configured provider opens a menu to re-verify it, make
it the default, switch or add a model, edit its connection, temperature, or
headers, rename it, or remove it. `/model` switches models with each model's
own limits, and `/effort` changes reasoning effort for the rest of the session.
Re-running setup keeps settings you added by hand. See
[adding or changing a provider](docs/USER_GUIDE.md#adding-or-changing-a-provider-later)
and [token limits](docs/USER_GUIDE.md#the-two-token-limits-and-what-happens-when-you-omit-them).

Then start Collomia in a repository for development, or any folder for Work:

```sh
cd /path/to/project
collo

cd /path/to/work-folder
collo --mode work
```

Add `--web` to open the same interface in your browser instead. It is served
only on loopback with a fresh access token per launch; see the
[browser terminal](docs/USER_GUIDE.md#browser-terminal) notes.

Useful checks:

```sh
collo doctor
collo config show
collo capabilities
```

For a manual or scripted configuration, use `collo init --global
--with-reference`, edit the generated strict JSON with its generated editor
schema, and run `collo config validate --strict`. The
[user guide](docs/USER_GUIDE.md) documents every provider and setting.

Security-critical containment lives under `permissions`: `sandbox`,
`command_env`, `network`, `commands`, `sandbox_allow_network`,
`sandbox_egress`, `sandbox_allow_read_outside_workspace`,
`sandbox_tool_caches`, `allow_outside_workspace`, `protect_credentials`,
`publication`, `unanalyzed_commands`, `read_only_commands`, and `work_reach`.
Their
platform-specific semantics and safe combinations are defined in the
[security model](docs/SECURITY.md), not duplicated in the starter file.

The top-level command surface is intentionally small:

| Purpose | Commands |
| --- | --- |
| Work and automate | `collo run`, `collo review`, `collo verify`, `collo replay` |
| Set up and inspect | `collo setup`, `collo init`, `collo config`, `collo doctor`, `collo capabilities` |
| Trust and security | `collo trust`, `collo policy`, `collo auth`, `collo audit` |
| Sessions and extensions | `collo sessions`, `collo skills`, `collo mcp` |
| Evaluate models | `collo eval` |
| Diagnostics and integration | `collo support`, `collo completion`, `collo schema`, `collo version` |

## Task profiles and execution strategies

**Developer** is the default task profile. It assumes software or repository
work and prefers repository inspection, scoped edits, and build/lint/test
evidence.

**Work** is the general-purpose task profile. It does not require Git, and by
default its turns end when the model stops calling tools, with no reminder or
gate from the runtime. Select it at startup with `collo work` or
`collo --mode work`, in a session with
`/mode work`, and in headless use with `collo run --mode work ...`. The choice
is persisted per session. See the [Work mode contract](docs/WORK_MODE.md).

Work mode uses the available tools and user-installed skills to choose an approach
for your request. It does not require a starter project or bundled workflow.
See [Work mode](docs/WORK_MODE.md) for capabilities and the evidence contract
that applies under `strict`.

**Standard execution** is the default: describe the task and Collomia works through
its ordinary governed tool loop. `max_iterations` is a consecutive no-progress
lease (24 cycles by default). The independent `max_turn_iterations` bounds each
user turn at 256 provider responses by default. Use `--max-turns 500` for a longer
task or `/limits 500` in the TUI, including while it runs. See
[completion and recovery](docs/COMPLETION.md).

Under `options.completion: "strict"`, completion uses the same file-evidence
rules in Developer and Work. Disposable helpers belong in `.collomia-tmp/`,
which neither the turn summary nor `strict` counts. Executable discovery is available during planning through
`inspect_environment`, and command tools preserve the PATH used to launch
Collo. See [runtime discovery](docs/USER_GUIDE.md#runtime-discovery-and-command-path).

**Orchestrated Goal** is an explicit per-session option for work where a durable,
inspectable graph and runtime-owned completion gates justify the additional
overhead:

```text
/orchestrate Implement the feature, update its documentation, and verify it
/orchestrate status
/orchestrate approve
```

A finished graph stays attached so you can still inspect it; `/orchestrate done`
releases it and returns the session to Standard mode, and for a goal with
nothing left to run your next ordinary prompt does the same. Saved graphs remain
inert until explicitly resumed. Graph bounds are visible,
user-configurable, and extendable by the user; `/orchestrate extend`
replenishes worker and attempt allowances as well as the aggregate envelope,
retaining accepted work. Bounds never weaken permission, scope, verification,
or publication gates. Read the
[Orchestrated Goal guide](docs/USER_GUIDE.md#orchestrated-goal)
for choosing the mode and operating it, and the
[architecture strategy](docs/ORCHESTRATION_STRATEGY.md) for its evidence,
authority, and recovery contracts.

The initial Work profile uses Standard execution only. Orchestrated Goal and
write-capable delegates remain Developer-only because their state and isolation
contracts are Git-backed; Collomia refuses that combination explicitly.

## Evaluating a model

`collo eval list` previews the balanced coding/Work quality tasks without model
calls. Use `collo eval run --live --provider NAME --output NEW_DIRECTORY` for
bounded trials, then `report`, `review`, and `compare` to inspect scorecards and
record acceptance. See [Quality evaluations](docs/QUALITY_EVALUATIONS.md) for
the two-task smoke test and repeated baseline workflow.

## Documentation

| Topic | Documentation |
| --- | --- |
| Install, upgrade, rollback, uninstall | [Installing](docs/INSTALLING.md) |
| Setup, providers, configuration, TUI, tools, workflows | [User guide](docs/USER_GUIDE.md) |
| Security boundaries and platform sandbox details | [Security model](docs/SECURITY.md) |
| Current implementation status | [Capability matrix](docs/CAPABILITIES.md) |
| Product feature overview | [Features](docs/FEATURES.md) |
| Beta suitability and known limits | [Beta status](docs/BETA.md) |
| Headless JSONL and CI/cron examples | [Automation](docs/AUTOMATION.md) |
| General-purpose non-software tasks | [Work mode](docs/WORK_MODE.md) |
| Orchestrated Goal design and evidence | [Orchestration strategy](docs/ORCHESTRATION_STRATEGY.md) |
| Configuration, session, and event compatibility | [Compatibility policy](docs/COMPATIBILITY.md) |
| Linux Landlock setup | [Linux sandbox guide](docs/LINUX_SANDBOX.md) |
| MCP protocol coverage | [MCP protocol](docs/MCP_PROTOCOL.md) |
| Testing and evaluation | [Testing](docs/TESTING.md) |
| Restart recovery and workspace checkpoints | [Standard recovery](docs/RECOVERY.md) |
| Retained task notes and earlier evidence | [Task context](docs/TASK_CONTEXT.md) |
| Real-model quality scorecards | [Quality evaluations](docs/QUALITY_EVALUATIONS.md) |
| Release process and verification | [Releasing](docs/RELEASING.md) |
| What changed in each release | [Changelog](CHANGELOG.md) |
| Current priorities and implementation history | [Roadmap](ROADMAP.md) · [history](docs/ROADMAP_HISTORY.md) |

## Build from source

Building requires the Go version declared in `go.mod` (currently Go 1.26.12):

```sh
git clone https://github.com/robert-mcdermott/collomia.git
cd collomia
go test ./...
go build -o collo ./cmd/collo
./collo --version
```

Development and release checks are documented in [Testing](docs/TESTING.md)
and [Releasing](docs/RELEASING.md). Security issues should be reported through
the private process in [SECURITY.md](SECURITY.md).

## License

Apache License 2.0. See [LICENSE](LICENSE).
