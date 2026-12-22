# Collomia — High-Level Feature and Security Summary

By default the model decides when a Standard turn is finished, and the runtime
reports what it observed in one line under the answer. The evidence-checking
completion controller of earlier releases is `options.completion: "strict"`;
an Orchestrated Goal always uses it. See [Completion](COMPLETION.md).

_Updated for v0.9.0 release preparation, 2026-12-21; source reviewed at `9812e13`.
Features are implemented unless identified
as experimental or unsupported; the generated
[capability matrix](CAPABILITIES.md) is the canonical current status._

- **Deployment and platform support**

  - Distributed as a single Go binary.
  - CI-tested on macOS, Linux, and Windows.
  - Provides an interactive terminal UI, a machine-readable headless mode, and an embedded browser terminal.
  - Designed as a local-first tool: sessions, configuration, trust records, and audit data remain on the user’s machine.
  - Checksum-verifying macOS/Linux and Windows installers validate the downloaded binary's reported version before replacing an existing installation.
  - The Windows installer supports AMD64 and ARM64, requires no elevation, works through the in-memory PowerShell installation form without changing execution policy, and updates the current user's PATH by default with an explicit opt-out.
  - Licensed under Apache 2.0.

- **Interactive user experience**

  - Full-screen terminal interface with 20 themes, light and dark, syntax highlighting, tabs, status indicators, command palette, responsive layouts, and configurable keybindings.
  - Honors `NO_COLOR`, includes a color-independent `plain` theme, and supports configurable alternate-screen behavior.
  - Integrated approval, question, diff, and hunk-review dialogs.
  - `collo work` starts the interactive session in the Work task profile in the current folder.
  - On macOS and Linux, `run_in_user_terminal` lets the model propose one command for the user to run in their own terminal, for a step that needs a password or an interactive sign-in. Collomia shows the exact command and asks every time, no rule or autonomy mode approves it, and it runs outside the sandbox as the user; the model receives the output and exit status.
  - The approval dialog can also deny with typed guidance that reaches the model as the refused call's result, run a command the user edited (assessed and ruled on from scratch, with no lasting grant), and approve every tool of one MCP server for the session.
  - Full-screen change review supports responsive unified and side-by-side diffs, folding, file and hunk navigation, line numbers, and safe external-editor handoff.
  - Activity center, session status dashboard, transcript browser, prompt history, draft preservation, and notifications.
  - Workspace-aware `@` file and folder selection, saved prompt insertion, and image attachments.
  - Text can be selected and copied with the mouse in the chat and the full-screen views, and pasted with a right or middle click. Copied text is as it was written, without frames or the line breaks of the window. The system clipboard is used locally and OSC 52 over SSH.
  - `alt+m` gives the mouse to the terminal and takes it back while the application is running.
  - With the mouse on, status-bar badges are controls: the model and autonomy badges open their pickers, and `✿ ▾` or `/controls` opens one menu for model, task mode, autonomy, reasoning effort, plan mode, completion policy, and mouse.
  - A one-line summary under each answer states what the runtime observed: files changed through tracked tools, and whether a recognized build or test passed, ran, failed, or was not run afterwards. It is never sent to the model.
  - A running turn can be steered by typing and pressing enter. Guidance arrives at the next iteration boundary, never interrupting an executing tool or a pending approval, and grants no permissions of its own.
  - The status bar keeps the cancel key visible at every terminal width, shortening or dropping lower-priority segments first.
  - Generates completion scripts for Bash, Zsh, Fish, and PowerShell without requiring a shell plugin.
  - Reduced-motion and reduced-dimming accessibility options.

- **Embedded browser terminal**

  - `collo --web` runs the same Bubble Tea interface through an embedded xterm.js client without requiring Node.js or npm.
  - The server binds only to loopback, creates a fresh 256-bit access token for each launch, requires the exact served origin, and permits one controlling connection.
  - Closing the browser connection terminates the PTY and child process group.
  - Browser mode runs on macOS, Linux, and Windows; the Windows backend uses a pseudoconsole and requires Windows 10 1809 or later.
  - It is a local single-user interface, not a remote collaboration service: it has no TLS, remote identity, reconnect, or observer mode and should not be exposed through a proxy or tunnel.

- **Headless operation and automation**

  - `collo run --jsonl` provides a versioned JSONL event stream for automation and integration.
  - `collo schema events` publishes the machine-readable event schema used by automation consumers.
  - Supports durable or ephemeral headless sessions.
  - Returns structured completion, failure, refusal, cancellation, and budget-exhaustion outcomes.
  - The turn summary is carried on the `turn.end` event's `text`, and `--completion-policy` selects the completion policy for a run.
  - Offline trace replay validates and renders recorded execution without loading configuration, providers, MCP servers, or tools.
  - Privacy-conscious support bundles exclude source code, prompts, session contents, audit records, and configuration values by default.

