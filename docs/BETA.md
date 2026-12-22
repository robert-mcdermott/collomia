# Collomia beta status and known limitations

v0.9.0 asks less often, keeps a turn going through failures, and makes the
terminal easier to use. The [plan](V0_9_PLAN.md) lists every item.

- Whole scripts that only read run without a prompt, on macOS and Linux.
- The mouse selects, copies and pastes.
- Setup reports what is wrong, and `/model` lists every configured model.
- A turn waits out an overloaded provider or a dropped connection, and shortens
  a conversation that is too long for the model.
- The status line says what is happening, and edits show their change.

It also fixes security problems in v0.8.0: a macOS sandbox escape, and commands
that ran without asking and should not have. The
[changelog](../CHANGELOG.md) describes them.

**How v0.9.0 was checked.**

- It passed the automated suite on macOS, Linux and Windows, with the race
  detector.
- Two live runs in a terminal on macOS with `deepseek-v4.1-flash:cloud` through
  Ollama: a Developer bug fix and a Work data question. Selecting, copying and
  pasting were checked with mouse sequences sent to a real terminal session.
- On 2026-12-21 the user tried a build by hand and accepted it. Which parts were
  tried was not recorded.
- Not run: live sessions on Linux or Windows; any provider other than Ollama,
  so the changes for Anthropic and Bedrock have automated tests only; the gates
  of autonomy-plan waves D and E. Whether tasks finish faster or succeed more
  often was not measured.

**One default is looser than in v0.8.0**: more commands count as only reading.
`read_only_commands: "prompt"` asks about all of them, and the `hardened` preset
sets it.

v0.8.0, the release before, made Work a general-purpose agent for the machine it
runs on. It was the fourth wave of the [autonomy plan](AUTONOMY_PLAN.md), and
what follows about it still holds.

- Work's read-only tools, and shell commands that only print, read outside
  the workspace without a prompt. Credential stores still ask.
- A file tool can write outside the workspace after asking, and one answer
  allows that folder for the session.
- `run_in_user_terminal` hands a step that needs your password to your own
  terminal. It asks every time and runs outside the sandbox.
- A command that outlives its timeout keeps running as a background process.
- A read-only delegate can run commands the shell analysis marks read-only.

**How v0.8.0 was checked.**

- It passed the automated suite on macOS, Linux and Windows.
- The `autopilot` half of the wave's gate passed: five live tasks in folders
  with no Git repository, no prompts, using `deepseek-v4.1-flash:cloud`
  through Ollama. The outputs were judged by reading them, and the research
  note's claims were not checked against its sources.
- On 2026-12-20 the user drove three checks by hand in the terminal UI on
  macOS, in `workspace` mode, and all three passed: `sudo -v` through the
  terminal hand-off; a write to another folder answered with the folder
  grant, followed by a second write that did not ask; and a program granted
  once that did not ask on its second run.
- Not run: the gate's five tasks in `workspace` mode; the terminal hand-off
  on Linux; `send_input` and the timeout hand-off by hand; a delegate's
  command under `read_only_commands: "prompt"`; anything on Windows beyond
  CI.

**Two defaults are looser than in v0.7.0**: where Work reads, and what a
read-only delegate may run. `work_reach: "workspace"` keeps Work in its
folder, and the `hardened` preset sets it. See the upgrade notes in the
[changelog](../CHANGELOG.md).

v0.7.0 changed who decides that a turn is finished and
how often Collomia stops to ask. That was the first three waves of the plan,
and what follows about it still holds.

- The model ends a turn by not calling a tool. The completion controller of
  earlier releases is `options.completion: "strict"`.
- Commands that only read run without a prompt in every mode.
- In `autopilot`, a command the analyzer cannot read runs under the OS
  sandbox without a prompt, and the web tools are approved.
- Sandboxed commands can write the usual tool caches, and they see the parent
  environment without what looks like a secret.
- The approval dialog can deny with guidance, run an edited command, and
  approve a whole MCP server. Status-bar badges are clickable controls.

**How v0.7.0 was checked.** Unlike v0.6.0, its changes have not had the
user's manual acceptance.

- They passed the automated suite on macOS, Linux and Windows, and the live
  runs recorded in the autonomy plan, which used `deepseek-v4.1-flash:cloud`
  through Ollama.
- The plan's own gate for the completion change, a rerun of Kanban30 and
  three Work-mode acceptance tasks, has not been run.
- The approval dialog's new answers and the clickable controls are covered by
  automated tests and have not been driven by hand in a terminal.