- **Configuration, instructions, and diagnostics**

  - A fresh installation has no invented provider or model. Interactive `collo` startup opens provider setup when none is configured and continues directly into the session only after verification; headless startup fails clearly and points to `collo setup`.
  - `collo setup` is a reusable provider-configuration flow: it lists configured providers for model changes and re-verification, probes local runtimes that are actually listening, reads each endpoint's own model catalog, and offers Azure and Bedrock as forms because neither is discoverable from a name and a key. The choice is proved with two real requests before anything is written — one completion, and one carrying a tool definition, since a model that answers prose but refuses tools cannot run the agent — and a failure names the endpoint, credential, or model at fault rather than reporting a status code. It asks before repointing `default_provider` and never writes an API key into a configuration file.
  - Setup shows each model's context window and max output with where the numbers came from: the endpoint (Anthropic's catalog, vLLM, LM Studio, OpenRouter-style catalogs, or the context Ollama is actually serving), a published table, or an assumption. It accepts overrides, asks rather than silently assuming when nothing established a value, and refuses a pair the loader would refuse. It offers the reasoning efforts the chosen model accepts and checks a chosen level with one request.
  - Re-running setup updates a provider in place and keeps settings it never asked about, such as headers, temperature, reasoning, pricing, timeouts, and unknown keys.
  - `/providers` (alias `/setup`) runs the same flow inside a session and applies changes live. A configured provider's menu covers re-verification, making it the default, switching or adding a model, editing its connection, temperature, or masked headers, renaming it (a stored key moves with it), and removing it (refused for the default and active provider).
  - Providers can hold per-model settings (`models`: limits, reasoning, pricing). `/model` applies the selected model's own settings, and a model without its own limits uses the catalog-reported or published ones rather than another model's. `/effort` changes the reasoning effort for the rest of a session.
  - Global and project configuration is schema-versioned, layered, origin-aware, and inspectable through `collo config show`.
  - Starter and commented reference configurations can be generated independently; reference JSONC files are documentation and are never loaded as active configuration.
  - `collo config validate --strict` detects unknown, misspelled, contradictory, and obsolete settings before a session starts.
  - User-wide and trusted project `AGENTS.md` or `COLLOMIA.md` files provide persistent coding conventions and repository-specific guidance without bypassing permissions or containment.
  - `collo doctor` checks the build, platform, merged configuration, repository trust, terminal, Git, provider credentials, MCP definitions, sandbox availability, and diagnostic storage.
  - `collo capabilities --markdown` exposes the generated implementation matrix, while `collo policy check` explains how a command would be classified without executing it.

- **Model and provider support**

  - Supports OpenAI and OpenAI-compatible endpoints such as Ollama, vLLM, and LM Studio.
  - Supports Anthropic-compatible APIs.
  - Supports AWS Bedrock ConverseStream and Bedrock Mantle.
  - Supports Azure OpenAI and Azure AI Foundry, including API-key, bearer-token, and Azure credential-chain authentication.
  - Provides model discovery and a capability registry covering tools, streaming, reasoning, images, structured output, usage reporting, caching, parallel tools, context limits, and endpoint compatibility.
  - Contradictory or unsupported model configurations fail before a provider request is sent.
  - Provider failures are classified, with bounded retries, backoff, jitter, `Retry-After` handling, configurable timeouts, and circuit-health reporting. A turn outlasts a dropped connection or an overloaded provider: it waits, says why and for how long, and sends the request again up to five times.
  - Streaming output normalizes text, reasoning, tool-call arguments, usage, warnings, and errors across providers.
  - Readable thinking is kept with the answer it preceded, so reopened sessions show it; synchronous fallbacks extract it too. On the Anthropic, Azure Foundry-Claude, and Bedrock-Claude routes, signed thinking is replayed verbatim to the endpoint that issued it so the model keeps its reasoning across tool calls, and Claude models that think by default are asked for summarized display. A refused replay falls back to not replaying rather than failing the turn.
  - Prompt caching is requested automatically on Anthropic-compatible routes, where the stable prefix of tool schemas and system prompt is otherwise resent in full on every call of a turn. OpenAI-family endpoints cache implicitly; Bedrock is declared without support rather than sending a cache point that varies by model and region.
  - Reported token counts always describe the whole prompt, with cache reads and writes broken out and priced separately.

- **Built-in web access**

  - `web_search` searches DuckDuckGo's no-JavaScript endpoints without an API key, account, or additional configuration.
  - Search failover declares every endpoint it may contact, distinguishes engine/parsing failures from an empty result set, and reports DuckDuckGo throttling as rate limiting.
  - `web_fetch` retrieves one HTTP(S) URL as readable text, markdown with resolved links, or the unchanged textual response body.
  - HTML extraction removes scripts, styles, navigation, headers, footers, asides, and hidden content while preserving useful headings, lists, code blocks, and tables; JSON, plain text, and source files pass through unchanged.
  - Fetches are bounded by a 30-second retrieval timeout, a 5 MiB response limit, and a 1 MiB extracted-text limit; oversized tool output uses the ordinary session artifact mechanism.
  - The tools can reach only the public internet. Connect-time IP checks reject loopback, private, link-local, cloud-metadata, carrier-grade NAT, multicast, documentation, benchmark, and reserved address ranges, including IPv4-mapped and NAT64 forms.
  - The public-address guard cannot be disabled through configuration, inherited proxy settings are ignored, URL credentials are stripped, and no cookie jar is retained.
  - Same-site redirects may be followed, but a redirect to another site is reported and must be fetched as a separate action.
  - Both tools carry external risk, declare their destination hosts for scoped permission rules or session grants, and frame returned material as external data rather than authoritative instructions.
  - Sites that require JavaScript, bot challenges, or browser-specific TLS behavior may still refuse retrieval; the tools do not solve challenges, rotate identities, or bypass site policy.
  - Either tool can be removed from the active tool set through `options.disabled_tools`.

- **File and workspace tools**

  - Workspace-rooted file reading, directory listing, and text search.
  - In the Work profile, the read-only file tools resolve any path (`permissions.work_reach`, `anywhere` by default). Credential stores are ruled on first, and a search started outside the workspace skips them and says how many it skipped.
  - In the Work profile, a file tool can write outside the workspace: the write asks in every autonomy mode, and one answer allows that folder for the session, for the file tools and for sandboxed commands. The home directory, a filesystem root, and a folder holding a credential store are never offered as a grant. A folder that does not exist yet is created once the write is approved.
  - A Work session has a private scratch directory under `~/.collomia/scratch/`, removed at the end of the session if empty and otherwise after 30 days without a write.
  - Atomic file creation and replacement with mode preservation and undo support.
  - Exact-match editing and multi-file patch application.
  - Patch operations are prevalidated, protect against unsafe paths and symlink traversal, and produce machine-readable change sets.
  - Filesystem protections address symlink races, hard-link aliasing, path traversal, and time-of-check/time-of-use risks.
  - Oversized tool results are stored as bounded artifacts that can be read incrementally.
  - Image and artifact quotas prevent unbounded context growth.

- **Command execution**

  - Foreground and background command execution with live output.
  - Timeouts, output limits, cancellation, and process-tree termination.
  - Under the default completion policy, a command still running at its timeout is handed to the background-process tools instead of being killed, and the model is told it has not finished. Commands run with a pseudo-terminal, and every command under `strict`, are still terminated.
  - A background process started with `stdin: true` can be answered with `send_input`; standard input stays closed otherwise.
  - Pseudo-terminal execution on every platform: a Unix PTY, or a Windows pseudoconsole whose child is created suspended and joined to a job object before it runs, so cancellation reaches the whole process tree with no window for a descendant to escape it.
  - Sandboxed commands default to a filtered environment: the parent's, without variables whose names or values look like secrets and without any credential the loaded configuration uses. It is a filter by name and shape, not a boundary, and `SSH_AUTH_SOCK` passes by design.
  - A documented minimal allowlist (`command_env: "minimal"`) also omits proxy settings, cloud profiles, and unrelated toolchain state; full inheritance remains an explicit compatibility option, and individual values can be supplied through the command itself or a wrapper.
  - Background-process listing, output retrieval, and termination through the `/ps` interface.
  - Background processes use the same permission and sandbox rules as foreground commands and are stopped when the session exits.
  - Command analysis recognizes risk based on the command’s likely outcome, rather than relying only on executable names.
  - On macOS and Linux, a command whose whole effect is to print — a closed, conservative list such as `ls`, `grep`, `git status`, and `git log | head` — is classified read-only. A flag that writes or executes, a path outside the workspace, a variable expansion, a redirection to a file, or network use takes a command off the list.
  - Outcome classification covers both destruction and publication, so applying infrastructure, pushing an image, opening a pull request, or publishing a package is treated as consequential rather than ordinary.
  - Read verbs and rehearsal switches such as `--dry-run` are excluded from publication classification, and a download-direction copy is distinguished from an upload.