**Six defaults are looser than in v0.6.0**: completion, read-only commands,
unanalyzed commands in `autopilot`, web tools in `autopilot`, tool caches, and
the command environment. Each can be set back; see the upgrade notes in the
[changelog](../CHANGELOG.md). The `hardened` preset keeps the v0.6.0 values of
`read_only_commands`, `unanalyzed_commands`, `sandbox_tool_caches` and
`command_env`.

The `strict` completion contract is unchanged from v0.5.x and an Orchestrated
Goal always uses it; see [completion behavior](COMPLETION.md). The v0.6.0
provider, model and MCP work is unchanged. These checks do not establish a
cross-model success rate or replace exact-tag cross-platform release CI.

Collomia is suitable for a public **technical beta** aimed at developers and
technical users who want an interactive, inspectable local terminal agent.
Beta means the core permission, session, provider, editing, Work, MCP, and
multi-agent paths are usable and heavily tested; it does not mean unattended
execution is risk-free or that every roadmap feature is complete.

W7a retained task context passed its offline and user manual-testing gates.
Bounded model notes and original evidence survive compaction/resume, but notes
can be stale, long/older requests require retrieval, and model use is not
guaranteed. W7b adds durable Standard obligations (kept only under `strict`
since v0.7.0) and bounded workspace checkpoints; it passed its offline and
user manual-testing gates. Interrupted actions require
inspection, retained history has explicit limits, and external effects cannot
be restored. See [Task context](TASK_CONTEXT.md) and [Standard recovery](RECOVERY.md).

Work mode remains general-purpose and uses available tools and user-installed
skills. The proposed bundled reporting workflow was withdrawn before acceptance.
Retained image inspection and XLSX structural checks are general tools; they do
not prescribe an analysis or document-generation method. Images require model
support, and structural validation does not prove calculations or appearance.

Under the default completion policy a failed, timed-out or interrupted command
is an ordinary tool result and never locks the session. Under `strict`,
observed ordinary native shell exits permit inspection and repair without a
manual recovery acknowledgement, failed checks still require resolution, and
interruptions and failed opaque external tools retain the recovery guard. Each
action retains its permissions, and remote mutations are not automatically
replayed. Command analysis cannot identify every effect hidden inside scripts.

## Appropriate beta use

- Interactive repository work with `permissions.mode: "ask"`.
- Work-mode research, analysis, document/data artifacts, knowledge retrieval,
  direct Q&A, and governed external actions in non-sensitive ordinary folders.
- Reviewable workspace edits backed by Git and Collomia's diff/undo tools.
- Provider, MCP, skills, hooks, LSP, web lookup, and headless evaluation in
  non-production environments.
- Default `auto` sandboxing after reviewing the platform-specific behavior and
  granting only the dependency roots a toolchain needs beyond the default
  tool caches.

Keep valuable repositories backed up, review permission dialogs and diffs, and
use ordinary Git branches for recoverability. Start with non-sensitive projects
when evaluating new providers, MCP servers, hooks, skills, or agent profiles.

## Important limitations

- Under the default completion policy the runtime does not check that work is
  finished, verified or correct. The model ends the turn, and a model that
  stops early or reports success it did not achieve is not caught.
  - The line under an answer reports observations only. It counts files
    changed through Collomia's file tools, so a file changed by a shell
    command is not seen, and "passed" means a recognized build, lint or test
    command exited zero after the last tracked change.
  - `nudge` adds at most one reminder per turn and never blocks.
  - `options.completion: "strict"` or a `stop` hook is the way to enforce a
    rule. See [Completion](COMPLETION.md).
- Read-only command approval is a judgement about a command's text, on macOS
  and Linux only. Since v0.9.0 it follows whole scripts: loops, `cd`,
  variables, `$(…)`, `find -exec` and `xargs`. The list is closed and
  conservative, but a symlink inside the workspace that points outside it is
  followed, and what the command prints goes to the model provider like any
  tool result. It is withheld while any rule asks or denies by path. Set
  `read_only_commands: "prompt"` to be asked about every command.
- Since v0.8.0, Work reads outside its workspace without a prompt. Credential stores are recognized by location and file
  name, so a secret kept in an ordinary file is read like any other file, and
  a symlink to a credential file is followed. What Work reads is sent to the
  model provider. Set `work_reach: "workspace"` to keep Work in its folder.
- Since v0.8.0, a read-only delegate can run commands the shell analysis
  marks read-only. That is a reading of the command's text, not a boundary.
  Remove `run_command` from an agent profile's `tools`, or add it to
  `disabled_tools`, to keep delegates on the file tools alone.
- A turn that waits out a provider failure can take about two minutes longer
  before it gives up. A reply that was cut off is asked for again, so the
  provider may charge for both.