- **Code intelligence and LSP**

  - Incremental, ignore-aware symbol indexing for Go, Python, JavaScript, TypeScript, and Rust.
  - Language Server Protocol integration for diagnostics, definition lookup, reference lookup, and file formatting.
  - Automatic or configured discovery of `gopls`, Pyright, TypeScript Language Server, and `rust-analyzer`.
  - LSP formatting is treated as a tracked file change and participates in undo and review.
  - Definition and reference requests can identify locations by file, line, and symbol without requiring the user to know an exact character column.
  - Read-only Git tools expose status, diff, log, and blame information. Separate `git_commit` and `git_branch` tools provide narrowly scoped writes under ordinary permission checks; `git_commit` declares its exact paths so credential protection can inspect what enters history, and neither tool pushes.
  - `/review` performs read-only review against uncommitted changes, a Git reference, or custom instructions.
  - `/verify` discovers and runs applicable build, lint, and test commands, preserving the resulting evidence.

- **Planning and agent workflow**

  - Developer and Work are persisted task profiles independent of execution strategy, planning state, and permission autonomy. Developer remains the software/repository default; `--mode work` and `/mode work` support non-Git Q&A, research, analysis, automation, knowledge retrieval, document artifacts, and governed external actions. The profile approves no tool and permits no publication; since v0.8.0 it does change where the session reaches on disk, as the file-tool and permission items describe.
  - Work leaves out the Git wrappers, the language-server tools, `detect_verification`, and `search_symbols`; an agent profile that names one keeps it.
  - Under the default completion policy, each user message carries a short context block for the model: the date and time, the folder, the platform and shell, the autonomy mode, whether commands are sandboxed, and the host for a session over SSH. It is saved with the session and not shown in the transcript.
  - `validate_artifact` emits a typed path- and SHA-256-bound structural/content receipt for bounded text, Markdown, JSON, CSV/TSV, XLSX, DOCX, PPTX, PDF, and binary files. It is available under every completion policy and creates an obligation only under `strict`, where Work also matches evidence to the outcome: analysis records inputs/calculations, research records sources/inference, and external actions retain receipts/read-back. Artifact validation explicitly does not claim factual correctness or visual quality.
  - The initial Work profile uses Standard execution and refuses Orchestrated Goal and write-capable delegation while those mechanisms depend on Git state tokens and isolated worktrees.
  - `options.completion` selects who decides a Standard turn is finished. `auto`, the default, is `nudge` for Developer and `trust` for Work: the turn ends when the model stops calling tools, answers stream as written, a failed, denied, or timed-out call is an ordinary tool result with no session lock, and the plan is a task list. `nudge` adds at most one reminder per turn, when source files changed, nothing ran afterwards, and the project has a build or test to run. `--completion-policy` and `/completion` set it for a run or a session.
  - `strict` restores the evidence-checking completion controller that the items below marked "under `strict`" describe; an Orchestrated Goal always uses it.
  - Structured plans can be created and updated through a dedicated planning tool; partial updates preserve omitted steps unless replacement is explicit.
  - Under `strict`, housekeeping errors and native input rejected before execution are correction feedback, not task-failure obligations. Supported plain Standard project builds capture input scope before execution when explicit verification metadata is absent; explicit scopes remain authoritative.
  - Plans are persisted with sessions and can remain pinned in the interface.
  - Under `strict`, in primary execution mode, a bounded completion controller refuses an ordinary final response while an active plan is unfinished, a terminal plan step lacks evidence/reason, a relevant project change lacks current verification, or an actual task failure lacks automatic recovery or a validated structured disposition. Failed calls are named by ID; `update_plan.resolved_failures` binds retries/alternatives to exact successful tool-call receipts and distinguishes unnecessary skipped attempts from genuine blockers. Recovery notices advertise bounded exact receipt candidates and distinguish provider-envelope call IDs from provenance identifiers embedded inside tool output. Refused or unrecognized verification is explained in the next tool result, and recognized proof receives a current-state receipt.
  - Under `strict`, the controller provides at most two deterministic continuation notices while actual completion gaps do not reach a new low; changing an invalid receipt guess, rewording a diagnostic, or adding a side failure cannot renew the allowance. Standard validation gaps list only the bounded workspace-relative tracked paths still outstanding, omit artifacts with accepted current receipts, and preserve a separate unknown-path warning. A verification-only terminal gap reports `needs_verification` rather than `blocked`. A final answer intercepted only for failed-tool bookkeeping is reused after a metadata-only resolution instead of regenerated. Planning mode remains able to finish with pending implementation steps, and an old terminal plan does not block an unrelated later question.
  - **Orchestrated Goal** is Collomia's optional evidence-gated durable execution workflow. The model proposes a bounded dependency graph; the runtime owns readiness, immutable attempts, evidence freshness, conservative recovery, aggregate accounting, and the terminal outcome. Standard mode remains the permanent default.
  - End-to-end graphs using the serial primary lane and at most two independently ready governed `read_only` workers are supported. The TUI-only flow requires `/orchestrate <goal>` followed by explicit approval; repository content, configuration, instructions, skills, hooks, model output, and persisted graph bytes cannot opt the user in.
  - Candidate-only `isolated_write` waves remain experimental. At most two pairwise-disjoint terminal writers work from one clean stable Git commit in retained worktrees, keep ordinary permission and hook checks, must stay inside declared scopes, and must pass the repository's detected verification in each child tree. A passing wave stops at `awaiting_review` with the parent unchanged.
  - Candidate publication is never automatic. The user-only `/orchestrate integrate <node-id>` applies one whole verified candidate under a durable recoverable checkpoint and ordinary integration permission; `/orchestrate verify` then checks the combined parent, while `/orchestrate waive <reason>` records a typed user judgement where no meaningful automated check applies. Interrupted publication blocks further integration, verification, and waiver until the prior bytes are restored or the user records that the current workspace is being kept.
  - A graph that reaches a terminal state stays attached so it remains inspectable, and owns the session's scheduling until it is released. `/orchestrate done` releases one that has finished and returns the session to Standard mode without deleting its transcript or evidence; for a `done` or `cancelled` graph the next ordinary prompt does the same before running. Release refuses a running graph, and refuses one still holding a user decision at `awaiting_review` or `awaiting_verification` — abandoning either remains `/orchestrate cancel`.
  - Graph state survives restart but remains inert until explicit resume. Multi-worker recovery preserves stable node order and spent allowance, closes interrupted attempts instead of resuming them in place, safely recomputes eligible reads, and never replays an ambiguous mutation. Retained worktrees remain attributable and have explicit reconcile/discard controls.
  - The whole-graph envelope defaults to 96 provider iterations, 1,000,000 charged tokens, $5 estimated cost when pricing is complete, and 30 active minutes. The user may size it through `options.orchestration_*` and grant another configured envelope with `/orchestrate extend`; repository-controlled input and the model cannot widen it, and no resource extension weakens permission, verification, write-scope, or publication gates.
  - Optional branches/node cancellation, automatic candidate selection or integration, and headless activation are not implemented.
  - Headless results preserve the schema-v1 `ok`/`error`/`cancelled` process status and add a goal-level `done`/`blocked`/`needs_verification`/`cancelled`/`budget_exhausted` outcome. Outside `strict`, a turn the model ended itself is `done`, `cancelled`, or `budget_exhausted`, never `blocked` or `needs_verification`.
  - The agent can request structured user decisions through a terminal dialog.
  - Tool iterations, tokens, cost, and elapsed time can be bounded.
  - Named profiles can define provider, model, role, reasoning effort, tools, skills, iteration limits, and financial or time budgets.

- **Session and context management**

  - Durable local sessions support resume, fork, rewind, crash recovery, and searchable transcripts.
  - Command-line session administration supports listing, inspection, renaming, archiving, unarchiving, and explicit deletion.
  - Session storage is append-only and fails safely if a required durable write cannot be completed.
  - Rewinding creates a new branch of the conversation; it does not silently replay tool actions.
  - Restoring branches the conversation and reverses the file changes recorded after that turn as one operation, refusing the whole operation and naming every affected file if anything changed outside Collomia. Commands, network calls, and other external effects are never reversed.
  - Automatic and manual context compaction preserve important evidence, including failed verification results. Old tool results are shortened first, and a request that is too long for the model is shortened and sent again.
  - Token and cost accounting is available per turn and per session, with configurable budget limits.
  - Images and other attachments are retained as governed session context.

- **Permission model**

  - Supports `ask`, `workspace`, and `autopilot` autonomy modes.
  - Autonomy modes affect approval behavior but are explicitly not presented as an operating-system security boundary.
  - Ordered `allow`, `prompt`, and `deny` rules can be scoped to tools, paths, commands, hosts, and MCP servers.
  - Per-capability approvals separate file access, command execution, network endpoints, and credential access.
  - A session grant covers only the exact declared capability; all required dimensions must be independently authorized.
  - Blanket tool approval and autopilot do not implicitly authorize protected credential access.
  - Read-only commands run without a prompt in every mode (`read_only_commands`, `allow` by default). Whole scripts are followed: loops, `if`, `cd`, variables, `$(…)`, `find -exec` and `xargs`; anything that cannot be followed asks. Rules, credential protection, one-time confirmations, and the `allowlist` posture are evaluated first, and the approval is withheld while any rule asks or denies by path.
  - In `autopilot`, a command the analyzer cannot read (`python3 -c`, `bash -c`, `$(…)`) runs without a prompt when the OS sandbox will confine it (`unanalyzed_commands`). A credential store, a publishing operation, or a destructive operation named in it still prompts, and with the sandbox off or unavailable it prompts as before.
  - In the Work profile, the read-only file tools and print-only commands read outside the workspace without a prompt in every mode (`work_reach`); a credential store still prompts, and so does a program that prints file contents when pointed at a folder holding one. It requires `sandbox_allow_read_outside_workspace`.
  - `autopilot` approves the built-in `web_search` and `web_fetch`; MCP calls and other external actions still need a rule, a session grant, or a person.
  - One session grant can cover every tool of an MCP server; a `deny` or `prompt` rule for one of its tools still wins.
  - Catastrophic command protections include non-overridable denials and one-time confirmation for narrowly legitimate destructive actions.
  - Publishing, deploying, and pushing are governed separately by `publication` (`off`, `prompt` by default, `deny`): package and container registries, source remotes, code-forge writes, infrastructure applies, and commands executed on another host are not covered by autonomy mode, a tool-wide approval, or an allow rule naming only an executable.
  - Rule `command` patterns match either an executable name or, when the pattern contains a space, an operation such as `npm publish` or `gh pr create`, so a policy can permit dependency installation while gating releases.
  - Permission enforcement is shared across foreground commands, background commands, PTYs, delegated verification, hooks, and other execution paths.