- Selecting with the mouse needs `options.mouse`, the default. Over SSH a copy
  goes through the terminal's own clipboard sequence, which some terminals
  refuse and which cannot report failure. Pasting with a click is not
  available there; use the terminal's paste key.
- A command run through `run_in_user_terminal` runs as you, outside the
  sandbox, with your terminal. Collomia shows the exact command and asks
  every time, and that prompt is the only control. It is available in the
  interactive terminal UI on macOS and Linux, not headless and not on
  Windows.
- A folder allowed for a Work session, and its scratch directory, are
  writable by sandboxed commands as well as by the file tools. The grant
  lasts for the process. On Windows the scratch directory's privacy comes
  from the user profile's inherited access rules, not from a mode Collomia
  sets.
- The default command environment under a sandbox is a filter by name and
  shape, not a boundary. A secret under an unremarkable name that the
  configuration does not use reaches commands, and `SSH_AUTH_SOCK` passes by
  design, so a command can have the SSH agent sign with the keys it holds.
  `command_env: "minimal"` is the stricter allowlist.

- `collo eval` is an experimental, controlled Standard-mode quality harness
  with 12 synthetic coding/Work tasks. Machine checks and human acceptance are
  separate; source-writing rubrics need review. It does not measure live web
  research, the user's full MCP/skills environment, durable restart, forced
  compaction, or Orchestrated Goal. Live calls are opt-in and missing usage
  stops a batch. The initial GLM baseline passed 24/24 machine checks but prose
  review found unsupported details and a technical explanation error; these fixtures do
  not establish a SOTA ranking. See [Quality evaluations](QUALITY_EVALUATIONS.md).

- Under `strict`, Work's final-artifact gate checks current-turn validated files and declared
  deliverables, not every file a script might create or every remote effect.
  Artifact roles are model-authored task intent. Rechecks are bounded to 64
  receipt paths and 64 declarations per turn, with at most 64 MiB per file;
  they are point-in-time checks, not locks against later edits. They establish
  byte/target freshness, not factual or visual quality. Receipts are not trusted
  across restart; open-plan deliverables need fresh validation. External
  response loss remains uncertain until safe read-back or user clarification;
  this gate does not add connector-specific reconciliation or automatic replay.
- Rejected terminal provider responses stop explicitly rather than continuing
  automatically. Partial text and prior workspace effects remain; inspect them
  before continuing. Legacy compatible endpoints with nonempty payloads and no
  stop reason remain supported, and natural-language refusals without a provider
  refusal field cannot be identified reliably. Standard retry recovery requires
  the same tool and complete arguments; changed operations need an explicit
  alternative receipt. `read_file` can page through large inputs, but a single
  returned line must fit within its 1 MiB page and scanning to a late line takes
  time proportional to the preceding input.
- Thinking summaries display only readable text emitted by the selected
  adapter/model, and are kept with each answer so reopened sessions show them
  (64 KiB per response, truncation stated).
  - Claude models that think by default are asked for summarized display.
    Other providers' thinking is shown only when their API returns it.
  - Signed thinking is carried between requests only on the Anthropic,
    Foundry-Claude, and Bedrock-Claude routes. A refusal falls back to not
    carrying it. Follow the gated
  [improvement plan](IMPROVEMENT_PLAN.md) for provider/state follow-up work.
- Sandboxing defaults to capability-aware `auto`, while command network access
  and broad command reads remain available for compatibility. On macOS and
  Linux the usual tool caches are writable by default, which means a sandboxed
  command could tamper with a cache that a later build outside the sandbox
  uses; a cache outside that list may still need a narrow writable grant.
  Sandboxed commands receive the filtered environment by default, and Windows
  AppContainer always confines user-data
  reads and blocks ordinary unpackaged localhost services. `auto` warns and
  continues when a backend is unavailable; use `require` for fail-closed
  operation.
- Endpoint-scoped policy for commands — host rules, the `network: "scoped"`
  posture, and per-capability session grants — describes only the endpoints a
  command's own text names. A program that opens a socket without naming it on
  a command line is invisible to that layer. OS-enforced per-host egress does
  exist as opt-in `sandbox_egress: "scoped"`, but it is experimental and macOS
  only: Landlock filters TCP by port rather than address, and Windows
  AppContainer cannot reach a loopback broker at all, so neither platform gets
  an enforcement claim it could not keep. The built-in `web_search` and
  `web_fetch` tools are the exception to all of this — Collomia opens those
  connections itself and enforces a public-internet-only address boundary that
  no configuration can disable.