- **Monotonic containment policies**

  - Configuration is layered from built-in defaults through user, project, and environment settings.
  - Repository or project configuration may tighten containment but cannot weaken the user’s established security posture.
  - Monotonic enforcement applies to sandbox policy, sandbox network and outside-workspace reads, sandbox tool caches, the command environment, outside-workspace access, Work's reach, command posture, unanalyzed and read-only command handling, network posture, scoped egress, credential protection, publication posture, and containment presets.
  - Attempts by project configuration to weaken containment are refused and reported.
  - Only the global configuration owner can explicitly disable the operating-system sandbox.
  - Configuration inspection reports both effective values and their origins.
  - Strict schema validation catches unknown, misspelled, contradictory, or obsolete settings.

- **Containment presets**

  - `frictionless`, `standard`, and `hardened` presets expand into ordinary, inspectable configuration fields.
  - Explicit settings override preset-derived values.
  - Presets do not silently change the selected autonomy mode.
  - Hardened mode requires stronger sandbox, read, credential, publication, command, and network postures. It also keeps the minimal command environment, grants no tool caches, prompts for read-only and unanalyzed commands, and keeps Work in its workspace.
  - The current hardened preset does not itself disable all network access or enable the scoped-egress broker; those remain separate explicit choices.

- **Operating-system sandbox** — _experimental_

  - macOS containment uses Seatbelt through `sandbox-exec`.
  - Linux containment uses Landlock.
  - Windows 11 containment uses AppContainer with Job Objects.
  - Command writes are confined to the workspace, approved temporary locations, and, by default on macOS and Linux, the usual tool caches (`sandbox_tool_caches`); directories holding programs on `PATH` are not included.
  - Reads outside the workspace can optionally be prohibited.
  - Remote network access can be denied while retaining controlled loopback communication.
  - Sandbox state is always visible: contained, unsandboxed, or degraded.
  - `sandbox=require` fails closed if the requested backend cannot be established.
  - `sandbox=auto`, currently the default, visibly degrades and continues without OS containment if a backend is unavailable.
  - `sandbox=off` is an explicit global-only opt-out.
  - Process-group or job termination is used to limit orphaned subprocesses.

- **Network policy and scoped egress**

  - Network permissions may be scoped to specific hosts and endpoints.
  - Host policy considers declared HTTP endpoints and recognizable endpoints embedded in command text.
  - Endpoints that cannot be reliably interpreted remain undetermined and are not automatically treated as authorized.
  - Network and command postures participate in monotonic project-policy enforcement.
  - An experimental macOS scoped-egress mode blocks direct remote connections from sandboxed commands.
  - In scoped-egress mode, commands connect through a loopback `CONNECT` broker that may dial only hosts allowed by host-scoped policy.
  - The broker does not intercept or decrypt TLS.
  - Scoped egress fails closed when required and visibly degrades when used in automatic mode.
  - Scoped egress is opt-in and is not currently enabled by a containment preset.