- Credential files are protected by conventional location, not by detecting
  secret material. Reaching one prompts by default and is not covered by a
  broad approval, but a key stored somewhere unconventional is not recognized,
  and the check describes what a command's text names rather than what a
  running process opens. Redaction does not sit between a tool result and the
  provider, so a secret an agent legitimately reads still reaches the model.
- `autopilot` is not a promise that arbitrary commands are safe. Built-in
  catastrophic denials, policy, and OS sandboxing reduce risk but do not replace
  review, backups, source control, or host isolation.
  - A command the analyzer cannot read, such as `python3 -c "…"` or
    `bash -c "…"`, runs without a prompt when the OS sandbox will confine it.
    The sandbox confines writes. Unless `sandbox_allow_network` and
    `sandbox_allow_read_outside_workspace` are off, such a command can still
    use the network and read files outside the workspace.
    `unanalyzed_commands: "prompt"` restores the prompt.
  - It approves the built-in `web_search` and `web_fetch`, which read the
    public internet only.
  - It does not approve everything: MCP tool calls and other actions
    classified as external risk still require a rule, a session grant, or a
    person, and neither does it approve publishing.
- Publishing, deploying, and pushing require their own decision by default
  (`permissions.publication`), covering package and container registries,
  source remotes, code-forge writes, infrastructure applies, and commands run
  on another host. This is a policy layer, not enforcement: it reads what a
  command's text says it will do, so a build script that uploads an artifact
  without naming the operation is outside its view, its catalogue of publishing
  tools is finite, and it cannot distinguish `kubectl apply` against a local
  cluster from the same command against production. Set it to `off` to restore
  the behavior of earlier releases exactly.
- macOS and Windows release binaries are not yet platform code-signed or Apple
  notarized. Release provenance is signed through GitHub/Sigstore instead.
- `run_command` with `pty: true` and `collo --web` now work on every supported
  platform. Windows uses a pseudoconsole, which requires Windows 10 1809 or
  later; on anything older the console cannot be created and the command
  reports that rather than running without terminal semantics. Windows has no
  signal equivalent to SIGTERM, so cancelling a pseudoconsole session closes
  the child's console input and terminates the job after a short grace period
  rather than asking politely first.
- MCP OAuth, experimental tasks, resource subscriptions, audio passthrough,
  annotations, and argument-level permission matching remain incomplete.
- LSP code actions are not implemented. Diagnostics, `find_definition`,
  `find_references`, `format_file`, and the lexical symbol index are available
  now, and each language server must be installed for its language.
- The built-in web tools read the public web and nothing else. They cannot
  reach a local development server, an intranet host, or a cloud metadata
  endpoint, and that boundary has no configuration escape — use `run_command`
  with `curl` for anything inside your own network. They do not run
  JavaScript, so a page that renders its content client-side comes back as a
  near-empty shell with a note saying so rather than as the article. Search
  parses DuckDuckGo's HTML endpoints, which can change without notice; a
  layout change is reported as an engine failure rather than as "no results",
  and bursts of searches are rate limited per address. Page content is
  untrusted external data: it arrives inside a provenance frame, but framing
  guides a model rather than constraining it, and the controls that actually
  hold are the permission pipeline and the address boundary.
- Orchestrated Goal is an optional TUI workflow for **evidence-gated durable
  execution**. End-to-end graphs made of `primary` and `read_only` nodes are a
  supported capability: the model proposes the dependency graph, but the
  runtime owns readiness, attempts, evidence freshness, recovery, accounting,
  and terminal state. Up to two independent read-only workers can run in
  parallel before work returns to the serial primary lane. Ambiguous mutating
  actions are never replayed after interruption, and saved graph bytes remain
  inert until the user explicitly resumes or retries them.
- The `isolated_write` candidate wave is still experimental. It runs at most
  two pairwise-disjoint writers in retained Git worktrees, verifies them there,
  and stops at `awaiting_review` without changing the parent workspace. There
  is no automatic candidate selection or integration. Publishing a candidate
  requires `/orchestrate integrate <node-id>`, followed by fresh combined-
  workspace checks through `/orchestrate verify` or a written user waiver.
  Interrupted publications must be reconciled before integration,
  verification, or waiver can continue.