- **Credential and secret protection**

  - `protect_credentials` supports `off`, `prompt`, and `deny`, with `prompt` as the standard posture.
  - Conventional credential stores and files receive special protection.
  - Credential access requires an exact rule or exact session grant; blanket approval is insufficient.
  - Under `deny`, no interactive grant can override the prohibition.
  - Optional provider-secret storage uses macOS Keychain or Windows Credential Manager and is managed through `collo auth set|list|status|import|rm`.
  - Credential values are never returned by the management commands, and interactive entry avoids command-line arguments and shell history.
  - Provider secrets follow defined configuration, environment, provider-family, and secure-store precedence; `collo auth status` reports which source won.
  - Linux has no credential-store backend, and there is intentionally no silent plaintext-file fallback.
  - Sensitive values are redacted from displays, diagnostics, support artifacts, and applicable logs.
  - Sandboxed commands receive a filtered environment by default, which drops secret-looking variables and the credentials the configuration uses; `command_env: "minimal"` is the stricter allowlist.
  - Credential recognition is primarily path- and convention-based rather than general content inspection.

- **Auditability and review**

  - File changes are presented for review before approval where required.
  - Multi-hunk `write_file` changes support individual hunk acceptance; other edit mechanisms support file-level review.
  - A JSONL audit ledger records every permission decision and execution outcome outside the workspace, readable through `collo audit` with filters for session, actor, tool, time window, and refusals, plus JSONL output for external tooling.
  - Every entry names the session and the actor that produced it — `primary`, or `agent:<profile>` with the delegated task id — so one workspace ledger holding concurrent delegated agents can still be separated into what each was permitted to do.
  - A ledger write failure does not stop the agent loop, but it is never silent: failures are counted, reported to the session once, and declared in the file as a gap entry stating how many entries were lost, since when, and why.
  - `collo audit` reports the record's integrity — declared gaps, unreadable lines, a generation discarded at rotation — before any entries, and `collo doctor` reports the same as a warning check, so an incomplete record is never read as a complete one.
  - Ledger growth is bounded by rotation at 64 MiB with one retained previous generation, and a rotation that discarded older history records that fact.
  - There is no configuration setting that makes a failed audit write stop an action; audit is fail-visible, not fail-stop, and is not one of the monotonically clamped containment fields.
  - The session status view exposes effective permissions, grants, sandbox state, network posture, and configuration origins.
  - Containment degradation is shown rather than silently hidden.

- **Repository and configuration trust**

  - Repository-provided `.collomia.json`, project skills, and project instructions are quarantined until the repository content is explicitly trusted.
  - Trust decisions are content-bound so meaningful changes can invalidate prior trust.
  - Project configuration cannot disable the sandbox or weaken global containment.
  - Project/global precedence and shadowing are inspectable.
  - Path, symlink, and workspace-boundary checks are consistently applied to repository-supplied resources.

- **MCP integration**

  - Supports trusted MCP servers over standard input/output and streamable HTTP, offering MCP 2026-07-28 and negotiating down to 2025-11-25 and earlier. Server questions work both as the 2026-07-28 input round trip and as older servers' mid-call requests, asked one request at a time.
  - Supports MCP tools, resources, prompts, progress notifications, and structured or rich content.
  - MCP-produced content is wrapped with external-data provenance so it is not treated as trusted system instruction.
  - Text, structured data, embedded resources, and images can be passed to capable models; safe textual markers are used for unsupported media.
  - MCP servers can be listed, inspected, added, removed, enabled, disabled, tested, refreshed, reconnected, and health-checked.
  - Runtime status includes protocol version, advertised capabilities, catalog state, errors, and connection health.
  - Failed or disabled servers have their tools withdrawn.
  - Tool-list changes can hot-refresh while preserving the last known good catalog on failure.
  - MCP resources can be browsed and previewed.
  - MCP prompts are expanded into editable user input rather than executed invisibly.
  - Interactive elicitation forms are supported; URL-based elicitation is declined.
  - Headless clients do not advertise elicitation that they cannot safely handle.
  - Server pinning records command, arguments, URL, environment-key names, and remote identity outside the repository; meaningful changes are flagged for review.
  - MCP tasks, resource subscriptions, and OAuth flows are not currently supported.

- **Skills system**

  - Skills use YAML front matter and may declare metadata and allowed tools.
  - Skill instructions, scripts, references, and assets are discovered progressively and loaded on demand.
  - Skills may be installed globally or supplied by a trusted project.
  - Project skills override global skills with visible shadow reporting.
  - Skills can be listed, inspected, created, installed, updated, removed, enabled, and disabled.
  - Skill inspection includes SHA-256 identity information.
  - Symlinked skill content is refused to reduce redirection and substitution attacks.
  - Project skills remain subject to repository trust and cannot bypass ordinary permissions.

- **Hooks and policy extensibility**

  - Hooks are available for session, prompt, permission, tool, file-change, compaction, subagent, and stop events.
  - Prompt and tool-start hooks can block an operation through defined exit status or decision JSON.
  - A `stop` hook can send a finished turn back to work with a reason, at most three times per turn.
  - Hooks can tighten policy or stop actions but cannot grant permission, bypass the sandbox, or weaken containment.
  - Hook execution remains within the same permission and trust framework as the rest of the system.
  - An optional external reviewer command receives structured action metadata before automatic non-read actions and may deny or escalate them, but can never turn a prompt or denial into an approval.

- **Multi-agent and delegated work**

  - Supports named primary and delegated agent profiles.
  - Delegated agents can have narrower model, role, reasoning, tool, skill, iteration, token, cost, time, and write-scope limits.
  - Delegated permissions can only tighten the parent’s authority.
  - A read-only delegate can run shell commands the analysis marks read-only; any other command is refused at execution without a prompt. The parent's rules, `read_only_commands`, the `allowlist` posture, and credential protection apply, and a delegate of a Work session that reads outside its folder does too. Orchestrated Goal workers and `/plan` run no commands.
  - A configurable FIFO scheduler manages global and per-provider concurrency.
  - Agents with disjoint repository-relative write scopes may run concurrently; overlapping or workspace-wide scopes are serialized.
  - Queue time participates in cancellation and timeout accounting.
  - Users can inspect, steer, and stop delegated work.
  - Candidate changes can be verified in retained worktrees and compared using read-only evidence.
  - Applying delegated changes requires freshness checks and guarded three-way comparison.
  - Non-overlapping changes may be composed; conflicts are surfaced rather than silently overwritten.
  - Delegated workflows do not automatically commit, merge, push, or delete worktrees.
  - Resumed sessions retain delegation evidence without rerunning prior tool actions.

- **Quality and supply-chain controls**

  - Offline agent evaluations cover search, bug fixes, refactoring, tests, review, refusals, injection resistance, recovery, rewind, compaction, delegation, and integration.
  - Includes provider contract tests, integration fixtures, parser fuzz smoke tests, and performance baselines.
  - Release workflows include cross-platform testing, race detection, vetting, installer tests, vulnerability scanning, evaluation gates, and native smoke tests.
  - Release artifacts include checksums, CycloneDX software bills of materials, and Sigstore/GitHub attestations.
  - Native platform signing and broader package-manager distribution remain incomplete.
  - Security reporting is documented through `SECURITY.md` and GitHub private vulnerability reporting.

- **Important security boundaries and limitations**

  - Collomia remains a technical beta; its documented controls are not a claim that unattended execution is risk-free.
  - The operating-system sandbox and scoped-egress broker are marked experimental.
  - Default `sandbox=auto` is fail-visible but fail-open; deployments requiring strict containment should use `sandbox=require`.
  - The standard preset permits command network access and outside-workspace reads unless explicitly tightened.
  - Under the default completion policy the runtime does not verify that work is finished or correct; the turn summary reports observations only. `strict` is the setting that checks evidence.
  - In `autopilot`, a command the analyzer cannot read is answered for by the sandbox, which confines writes; under the standard preset such a command can still use the network and read files outside the workspace.
  - Read-only classification and the filtered environment are judgements about text and names, not enforcement: a symlink inside the workspace is followed, and a secret under an unremarkable name that the configuration does not use reaches commands. Writable tool caches mean a sandboxed command could tamper with a cache a later build uses.
  - Work reads outside its workspace by default, and what it reads is sent to the model provider like any tool result. Credential stores are recognized by location and file name, so a secret kept in an ordinary file is read like any other file.
  - A command run through `run_in_user_terminal` is outside the sandbox and runs as the user; the approval prompt is its only control.
  - Provider HTTP traffic, remote MCP connections, hooks, and LSP processes run in the Collomia process and are outside the command sandbox and command egress broker.
  - MCP and skills are governed by trust and integrity checks, but installing or enabling them still extends the trusted computing base.
  - The audit ledger records what the permission layer decided and what the resulting execution returned. It is not a system-call audit: a program that was approved and then opened a socket or read a file on its own is outside its view. A ledger write failure is reported and declared rather than silently dropped, but no setting causes it to stop an action.
  - Publication classification is a policy layer, not egress enforcement. It describes what a command's text says it will do, so a program that uploads an artifact without naming the operation on its command line is outside its view, and its catalogue of publishing tools is finite.
  - There is no hosted enterprise identity plane, centralized SSO/RBAC service, or remote policy administration layer.

Under `strict`, task-scoped completion accepts native artifact receipts in both modes.
Disposable `.collomia-tmp/` helpers and declared scratch files do not require
separate checks; requested outputs and unrelated application changes remain
tracked. See [Completion](COMPLETION.md).