- Orchestrated Goal requires explicit per-session user activation through
  `/orchestrate <goal>` and `/orchestrate approve`. Configuration, repository
  content, a saved graph, and headless flags cannot enable it. Its aggregate
  iteration, token, cost, and active-time limits are user-configurable and can
  be explicitly extended, but extensions never weaken permission,
  verification, write-scope, or publication gates. A finished graph stays
  attached until it is released: `/orchestrate done` returns the session to
  Standard mode, and a `done` or `cancelled` graph is released by your next
  ordinary prompt. Optional node cancellation,
  recursion, and automatic candidate ranking are not implemented. See the
  [Orchestrated Goal guide](USER_GUIDE.md#orchestrated-goal) for operation and
  the [strategy](ORCHESTRATION_STRATEGY.md) for the durable authority and
  maturity contract.
- Work mode is a task/evidence profile, not a new permission or isolation
  boundary. It supports non-Git folders and validates common artifact
  structure/content at a path and digest, but that receipt does not prove
  factual correctness, source quality, accessibility, or visual polish.
  Review important reports and decisions yourself. The initial release uses
  Standard execution and refuses Orchestrated Goal and write-capable
  delegation until those Git-backed mechanisms have a designed non-Git state,
  isolation, recovery, and publication contract.
- Standard mode's `max_iterations` is a consecutive no-progress lease rather
  than a whole-turn guillotine. Novel tool evidence renews it; equivalent
  repeated output does not. Independent `max_turn_iterations` (256 by default)
  stops continuous churn; `--max-turns` and live `/limits` let users raise it. Under `strict`, after a verification gap is named, Collomia
  explains why an ad hoc or composed passing command did not count and emits a
  receipt when a recognized check does count. If proof alone remains missing,
  the terminal outcome is `needs_verification`, not a claim that the work is
  blocked. Unscoped recognition remains conservative. Explicit scoped checks can use
  custom scripts; their exit status and file freshness are observed, but test
  adequacy is not certified. A trivial always-passing check is insufficient
  evidence of functionality even when its process receipt is valid.
- Prompt caching is requested on the Anthropic Messages routes only, with the
  provider's default five-minute lifetime, so a session resumed after a longer
  pause pays a full uncached prompt again. OpenAI-family endpoints cache
  implicitly and need nothing from Collomia. Bedrock is declared without cache
  support on purpose: its cache points vary by model and region and fail the
  whole request rather than being ignored, so support waits until it can be
  qualified against a real deployment. An endpoint that rejects a cache
  breakpoint disables caching for the life of the process after one wasted
  request, which is correct but costs that request.
- `collo setup` proves a provider configuration with two real requests before
  writing it, but that is a reachability and tool-acceptance check rather than a
  judgement about the model: one that answers a trivial prompt and accepts a
  tool definition can still be too weak to drive an agent usefully. Azure
  OpenAI and Bedrock are configured by naming their fields rather than by
  enumeration — deployment listing needs the ARM management plane and Bedrock's
  `ListFoundationModels` needs a dependency Collomia does not carry — so a
  mistyped deployment or a region without model access is caught by the
  verification step rather than prevented by a list, and sovereign-cloud
  endpoints are untested. Setup writes the user-level configuration only, never
  a repository's `.collomia.json`. It can store a key in the OS credential
  manager on macOS and Windows; other platforms, including Linux, have no
  supported backend, so a key there is referenced by environment-variable name
  and must be exported by the user.
- Provider behavior still depends on the selected model, account, deployment,
  regional availability, and upstream API changes. Use the capability display,
  `collo doctor`, and live provider qualification before relying on a hosted
  endpoint.
- The project has extensive automated security tests, and continued
  adversarial testing remains ongoing beta work. Passing an assessment is not
  a claim that unattended execution is risk-free.
- Configuration, event, and session formats have explicit version checks and a
  documented [compatibility policy](COMPATIBILITY.md), but downgrading a global
  state directory after a newer release has written to it is not guaranteed.
- Durable-session write failures fail visibly and block later provider/tool
  boundaries. An action already executing at the instant of a disk failure or
  process death may still have taken effect; resume marks it interrupted and
  requires inspection instead of replaying it.
- The audit ledger records what Collomia's permission layer decided and what
  the resulting execution returned; it is not a system-call audit, so a program
  that was approved and then opened a socket or read a file on its own is
  outside its view. A ledger write failure does not stop the agent loop, but it
  is reported and declared in the file as a gap, so an incomplete record never
  reads as a complete one — check with `collo audit` or `collo doctor`.
  Redaction is best-effort pattern matching, so review a ledger before sharing
  it.

Do not advertise the beta as safe for unattended production changes,
deployments, credential-bearing automation, or security-critical environments.

## Reporting problems

Run `collo doctor` first. For reproducible runtime failures, note the opaque
`err-…` identifier and create a privacy-conscious bundle with:

```sh
collo support bundle
```

The default bundle excludes configuration values, prompts, source files,
session transcripts, audit content, and logs. Review any bundle before sharing
it. Use the repository's [security policy](../SECURITY.md) for vulnerabilities;
use an ordinary issue for non-sensitive defects and usability feedback.
