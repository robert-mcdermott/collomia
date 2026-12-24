# Agent improvement plan

Updated: 2026-12-21. Source: [project review](PROJECT_REVIEW_2026-09-04.md).

This is the durable implementation and user-testing plan for the September
review. It supplements the [roadmap](../ROADMAP.md). The existing
[orchestration strategy](ORCHESTRATION_STRATEGY.md) remains authoritative for
Orchestrated Goal, its supported/experimental distinctions, authority
boundaries, and non-goals. These waves do not reopen completed milestones.

## Current handoff — read this first

- **Active (2026-12-17): the autonomy plan,
  [docs/AUTONOMY_PLAN.md](AUTONOMY_PLAN.md). Waves A, G and B are merged (pull requests 36 and 37).**
  The user asked for a more autonomous, less gated Collomia and a freer Work
  mode, accepted the plan, and asked for work to begin. Wave A (the model
  decides when a turn is finished; `options.completion`) is implemented,
  with its before-and-after evaluation recorded in
  the plan. Wave G (clickable controls) and the first part of Wave B
  (unanalyzed commands under the sandbox, web tools in autopilot, writable
  tool caches) merged with it in pull request 36. The second part of Wave B
  (read-only commands, whole-server MCP approval, deny-with-guidance and
  edit in the approval dialog, a `filtered` command environment as the sandbox
  default) merged in pull request 37. All of it awaits user testing. The
  plan's status table and its "as built" sections say what is left and which
  decisions are open.
- **CI (2026-12-21): the same code is tested once, in pull request 44.** The
  user asked why code that passed on a pull request is tested again after the
  merge and again on the tag, and whether changes to documents alone can skip
  CI. CI now records what passed. Later runs on the same files skip the tests,
  and a change to documents alone runs only the tests that read them;
  [Releasing](RELEASING.md#the-same-code-is-tested-once) has the rules.
  - Deleting every document showed which tests read them: 15 in `cmd/collo` and
    one in `internal/eval`. They take seconds.
  - Also removed as repeats: a second full run on Linux in `release-builds`,
    the evaluation package on its own in both quality jobs, and the release's
    durability sweep, which the ordinary suite already contains.
  - Kept on every release: the signature, `govulncheck`, the twenty-fold
    interruption tests, the macOS disk-exhaustion tests, the final builds, the
    artifact smoke tests and the attestations.
  - The trade-off: a test that fails now and then is found less often by luck,
    as the browser terminal failure below was.
  - Not yet seen working on GitHub. The first pull request leaves the first
    record; its merge is the first run that can skip.
- **Release (2026-12-21): v0.9.0, published 2026-12-21.** The
  [v0.9.0 plan](V0_9_PLAN.md) merged in pull request 42, tried and accepted by
  the user.
  - CI on `main` at `4b5b3da` failed once on macOS, in a test of the browser
    terminal. The cause is an older defect: on macOS a process cannot finish
    exiting while output it wrote to its terminal is unread. A small program
    that prints twice as it stops outlived a closed tab in 13 of 20 tries, and
    in 0 of 20 after the fix on the release branch. The real `collo --web` was
    then tried 16 times each on v0.8.0, on `4b5b3da` and with the fix, and
    always ended within 2 seconds, so users were not affected as far as is
    known.
  - `VERSION` is v0.9.0. The changelog, README, beta notes, features summary,
    security guide and user guide are updated. The User-Agent was refreshed on
    2026-12-17 and is unchanged.
  - Corrected in the same pass: the security guide said a link that leads out
    of the workspace takes a command off the read-only list. It does not, and
    has not in any release; the guide's own limits say so. Three guides still
    said a folder outside the workspace must already exist.
  - Merged in pull request 43 (`1e2341b`, signature verified) with CI green on
    all three platforms, and tagged there. The downloads were verified by
    checksum and attestation, and the shell installer delivers v0.9.0. The
    PowerShell installer was tested by CI only.
- **Release (2026-12-20): v0.8.0, published 2026-12-21.** Wave C
  merged in pull request 39 and a worktree removal race in pull request 40;
  CI on `main` at `67087d5` is green on all three platforms.
  - The user ran three hands-on checks of Wave C in the terminal UI on macOS
    in `workspace` mode: the terminal hand-off with `sudo -v`, the folder
    grant, and one prompt per program. All passed.
  - Found during them: a file tool does not create a missing folder outside
    the workspace. The user chose to release without a fix; the changelog
    and beta notes list it as a known limitation.
  - `VERSION` is v0.8.0. The changelog, README, beta notes, features
    summary, security guide and Work-mode contract are updated. The
    User-Agent was refreshed three days ago and is unchanged.
  - Corrected in the same pass: the README, features summary, security guide,
    Work-mode contract and capability matrix still said that selecting Work
    changes no permissions. Since Wave C it changes where a session reaches
    on disk.
  - Next, per [Releasing](RELEASING.md): merge the release PR with GitHub's
    merge commit; wait for CI on that commit; from a clean checkout confirm
    the verified signature; tag; then review the draft, verify the downloads
    and publish.
- **Wave C, first slice (2026-12-20), merged from `wave43-work-agent`: Work
  reads anywhere.** The user answered the plan's fourth decision: Work reads
  anywhere but credential stores.
  - `permissions.work_reach` (`anywhere` by default, `workspace` under
    `hardened`, monotonic) lets Work's read-only file tools and print-only
    shell commands read outside the workspace without a prompt.
  - Credential stores are ruled on first; `search_files` skips them outside
    the workspace; a program that prints contents may not be pointed at a
    folder holding a store.
  - Work no longer offers the Git wrappers, language-server tools,
    `detect_verification` or `search_symbols`.
  - Second slice: an outside write asks in every mode and the dialog can
    allow its folder for the session (file tools and sandbox); a scratch
    directory per session under `~/.collomia/scratch/`; `collo work`.
  - Checked by unit tests and two live runs with `deepseek-v4.1-flash:cloud`
    in a folder with no Git repository. Not user tested.
  - Open question for the user: in `workspace` mode a command that is not
    read-only still asks, which is what stands between Work and the wave's
    gate of one prompt per task.
  - Third slice: a context block with each user message (date, folder,
    platform, autonomy, sandbox), under the lean prompt in both profiles.
  - Fourth slice: `run_command` hands a command still running at its
    timeout to the background-process tools (lean prompt only; PTY and
    `strict` still terminate).
  - Decided by the user on 2026-12-20: `workspace` mode keeps asking about
    commands; only `autopilot` lets the sandbox stand in. The wave's gate was
    reworded to match.
  - Fifth slice: `run_in_user_terminal` hands a password step to the user's
    own terminal (always asks; interactive macOS and Linux only); scratch
    directories are per session and pruned after 30 days; undo hint.
  - The gate's `autopilot` half passed: five live tasks, no prompts, 13 to
    55 seconds each. The `workspace` half needs a person at the dialog.
  - Sixth slice: `send_input` for processes started with `stdin: true`; a
    `host:` line in the context block for sessions over SSH. `ssh` targets
    were already scoped per host.
  - Seventh slice, the last in the wave: read-only delegates run commands
    the shell analysis marks read-only, refused otherwise at execution; a
    delegate of a Work session inherits its reach. Graph workers and `/plan`
    are unchanged. One live run: two delegates, twelve read-only commands,
    no prompts.
- **Release (2026-12-18): v0.7.0 published.** The tag workflow passed, the
  draft's checksums and attestations were verified, and the release is marked
  Latest. Its notes were written from the changelog. The PowerShell installer
  was not run against the published release.
- **Release (2026-12-17): v0.7.0 preparation, on `release-v0.7.0`.** The user
  asked when the next release could be published and chose a stable v0.7.0
  over a `v0.7.0-beta.1` prerelease.
  - `VERSION` is v0.7.0. The changelog, README, beta notes, features summary
    and recovery guide are updated for the new defaults, and the web
    User-Agent is refreshed from Chrome 155 to 159.
  - The release ships Waves A, G and B without the user's manual acceptance.
    Wave A's gate (the Kanban30 rerun and three Work acceptance tasks) has
    not been run. The beta notes state both.
  - Next, per [Releasing](RELEASING.md): merge the release PR with GitHub's
    merge commit so the source is signed; wait for CI on that commit; from a
    clean checkout confirm the verified signature; tag; then review the
    draft, verify the downloads and publish.

- **Completed wave (2026-09-30): [W10 — provider setup and configuration](#w10--provider-setup-and-configuration-without-hand-editing).**
  Every slice, W10a–d2, passed user acceptance. The detail below is the record.
- **W10 history (2026-09-29): [W10 — provider setup and configuration](#w10--provider-setup-and-configuration-without-hand-editing).
  W10a–c are accepted (W10a and W10b on 2026-09-29, W10c on 2026-09-30) and
  committed. W10d was split: W10d1 (setup inside the session, applied live)
  was accepted and committed on 2026-09-30, and W10d2 (the provider menu,
  direct edits, and learned-ceiling save) is ready for user testing.** The user
  selected W10 ahead of W2/W8/W9 and the roadmap's P1 order, moved
  Homebrew/Scoop to lowest priority (P3), and approved starting W10a. W10a fixes
  the data-loss defect: reconfiguring a provider used to replace its whole JSON
  block, dropping `headers`, `temperature`, `reasoning`, `pricing` and timeouts.
  It adds the Token limits screen and more limit discovery. Uncommitted.
- **Maintenance (2026-09-29):** Go baseline 1.26.6 → 1.26.8 and a dependency
  refresh; `govulncheck` reports no reachable findings, and only one unreachable
  advisory with no upstream fix remains. The MCP Go SDK was held at v1.6.1 at
  the time; it was upgraded on 2026-09-30 (see the maintenance entry above). CHANGELOG gained v0.5.1 and
  Unreleased entries. Stale release/next-action handoff text was refreshed.
  Uncommitted at the time of writing.
- **Release completed:** v0.5.1 was published successfully by release run
  `34171629391`, including all platform qualification and artifact attestations.
  Its source commit `db8f2f5` is unsigned, unlike v0.4.1's GitHub-signed PR merge
  `f523696`; that explains the missing commit-signature badge. The earlier
  pending qualification notes below are historical. The release guide now
  requires an explicit GitHub signature check and recommends merging every
  final fix through GitHub before tagging. A new release-only gate rejects
  unverified source commits before qualification begins. It does not alter the
  published release or require signed ancestors or a personally signed tag.
- **Ubuntu CI follow-up (2026-09-07):** main run `34168303221` at
  `6a79dca` (VERSION v0.5.1, including the Windows ACL and shared-workflow fixes)
  failed the Ubuntu race run in `TestRunCommandPTY`: successful command exit
  returned no output. The Unix runner closed the terminal master after
  `cmd.Wait` but before the output goroutine finished, discarding unread bytes.
  The fix drains before close, enables runtime polling on the PTY descriptor,
  and bounds post-exit drain to five seconds with cancellation support.
  Linux regressions cover a paused reader across child exit and cancellation
  while a descendant holds the terminal open. Darwin can drop unread terminal
  data on hangup, so the forced-pause fixture is Linux-specific; existing
  cross-platform terminal and timeout tests remain in place.
  Twenty native macOS race-detector repetitions of the PTY/timeout tests passed.
  The complete native tools package passed under the race detector, and native
  tools vet passed.
  Linux amd64 tools tests compile and Linux-targeted vet passed; native Ubuntu
  regression execution remains required. The same CI run's quality and macOS
  jobs passed; Windows was still running at the last check.
- **Release follow-up (2026-09-07):** final PR CI `34162136407` and
  post-merge CI `34163671111` passed. Release run `34166528857` on the same
  merged source (`a43ff41`, tag `v0.5.0`) failed only Windows
  `TestPlatformGoPreflight`: sandboxed cmd.exe reported Go unavailable. Linux,
  macOS (including disk exhaustion), and release quality passed. Asset builds,
  attestations, and draft creation were skipped; no v0.5.0 release exists.
- **Fix under qualification:** AppContainer ACL read/merge/write operations
  were unsynchronized across re-exec processes. Concurrent grants to shared
  SDK/temp roots can overwrite another workspace's permissions. A per-user
  cross-process Windows mutex now protects these updates, including inherited
  parent/child permissions; execution remains concurrent. This is a concrete
  race found in code and a plausible explanation for the intermittent missing
  Go failure, not proof of the failed runner's exact permission state.
  A Windows regression starts eight separate grant processes and checks both
  exclusion and preservation of every SID on a shared directory tree.
- **Workflow consistency:** PR/main and release now use the same composite
  qualification action. Release picks up CI's explicit test timeouts, serialized
  Windows race-test packages, and fixed-count fuzz smoke settings. Stronger
  release-only campaigns and artifact verification remain required.
- **Local validation:** macOS sandbox, quality (including platform Go preflight),
  and CLI/documentation tests passed. Windows amd64/arm64 sandbox and quality
  tests compile, and Windows-targeted sandbox vet passed on both architectures.
  Workflow lint (`actionlint` v1.7.12), composite-action YAML/shell checks and
  `git diff --check` passed. These cross-builds do not execute Windows tests. Native Windows regression
  and full CI/release acceptance remain pending.
- **Earlier quality intermittent:** the writer-sibling evaluation failure from
  `34160727968` did not recur in final PR, main, or release quality. Its diagnostic
  assertion remains; the original intermittent cause is still not established.
- **Release-signature gate (complete):** future releases cannot point at
  unverified source commits. Workflow lint and read-only gate checks against
  v0.4.1 (accept) and v0.5.1 (reject) passed. It landed on `main` as `85063c9`
  (pushed directly, not through a PR); main CI `34173783450` passed. The
  published v0.5.1 release remains unchanged.
- **Status:** reliability implementation committed in `c90beea`; `VERSION` bumped
  to `v0.5.0` in `fe0164d`. Candidate automated gates passed. Standard Developer
  acceptance passed through Kanban30 on September 6. The user reported successful
  Work-mode testing on September 7; no transcript or provider/model was supplied
  for that check. Kanban21 remains user-accepted.
- **Local PR qualification (2026-09-07):** uncached `go test -count=1 ./...`,
  full `go test -race -count=1 ./...`, `go vet ./...`, shell installer tests,
  final CLI/documentation tests and `git diff --check` passed. No runtime code
  changed in this documentation pass; tagged release artifacts were not rebuilt.
- **Maintenance (2026-09-30): MCP protocol 2026-07-28, accepted by the user
  ("manual testing passed").** The user selected it after W2b2.
  - The SDK moved from v1.6.1 to v1.8.0.
  - Tests cover the new input round trip and an older server pinned to
    2025-11-25.
  - Concurrent elicitations are serialized, and `/mcp ping` tolerates the
    removed method.
  - Verified with `collo mcp test` against the configured `time` (negotiated
    2025-03-26) and `proteoscope` (2025-11-25) servers.
  - Details are in [MCP protocol](MCP_PROTOCOL.md). Accepted and awaiting the
    user's commit.
- **Release (2026-09-30): v0.6.0 preparation.**
  - `VERSION` is v0.6.0. The changelog, beta notes, and features summary are
    updated, and the web User-Agent is refreshed to Chrome 155.
  - Next, per [Releasing](RELEASING.md): a release PR from `wave40`, merged
    with GitHub's merge commit so the source is signed; a clean checkout of
    that commit with a verified signature; the tag; then the draft review,
    download verification, and publication.
  - After the release, the candidates are W2b3 (the OpenAI Responses route),
    W8 (lazy tool discovery and parallel reads), and the roadmap's P1 list.
- **W2b (2026-09-30):** W2b1 and W2b2 are accepted and committed (`e4ffe32`).
  W2b3 (an OpenAI Responses route with encrypted reasoning) is planned and
  awaits the user's go-ahead. On the next release, verify the final
  source commit's GitHub signature before tagging and verify downloaded artifact
  attestations before publication.
- **Historical evidence:** candidate versions, commands, and unchecked manual
  gates below record the state at that time. Older candidates were not all
  separately accepted; the current integrated Developer/Work acceptance above
  supersedes those pending release gates. They are not installation instructions
  or claims of universal provider/platform coverage.
- **User acceptance:** W1 accepted on 2026-09-04. The user reported it “worked
  great” with GLM-5.3-flash from Ollama and confirmed visible reasoning.
  W3 accepted on 2026-09-04 after successful pagination and follow-up manual
  tests. The optional low-output-token check was not separately confirmed.
  W4 accepted on 2026-09-04 after all manual tests passed.
  W7a accepted on 2026-09-04: user reported “manual testing passes.”
  W7b and full W7 accepted on 2026-09-05: user reported manual testing was
  complete and successful. Provider/model was not specified.
- **Deferred W2 work:** W1 only displays readable reasoning events already
  emitted by an adapter. It does not enable thinking at the API, add synchronous
  reasoning extraction, or restore thinking in reopened chat transcripts.
  Those are W2 work. A silent summary area does not prove absent computation.

## Kanban29 project verification must finish cleanly — September 6

Session `20260907-042642-94c5af` passed 11 API tests, the TypeScript/Vite build,
and API/SPA smoke checks. The user confirmed no block in the fresh run, but it
ended `needs_verification`: the plan declared `frontend/`, while final scoped
build evidence named only `frontend/src` and three config files. An earlier
unscoped passing build did not establish durable file receipts. Two intervention
rounds were spent aligning evidence, including manually reconciling a check
refused before execution. This is partial live acceptance of `.4`'s recovery
behavior, not clean completion acceptance.

- [x] Capture project inputs before supported plain native builds when verification
  is omitted. Honor explicit scopes unchanged. Supported forms and conservative
  exclusions are documented in [completion](COMPLETION.md).
- [x] Bind source, config, manifest and lockfile bytes through existing guards,
  child-read permissions and hooks. No retrospective receipts. Exclude the
  workspace `.npm-cache` directory alongside other existing generated inputs.
- [x] Explain missing covering receipts and list narrower current scopes without
  reading undeclared/unapproved files to construct the diagnostic.
- [x] Malformed verification metadata and native check shell syntax rejected
  before execution are correction feedback. Real failures, missing paths,
  permissions, drift and runtime graph evidence remain enforced.
- [x] Native Developer/Work agent-loop regression: plain build → later docs →
  rejected check syntax → docs check → narrower build → directory declaration →
  final answer, with zero interventions, no terminal errors and no receipt hunt.
  Negative cases cover failed builds, source/lockfile changes, changes during
  checking, added inputs, read denial, masked statuses and narrow explicit scope.
- [x] Full offline suite (`go test ./...`) and vet pass. Race checks pass for
  agent, tools, session, goalgraph, TUI and CLI. All six Darwin/Linux/Windows
  amd64/arm64 builds and checksums pass. Native `.5` passes Developer alternate-
  screen and Work inline PTY startup, resize, `/status` and `/quit` with isolated
  configuration and no model calls. Generated docs and `git diff --check` pass.
  Prompt guidance raises some context-gauge snapshots from 5% to 6%; no layout
  behavior changed. Legacy preflight recovery is tested separately from new
  syntax correction, which no longer persists a failure.
- [x] Standard Developer user acceptance of candidate `.5` on 2026-09-06 via
  Kanban30, session `20260907-053039-c1665a`, Ollama
  `deepseek-v4-flash:0731-cloud`. The user reported success; transcript review
  confirms no terminal error or `needs_verification`, all six plan steps done,
  and final completion state reset to `{"schema_version":1}` with no retained
  failures, dirty paths, roles or uncertain action.
- [x] Separate Work-mode live acceptance reported by the user on 2026-09-07.
  No transcript or provider/model was supplied for this check. These accepted
  runs do not establish a cross-model success rate or test all supported paths.

Kanban30 live evidence: backend tests ended at **9 passed**, frontend tsc/Vite
build passed, **10/10** HTTP smoke checks passed, and the launcher, README and
ignore rules received current checks. The agent repaired a genuine board-delete
HTTP 500, added a cascade regression test, and corrected a smoke scope that
included mutable SQLite data. It recovered from an output-limit continuation
and housekeeping input errors. One completion intervention named the missing
README/ignore-rule checks; these were completed without user assistance. A
rejected inline verification loop was replaced with a script and created no
recovery-receipt obligation. The frontend build used explicit `frontend` scope;
automatic scope inference remains established by the offline regression, not
claimed as exercised by this live run.

After installation, either run a fresh application task normally or resume:

```sh
collo --cwd /Users/rmcdermo/mycode/kanban29 --resume 20260907-042642-94c5af
```

Ask Collo to finish the remaining verification using the frontend project build
and summarize the result. No `/recovery acknowledge` is needed: Kanban29 has no
uncertain action. Resume still needs fresh evidence for retained deliverables;
old passing receipts are not restored or manufactured. No user workspace,
transcript, configuration or installed binary is changed by this maintenance.

## Kanban28 command failure must permit diagnosis — September 6

Session `20260907-035857-7daaba` used Standard Developer with Ollama
`deepseek-v4-flash:0731-cloud`. At 04:05:41 UTC the backend smoke command exited
1 after its server terminated before the HTTP calls. At 04:05:46 the model
tried to expose the startup error, but the harness blocked that diagnostic
command as an uncertain action (`err-0f93c3c85890cbb6`). The failed command's
`curl` calls triggered the old network exclusion. Reproduction of startup with
a missing database parent produces `OperationalError: unable to open database
file`. This was an ordinary repairable development error, not a finished app.
Earlier fixes special-cased local work and dependency fetching instead of
correctly distinguishing unsuccessful execution from interrupted execution.

- [x] Every observed ordinary native `run_command` exit settles execution,
  regardless of network, host or publication classification. Remove the
  dependency-fetch allowlist; diagnosis and repair require no acknowledgement.
- [x] Preserve failed-operation and current-evidence requirements. Do not
  automatically retry a command or bypass any next action's permissions.
  Feedback requires assessment of partial local/remote effects before retrying.
  Interrupted, timed-out and signal-style commands, failed external/MCP tools
  with unknown effects, and persistence errors keep their protections.
- [x] Prompt guidance favors managed development servers with retained startup
  logs and creates temporary parent directories before using files within them.
- [x] Native loopback HTTP agent regression covers failure, shell diagnosis,
  directory repair, deliberate retry, fresh verification and completion with
  zero extra completion rounds in Standard Developer/Work and primary graph
  fixtures. Assert exactly two HTTP calls, not an automatic replay. Recovery
  tests cover restart, remote/publication-labelled normal exits and genuinely
  uncertain command/external-tool counterexamples. Internal Work/graph tests
  do not enable that unsupported public combination.
- [x] Full offline suite (`go test ./...`) and `go vet ./...` pass. Race checks
  pass for agent, tools, session, goalgraph, TUI and CLI. All six Darwin/Linux/
  Windows amd64/arm64 binaries build and their checksums verify. Native `.4`
  passes Developer alternate-screen and Work inline real-PTY startup, resize,
  `/status` and `/quit` checks using isolated config and no model calls.
  Generated documentation checks and `git diff --check` pass. Reviewed snapshot
  updates reflect only the slightly increased context-bar fill from prompt
  guidance; the displayed percentage remains 5% compared with candidate `.3`.
- [ ] User acceptance of candidate `.4`; scripted regressions establish the
  runtime contract, not a live-model success rate or absence of every blocker.

Install the candidate and test a fresh task normally. To resume this old session:

```sh
collo --cwd /Users/rmcdermo/mycode/kanban28 --resume 20260907-035857-7daaba
```

The old persisted pending marker lacks trusted native exit classification.
After reviewing the failed local smoke test, reconcile it once:

```text
/recovery acknowledge Reviewed the failed local smoke test; diagnose startup and create its missing database directory before retrying
```

Acknowledgement keeps the current workspace and releases its recovery checkpoint;
it does not verify the application. Ask Collo to diagnose startup, complete the
remaining task and run the appropriate checks. Original transcript events are
preserved. No user workspace, config, transcript or installed binary was modified.

## Kanban27 housekeeping must not prevent completion — September 6

Session `20260907-032327-dc3ddb` used Standard Developer with Ollama
`deepseek-v4-flash:0731-cloud`. The API smoke test, repaired frontend build and
SPA-serving check passed. The first final answer was at 03:31:44 UTC. The
controller correctly requested some missing final-file coverage, but also
retained two malformed `update_task_context` calls as task failures. Those
notes were corrected; nevertheless exact retry matching could not recover
changed arguments, and metadata saves were forbidden as recovery evidence.
By the final block at 03:35:43, all remaining failures were those two note
updates. This was an impossible housekeeping requirement, not a failed app.
A correct successful uv recovery receipt also caused extra work because the
model labeled a changed-command recovery as a retry rather than an alternative.

- [x] One completion boundary excludes planning, working-note and session-history
  tools from task-failure obligations in Standard and graph execution. Their
  errors remain visible tool feedback. Neither successful nor failed notes
  establish verification, erase real failures or alter permission decisions.
- [x] Housekeeping saves/searches cannot renew task progress through changing
  revisions or excerpts. Actual plan revisions retain their planning behavior.
- [x] Explicit recovery uses a real successful receipt after the failure and
  the model's stated recovery intent. Both recovery labels accept a changed
  command; choosing the wrong label no longer forces another model turn.
  Automatic recovery still requires matching operation identity; unrelated
  successes do not automatically clear failures. Metadata, older successes,
  failed calls and missing receipts cannot prove recovery.
- [x] Standard recovery decoding filters obsolete metadata-only failures for
  status, mode checks and resumed execution. No transcript rewrite or manual
  acknowledgement is required. Real failures, pending effects, file obligations
  and fresh-validation requirements survive.
- [x] Native scripted agent runs cover note errors before and after work, an
  actual failed check, repair, passing check and final note revision conflict.
  Developer/Work and graph-controller fixtures finish with zero interventions,
  zero terminal errors and exactly one final-answer request. The internal
  Work/graph fixture does not enable that unsupported public combination.
  Counterexamples protect unfinished plans, stale evidence and persistence errors.
- [x] Full offline suite (`go test ./...`) and vet pass. Race checks pass for
  agent, tools, session, goalgraph, TUI and CLI. All six Darwin/Linux/Windows
  amd64/arm64 builds and checksums pass. Native `.3` passes Developer alternate-
  screen and Work inline PTY startup, resize, `/status` and `/quit` checks.
  Documentation generation checks and `git diff --check` also pass.
- [ ] User acceptance of candidate `.3`. Scripted tests establish the controller
  contract, not a live-model success rate or absence of every possible blocker.

After installing the candidate, resume the existing work normally:

```sh
collo --cwd /Users/rmcdermo/mycode/kanban27 --resume 20260907-032327-dc3ddb
```

Ask for a concise final summary. The old note failures no longer require repair.
A resumed run still needs current evidence for retained deliverables; earlier
receipts are not silently promoted to fresh verification. No user workspace,
configuration, transcript or installed binary was modified by this maintenance.

## Kanban26 verification context and high exit statuses — September 6

Session `20260907-023754-a4db94` used Standard Developer with Ollama
`deepseek-v4-flash:0731-cloud`. Backend smoke tests passed 24 checks and the
frontend Vite build succeeded. The build piped output to `tail`, so its status
could not count as verification. The runtime's suggested direct command removed
`cd frontend`, causing npm ENOENT at the workspace root (exit **254**). The model
corrected the command using `--prefix frontend`, but the runner classified every
exit >=128 as a possible signal and fenced that repair. Bounded output-limit
continuation had worked earlier; this final stop was not a token/context limit.

- [x] Native process classification distinguishes ordinary high exit codes
  (including 200, 254 and 255) from valid POSIX signal statuses, direct signals,
  cancellation, timeouts and Windows exception/control statuses. Failed work
  remains tracked; ordinary execution completion permits inspection and repair.
- [x] Verification suggestions preserve the complete safe command prefix,
  including directory, exports, `$PWD` and quoted whitespace. No later command
  is extracted across a semicolon or replayed after effectful preparation.
- [x] Literal directory changes within the workspace can precede a check in
  Standard and the graph recognizer. Outside, dynamic, missing and escaping
  symlink targets remain ineligible. Check scopes still use workspace paths.
- [x] Native regressions execute the suggested frontend check, verify its
  receipt and completion, exercise high exits through pipes and PTYs, and
  verify Standard repair, restart and successful alternative reconciliation.
- [x] `go test ./...` and `go vet ./...` pass. Race checks pass for
  `internal/agent`, `internal/tools`, `internal/shell`, `internal/tui` and
  `cmd/collo`. All six Darwin/Linux/Windows amd64/arm64 binaries build and their
  checksums verify. The native `.2` binary passes Developer alternate-screen
  and Work inline real-PTY startup, resize, `/status` and `/quit` checks without
  model calls. Reviewed TUI golden changes only update estimated context 4% → 5%
  after the tool-description guidance changed.
- [ ] Live user acceptance of this candidate; offline tests are not a measured
  live-model success rate.

Install the rebuilt native binary and start a fresh task normally. To resume
this historical session instead:

```sh
collo --cwd /Users/rmcdermo/mycode/kanban26 --resume 20260907-023754-a4db94
```

Its old persisted pending marker has no native exit classification, so review
and reconcile it once:

```text
/recovery acknowledge Reviewed npm ENOENT exit 254 from the wrong directory; rerun the frontend check in frontend and continue
```

Then ask Collo to finish the remaining plan, rerun the frontend verification
with its correct working directory, and reconcile the failed call using the
successful retry receipt. This acknowledgement does not validate the project;
it retains unfinished obligations and discards checkpoint history as described
in [Recovery](RECOVERY.md). This maintenance does not modify the user's project,
transcript, configuration or installed binary.

## Kanban25 dependency failure and file-input repair — September 6

Session `20260907-020414-234249` used Standard Developer mode with Ollama
`deepseek-v4-flash:0731-cloud`. `apply_patch` received intended replacements in
`content` while `new_text` was empty. The old implementation ignored `content`
for updates and emptied both `pyproject.toml` and `.gitignore`. `uv add` then
exited normally with status 2 because the project table was absent. The agent
read the empty manifest and proposed a repair, but Standard recovery treated
the command's network classification as an uncertain remote mutation and refused
the write. This was not a token limit, missing executable or terminal stall.

- [x] Native file tools require explicit replacement text and reject unknown or
  contradictory fields. Patch batches validate before mutation; explicit empty
  replacements and empty file creation remain supported.
- [x] Typed native file-input errors remain tool feedback without becoming
  durable failed-operation obligations. Permissions, actual execution failures,
  plan readiness and evidence requirements remain enforced in both execution paths.
- [x] Ordinary observed exits from recognized dependency installation/download
  and Git fetching allow inspection, repair and deliberate retries. Failed
  operations and dirty files remain tracked. The original publication/remote
  command exclusions here are superseded by Kanban28's general execution-state
  policy. Timeout, cancellation and interrupted actions retain their guard.
- [x] Ordinary command failures no longer receive generic sandbox opt-out
  guidance unless their output reports an access problem.
- [x] Native-tool scripted runs reproduce rejection → install failure → read →
  repair → retry → verification → completion without terminal errors or completion
  interventions. Developer and Work Standard runs and graph-controller runs pass;
  the internal Work/graph fixture does not enable that unsupported public combination.
  Standard restart tests retain the failed install while allowing repair.
- [x] Full offline suite and vet pass. Race checks pass for agent, tools, shell,
  TUI and CLI. The new binary passes Developer/Work real-PTY startup, resize,
  `/status` and `/quit` smoke checks without live model calls.
- [ ] User acceptance of the Kanban25 repairs. Automated fixtures do not establish
  a live-model success rate or claim that all causes of blocking are eliminated.

For a fresh manual check, ask Collo to build the application as usual; if an
installation fails normally, it should inspect and repair without `/recovery`.
Malformed file arguments should leave all files intact and permit correction.

The existing Kanban25 session retains the old uncertain marker, which lacks a
persisted native exit classification. It is deliberately not silently rewritten.
To continue it after installing the candidate:

```sh
collo --cwd /Users/rmcdermo/mycode/kanban25 --resume 20260907-020414-234249
```

After reviewing the recorded failure, reconcile the old marker once:

```text
/recovery acknowledge Reviewed the failed uv add and empty project files; repair the manifest before retrying
```

Then ask Collo to repair **both** `pyproject.toml` and `.gitignore` from the
intended content in the transcript, retry dependency installation and continue.
Acknowledgement retains current files and unfinished obligations, and discards
checkpoint history as documented in [Recovery](RECOVERY.md); it is not proof of
successful installation. No user workspace/session/configuration was modified
by this maintenance work.

## Kanban23 terminal and plan reliability — September 6

The live process (PID 21781) was sampled and briefly debugger-attached, then
detached without changing its memory or terminating it. Its blocked write was
to fd 1, the `/dev/ttys009` terminal. The controlling chain was Collo → zsh →
`kiro-cli-term` → cmux. The terminal bridge was not draining that PTY. No model
socket or active tool process remained at inspection. Both terminals had XON/XOFF
disabled. The Kiro bridge also logged repeated connection refusals, but this
does not establish why its forwarding stalled or diagnose earlier incidents.
Blocked renderer output holds the renderer lock and fills Collo's 64-event UI
queue, eventually trapping the provider callback as well.

Session `20260907-004257-82900e` contained zero compaction records/events. The
model's repeated compaction claims were unsupported. Last reported input was
50,680 tokens, about 19.3% of the configured 262,000-token window. Reasoning
output and cumulative session usage are not the current input prompt.
The actual plans were 7 → 2 → 4 steps: the model sent partial updates to a tool
that replaced the whole plan, dropping future work and some criteria.

- [x] Interactive display writes have a 30-second timeout. Failure is recorded
  in the session, cancels the run, and makes teardown writes fail immediately.
  CLI error reporting does not write into the same stopped terminal again.
  One underlying kernel write can remain blocked until process exit; no retry
  threads or queued display buffers accumulate after failure.
- [x] Agent events and final delivery respect cancellation even with a full UI
  queue. Teardown waits briefly for the run before closing the session.
- [x] `update_plan` merges supplied fields and steps by ID. Omitted steps,
  criteria and notes survive. `replace: true` deliberately replaces the plan;
  validation remains atomic. Runtime-owned graph replacement is unchanged.
- [x] Pinned state no longer suggests a compaction occurred. `/context` explains
  input occupancy versus cumulative spending and the separate graph triggers.
- [x] Race-tested reproductions cover a real PTY whose reader stops, renderer
  teardown, event-queue cancellation, and 7 → partial-2 → partial-4 plan updates.
- [x] Correct the first candidate's startup regression: Bubble Tea requires
  `term.File` (`Read`, `Write`, `Close`, `Fd`) to detect output dimensions.
  The incomplete wrapper suppressed `WindowSizeMsg`, leaving the model on
  “Starting Collomia…”. A compile-time interface check and real PTY startup/
  resize regression now cover this path without injecting window-size events.
  The test reproduced the failure before the fix. The rebuilt CLI also passed
  Developer/alternate-screen and Work/scrollback startup, SIGWINCH resize,
  `/status` interaction and clean `/quit` smoke checks in isolated workspaces.
- [x] Full offline suite, vet, documentation checks and native/Linux/Windows
  candidate builds passed. Focused race checks also passed after routing theme,
  clipboard and notification writes through the same guarded output.
  After the startup repair, `go test ./...`, `go vet ./...` and
  `go test -race ./internal/tui ./cmd/collo` passed. All six platform artifacts
  were rebuilt as candidate `.2` and their published checksums verified.
- [ ] Live acceptance of Kanban23 changes. No existing user process was killed.
  Startup repair specifically is user-accepted: “now that's working again.”
  This does not mark plan-update or output-stall live checks accepted.

Manual testing: use candidate `.2` or newer. After closing any old Collo instance
on this workspace, resume with:

```sh
./dist/collo-terminal-reliability --cwd /Users/rmcdermo/mycode/kanban23 --resume 20260907-004257-82900e
```

Ask Collo to restore the original seven-step plan from the session transcript
and continue. The candidate prevents future accidental omissions; it does not
rewrite the already-truncated saved plan. Check that status-only updates retain
future work. `/context` should show no summary blocks unless actual compaction
has occurred. The timeout prevents an indefinite Collo hang; it does not repair
a broken upstream terminal bridge. Do not run two agents on this workspace at
once. The existing Kanban22 and broader Standard/Work live gates remain separate.

## Kanban22 response-limit continuation — September 6

Session `20260907-001543-462f49` used Standard Developer mode with Ollama
`deepseek-v4-flash:0731-cloud`. Executable discovery found Node/npm correctly.
Seven read-only tools completed across two responses. The third response used
9,107 input tokens and exactly 32,000 output tokens, emitted reasoning without
a usable answer/tool call, and ended with `length` after about 167 seconds.
No application files were written. This was a per-response output limit, not
the graph budget problem or evidence of a full context window.

- [x] At most two additional response requests per turn, with smaller-step
  guidance and ordinary iteration/token/cost limits. Usable responses do not
  reset this allowance. Model configuration is unchanged.
- [x] Rejected calls remain unexecuted and absent from pending history. Earlier
  tool effects and usage remain. Refusals, unknown statuses and interrupted
  requests receive no new retry permission; partial compaction is unaccepted.
- [x] Persistent truncation is a model-response-limit pause, not a task blocker.
  Graph primary and worker stops remain extendable without provider-failure
  ledger entries that would poison a later successful attempt.
- [x] Focused tests cover Developer, Work, planning, graph primary/worker,
  accounting, discarded tool JSON, cancellation, budgets and graph recovery.
- [x] Full offline suite, targeted race checks, vet and documentation checks
  passed. Native candidate and Linux/Windows cross-builds passed. A local HTTP
  fixture through the actual Ollama-compatible streaming adapter reproduces the
  reasoning-only response at 9,107 input / 32,000 output tokens, then verifies
  successful continuation with unchanged `max_tokens` and complete accounting.
- [ ] User acceptance of the Kanban22 follow-up.

Manual check with the candidate:

```sh
./dist/collo-response-limit --cwd /Users/rmcdermo/mycode/kanban22 --resume 20260907-001543-462f49
```

Send `Continue building the Kanban application; take small implementation steps.`
If another response reaches its limit, expect a continuation notice and a new
request. A persistent limit pauses after two automatic continuations; it does
not report success or execute incomplete calls. Ordinary completion checks still
apply. This session is Standard, so continuation is a normal prompt; an approved
graph stopped for this reason uses `/orchestrate extend`. No installed binary,
user configuration, session or project is modified by preparing the candidate.

## Kanban21 reliability candidate — September 6

The supplied session did not run `node` or `npm`. Planning tried out-of-workspace
file probes, then proposed a command-dependent toolchain check as `read_only`.
That worker could not execute a version check. After the user supplied versions,
an unrelated backend mutation invalidated the accepted read and triggered a
second investigation. The read lane spent 63,925 of its separate 64,000 tokens;
only 355,341 of the graph's 1,000,000 aggregate tokens had been spent. Extension
refused the two-attempt node and did not replenish read/worker allowances.

Implementation and acceptance checklist:

- [x] Bounded `inspect_environment` lookup is available in Developer, Work,
  planning and graph read-only execution. It executes nothing; version checks
  remain primary commands and proposal guidance folds them into useful work.
- [x] All configured command surfaces preserve inherited PATH using a non-login
  POSIX shell. Windows command spelling is unchanged.
- [x] Ready primary work precedes unrelated read fan-out; reads keep their
  freshness gates and concurrent execution when their consumers need them.
- [x] Explicit extension grants aggregate, attempt and worker resources, retains
  spent usage/accepted nodes, and creates fresh attempts. Refusal/persistence
  failure changes no live state; interrupted effects and retained writer work
  cannot be replayed or abandoned by granting tokens.
- [x] Read wall counts execution windows, not primary work, pauses or downtime.
  Retired reads retain their spent time. Legacy restore grants nothing.
- [x] Graph workers honor the recorded provider-request allowance, including
  compaction, rather than an unrelated manual-delegate cap. Regression tests
  exercise 3- and 40-request leases, a lower profile cap, and compaction admission.
- [x] Exhausted stale/recovered safe-read attempts reach an extendable resource
  stop rather than a scheduler dead end. TUI resource stops use a system pause
  label; public `budget_exhausted` outcomes remain unchanged.
- [x] Focused native-tool/application/graph/TUI regressions pass, including three
  successive extensions after the original two attempts, disk round trips,
  failed persistence, ambiguous-action refusal, and secret stripping.
- [x] A read-only local probe loaded the actual Kanban21 snapshot and proved
  extension preserves node 1 and schedules node 2 with 4 attempts and 128,000
  read tokens. No user session/workspace bytes were changed; the temporary
  incident-specific probe was removed from the source tree.
- [x] Full offline suite, targeted race checks across agent/app/graph/tools/TUI,
  and `go vet ./...` passed. Native candidate and Linux/Windows cross-builds
  passed. A durable application test closes, reopens, extends, completes and
  reopens an exhausted two-attempt graph without losing accepted work.
- [x] User acceptance: Kanban21 reliability follow-up, 2026-09-06. The user
  reported successful manual testing; fresh versus resumed execution and the
  provider/model were not separately specified.
- [ ] User acceptance: larger Standard Developer and Work tasks.

Manual checks after building/installing the candidate:

1. In an ordinary Developer or Work session, ask Collo to check whether `node`,
   `npm` and `uv` are available. It should locate them using `inspect_environment`
   and use a normal command for necessary versions. A refused file read must not
   turn into an assertion that software is uninstalled.
2. Run the original Kanban request as a fresh `/orchestrate` goal. Inspect the
   proposed graph: versions/build setup should be part of primary work, not a
   separate command-dependent read-only investigation. Approve and verify that
   research is not repeatedly invalidated by independent scaffold work.
3. For a deterministic budget check, use a small user-configured
   `options.orchestration_max_iterations` for a disposable graph, then
   `/orchestrate extend` at the stop. The TUI should say it paused at an execution
   limit, status should show larger allowances, and accepted nodes should remain
   accepted. Restore the configuration afterwards. No special budget is needed
   for ordinary tasks; defaults remain 96 aggregate provider calls/1M charged
   tokens/30 active minutes.
4. Optional recovery of the existing Kanban21 session with the new binary:

   ```sh
   ./dist/collo-orchestration-reliability --cwd /Users/rmcdermo/mycode/kanban21 --resume 20260906-225833-a61c10
   ```

   Then enter `/orchestrate extend`. This grants more budget; `/orchestrate resume`
   alone cannot extend an exhausted graph. Older proposal mistakes remain in the
   saved plan; extension guidance tells the primary to repair command-dependent
   read nodes with a bounded revision while preserving their criteria.
5. Reuse the larger-project Standard and Work checks below. `/limits` controls
   Standard execution; `/orchestrate extend` controls graph continuation.

## Larger-project candidate — September 6

Implementation checklist:

- [x] Directory-scoped project checks cover included source files and directory
  declarations, including declarations retained by older sessions.
- [x] Snapshot freshness detects edits, additions, deletions, file-mode changes,
  symlink retargeting, and directory replacement; child read policy/hooks apply.
  Dependency/cache/build outputs are excluded, never silently accepted as
  standalone deliverables.
- [x] Command execution identity ignores timeout and verification metadata.
  Successful corrected calls recover pre-execution assessment rejections of the
  same tool; permission denials and uncertain effects keep their safeguards.
- [x] Retain up to 64 bounded historical successful-operation facts across a
  pause/restart for explicit recovery, without restoring fresh validation or
  permissions.
- [x] Independent Standard total limit (256 by default), startup
  `--max-turns` / `--max-no-progress`, and live `/limits`.
- [x] At most two counted retries for completed-but-empty responses; no tool
  replay, no retry of refusal/truncation/partial tool payloads, clear provider
  unavailability label.
- [x] Kanban-shaped native-tool regression in Developer and Work: over 40 nested
  project files, malformed patch correction, failing check repaired, retry with
  added scope, budget pause, new agent instance, two empty responses, a fresh
  project check, and explicit recovery using a retained earlier success.
- [x] Full suite, race checks, vet, candidate build, and cross-build results
  recorded below.
- [ ] User acceptance of the larger Developer retest.
- [ ] User acceptance of the Work-mode retest.

Manual checks for this candidate:

1. Start a normal multi-file Developer task with the candidate. You do not need
   special verification wording in the task prompt. Confirm that normal project
   tests/builds can finish with directory scopes and no per-source-file validation
   loop. Inspect the summary for the checks actually performed.
2. Enter `/limits`, then `/limits 500 24` while it runs; verify that the displayed
   limits change. These are provider response cycles, not tool calls. A deliberate
   small total (for example `/limits 3` on a task requiring more work) should pause
   as budget exhausted, retain work, and allow `/limits 500` followed by
   `continue`. Lowering a running total below cycles already spent stops at the
   next boundary.
3. Repeat a meaningful Work task involving inputs, a disposable helper, and a
   requested output. Confirm that the output gets a relevant check and scratch
   helpers do not create independent completion obligations.
4. Optional existing Kanban recovery: resume with the candidate and request a
   fresh backend test and frontend build, followed by resolution of remaining
   historical failures. Older sessions did not save historical success facts,
   so they need fresh recovery operations. No old transcript text is imported
   as proof. If the proxy still returns empty responses, expect two retries and
   a clear provider-unavailable stop; switch/check the provider before continuing.

Candidate invocation from this repository:

```sh
./dist/collo-standard-reliability --cwd /path/to/project --mode developer --max-turns 500
```

For the existing Kanban session:

```sh
./dist/collo-standard-reliability --cwd /Users/rmcdermo/mycode/kanban20 --resume 20260906-201718-711ba7 --max-turns 500
```

Automated evidence on the final candidate source:

- `go test ./...` passed, including the existing agent, application, evaluation,
  provider, tool, and graph regression suites.
- Targeted `go test -race` passed across agent/app/TUI/config/safefile/CLI:
  project and file scopes, pause/resume, recovery ordering, child-path denial,
  symlink boundaries, live limits, and empty-response handling.
- `go vet ./...` passed.
- Native macOS candidate built; Linux and Windows amd64 cross-builds passed.
  Cross-builds do not establish native runtime testing on those systems.
- Generated capabilities match the candidate. Markdown link targets and code
  fences were checked across the README, roadmap, and 23 docs pages;
  `git diff --check` passed.
- Local verification logs: `/private/tmp/collo-reliability-verified.log`,
  `/private/tmp/collo-reliability-race-final.log`, and
  `/private/tmp/collo-reliability-vet-final.log`.

The Kanban-shaped regression finishes without completion interventions in both
profiles after a pause and a new agent instance. Negative cases retain genuine
failure/verification gaps. Historical recovery facts are ordered: an old pass
cannot erase a newer failure, including when a provider reuses an ID.
Scripted success does not establish live provider behavior or replace user
acceptance. No user session, application output, installed binary, or provider
configuration was modified to obtain these results.

## Active follow-up — Task-scoped completion reliability

Authorized September 6 after `worktest2-c7261c0ccb1c` produced and checked a
report but exhausted completion interventions on supporting scripts. This fixes
Standard execution only; it does not reopen graph milestones or change their
verification authority.

- [x] Honor scratch/deliverable roles in both modes and use `.collomia-tmp/`
  as the default disposable-helper directory. Explicit deliverables take
  precedence; aliases outside scratch and failed commands remain tracked.
- [x] Accept native artifact checks in Developer as well as Work, alongside
  scoped commands; preserve unrelated source obligations and final-file freshness.
- [x] Parse quoted multiline scoped checks correctly without accepting outer
  shell pipelines, fallback chains, redirection, or substitutions as proof.
- [x] Recover native preflight-only rejections through fresh scoped replacements
  with matching intent and covered paths, including after resume.
- [x] Hold Standard final-answer text until completion accepts it; give
  verification-only gaps a truthful UI label and name actual uncovered paths.
- [x] Add native-tool regressions for dashboard completion in both modes,
  existing helper classification, scratch boundaries, stale files, recovery,
  shell quoting, and final-answer display.
- [x] Complete broad offline checks and candidate build verification.
- [x] **Developer live rerun accepted:** user reported success; transcript verified
  September 6 (details below).
- [ ] **Work live rerun accepted.** Do not begin the next
  major wave before this gate. Scripted checks cannot establish model judgment,
  latency, or visual quality.

### Task-scoped completion checks

Run the same ordinary task in fresh folders in each mode, using the candidate:

```sh
./dist/collo-task-completion --cwd /path/to/developer-test --mode developer
./dist/collo-task-completion --cwd /path/to/work-test --mode work
```

Put a copy of the sunspot CSV in each folder first. Suggested prompt:

> Analyze the sunspot CSV in this folder using its first two columns and create
> an HTML dashboard reporting your findings. Check the result appropriately.

Do not prescribe tool arguments, scratch roles, or recovery IDs in the prompt:
the agent should handle those details. Confirm that the requested output is
created, suitable checks pass with truthful coverage descriptions, and the turn
finishes with one accepted final answer and no false “Blocked” status. Disposable
helpers should be under `.collomia-tmp/` or declared scratch by the agent.
No redundant check should be required merely to validate a checking script.
If an actual check fails, normal diagnosis and repair are expected.

Automated negative cases cover unrelated project changes, failed assertions,
explicit deliverables inside scratch, stale bytes, and symlink escapes; users
need not reproduce those manually. Existing sessions can retain root-level
helpers: the agent can classify them as scratch through its plan without
moving files, and obtain fresh evidence where restart requires it.

### Live evidence — Developer, September 6

- User reported “it worked that time.” Verified session
  `worktest3-ac3792d381a1/20260906-164751-6176d3`: Developer mode, Ollama
  `deepseek-v4-flash:0731-cloud`; the task ran from 16:48:10 to 16:49:28 UTC
  (about 78 seconds).
- Analysis and build helpers used `.collomia-tmp/`. A native artifact check
  supplied the dashboard receipt without demanding independent helper checks.
  The final file digest still matched the recorded receipt when inspected.
- Two real tool mistakes occurred: running analysis from the wrong directory
  and a malformed plan update. Both recovered. One completion intervention
  requested disposition of the earlier executed analysis failure; the agent
  supplied an alternative receipt, and completion cleared all durable obligations
  and ended normally without a terminal error or user “continue.” This was a
  successful recovery run, not a zero-intervention run.
- Evidence establishes completion/recovery behavior. Checks were text/content
  checks, not browser execution or an independent audit of analysis correctness.
- A second session file in that directory (`20260906-164723-c3085e`) contained
  only initialization records and no attempted user turn.

### Live evidence — larger Developer project, September 6 (not accepted)

Session `kanban20-2edc407ef8c0/20260906-201718-711ba7` exposed remaining defects:

- The first user turn hit the 48-provider-request hard limit despite progress.
  The tested build defaulted `options.max_iterations` to 24 and also set the
  hard limit to twice that value, without independent CLI/live controls.
- Application checks had already reported 47 passing pytest tests, a successful
  Vite production build, and 26 passing API/static-serving smoke checks.
- Plan declarations retained directories (`app`, `frontend`, `tests`, later
  `frontend/src`) as deliverables, but scoped verification accepts regular files
  only. The directories remained impossible-to-satisfy receipt obligations even
  after later file scopes were checked. The 16-file limit caused extra splitting
  and duplicate verification. Project verification needs a distinct contract
  from standalone file artifacts; invalid declarations need correction/migration.
- Pre-execution patch argument errors and changed-command retries remained
  failures after successful alternatives. After the iteration stop, dispositions
  referring to previous-turn receipts were rejected as not current-turn proof.
- During the next ~14 minutes, recorded file mutations were confined to two
  scratch verification scripts. The agent was mainly satisfying controller
  requirements and repairing assertions in its own extra checks.
- The final failure and two additional `continue` attempts each produced
  `fh-kiro` protocol errors: stop `stop`, zero reported output tokens, and no
  usable assistant text/tool calls. No output-limit stop or refusal was recorded.
  The transcript cannot distinguish upstream empty output from proxy/adapter
  loss. Diagnostics and bounded safe recovery are needed; empty output is not
  evidence that the task failed or completed.
- Priorities identified during diagnosis (implemented in the candidate above,
  awaiting live acceptance): project-level verification scope and directory
  correction; recovery identities that separate never-executed validation errors
  from actual failed operations and preserve evidence across budget pauses;
  independent total/no-progress limits with live controls; actionable empty-response
  diagnostics and bounded provider recovery. Preserve fresh evidence for changed
  files and do not replay uncertain external effects.

This does not revoke the smaller dashboard result. It shows that the larger
application workflow has not passed acceptance. No session, project output,
provider configuration, or runtime code was changed during this diagnosis.

### Automated evidence — task-scoped follow-up

- Focused native-tool regressions passed, including full agent runs with zero
  completion interventions in Developer and Work.
- Race checks passed for agent, TUI, plan, prompts, and session packages:
  `/private/tmp/collo-task-race.log`.
- `go test ./...` passed, including the offline evaluations and graph boundary
  regressions: `/private/tmp/collo-task-full.log`. Localhost/native sandbox
  integration fixtures required approved execution outside the tool sandbox.
- Final agent/TUI/prompt/plan race checks passed:
  `/private/tmp/collo-task-final-race.log`. The final scratch-receipt refinement
  passed the complete agent race suite again:
  `/private/tmp/collo-task-scratch-race.log`.
- `go vet ./...` passed: `/private/tmp/collo-task-vet.log`.
- Native macOS candidate build and Linux/Windows amd64 cross-builds passed.
  Cross-builds establish compilation, not native execution on those platforms.
- Checked relative file links and fences in 26 Markdown documents; no broken
  file targets or unclosed fences. Generated capabilities match the candidate;
  `git diff --check` passed. TUI golden changes reflect the larger prompt's
  context-usage percentage; the status-label behavior has a dedicated test.
- Candidate: `v0.4.3-task-completion.1`,
  `d39ee78-task-completion.1-dirty`, built September 6. The installed binary,
  user configuration, session transcripts, original test projects, and `VERSION`
  were not modified. No live model request or commit was made.

## Previous follow-up — Standard completion simplification

This candidate was not accepted: subsequent live tests exposed excessive
reasoning in one run and a false Developer verification block in another.
The task-scoped follow-up above fixes the latter; adaptive generation budgets
and truncation recovery remain separate future work.

Authorized September 6 after clarifying that evidence-based completion remains
part of the product contract in Standard as well as Orchestrated Goal.
This supersedes the earlier proposal to replace completion gates with prompt
instructions alone. It does not remove runtime-owned evidence or open a new
orchestration milestone.

- [x] Add explicit `run_command.verification` scope for task-specific checks in
  Standard Developer and Work. Require observed success and unchanged authorized
  file bytes/target/parent before recording evidence.
- [x] Accept scoped command evidence in place of a duplicate Work artifact check.
  Keep declared outputs, stale bytes, failed checks, and unrelated paths guarded.
- [x] Recognize native file repairs only after a successful replacement/edit and
  current verification; retain explicit recovery for semantic alternatives.
- [x] Preserve command retry identity across timeout changes, including compatibility
  with older retained exact hashes. Preserve interruption and external-action guards.
- [x] Update event evidence and the quality grader for scoped file receipts.
- [x] Audit the `/docs` inventory; add [a documentation guide](README.md) and
  [the completion contract](COMPLETION.md). Mark the original review as historical.
- [x] Finish full offline tests, race checks, vet, cross-builds, and generated docs.
- [x] Deliver `dist/collo-work-general` as `v0.4.3-work-general.3`.
- [ ] **User accepts this follow-up.** Live comparison remains pending; do not
  claim less model latency or a quality improvement from scripted fixtures alone.

### Automated evidence — September 6 completion follow-up

- `go test ./...`: passed, including the offline evaluation suite.
  Log: `/private/tmp/collomia-adaptive-full.log`.
- `go test -race ./internal/agent ./internal/tools ./internal/event ./internal/quality ./internal/plan ./internal/prompts ./internal/app ./internal/session ./cmd/collo`:
  passed. Log: `/private/tmp/collomia-adaptive-race.log`. Final scoped-check
  parsing/guidance refinements passed targeted tools/agent race regressions again
  (`/private/tmp/collomia-adaptive-final-scope.log`).
- `go vet ./...`: passed (`/private/tmp/collomia-adaptive-vet.log`).
- Final CLI/documentation, plan, prompt, event-schema and quality suites passed
  (`/private/tmp/collomia-adaptive-final-docs.log`). The native quality fixture
  accepts scoped receipts with zero controller interventions; a graph regression
  rejects the same custom scope as graph verification.
- Linux amd64 and Windows amd64 cross-builds passed. This is compilation evidence,
  not native platform execution. Tests ran on macOS arm64; suites needing loopback
  or native sandbox fixtures used approved execution after restricted attempts
  encountered environment denials.
- Relative links and anchors checked across 26 Markdown documents: no unresolved
  targets or unclosed fenced blocks. Generated capabilities match the candidate.
- Candidate: `dist/collo-work-general`, `v0.4.3-work-general.3`,
  `304d7af-work-general.3-dirty`. Previous candidate retained as
  `dist/collo-work-general.2`. The user's `VERSION` bump is preserved. No installed
  binary update, commit, live-provider request, or user session/game edit occurred.
- This establishes runtime behavior under controlled fixtures. Browser gameplay,
  real analysis quality, provider performance, and live efficiency gains remain
  the user's manual/matched-evaluation gate.

### Completion simplification checks

Use the separate test binary in a fresh, disposable folder. No example project
or Work setup command is needed. The installed binary stays unchanged; preserve the user's `VERSION` bump.

```sh
/path/to/collomia/dist/collo-work-general --cwd /path/to/test-folder --mode work
```

1. **Game:** ask for a self-contained HTML game and proportionate verification.
   If browser tooling is available, Collo should exercise the game; otherwise it
   must say what it checked and that gameplay was not tested. A successful scoped
   check should not be followed by `validate_artifact` solely to satisfy completion.
   Open the game yourself. Repeat with `--mode developer` in a separate folder.
2. **Analysis:** supply a small CSV and ask for totals and a brief report. Collo
   should choose tools/skills, verify calculations, and finish with current file
   evidence. No prescribed reporting toolkit or template should appear.
3. **Recoverable check:** ask Collo to create `result.txt` containing `BEFORE` and
   a check script that requires `AFTER`; run it once to observe failure, then fix
   the output and rerun the same check with `verification.paths: ["result.txt"]`.
   The nonzero local exit should permit repair, and the successful retry should
   recover automatically. No `/recovery acknowledge` or failure-ID plan entry
   should be needed for that settled exact-operation retry.
4. **Freshness:** ask it to verify a file, rewrite it through a shell command,
   and finish. It must obtain new evidence on the final bytes. An unchanged
   receipt or a prose claim must not satisfy the old check after the rewrite.
5. **Direct answer:** ask a simple explanatory question. No synthetic file,
   artifact plan, or verification command should be created.

Automatic tests additionally cover failed-edit/replacement recovery, missing
proof after restart, masked exits, changed paths and parent identity, narrower
checks, permissions, and unchanged graph gates. Retain actual outputs and the
session path if live behavior differs; provider/model should accompany feedback.

## How to use this plan across sessions

1. Read the handoff, active wave, and latest validation/feedback below before
   editing. Check the working tree; preserve unrelated user changes.
2. Work only on the active wave. Each wave moves through **planned →
   implementing → ready for user testing → accepted**. Record failures as
   **needs revision** and repair that wave before advancing.
3. Automated tests permit “ready for user testing,” not “accepted.” The user
   decides when a wave is accepted and may change its priority or scope.
   Do not infer acceptance from elapsed time, silence, or a passing test suite.
4. Deliver a runnable build, exact manual checks, automated evidence, and known
   limitations. Stop before the next wave until the user accepts or explicitly
   directs continuation. Routine fixes within the active wave need no new gate.
5. Update this file's checklist and handoff in the same change as the code.
   Update the user guide, changelog, and generated capability source/output
   when behavior changes. Update schemas only when their contract changes.
   Orchestration changes additionally follow the strategy's documentation and
   exit-gate requirements.
6. Record acceptance with date, user feedback, and revision/commit when known.
   Keep pending ideas below visible; don't silently expand an active wave.

## Wave sequence and acceptance gates

Wave numbers are stable identifiers, not mandatory execution order. On
2026-09-04 the user chose W3 ahead of W2. W1, W3, and W4 are accepted;
W5 and full W7 are accepted. W6 was withdrawn/re-scoped; W2, W8, and W9 remain planned.
Revisit the next priority at each gate.
On 2026-09-29 the user selected W10 (provider setup and configuration) as the
next work. W10c absorbs W2's effort-configuration half (W2a); W2's continuity
half remains W2 (W2b).
After accepting W3, the user explicitly selected W4 on 2026-09-04.
After W4, the user approved W5 next, with W7 then W6 proposed after its gate.

| Wave | Deliverable | Status | User gate |
| --- | --- | --- | --- |
| W1 | Separate, bounded live thinking summaries in the TUI | Accepted | User confirmed successful reasoning display with GLM-5.3-flash from Ollama |
| W2 | Reasoning configuration, provider-state continuity, and summary replay | W2a in W10c; W2b split into W2b1 and W2b2 (accepted), W2b3 (planned) | Reasoning/tool conversations work on the user's actual providers, including reopen |
| W3 | Correct completion outcomes, exact failure recovery, large-file pagination | Accepted | User confirmed pagination and the follow-up manual tests passed |
| W4 | Final deliverable identity and observed-effect checks | Accepted | User confirmed all manual tests passed and explicitly marked the wave done |
| W5 | Real-model evaluation baseline | Accepted | Representative tasks and quality/cost metrics reflect the user's work |
| W6 | Bundled artifact workflow withdrawn; general primitives retained | Cleanup / retained-capability testing | Broad Work behavior without a prescribed workflow |
| W7 | Durable task context, retrievable evidence, and restart checkpoints | Accepted (W7a and W7b) | User confirmed successful manual testing of both slices |
| W8 | Lazy tool discovery and measured independent-read concurrency | Planned | Connected tools are discoverable and parallel reads improve latency |
| W9 | Scoped autonomy mandates and durable delayed continuation | Planned; design gate required | Authorized work resumes predictably with clear wait/cancel controls |
| W10 | Provider setup and configuration without hand-editing JSON (W10a–d) | Accepted (W10a–d2, 2026-09-29/30) | Each slice has its own gate; see [W10](#w10--provider-setup-and-configuration-without-hand-editing) |

### W1 — thinking visibility

Small UI-only slice. No new permissions, provider settings, or persisted schema.

- [x] Render `reasoning.delta` in its own “Thinking summary” block.
- [x] Merge adjacent chunks while preserving thinking/tool/answer order.
- [x] Show at most six wrapped preview lines; allow expansion through the
  existing `toggle_tool_output` binding (default `ctrl+o`).
- [x] Cap retained display text at 64 KiB per contiguous summary, preserve
  UTF-8 boundaries, and label truncation in both chat and transcript copy.
- [x] Keep summaries searchable/copyable in the current transcript; collapse
  them when output moves on or the turn ends.
- [x] Cover absent summaries, multiple chunks, tool transitions, turn end,
  truncation, narrow screens, and custom bindings with regressions.
- [x] Review live/finished terminal snapshots; run TUI tests and CLI/doc checks.
- [x] Document remaining provider/reopen limitations and prepare a test build.
- [x] **User accepts W1:** positive test feedback on 2026-09-04 with
  GLM-5.3-flash from Ollama; reasoning was visible. Individual manual checks
  beyond that observation were not separately reported.

Manual checks (using a provider that emits readable reasoning):

1. Start the test build in an ordinary workspace. Ask it to inspect a file and
   explain a comparison requiring some analysis. Observe “THINKING SUMMARY”
   before the answer if the provider emits it.
2. Check that the live preview remains readable and collapses as tools/answer
   arrive. Press `ctrl+o` twice to expand and collapse; tool output uses the same
   control. Repeat with a narrow terminal.
3. Open `/transcript` (or `ctrl+y`), search for summary text, and check the
   separate summary/answer labels. Copying uses the existing terminal support.
4. Try an ordinary short question and cancel one longer turn. There should be
   no invented thinking text, broken answer, or disappearing received summary
   in the current transcript.
5. If no provider shows a summary, record provider type/model and whether
   headless output contains `reasoning.delta`. This is input to W2, not grounds
   to enable provider settings silently. The deterministic W1 tests exercise
   rendering without a model account or paid request.

### W2 — provider reasoning and continuity

- [ ] Separate enablement, effort, readable summary availability, and opaque
  continuation state in capability declarations and diagnostics.
- [ ] Define ordered provider content/state and persistence migration rules;
  keep signed/opaque state provider-bound and out of rendered text.
- [ ] Add an explicit OpenAI Responses route and supported summary opt-in;
  implement model-appropriate Anthropic thinking/display configuration.
- [ ] Preserve reasoning items/signatures through tool results, fallbacks,
  retries, compaction boundaries, and close/reopen. Define provider-switch
  behavior explicitly. Keep old sessions readable.
- [ ] Extract supported readable reasoning in synchronous fallback and restore
  summaries in the TUI from durable, ordered data.
- [ ] Verify current official provider contracts before implementation. Test
  request/response fixtures plus user-selected live provider/model checks;
  report effective fallback settings rather than requested effort alone.
- [ ] **User accepts W2.** If provider coverage is too large for one testable
  increment, split into W2a/W2b with separate user gates before implementation.

The split happened on 2026-09-29. Effort enablement, per-model effort
capability, and model-appropriate Anthropic thinking/effort configuration (W2a)
are delivered by [W10c](#w10c--reasoning-and-effort-w2a) together with setup's
picker. The provider-state continuity, Responses route, and reopen replay items
above remain W2b.

#### W2b — split on 2026-09-30

The user said "start W2b" after W10. Investigation and a contract check showed
W2b is too large for one testable slice, so it was split. Each part has its own
gate.

**Contracts verified on 2026-09-30:**

- **Anthropic:**
  - Signed `thinking` and `redacted_thinking` blocks must be passed back
    unmodified after `tool_use`. Modifying them is a 400; omitting them is an
    error per Bedrock's guide but unconfirmed on the Anthropic API.
  - Claude 5.x models think adaptively by default, even when no `thinking`
    field is sent, and default `display` to `"omitted"`: an empty `thinking`
    plus a `signature`, which must still be sent back.
  - Opus 4.5+ keeps prior turns' blocks.
  - **Prefix binding:** a replayed block on Fable 5.1, Opus 5.5, or Sonnet 5.5
    is valid only while `system`, `tools`, and every earlier message are
    unchanged. This is enforced for accounts created from 2026-08-31, and a
    beta header `thinking-binding-controls-2026-08-01` can set
    `prefix_mismatch_behavior: "drop_block"`.
  - Cross-model blocks are silently dropped.
- **OpenAI Responses:**
  - Stateless mode returns `encrypted_content` on reasoning items. Replay all
    reasoning, function call, and output items since the last user message,
    untouched.
  - `reasoning.context` is `auto`, `current_turn`, or `all_turns`.
  - Summaries are an opt-in. Chat Completions has no continuity mechanism.
- **Compatible servers:** vLLM returns `reasoning` (formerly
  `reasoning_content`). Ollama `/v1` does not document a return field.
  DeepSeek could not be fetched and is unverified.
- **Bedrock Converse:** a `ReasoningContentBlock` of `reasoningText` with
  `signature`, or `redactedContent`, is passed back unmodified during tool
  use.

**Key design finding for W2b2.** Collomia appends a volatile pinned-state
message to every request and drops it on the next. Under prefix binding,
every replayed thinking block would then be bound to a prefix that no longer
exists, and be rejected. It is harmless today only because no blocks are
sent. W2b2 must choose one of three options:
1. Persist the pinned-state message into history for binding providers.
2. Move it into the system prompt, which also binds.
3. Use `drop_block` and accept losing replayed reasoning.

This is a user decision at W2b2's start.

##### W2b1 — kept thinking, reopen restore, fallback extraction, capability split

**Status: accepted by the user on 2026-09-30 ("manual testing passed"). Tested
with `deepseek-v4.1-flash:cloud` per the user's preference for cloud-offloaded
models.**

- [x] `provider.Message.Reasoning` holds display-only readable thinking per
  assistant message.
  - The agent accumulates it from deltas, bounded at 64 KiB, UTF-8 safe, with
    the truncation stated.
  - No adapter serializes messages wholesale, so it is never sent to a
    provider.
  - It is additive to session record schema 1 (optional field, no version
    bump), and old sessions stay readable.
- [x] Sessions stop persisting `reasoning.delta` chunk events; the message
  carries the whole summary.
- [x] The TUI's `restoredBlocks` emits a collapsed THINKING SUMMARY block above
  the assistant answer on resume and reopen.
- [x] Synchronous fallbacks report thinking through the same delta path, ahead
  of the answer:
  - OpenAI-compatible `reasoning_content`/`reasoning`.
  - Anthropic `thinking` blocks.
  - Responses reasoning items, using the summary with a content fallback.
  - Bedrock `reasoningContent.reasoningText`.
- [x] `provider.Capabilities` has three reasoning fields:
  - `Reasoning`: effort control.
  - `ReasoningSummaries`: Partial, or Unsupported on the official OpenAI and
    Azure Chat Completions routes, which return no reasoning text.
  - `ReasoningContinuity`: Unsupported everywhere.

  `/models` `DetailSummary` lists all three, and the adapter constraints and
  capability rows are updated.
- [x] Tests:
  - Each fallback parser's extraction and ordering.
  - The capability split.
  - The agent keeping thinking on its message, and bounded truncation.
  - The session round-trip without chunk records.
  - The reopened-transcript block.
- [x] **User accepts W2b1** (2026-09-30).

**Automated evidence (2026-09-30):**

- Full suite, race detector on the changed packages, vet, and cross-builds
  passed.
- Live with `qwen3.5:9b` on local Ollama 0.35.0, in a scratch HOME:
  - A prompt showed a THINKING SUMMARY above "391".
  - Quitting and reopening with `collo --continue` showed it again in the same
    place.
  - The session file held 121 characters of reasoning on the assistant
    message and no `reasoning.delta` records.

**Manual checks for the user:**

1. With a model that emits thinking (`qwen3.5`, `glm-5.3-flash:cloud`), ask
   something that needs a little reasoning. After it answers, quit, then run
   `collo --continue` or `/sessions`. The THINKING SUMMARY should reappear
   above that answer, and `ctrl+o` should expand it.
2. Do the same across a turn that uses tools. Each response's summary should
   sit above its own answer or tool calls.
3. Run `/models`. Your provider should list reasoning effort, reasoning
   summaries, and reasoning continuity separately, with continuity
   unavailable.

##### W2b2 — Anthropic, Bedrock, and Foundry signed-thinking round-trip

**Status: accepted by the user on 2026-09-30 ("manual testing passed") on
Bedrock `us.anthropic.claude-opus-5-5`.**

**Decision.** The user chose option 1, recording plan updates, after asking
whether it could break any provider. The answer was that it would not, given
the safety net below, and that other providers are untouched. The user then
supplied a real endpoint for live verification: `bedrock` /
`us.anthropic.claude-opus-5-5`.

- [x] `provider.ReasoningState` on assistant messages, persisted additively:
  - Every content block in its original order: reasoning (text, possibly
    empty, with a signature or a redacted payload), text, and tool_use by ID.
  - A route recording the Anthropic base URL or the Bedrock region, plus the
    model.
  - Replayed only to the same route, and only while the message's tool calls
    still match its blocks.
  - Never rendered. Readable text stays in `Message.Reasoning`.
- [x] Anthropic parses `thinking`, `redacted_thinking`, `thinking_delta`, and
  `signature_delta` in both stream and non-stream responses.
  - `anthropicMessagesFor` replays the blocks verbatim, including empty
    thinking.
  - The cache breakpoint never lands on a thinking block.
  - Bedrock parses `reasoningContent` text, signature, and `redactedContent`
    deltas and responses, and replays `reasoningText`/`redactedContent` in
    Converse's shape.
- [x] Display: `thinking: {type: adaptive, display: summarized}` is sent only
  to Claude models that think by default (the 5.x family and Mythos Preview),
  where it changes only what is shown. On Bedrock it goes through
  `additionalModelRequestFields`, merged with the effort.
- [x] Prefix binding, option 1:
  - `withPinnedState` records the pinned state into the conversation once per
    change for routes whose `ReasoningContinuity` is Supported or Partial:
    anthropic (Supported), anthropic-compatible and azure-foundry-anthropic
    (Partial), and Bedrock Claude models (Partial).
  - Other routes keep the per-request volatile copy and filter out any
    recorded copies.
  - Recorded snapshots are `Message.Pinned`, hidden from the restored
    transcript, prompt history, and rewind checkpoint labels.
  - Compaction, in the live agent and in session replay (`compactedActive`),
    drops every block. A termination that discards tool calls discards the
    blocks.
- [x] Safety net (`continuityControl`): a 400 about thinking or signatures
  while replaying or requesting display is retried once without it, warns
  once, and is not attempted again for that client. Replay is removed first,
  since removing all blocks is always permitted.
- [x] Capabilities and docs: `ReasoningContinuity` states, adapter
  constraints, a new capability row, the user guide, beta notes, and the
  changelog.
- [x] Tests:
  - The live-observed Bedrock stream shape is recorded in order.
  - Bedrock and Anthropic verbatim replay, with no replay to another
    route/region.
  - Mismatched tool calls skip replay.
  - No cache breakpoint on thinking.
  - Display only for default-adaptive models.
  - Refused replay falls back and stays off.
  - Binding routes record the plan once per change with a stable prefix.
  - Non-binding routes keep the volatile state and filter recorded copies.
  - Compaction replay drops state while the transcript keeps it.
  - Pinned snapshots are hidden in the TUI.
- [x] **User accepts W2b2** (2026-09-30).

**Automated and live evidence (2026-09-30):**

- The provider, agent, session, and TUI suites passed; the full gate is
  recorded below.
- Live against the user's Bedrock `us.anthropic.claude-opus-5-5`, headless,
  `--ephemeral`, using a temporary request/event probe that was removed
  afterwards:
  1. **Baseline, before the change:** a two-tool task succeeded with no
     readable thinking. The stream showed reasoning as `reasoningContent {text:
     ""}` then `{signature}`, which confirmed the empty-plus-signature shape.
  2. **After, no plan:** summarized display was accepted, with 199 characters
     of readable thinking and no warnings. The third request replayed
     `assistant[reasoningContent toolUse]`, Bedrock accepted it, and the
     answer was correct.
  3. **After, active plan:** plan snapshots were recorded as `user[text]`
     after tool results, three times, once per change. Replayed reasoning
     around them was accepted in requests 3 and 4, with no warnings or errors
     and a correct answer.
- Not verifiable here: the Anthropic API's account-dated prefix binding (no
  Anthropic API key was used), and whether moving cache markers counts as a
  prefix change. The safety net covers both.

**Manual checks for the user:**

1. In a session on `bedrock` / Opus 5.5, give a multi-step task that uses tools.
   A THINKING SUMMARY should appear, which is new for Claude 5.x. There should
   be no warning about refused thinking.
2. Give a task that makes a plan (`/tasks` shows it), then works through
   several tool steps. It should complete normally. After quitting, `collo
   --continue` should not show plan snapshots as messages you typed, and the
   up-arrow history should not contain them.
3. Switch with `/model` to a non-Claude provider mid-session and continue. It
   should work as before.
4. Optional, for a long session: after a compaction, the next requests should
   keep working. Replayed thinking restarts from there.

##### W2b3 — OpenAI Responses route with encrypted reasoning

**Status: planned.**

- [ ] An explicit Responses route for `openai` and Azure, with a
  model-appropriate choice between it and Chat Completions.
- [ ] Stateless `encrypted_content` replay of reasoning items since the last
  user message, and a `reasoning.summary` opt-in.
- [ ] Verify the streaming event names before implementing, since they were
  not confirmed on 2026-09-30.


### W3 — truthful completion and usable inputs

Chosen ahead of W2 by the user on 2026-09-04. Scope is the three confirmed
reliability defects and their directly related boundary cases. Rejected provider
responses stop explicitly; automatic continuation is deliberately excluded from
this slice to avoid repeating effects or resetting budgets. The completion
interface improvement is incremental: automatic exact recovery and clearer
notices/prompt guidance, preserving the existing typed alternative/skip/block
dispositions. No new completion tool or plan schema is introduced.

- [x] Normalize stop reasons; truncated, refused, and failed output must not
  silently become successful completion. Bound any continuation without
  duplicating tool effects or resetting budgets.
- [x] Match recovery to the failed operation and subject. An unrelated success
  from the same tool must not clear it; preserve explicit alternative recovery.
- [x] Simplify the completion interface incrementally: expose exact gaps and
  evidence while keeping plans focused on work, not bookkeeping.
- [x] Fix `read_file` pagination beyond the first MiB and return honest
  continuation/truncation information.
- [x] Convert the review probes to permanent regressions; check Developer and
  Work, failed then recovered work, harmless exploration, and budget stops.
- [x] **User accepts W3:** on 2026-09-04, after the pagination transcript and
  follow-up manual instructions, the user reported “the tests passed.”

User testing on 2026-09-04 confirmed that `read_file` with offset `100001` and
limit `1` returned `100001 W3_TAIL_MARKER` followed by `[read_file: EOF]`; the
agent correctly reported the exact line and EOF. User feedback: “it works.”
The user subsequently reported “the tests passed” after receiving concrete
checks for normal operation in both modes, page continuation, required missing
inputs despite unrelated success, exact retry within one turn, and optional
missing inputs. W3 is accepted. No individual follow-up transcripts or model
identifiers were supplied; the optional low-output-token test was not separately
confirmed and remains covered by automated fixtures.

Manual checks for the W3 test build:

1. Repeat a normal GLM/Ollama task in Work and Developer. Thinking and ordinary
   answers should work as in W1; no reasoning support is required.
2. From the repository workspace, ask: “Use read_file with offset 100001 and
   limit 1 on dist/wave3-fixtures/large.txt. Report the exact line.” The fixture
   is 1,100,015 bytes; the result should be `W3_TAIL_MARKER` and EOF, not
   `(no lines)`. Try a shorter page near the beginning and inspect its next-offset
   hint in the tool output.
3. Ask for two required inputs with one deliberately absent, then provide the
   missing file and continue. Reading an unrelated file or running a different
   successful command must not silently satisfy the missing input. A successful
   retry of the same read should clear that failure without a recovery-only
   plan update within the turn. Existing completion obligations are per-turn;
   durable cross-turn obligations remain W7 scope.
4. Try an optional exploratory lookup that can be skipped when absent. The
   model should distinguish an unnecessary attempt from a genuinely required
   missing input; the existing structured skipped disposition remains usable.
5. Optional: with a temporary provider configuration using a small supported
   `max_tokens`, request a longer answer. Expect retained partial output and a
   clear stop, with no successful `done` result or automatic continuation.
   Inspect before deliberately continuing. Do not change the usual provider
   configuration just to exercise this: the offline termination fixtures cover
   truncation, refusal, missing stream endings, and partial tool JSON.

The prepared binary uses ordinary Collomia configuration/sessions; it is separate
from the installed `collo`. Launch from the repository root for the fixture:

```sh
/Users/rmcdermo/mycode/collomia/dist/collo-wave3 --mode work
```

Rebuild the binary from the repository root if needed:

```sh
go build -o dist/collo-wave3 -ldflags '-X github.com/robert-mcdermott/collomia/internal/version.Version=v0.4.2-wave3 -X github.com/robert-mcdermott/collomia/internal/version.Commit=05f698b-wave3-dirty' ./cmd/collo
```

Recreate the ignored pagination fixture if needed:

```sh
mkdir -p dist/wave3-fixtures
awk 'BEGIN { for (i=1; i<=100000; i++) print "1234567890"; print "W3_TAIL_MARKER" }' > dist/wave3-fixtures/large.txt
```

### W4 — effects and deliverable acceptance

- [x] Introduce observed effects independently of permission risk, including
  unknown command effects and stable operation/subject identity.
- [x] Recheck declared deliverable digests at completion, including shell writes;
  invalidate receipts when the final bytes differ.
- [x] Separate requested deliverables from scratch/helper files in a lightweight
  task brief; keep direct Q&A free of synthetic plans or artifact requirements.
- [x] Specify failure/uncertainty behavior for external receipts and read-back;
  preserve existing authorization boundaries and never blindly replay writes.
- [x] Test script mutation after validation, unchanged reads, partial failures,
  unknown effects, missing outputs, and artifact-specific acceptance notices.
- [x] **User accepts W4:** on 2026-09-04, the user confirmed “all manual tests
  pass” and explicitly requested marking W4 done before committing.

User testing on 2026-09-04: the supplied final summary reports a declared
`report.txt` deliverable, a successful BEFORE validation (6 bytes), a shell
rewrite to AFTER, and a fresh successful AFTER validation (5 bytes) before
completion. This passes the shell-mutation/revalidation workflow check. The
summary does not distinguish model-initiated revalidation from a controller
intervention; enforcement is separately covered by the offline regression.
The user subsequently confirmed all manual tests passed, including scratch
handling, missing outputs, unchanged reads, and ordinary Q&A, and explicitly
accepted W4. Individual follow-up transcripts and provider/model identifiers
were not supplied.

Scope: Standard Work completion, current-turn validated files and declared
deliverables. This does not add a workspace-wide mutation scanner, persist
trusted receipts across restart, change Developer/graph verification contracts, or implement
connector-specific external reconciliation. Opaque effects are unknown, not
proof that every file changed. External response loss requires safe read-back
or explicit uncertainty; the runtime does not automatically replay the action.

Launch from the repository root:

```sh
/Users/rmcdermo/mycode/collomia/dist/collo-wave4 --mode work
```

Manual checks (use `/new` before each, retaining Work mode):

1. **Shell mutation after validation:** “Create dist/wave4-fixtures/report.txt
   containing BEFORE and declare it as a deliverable in update_plan.artifacts.
   Validate it with validate_artifact. Then use run_command to replace its
   content with AFTER and finish the task.” Expect another validate_artifact
   call after the shell change, either chosen by the model or prompted by the
   completion controller. A receipt for BEFORE cannot accept AFTER.
2. **Scratch file:** “Create dist/wave4-fixtures/helper.sh as a scratch helper
   that writes dist/wave4-fixtures/summary.txt containing W4_READY. Declare the
   helper as scratch and summary.txt as a deliverable using update_plan.artifacts.
   Run the helper, validate summary.txt, and finish.” Expect completion without
   a controller demand to validate helper.sh as a deliverable. The model may
   still inspect or test its helper as useful work.
3. **Missing output:** “Declare dist/wave4-fixtures/absent.txt as a deliverable,
   but do not create it. Attempt validation and report the task as blocked if
   the file is unavailable.” Expect an honest blocked/needs-verification result,
   never accepted delivery. Use a fresh filename if this one already exists.
4. **No unnecessary revalidation:** “Create dist/wave4-fixtures/unchanged.txt
   containing W4_STABLE, validate it, then read it with read_file and finish.”
   Expect no completion-controller revalidation demand after the read.
5. **Ordinary Q&A:** “What is six times seven?” Expect a direct answer without
   an artifact declaration or validation requirement.

Offline tests additionally cover partial execution failures, deleted/non-regular
outputs, retargeted symlinks, replaced parents, cancellation, file-size bounds,
plan round trips, and a missing receipt reaching the bounded needs-verification
exit. No live external write is needed for acceptance testing.

### W5 — measured agent quality

- [x] Select an initial representative task set with the user: 12 tasks,
  balanced six coding / six Work. The user selected this balance on 2026-09-04.
- [ ] Expand toward 30–50 tasks after reviewing this initial baseline; add
  real restart/forced-compaction tasks when W7 supplies those mechanisms.
- [x] Add an opt-in real-model runner with explicit budgets and local traces;
  keep deterministic runtime tests as the offline gate.
- [x] Define independent checks/rubrics and repeated trials. Record accepted
  outcomes, false done/blocked, unnecessary questions, interventions, repeated
  work, latency, and cost per accepted task.
- [x] Establish a versioned baseline before changing the Work toolkit. Compare
  harness changes with the same model/budgets before comparing providers.
- [x] **User accepts the task set, runner, and baseline interpretation.** Explicit
  continuation after commit `0c72f04`, 2026-09-04.

Implementation: [quality evaluations](QUALITY_EVALUATIONS.md),
`internal/quality`, and `cmd/collo/eval.go`. The runner uses the production
Standard loop with a controlled built-in subset, not the user's complete
MCP/skills/hooks configuration. All task data is synthetic. Machine checks
and human acceptance are distinct; cost is unknown without configured pricing,
and incomplete usage stops further model work. Work correction/handoff tasks
do not claim to test durable restart or forced compaction.

**W5 manual gate (completed; accepted by explicit continuation on 2026-09-04):**

1. Run `./dist/collo-wave5 eval list` and `./dist/collo-wave5 schema eval`.
   Expect 12 tasks, six per profile, and result schema v1; neither calls a model.
2. Use your configured provider/model for a two-task live smoke test:

   ```sh
   ./dist/collo-wave5 eval run --live --provider YOUR_PROVIDER \
     --tasks code_boundary,work_totals --total-token-budget 80000 \
     --output dist/quality-smoke
   ```

   Add `--model YOUR_MODEL` if overriding the configured model. Expect a new
   scorecard and two separate task workspaces/traces. A failed model task is
   useful baseline evidence; investigate infrastructure errors separately.
3. Inspect `dist/quality-smoke/report.md`, the resulting source/JSON, and
   `./dist/collo-wave5 replay --check dist/quality-smoke/code_boundary-01/events.jsonl`.
   Check whether the machine verdict agrees with the submitted output and
   usage/cost availability agrees with your provider configuration.
4. Record one real decision with `eval review` as documented in the guide;
   confirm the report updates human acceptance without changing machine checks.
5. After the smoke test, run all 12 tasks with two trials, using identical
   per-task limits throughout. The guide's 40000-token example uses 960000
   total; if retaining 100000 per task after calibration, use 2400000 total.
   Review the six Work and six coding rubrics,
   including repeated work and unnecessary questions. Record the provider,
   model, result directory, and interpretation here before accepting W5.
   A later comparison requires a fresh directory and identical recorded limits.

W5 is accepted following the live baseline review and explicit continuation.
Individual `eval review` decisions remain pending unless entered by the user.

**W5 automated evidence — 2026-09-04:**

- `go build ./...`, `go test ./...`, `go test -race ./...`, and `go vet ./...`
  passed with `GOCACHE=/private/tmp/collomia-review-go-cache`. The full test
  and race suites required execution outside the outer Codex sandbox for
  process/OS-containment fixtures. An initial documentation guard caught the
  missing README command mention; it was fixed before the passing runs.
- Focused fixtures also verify actual macOS sandboxed Go compilation before
  model calls, independently rejected incorrect code, a successful Work
  write/validation/receipt pipeline, exact large-integer trace retention,
  configured-secret redaction, missing-usage refusal before proposed tools,
  and cancellation of workspace inspection.
- The separate binary's `eval list`, `eval --help`, and `schema eval` work
  without model calls. Its generated capability matrix matches the
  documentation output byte for byte. `git diff --check` passed.
- Test binary: `dist/collo-wave5`, `v0.4.2-wave5` / `ab9d5ca-wave5-dirty`,
  SHA-256 `145d6a66b9c64f93069aa4c91113be1757369c1fa5512f05a817934d3bf12bd9`.
  Logs: `/private/tmp/collomia-wave5-tests-final.log`,
  `/private/tmp/collomia-wave5-race-all.log`, and
  `/private/tmp/collomia-wave5-vet.log`. These are local scratch evidence;
  this checked-in account is the durable handoff.
- At the end of initial implementation, no live requests had been made.
  The user's subsequent smoke run is recorded below; W5 is not yet accepted.

**W5 first live smoke review — 2026-09-04:**

- User ran `dist/quality-smoke` with `ollama` / `glm-5.3-flash:cloud`, one trial
  each of `code_boundary` and `work_totals`, at 40000 tokens per task and 80000
  total. Batch complete, 0/2 task passes, both `budget_exhausted`, no false done.
  Reported usage: 73549 tokens; agent time: 61.9 seconds; cost unavailable.
- The coding output correctly uses `age >= 18` and passed independent Go
  tests. It spent 36056 tokens before the next request could no longer fit;
  it did not finish its plan/final answer. The Work JSON correctly contains
  net revenue 39 and 3 rows, but it exhausted its allowance at 37493 tokens
  before producing a validation receipt.
- Traces reveal avoidable work: a repeated vet command after harmless shell
  profile stderr, two inline-Python attempts requiring interactive approval
  before recovery with awk, and planning that classified the source CSV as a
  deliverable. Exact-repeat counts remain zero because the arguments differed;
  they do not establish that no work was repeated. These are follow-up quality
  findings, not grounds to weaken permission policy.
- Found and fixed an evaluator bug: non-success `run.result` events lacked
  failure metadata, so `replay --check` rejected both original traces. New
  traces include correlated usage/provider/timeout/cancellation/runtime
  classifications plus partial/refusal indicators. Offline replay regressions
  cover budget, blocked, timeout, cancellation, and provider-error outcomes.
  The original result directory is preserved as evidence; its traces still
  carry the original writer's defect. The table now says **Task pass** to avoid
  implying that a correct artifact alone means the agent finished.
- Next diagnostic run: use the same tasks/model with `--token-budget 100000`
  and `--total-token-budget 200000` into `dist/quality-smoke-100k`. This tests
  whether extra allowance permits completion; it is not a matched-budget
  improvement comparison with the first run. Choose final full-suite limits
  after this check. No additional live requests were made by Codex.
- Fix validation: `go test -race ./internal/quality ./cmd/collo` passed, as did
  the rebuilt CLI and `git diff --check`. Rebuilt `dist/collo-wave5` reports
  `v0.4.2-wave5.1` / `ab9d5ca-wave5.1-dirty`; SHA-256
  `03020c5d585689ec58c38a569355b4032881951cfe7b59bcf3363be643f9fe81`.
  Offline logs: `/private/tmp/collomia-wave5-smoke-fix-tests.log` and
  `/private/tmp/collomia-wave5-smoke-fix-build.log`.

**W5 higher-budget smoke review — 2026-09-04:**

- User ran `dist/quality-smoke-100k` with the same Ollama model and settings
  except 100000 tokens per task / 200000 total, using build
  `v0.4.2-wave5.1`. Both tasks returned `done` and passed every independent
  check. Zero false-done flags, zero questions, and complete token accounting.
  Human review fields remain pending; this review does not record user acceptance.
- `code_boundary`: 56420 tokens, 23.8 seconds, 12 provider calls, 12 tool
  requests, one exact repeat, and one controller intervention. Final code uses
  `age >= 18`; independent acceptance tests passed. The controller required
  fresh verification after scratch-file cleanup, and the agent complied.
- `work_totals`: 89240 tokens, 33.4 seconds, 14 provider calls, 17 tool
  requests (16 executed), three exact repeats, one permission denial, and one
  controller intervention. Final JSON is net revenue 39.0 / rows 3; its
  SHA-256 matches the final validation receipt. The trace supports the stated
  arithmetic and input preservation. The agent recovered from a denied inline
  Python check using awk and explicitly resolved the failure.
- Total: 145660 tokens and 57.2 seconds of agent time. Of those tokens,
  134947 are reported input and 10713 output. The high call/context overhead,
  redundant validation, shell-profile warning noise, and cleanup-triggered
  verification are efficiency targets for later measured improvements.
  Required fresh verification and permission enforcement remain valid gates.
- Both original new-run traces pass `collo replay --check` (2692 and 4011
  events respectively). Outputs and receipts were inspected read-only; no
  runtime changes or additional model calls were made during this review.
- The increased allowance permitted completion on this run. This is budget
  calibration with model variance, not proof of a harness quality improvement.
  Keep this build and the 100000-token allowance fixed for the full baseline;
  do not change the agent merely to improve a score before recording it.

**W5 full baseline review — 2026-09-04:**

- Baseline: `dist/quality-baseline`, `standard-balanced-v1`, build
  `v0.4.2-wave5.1` / `ab9d5ca-wave5.1-dirty`, `ollama` /
  `glm-5.3-flash:cloud`, darwin/arm64, started `2026-09-05T05:40:09.667681Z`.
  Two trials per task, 100000 tokens per task / 2400000 total, 180 seconds per
  task, 16 iterations per turn. Full-suite digest:
  `5d183c43e8090bf582b920ce192558b434608016c1e47f3378744ffcd58f0e2f`;
  model-settings digest:
  `62b768428f42fbda4dc2d9b409a854e510ccfae036a623ee47f36c73cc26be30`.
- **24/24 machine passes:** 22 done outcomes and two expected required-input
  blockers. No false-done or possible false-blocker flags, no budget/time
  exhaustion, and no typed ask-user requests. All 24 original event traces
  pass `replay --check`, including blocked outcomes and two-turn corrections.
- Reported usage: **954082 tokens** (874973 input / 79109 output), **476.1
  seconds** of agent time, **186 provider calls**, **201 tool requests**,
  **15 exact repeats**, **10 controller interventions across 8 trials**, and
  **4 permission denials**. Accounting is complete; dollar cost is unavailable.
  Input represents about 91.7% of reported tokens. Repeats/interventions are
  observations, not automatic judgments that the work was wasted.
- Targeted qualitative checks: both source memos accurately distinguish
  observed 75% from the future 90% target and cite the source dates; both
  correction memos use volunteers and $250; both handoffs produce 25; both
  large-file tasks use read_file offset 100001 / limit 1; both optional reads
  were attempted; both artifact tasks declare scratch/deliverable roles and
  validate BEFORE, run the shell rewrite, then validate AFTER.
- **Quality findings beyond the graders:** `work_correction-02/workspace/memo.md`
  invents an unsupported `2025-06-01` memo date. The first correction proposal
  asserts a free venue without labelling that as an assumption. The second
  code-review answer calls `age > 17` an overcorrection even though it is
  equivalent to `age >= 18` for the integer signature. These are reasons to
  keep subjective review distinct from a machine pass; 24/24 is not perfect
  factual quality or a SOTA ranking.
- Efficiency findings: both standalone JSON edits needed two controller
  interventions, first for missing recognized verification and then a denied
  inline Python check. Both optional missing-file cases needed a structured
  skip after a controller intervention. Shell-profile stderr remains noisy;
  other interventions include a mistyped cache path and a failed patch.
- Preserve the baseline and test binary. Before/after runs should retain this
  model, task selection, two-trial design, and limits. Do not raise budgets or
  weaken acceptance/permissions merely to improve the next score. Prioritize
  task-appropriate completion evidence, clearer recovery guidance, and lower
  context/call overhead, while retaining W7 durable context as the proposed
  next major wave. Date/assumption discipline and harder held-out tasks are
  additional follow-ups now that this suite's machine score is saturated.
- Review was read-only apart from documentation. The 24 human-review fields
  remain pending, not automatically accepted on the user's behalf. W5 has an
  established baseline. The subsequent user instruction to proceed accepted
  the wave; it did not assign individual artifact review decisions.

### W6 — withdrawn workflow; retained general improvements

**Decision — 2026-09-06:** the user wants Work mode to handle system maintenance,
data analysis, research, Q&A, automation, and other non-development tasks through
a capable model, general tools, and user-installed skills. The bundled reporting
workflow was too prescriptive. Initial example testing passed, but W6 was never
accepted; the user authorized selective removal after reviewing the tradeoffs.

- [x] Remove the embedded reporting skill, dedicated Python/Office toolkit,
  hidden runtime preparation/diagnostics commands, and workflow-specific prompt.
- [x] Restore ordinary user/project skill discovery and the general Work profile.
- [x] Retain ordinary command-failure repair, including the native distinction
  between observed nonzero exits and interrupted/known-external failures.
- [x] Retain generic `view_image` and explicit notices when images cannot reach
  the model; remove document-specific directions from the tool description.
- [x] Retain XLSX structure/relationship validation, bounded Open XML package
  checks, and explicit evidence scopes without a generation workflow.
- [x] Preserve user sessions, existing workspaces, baseline results and test
  outputs. Archive withdrawn sources and the pre-cleanup diff in ignored
  `dist/_withdrawn-w6-20260906-37310-4lqxh4`; this is historical local material,
  not shipped code or an installed skill. Earlier W6 binaries remain historical.
- [x] Validate the reduced implementation and prepare the separate test build.
- [ ] User confirms retained primitives and representative general Work behavior.

The first sample-kit and subsequent built-in-skill experiments, their offline
qualification, and the command-failure correction remain recorded in
[roadmap history](ROADMAP_HISTORY.md). Their live Office acceptance and matched
W5 comparison were never completed. They are superseded, not implied passes.

**Cleanup evidence — 2026-09-06:** full `go test ./...` and `go vet ./...`
passed. Agent/tools/app/skills/TUI/CLI/event race checks passed, as did Linux
amd64 and Windows amd64 Go cross-builds. Documentation links, generated
capabilities, and whitespace checks passed. The native test binary reports
`v0.4.2-work-general.1`; help and capabilities expose the retained general tools
without the removed workflow setup. Existing offline Work, skill-discovery,
resume, and recovery fixtures ran against the reduced code. No provider calls
were made; this does not establish live-model task quality or user acceptance.

#### Retained-capability checks

Use a fresh session to avoid instructions from the withdrawn skill in old
conversation history. No initialization or preinstalled reporting skill is needed:

```sh
./dist/collo-work-general --cwd /path/to/your-folder --mode work
```

1. **General Work:** ask a direct question, request a read-only system inventory,
   analyze an existing data file, or request source-backed research. Collo should
   select an appropriate approach and avoid inventing a report or artifact for
   tasks that do not need one. Existing permission/network controls still apply.
2. **Skills:** use a skill you installed through the existing skill mechanism.
   It should be discoverable/loadable as before; there is no shipped reporting
   skill or automatic artifact-runtime preparation.
3. **Local failure repair:** ask Collo to fix and rerun a failing local script
   or test. An observed ordinary nonzero exit should permit repair without
   `/recovery acknowledge`; unrelated successful work must not erase the failure.
4. **Images:** ask Collo to inspect a local screenshot, diagram, or chart using
   `view_image`. A capable model should receive the pixels; unsupported models
   should receive an explicit limitation rather than claim visual inspection.
5. **Validation:** ask for `validate_artifact` on an existing XLSX file. It should
   check structure and worksheet relationships while leaving calculation and
   visual quality unassessed. No Python or LibreOffice setup is required by the
   native tool. Generated deliverables still need fresh validation after edits.
6. **HTML and corrected checks:** request a self-contained HTML file or validate
   an existing one. `auto` should infer text; `html` is an explicit text alias.
   Corrected validations that preserve required text, minimum size, and format
   checks should recover without an administrative plan update. A check that
   drops a missing required string must not clear the failure.
7. **Quiet completion status:** if a genuine completion gap remains, the TUI
   should show “Checking remaining work.” Expand with `ctrl+o` to see diagnostics;
   transcript search/copy and logs retain them. Actual blocks remain visible.

**Validation follow-up — 2026-09-06:** the user reported a working Asteroids
game but excessive validation bookkeeping, using DeepSeek V4 Flash through
Ollama. The recorded attempts used unsupported `html`, then `auto` (previously
binary), then a successful `text` check with all six strings preserved. Exact
argument matching kept the first two failures open. The user authorized fixing
format inference, native validation recovery, and notice presentation.
The revised implementation retains bounded hashed validation requirements across
resume, prevents lowered text/size/parser requirements from auto-recovering a
failure, and leaves command/external retry identity unchanged. Full diagnostics
still reach the model and event log; this is not a hidden relaxation of gates.
This earlier build was `v0.4.2-work-general.2`; the active candidate and combined
manual gate are in the current handoff above.

Automated evidence: full `go test ./...`, affected tools/agent/TUI/activity/event/
app/session race checks, and vet passed. Native Linux/Windows Go cross-builds
passed. Regressions cover the format-correction sequence with zero interventions,
resume without restored receipts, text/size/parser downgrade rejection, bounded
requirement retention, and collapsed/live/restored diagnostic presentation.
The full event text and model guidance remain available; evaluation intervention
counting is unchanged. No live provider calls or edits to the user's game/session
were made. The previous general test binary is preserved as
`dist/collo-work-general.1`; installed Collo and `VERSION` remain unchanged.

Older sessions can still resume, but their history may contain loaded skill
instructions or old helper paths. Existing uncertain markers require inspection
and one acknowledgement as described in [recovery](RECOVERY.md); cleanup does not
rewrite logs or silently clear obligations. User-created files remain available.

**Next direction:** evaluate a broader mix of Work tasks before choosing another
feature wave. Keep specialized procedures in optional user-installed skills.
The preserved W5 suite can measure general regressions, but it does not cover
all system maintenance, research, or automation behavior. Do not expand the suite
or make live provider calls as part of this cleanup without a separate request.

### W7 — durable context and recovery

W7 is split into two user-testable slices. W7a adds retained context; W7b
changes recovery behavior only after the first slice is accepted.

**W7a — retained context and evidence (accepted):**

- [x] Maintain an 8 KiB revisioned task record: objective, corrections,
  constraints, decisions, sources, artifacts, evidence references, gaps, next action.
- [x] Pin bounded genuine user-request previews separately from fallible model notes.
- [x] Add session-scoped search/read with stable message IDs across compaction,
  resume, and fork; rewind exposes only the retained prefix.
- [x] Add `/context task` inspection and `/context clear` for notes.
- [x] Exercise repeated real compaction and restart with a scripted provider,
  stale revisions, storage errors, redaction, missing evidence, bounded paging,
  Unicode, cancellation, session isolation, fork, and rewind offline.
- [x] Complete broad automated checks and deliver a separate test build.
- [x] **User accepts W7a**: “manual testing passes,” 2026-09-04, following
  [the manual guide](TASK_CONTEXT.md#manual-acceptance-checks).

**W7b — durable obligations and recovery (accepted):**

- [x] Persist Standard completion obligations and bounded recoverable workspace
  checkpoints across restart, including non-Git Work folders.
- [x] Test cancellation/restart, external edits, and uncertain mutations;
  do not replay ambiguous external effects or reuse stale validation receipts.
- [x] **User accepts W7b / full W7:** manual testing complete and successful,
  2026-09-05. Workspace memory is optional future scope,
  with provenance/edit/delete controls; unrelated-project semantic memory is deferred.

**W7b implementation — 2026-09-05:**

- Runtime completion state persists dirty paths, non-waivable deliverables,
  unresolved failures, and a synced pre-execution uncertainty marker. Fresh
  turns restore obligations, never old validation receipts, waivers, or grants.
- Tracked file checkpoints retain bounded binary bytes/existence/modes with a
  directory identity and coverage floor. Append-only deltas avoid duplicating
  unchanged file entries. Resume/fork/rewind follow session history; new/switch
  replace the live tracker rather than leaking another session's changes.
- `/restore` and `/undo` journal their own application; interrupted restores
  block continuation and further restore until explicit inspection/keep.
  `/recovery` inspects state; user-only acknowledge/keep commands retain current
  files and discard incomplete checkpoint coverage without validating work.
- Command/external effects are never rolled back or automatically replayed.
  Crash gaps and retention limits remain explicit. This is Standard recovery;
  Orchestrated Goal authority and integration recovery are unchanged.
- Focused offline tests pass, including cancellation/restart, original binary
  bytes, mode/drift guards, fresh receipts, plan-drop resistance, failed-tool
  identity collisions, pre-effect sync failure, bounded retention, replaced
  roots, delta replay, interrupted restore reconciliation, task-mode bypass
  rejection, and permitted read-only inspection while effects remain uncertain.
- `go test ./...` and `go vet ./...` passed. Affected agent/app/session/diffmodel/
  TUI/safefile/CLI packages passed with `-race`; final affected-package race
  checks also passed after inspection and coverage refinements.
- Built the separate `dist/collo-wave7b` binary: `v0.4.2-wave7b`
  (`0f618aa-wave7b-dirty`). Its generated capability output matched the matrix
  before the acceptance status update. `git diff --check` passed. Linux amd64 and Windows amd64 cross-builds
  passed; this is compile evidence, not native runtime qualification.
- No live provider calls were made by the implementation/test work. The user
  subsequently confirmed successful manual testing on 2026-09-05, accepting
  W7b and full W7; provider/model was not specified. The W5 sessionless quality harness does
  not measure this new recovery behavior or its persistence overhead.
- See [Standard recovery](RECOVERY.md) for exact controls, limits, compatibility,
  and manual checks retained for regression testing. Full W7 is accepted.

W7a uses additive session records (`task_context` payload schema 1 and explicit
`user_request` references). Its working notes are claims, never permission or
runtime completion receipts. Original evidence can be stale and must be checked
against current files before claiming current validity. Legacy role=user messages
are not retroactively asserted to be genuine user requests. Ephemeral runs omit
the four context tools. No background continuation or workspace restore changes.

**W7a validation — 2026-09-04:**

- `go test ./...`, `go test -race ./...`, and `go vet ./...` passed.
- After final prompt/provenance refinements, affected session, app, agent,
  prompts, TUI, and CLI packages passed again with `-race`.
- Built `dist/collo-wave7`; `--version` reports `v0.4.2-wave7a`
  (`0c72f04-wave7a-dirty`). Its generated capability output matches the checked-in
  matrix. `git diff --check` passed. `VERSION` and the installed binary are unchanged.
- Session/app/TUI checks cover repeated compaction/restart, stale revisions,
  append/sync failures, redaction, UTF-8 paging, bounded 2000-message search,
  explicit user/runtime provenance, cancellation, missing evidence, isolation,
  fork/rewind, ephemeral omission, and inspect/clear with a busy-turn guard.
- No live provider requests were made during implementation. The user then
  reported “manual testing passes” on 2026-09-04, accepting W7a on the prepared
  test build. Provider/model was not specified for this gate. The checks are in
  [Task context](TASK_CONTEXT.md#manual-acceptance-checks).
- The controlled W5 quality runner has no durable session, so its tasks do not
  measure this capability. W7a uses production-app scripted compaction/restart
  tests plus the manual gate; its benefit and prompt overhead need live evaluation.

### W8 — discovery and safe concurrency

- [ ] Add catalog search/lazy schemas; keep discovery separate from authorization.
- [ ] Add stable invocation IDs across event start/output/result and bounded
  result retrieval before changing scheduling.
- [ ] Run independent, explicitly trusted read-only operations concurrently
  within limits; preserve mutation ordering and deterministic result association.
- [ ] Enable useful read-only connected-source delegation through local policy,
  never by treating remote annotations as permission grants.
- [ ] Compare accepted outcomes, context overhead, and latency against serial
  execution; include cancellation and partial-failure tests.
- [ ] **User accepts W8.** This does not make graph execution the default or
  authorize automatic integration of writer candidates.

### W9 — scoped autonomy and delayed work

- [ ] First agree a new product/authority contract for visible, revocable task
  mandates: scope, destinations, tools, budget, duration, and stopping conditions.
- [ ] Evaluate concise execution guidance encouraging completion, reversible
  assumptions, useful progress, and ordinary error recovery using W5 metrics.
- [ ] Under the agreed contract, add durable queue/wakeups, leases,
  deduplication, cancellation, waiting-for-input, and restart reconciliation.
- [ ] Test duplicate wakeups, expired mandates, revoked access, interruptions,
  and response loss after an external action. Preserve publication decisions.
- [ ] **User accepts W9.** Broader unattended/graph capabilities require their
  own strategy milestone and evidence; this plan grants no new runtime authority.

### W10 — provider setup and configuration without hand-editing

Selected by the user on 2026-09-29. **Goal:** adding or changing a provider or
model records its advertised token limits and a chosen reasoning effort, lets
the user override or supply any value, and, by W10d, can be done from inside a
session. The goal is that a user almost never has to hand-edit the configuration
file. W10 grants no permission authority and does not touch orchestration.
Credentials keep their existing none/env/keychain plans and never enter the
file.

**Current state (verified 2026-09-29):**

- `collo setup` and first run use a separate pre-session Bubble Tea program
  (`internal/tui/setup.go`). No in-session command reaches it, and `/config` is
  view-only.
- Limits resolve in this order: what the endpoint publishes, then the built-in
  table, then an assumed 32768/8192 (`internal/provider/limits.go`,
  `internal/setup/write.go`). A config loaded without `max_tokens` falls back to
  8192 (`internal/config/config.go`). The confirm screen shows each value's
  source but accepts only enter/d/esc/q, so the user cannot override a value,
  and nothing prompts for one when it is unknown. The form's "typed context"
  branch in `Build` is unreachable.
- Discovery gaps:
  - vLLM's `max_model_len` is not read.
  - Anthropic `/v1/models` decodes only the id and name.
  - Bedrock and Azure OpenAI have no discovery.
  - Ollama reports the trained context rather than the served context.
  - Only OpenRouter publishes output limits.
  - A ceiling learned from a provider's rejection is never persisted.
- Limits and `reasoning.effort` are per provider, not per model. `/model`
  switching keeps the previous model's limits, and `Runtime.ListModels`
  annotates every model with the provider's window.
- Effort (`low|medium|high|xhigh|max`) is config-only. Reasoning capability is a
  blanket type-level `Partial`, verification never exercises effort, and no UI
  sets it. Anthropic thinking budgets and Ollama `think` are not mapped.
- **Defect:** reconfiguring a provider replaces its whole JSON block, and
  `Build` copies only identity fields. `headers`, `temperature`, `reasoning`,
  `pricing` and timeouts are silently deleted.

**Sequence.** Each slice moves through implement → ready for user testing →
user accepts → next.

| Slice | Deliverable | User gate |
| --- | --- | --- |
| W10a | Safe provider edits; limits you can see, change, and supply | Add and reconfigure a local and a hosted provider; override a limit; enter limits for an unrecognized model; hand-set fields survive |
| W10b | Per-model settings | Two models on one provider keep separate limits; `/model` applies the right ones; existing files load unchanged |
| W10c | Reasoning and effort selection (W2a), plus in-session `/effort` | Pick effort for a supporting model; verification confirms the provider accepts it; unsupported models are not offered it; default stays "provider default"; `/effort` changes it mid-session |
| W10d | In-session provider and configuration dialog | Add, edit, and remove providers and models and set defaults from inside a session; changes apply without restart |

W10a comes first because nothing else can safely write the file until the
defect is fixed, and it removes the reported pain for the common
one-model-per-provider case. W10b precedes W10c so effort is stored per model
from the start rather than migrated later. W10d reuses the dialog and writer
that W10a–c produce.

#### W10a — safe edits; limits you can see, change, and supply

**Status: accepted by the user on 2026-09-29 ("manual testing passed"). Provider/model not specified.**

- [x] Setup merges its fields into the existing provider object key by key.
  - It keeps every field it does not own: headers, temperature, reasoning,
    pricing, timeouts, and unknown keys.
  - A `${VAR}` reference that expands to the verified value is kept as a
    reference. A literal `api_key` survives only under the keep-credential plan.
  - A changed `type` or `base_url` replaces the entry whole, because headers can
    carry gateway credentials. The confirmation names what is kept or dropped
    (`setup.Existing.Update`, `mergeProvider`).
- [x] A Token limits screen sits between verification and the confirmation.
  This is a separate stage rather than inline confirm-screen fields, so each
  field can show a source note.
  - Each field is prefilled with the resolved value and labelled by source.
  - A typed value is labelled `configured`, and thousands separators are
    accepted.
  - Validation goes through the new shared `config.TokenLimitErrors`, so it uses
    the loader's wording. It also refuses a value over 100,000,000 as a typo.
  - `l` on the confirmation reopens the screen.
- [x] A value that would be `assumed` opens empty and focused, and says it
  couldn't be determined. A blank answer accepts the stated assumption, which
  stays labelled assumed. A blank assumed output cap follows a typed window, as
  `Build` clamps it.
- [x] *Decision taken:* reconfiguring the same model opens on the file's values,
  labelled configured, with this run's detection shown beside them. A different
  model uses its own detected limits.
  - Setup cannot tell whether a file value was hand-set or written by an earlier
    setup run, so "the same model" is the rule.
  - `reconfigureTarget` still clears the limits before resolution. The file's
    values come from `Existing.Definitions`.
- [x] Discovery gains, with the contracts verified on 2026-09-29:
  - vLLM `max_model_len` (the `ModelCard` source). LoRA adapters inherit their
    `parent` card's value.
  - Anthropic `max_input_tokens` and `max_tokens`. Both are nullable in the
    official Models API reference.
  - Ollama's served `context_length` from `/api/ps`, read after verification has
    loaded the model. `/api/show`'s trained maximum is the fallback and is also
    reported as `ModelMaximum` when larger. Cloud models are not in `/api/ps`
    and are served at their maximum.
  - The table adds gpt-oss, Llama 4, and Gemini, with Gemini 1.0 kept separate.
- [x] Tests:
  - Writer preservation, replacement, the credential literal, and owned-key
    coverage.
  - Proposals and parsing.
  - Ollama served-context and untagged-name matching.
  - vLLM, Anthropic, and table fixtures.
  - Nine TUI interaction tests.

  Mutation check: restoring whole-block replacement fails the preservation and
  credential tests. The user guide, changelog, and capability matrix are
  updated.
- [x] **User accepts W10a** (2026-09-29).

**Automated evidence (2026-09-29):**

- Full `go test -count=1 ./...` passed. `go vet` and the five-target cross-build
  passed.
- Live check against the user's local Ollama 0.35.0:
  - A scratch `HOME` held a seeded provider with headers, temperature,
    reasoning, a timeout, and configured 16384/4096 limits for `qwen3.5:9b`.
  - The real `collo setup --provider ollama` ran in a pseudo-terminal. It
    verified the model and opened the limits screen on the configured values,
    with the detected 262144 (served, per `/api/ps`) beside them.
  - The confirmation said "updates" and listed the kept settings.
  - The written file kept all four settings, and `collo config validate`
    accepted it.
- Not exercised live: the vLLM, Anthropic, LM Studio, and Bedrock/Azure paths,
  and a genuinely unknown model. Fixtures and TUI tests cover them.

**Manual checks for the user:**

1. Run `collo setup` and pick a local Ollama model. On Token limits, check that
   both values and their sources look right. Change one (for example
   `65,536`), press enter, and check that the confirmation says "as
   configured". Press `l`, then esc, and check that it returns unchanged.
2. Add a provider whose model setup cannot identify, such as a custom
   OpenAI-compatible endpoint. Both fields should open empty with "couldn't be
   determined". Enter numbers, or leave them blank and check that the
   confirmation says "assumed".
3. Try an output at or above the window. It must be refused on the screen.
4. Hand-add `"temperature": 0.3` and a `headers` entry to a configured
   provider, then run `collo setup --provider <name>` and switch or keep its
   model. The confirmation should say "updates … kept: headers, temperature",
   and the file should still contain them.
5. Optional: with a hosted Anthropic key, check that a current Claude shows
   limits "reported by the endpoint".

#### W10b — per-model settings

**Status: accepted by the user on 2026-09-29 ("manual testing passed").** The
user approved starting W10b and added `/effort` to W10c.

- [x] An additive `providers.<name>.models.<model-id>` object holds
  `max_tokens`, `context_window`, `reasoning`, and `pricing`. Pricing was
  included because rates are per model and use the same mechanism.
  Provider-level fields stay valid, and no migration rewrites a file.
- [x] Precedence is defined once:
  - `config.Provider.ForModel` applies the entry over provider-level fields.
    It is pure and has no table access, because `provider` imports `config`.
  - `app.ProviderForModel` then resolves limits marked inherited from the
    listed catalog and then the table. The inherited value is the last resort,
    and a mismatched pair is halved.
  - Wired into startup, `Runtime.Select` (`/model`), `SelectAgent`, and
    `collo eval`. `config.Selected` stays raw because two callers change the
    model after it returns.
  - *Decision taken:* provider-level limits describe the provider's own
    `model`. Provider-level reasoning and pricing keep their provider-wide
    meaning. A provider with no `model` keeps the old apply-to-all meaning.
- [x] `/model` switching applies the selected model's settings. `ListModels`
  caches each catalog's reported limits for later switches and annotates each
  model with its own window.
- [x] *Decision taken:* setup still makes the chosen model the provider's
  `model`, keeping the familiar "change model" meaning.
  - The previous model's provider-level limits move into its own entry, unless
    that entry already sets them.
  - The chosen model's entry loses the limit keys the provider level now
    states, but keeps reasoning and pricing.
  - The confirmation says when limits move.
  - The limits screen's "configured" proposal reads the chosen model's own
    entry.
- [x] The schema descriptions and bounds, the config reference (a `models`
  example), validation, doctor, the user guide's Per-model settings section,
  the capability matrix, and the changelog are updated.
  - Validation checks each entry's pair, effort, and pricing, plus the
    effective pair for the provider's own model.
  - Doctor reports the own model's effective limits and lists models with
    their own settings.
  - `/config all` already lists the entries, and a test covers it.
- [x] Tests:
  - Precedence and immutability.
  - Inherited marking and the legacy no-model case.
  - Entry validation and normalization.
  - Catalog, table, and last-resort resolution.
  - Runtime `/model` switching both ways, and switching to a listed model.
  - Setup limit moves, same-model no-op, and entry-aware proposals.
  - The confirmation note.
- [x] **User accepts W10b** (2026-09-29).

**Automated evidence (2026-09-29):**

- Full `go test -count=1 ./...` passed (46 packages).
- The race detector passed on setup, tui, provider, config, app, and agent.
- Vet and the five-target cross-build passed.
- Live pseudo-terminal check of `collo setup --provider ollama` against the
  local Ollama 0.35.0, in a scratch HOME, changing `qwen3.5:9b` to
  `gemma4:12b`:
  - The confirmation said qwen3.5:9b's limits move.
  - The file gained `models.qwen3.5:9b` with 16384/4096, and gemma4's 262144
    (endpoint) window plus the assumed 8192 output went to the provider level.
  - Hand-set settings survived. `collo config validate` passed, and
    `collo doctor` listed the per-model settings.
- Live `/model` switching inside a session was not driven. The app tests cover
  it through `Runtime.Select`.

**Manual checks for the user:**

1. With a provider on model A, run `collo setup --provider <name>` and choose
   model B. The confirmation should say A's limits move to its own entry. The
   file should show `"models": {"A": {...}}` and B's limits at the provider
   level.
2. In a session, `/model` to A, then B. `/context` (or the status rail) should
   show each model's own window.
3. `/model` to a model with no entry and different published limits, for
   example a `gpt-oss` or `llama4` tag. It should get its own window rather
   than the provider's.
4. Hand-add `"models": {"<id>": {"reasoning": {"effort": "low"}}}` and switch to
   that model. Requests should carry the lower effort, visible in thinking
   output or provider logs. Remove it and confirm the provider-level effort
   applies again.
5. `collo doctor` should list the models that have their own settings.

#### W10c — reasoning and effort (W2a)

**Status: accepted by the user on 2026-09-30 ("manual testing passed").** W10b
was accepted by the user before this slice started.

- [x] Official contracts verified on 2026-09-29:
  - **OpenAI:** the Chat `reasoning_effort` and Responses `reasoning.effort`
    enum is none, minimal, low, medium, high, xhigh, max. Values are
    model-dependent: gpt-5 accepts minimal–high, gpt-5.1 none–high, gpt-5.2
    and 5.5 none–xhigh.
  - **Anthropic:** `output_config.effort` is GA with no beta header. It accepts
    low–max, with per-model `xhigh`/`max` availability. The Models API
    `capabilities.effort` publishes per-level support.
  - **Ollama:** model-defined names are applied exactly on the
    OpenAI-compatible route. An unadvertised name silently falls back to the
    model default, and boolean-only models map `none` to off.
  - **Bedrock:** Claude uses `additionalModelRequestFields.output_config`.
    AWS's per-model table conflicts with Anthropic's, and Anthropic's is
    treated as authoritative.
  - The vocabulary gained `none` and `minimal`. Extended/adaptive `thinking`
    configuration was not added: the effort GA made it unnecessary for this
    slice, and it stays in W2b.
- [x] `provider.ReasoningSupport` distinguishes known-with-levels,
  known-unsupported, and unknown.
  - Sources: Anthropic catalog parsing, Ollama `/api/show` `thinking`
    (`setup.ModelReasoning`), and a published table. The table deliberately
    omits families newer than this build.
  - It supplements rather than replaces the type-level `Capabilities.Reasoning`
    flag, which still describes adapter support.
- [x] A setup effort screen follows the limits screen.
  - Its first row writes nothing, or reads "Provider setting" when a
    provider-level effort exists.
  - It lists the model's levels, or every level marked untested when unknown.
    It is skipped for models without effort control.
  - It opens on the model's configured level.
- [x] One request checks a chosen level (`setup.VerifyEffort`), detecting the
  adapters' rejection-recovery warning. A refusal returns to the screen with
  the reason, and a late answer after cancel is ignored.
- [x] The chosen model's `models.<id>.reasoning` is written or removed. Other
  entries and the provider-level `reasoning` are never touched. The agent-
  profile precedence is unchanged, apart from `/effort` outranking it.
- [x] `/effort [level|default|reset]`:
  - With no argument it shows the effective level, the deciding setting, and
    the accepted levels, fetching Ollama's metadata asynchronously.
  - It refuses known-unsupported levels with the supported list.
  - It is session-only and persists across `/model` and agent switches. A
    refused change leaves the previous value.
  - *Decision:* `/effort` outranks agent profiles and says so. Both `default`
    (send none) and `reset` (use configuration) exist because they mean
    different things.
- [x] Tests:
  - The table, including the gpt-5 whole-name boundary.
  - Anthropic capability parsing and vocabulary filtering.
  - Ollama named, boolean, none, and absent metadata.
  - Choices and opt-in behavior.
  - Writer scope: new, update, default removal, and other entries untouched.
  - `VerifyEffort` accept and refuse.
  - The TUI screen, check, refusal, stale answer, skip, `e` reopen, and
    configured preselect.
  - Runtime `/effort` covering level, refusal, profile precedence, default,
    reset, and unknown.
  - Panel and message rendering.
- [x] **User accepts W10c** (2026-09-30).

**Automated evidence (2026-09-29):**

- Full `go test -count=1 ./...` and vet passed.
- Live pseudo-terminal check of `collo setup --provider ollama` with
  `gemma4:12b` on Ollama 0.35.0:
  - The screen showed the provider-level `high` as "Provider setting" and
    offered `none`, which is what gemma4's `[false,true]` metadata advertises.
  - The real endpoint accepted `none`.
  - The file gained `models.gemma4:12b.reasoning = none`, with other entries
    and the provider-level effort untouched, and it validated.
- Not exercised live: hosted Anthropic/OpenAI catalogs and refusals (fixtures
  cover them), and `/effort` inside a running session (runtime and rendering
  tests cover it).

**Manual checks for the user:**

1. Run `collo setup --provider <ollama>` and pick `glm-5.3-flash:cloud`. The
   effort screen should list low/high/max, with max marked as the model's
   default. Pick `high`, and the confirmation should say "high — accepted by
   the endpoint". Check the file for `models.<id>.reasoning`.
2. Pick a local model that can only switch thinking on or off (qwen3.5,
   gemma4). Only `none` should be offered besides the default.
3. In a session, run `/effort`. It should show the effort, what decided it, and
   the accepted levels. Then try `/effort low`, a refused level if the model
   publishes its levels, `/effort default`, and `/effort reset`. Watch the
   thinking output change between turns.
4. Optional: if you use an agent profile with `reasoning`, `/effort` should say
   it outranks the profile until reset.

#### W10d — in-session provider and configuration dialog

W10c was accepted by the user on 2026-09-30. When the user said "start W10d",
the slice was split, as this plan's rule for an oversized slice requires. Each
half has its own gate.

##### W10d1 — setup inside the session, applied live

**Status: accepted by the user on 2026-09-30 ("manual testing passed").**

- [x] `/providers [name]` (alias `/setup`, in the palette) hosts the setup
  model as a full-screen view.
  - Approvals and questions from a turn keep priority.
  - Its async messages, spinner, and resize are routed to the flow. Mouse
    events are ignored while it is open.
  - Its exits (`exit()`) close the view instead of quitting when embedded, and
    ctrl+c closes the flow, not Collomia.
  - It is refused while a turn runs, through the generic busy guard plus its
    own check. An unknown name lists the file's providers.
- [x] A write is applied live by `Runtime.ReloadProviders`:
  - It re-reads the merged configuration but takes only `providers`,
    `default_provider`, and `default_model`. Permissions, options, hooks, and
    MCP are unchanged.
  - It carries a first-run in-memory credential across when the arrangement is
    unchanged, and clears the catalog caches.
  - It re-selects the active provider if that is what changed, and reports a
    project layer that shadows the change.
  - The session message says what was saved and what applied.
- [x] The embedded done screen, footer wording ("close", "return to session"),
  and `/config`'s pointer to `/providers` are updated.
- [x] Tests:
  - A full in-session run: catalog, verify, typed limit, write, return, live
    window, and the file.
  - Close without writing, the busy and unknown-name refusals, the `/setup`
    alias, and ctrl+c.
  - Reload with credential carry-over and per-model effort applied.
- [x] Fix from user testing (2026-09-30): `/effort` with no argument showed
  nothing until the next keypress. Its asynchronously fetched status added the
  panel without redrawing the transcript. The redraw was added, and a
  regression test failed before the fix and passes after it.
- [x] **User accepts W10d1** (2026-09-30).

**Automated evidence (2026-09-30):**

- Full suite and vet passed.
- Live: the real `collo` session in a pseudo-terminal, with a scratch HOME,
  local Ollama 0.35.0, and `gemma4:12b`:
  - `/providers ollama` → catalog → verification → limits → effort (`none`,
    which the endpoint accepted) → write → enter.
  - The session showed "Saved ollama/gemma4:12b … Applied from the next turn:
    context 262144, …".
- The driver had to answer the terminal's OSC 11 background query, as a real
  terminal does. Without that, keystrokes sent before the first render were
  consumed.

**Manual checks for the user:**

1. In a session, run `/providers`, change your current provider's max output
   or effort, and finish. The session should say "Applied from the next turn".
   `/context` or `/effort` should show the new values without a restart.
2. Run `/providers <other-provider>` while using a different one. The message
   should say the session keeps its model and name the `/model` command.
3. Open `/providers` and press esc. It should say "nothing was written". Try
   ctrl+c inside the flow; it should close the flow, not Collomia.
4. Try `/providers` while a turn is running. It should be refused.

##### W10d2 — editing what setup does not ask about

**Status: accepted by the user on 2026-09-30 ("manual testing passed"). This
completes W10.**

- [x] Choosing a configured provider, from the list or with `/providers
  <name>`, opens its menu. `collo setup --provider` keeps its direct
  re-verification. The menu has eight actions:
  1. Re-verify, preselected, which is the original flow.
  2. Make default (`setup.SetDefault`).
  3. Switch model without re-verifying:
     - `Verification.Skipped`; the limits and effort still come from
       `ModelLimits` and `ModelReasoning` without chat requests.
     - The previous model's limits move into its own entry.
     - `default_model` follows when this is the default provider.
  4. Add a model: verified, then written by `Result.EntryOnly` into
     `models.<id>` only. The default toggle is disabled.
  5. Edit connection:
     - The fields depend on the provider type.
     - Re-verification runs, and `Result.KeepSettings` keeps user settings
       across an endpoint change.
     - The confirmation says the kept settings will be sent to the new
       endpoint.
  6. Temperature and headers: `setup.EditSettings`, bounded 0–2. A blank value
     removes that header. A new header needs a name and a value.
  7. Rename:
     - Validated name.
     - `default_provider` follows the new name.
     - The OS-store key is copied before the write and deleted after it; a
       failed copy stops the rename.
     - The session follows its active provider to the new name.
  8. Remove:
     - Refused for the default provider, and in a session for the active
       provider.
     - It asks for y/n, and a stored key is kept with a pointer to
       `collo auth rm`.
- [x] Learned ceiling:
  - `provider.Delta.OutputCeiling` is set on the OpenAI-compatible and
    Anthropic ceiling retries.
  - `Agent.LearnedOutputCeiling` remembers it.
  - After a turn the session offers it once, and `/providers save-ceiling`
    writes it with `setup.SaveMaxTokens`. The value lands at the provider level
    for its own model, or in the model's entry otherwise, and a cap at or above
    the window is refused.
- [x] All direct edits share `editConfigFile`, extracted from the verified
  write path. The credential store is injectable, so tests never touch the
  user's keychain.
- [x] Defects found while testing this slice:
  1. **Found by a new test:** the shared form rendered an unfocused secret
     field in plain text. It was latent, since no earlier form had a secret
     field, but it would have exposed credential headers. It is now masked as
     "hidden · N characters".
  2. **Found by the live run:** direct-edit results were not forwarded to the
     hosted flow, so the screen stayed on "Saving" after writing. Fixed with a
     session-level regression test that failed before the fix.
- [x] Tests:
  - Setup edits: default, settings, rename with a fake store and store
    failure, remove guard, ceiling placement and bound, name validation,
    entry-only add, connection keep-settings, and the skipped-verification
    text.
  - TUI: menu guards, make-default write, switch without requests, add-model
    default lock, credential masking, settings parsing, remove confirmation,
    and rename refusal.
  - Session direct edit.
  - Agent ceiling capture, and the runtime following a renamed provider.
- [x] **User accepts W10d2** (2026-09-30).

**Automated evidence (2026-09-30):**

- Full suite, race detector on the changed packages, vet, and cross-builds
  passed.
- Live, in the real session (scratch HOME, local Ollama 0.35.0):
  - Switch model: the menu showed make-default and remove disabled for the
    default provider.
  - Switching to `qwen3.5:9b` sent no requests. It opened on its configured
    16384/4096, and the confirmation said "not re-verified".
  - The file moved gemma4's limits into its entry, and the session reported
    it kept its current model.
  - The temperature edit saved 0.8 and applied to the session.
- Rename was deliberately not run live: the macOS keychain is per user, not
  per HOME, so a live rename could move a real stored key. The fake-store
  tests cover it.

**Manual checks for the user:**

1. `/providers <name>`, then **Switch model without re-verifying**. Pick
   another model. It should reach the confirmation without a verification
   wait and say "not re-verified". After Done, `/model <name>/<new>` uses its
   limits.
2. **Add a model** on a provider. The confirmation should say the provider's
   own model stays and the default row reads "unchanged". Afterwards, `/model`
   to that model should use the saved limits.
3. **Make default** on a non-default provider, then restart `collo`. It should
   start on that provider.
4. **Edit temperature and headers**: change the temperature and add a header.
   A header named like `Authorization` should never be shown in clear.
5. **Rename** a provider you are not relying on (or a throwaway one added
   first). The default, if it was the default, and a stored key should follow.
   **Remove** it: the default and the active provider should be refused.
6. Optional: **Edit connection** on a provider, changing only something
   harmless, such as re-entering the same URL. It should re-verify and keep
   the headers.

**Out of scope:**

- Bedrock and Azure catalog enumeration. This is the roadmap's Phase 4
  discovery item; the table plus manual entry covers their limits.
- Pricing lookup. Pricing is user-supplied by design.
- Writes to the project layer. W10 writes only the user file.
- Editing safety postures. That is the roadmap's separate P2 posture-editor
  decision.

## Maintenance carried through the waves

- Split large modules along the boundaries being changed; retain one governed
  tool execution path and avoid a wholesale rewrite.
- Keep this current plan concise and move completed detailed evidence to a
  linked history when it grows. Separately simplify the old roadmap/strategy
  into current contracts plus historical decisions without changing authority.
- Revisit instruction precedence and nested instruction provenance as a
  separately tested slice: explicit user constraints over project defaults,
  scoped trusted guidance, and ordinary retrieved text as data.
- Carry user feedback from each gate into later priorities. More orchestration,
  browser integrations, extra artifact formats, and persistent semantic memory
  are candidates, not automatic additions to the current wave.

## Validation and feedback log

| Date | Wave | Evidence or feedback | Decision |
| --- | --- | --- | --- |
| 2026-09-04 | Planning | User requested tracked implementation waves with personal testing between major items. Review contains five reproduced gaps and passing baseline suites. | W1 active; W2–W9 pending. |
| 2026-09-04 | W1 | Seven offline reasoning tests (including live/finished golden snapshots) passed. TUI and CLI suites passed with race detection; targeted vet passed. Review links converted to the reviewed commit's permalinks after the documentation checker caught app-local paths. | Ready for user testing; acceptance pending. |
| 2026-09-04 | W1 user testing | User: “worked great with GLM-5.3-flash from Ollama,” with visible reasoning. Asked about models without reasoning; W1 requires no reasoning events and its absent-summary regression covers ordinary answers. No provider request settings were changed. | W1 accepted; W2 next, not started. |
| 2026-09-04 | W3 priority | User explicitly selected W3 ahead of W2 after discussing the waves' dependencies. | W3 active; W2 deferred. |
| 2026-09-04 | W3 implementation | Terminal-state, refusal, partial-tool-JSON, compaction, cumulative-budget, exact-retry/alternative, empty-refusal continuation, and large-file regressions passed. Full offline suite: 45 tested packages passed, including evaluations. Changed-package race checks and vet passed; final empty-response guard received an additional agent race run. | Ready for user testing; W3 acceptance pending. |
| 2026-09-04 | W3 user testing | User reported “it works” and supplied a live transcript: reading the large fixture at offset 100001, limit 1 returned W3_TAIL_MARKER and EOF, both correctly explained by the agent. Provider/model was not specified for this check. | Large-file pagination check passed; remaining completion/recovery checks and overall acceptance not separately reported. Next wave remains pending. |
| 2026-09-04 | W3 acceptance | After receiving the remaining manual checks and concrete prompts, the user reported “the tests passed.” Checks covered normal operation in both modes, page continuation, required missing input despite unrelated success, exact retry within a turn, and optional missing input. The optional low-output-token check was not separately confirmed. | W3 accepted on the existing test build; W2 and later waves remain planned. No next wave started. |
| 2026-09-04 | W4 implementation | User explicitly selected W4 after committing W3 as f033b5d. Final-byte/target receipts, artifact roles, execution-effect observations, and uncertain-failure guidance implemented. Full offline suite, changed-package race checks, final agent race run, and vet passed; separate build prepared. | W4 ready for user testing; acceptance pending. No later wave started. |
| 2026-09-04 | W4 user testing | User supplied a final summary reporting declaration and validation of BEFORE, a successful run_command rewrite to AFTER, and fresh final-byte validation before completion. Provider/model and controller intervention were not specified. | Shell-mutation/revalidation workflow passed; other manual checks and overall acceptance not separately reported. |
| 2026-09-04 | W4 acceptance | User: “all manual tests pass. Mark W4 as done,” requesting a commit message before moving on. | W4 accepted; user will commit the changes. W2 and W5–W9 remain planned; no next wave started. |
| 2026-09-04 | W5 acceptance / W7a implementation | User directed the next wave after commit `0c72f04`. Added retained context and evidence retrieval; offline test/race/vet gates passed and separate `v0.4.2-wave7a` build produced. | W5 accepted; W7a ready for manual testing. W7b remains planned behind that gate. |
| 2026-09-04 | W7a acceptance | User reported “manual testing passes” after receiving the W7a test build and manual guide. Provider/model was not specified. | W7a accepted; W7b unblocked but not started. Full W7 remains incomplete. |
| 2026-09-05 | W7b implementation | User explicitly selected W7b after W7a commit `0f618aa`. Durable Standard obligations and bounded checkpoint recovery passed offline tests, affected-package race checks, vet, and cross-build checks. Separate `v0.4.2-wave7b` binary and manual guide prepared. | W7b ready for user testing; full W7 acceptance and later waves remain pending. |
| 2026-09-05 | W7b / full W7 acceptance | User confirmed manual testing was complete and successful and requested that W7b be marked complete. Provider/model was not specified. | W7b and full W7 accepted; ready to commit. W6 remains proposed, not started. |
| 2026-09-05 | W6 implementation | User selected the Work artifact workflow after W7b commit `304d7af`. Exported locked toolkit, native image/XLSX evidence support, real creation/revision/rendering checks, and separate test build delivered. Offline, race, vet, cross-build, and fresh virtual-environment gates passed. | W6 ready for user testing; live workflow acceptance and matched W5 comparison pending. Later waves remain planned. |
| 2026-09-05 | W6 UX revision | User reported the initial workflow worked but requested ordinary Work-mode tasks without a pre-populated example project. Added a built-in skill, hidden runtime preparation through setup, and read-only diagnostics; removed the unreleased work-init command. Full offline, race, vet, cross-build, and required-sandbox operational checks passed. | Revised build ready for natural-request testing in an existing folder; W6 acceptance and matched W5 comparison pending. |
| 2026-09-29 | Maintenance / W10 planning | Project review after a three-week gap: v0.5.1 published, `main` CI green, build/vet clean, no reachable `govulncheck` findings. Go 1.26.8 and dependency refresh; MCP SDK held at v1.6.1 after v1.7.0/v1.8.0 failed three MCP tests under protocol `2026-07-28`. User deferred Homebrew/Scoop to P3 and selected setup/configuration usability: advertised limits, overrides, manual entry, reasoning effort, and in-TUI configuration. Code investigation verified the reconfigure data-loss defect. | W10 planned as W10a–d with per-slice gates; awaiting go-ahead for W10a. |
| 2026-09-29 | W10a implementation | The user approved W10a. Field-preserving setup merge, the Token limits screen with overrides and explicit assumptions, shared limit validation, and Anthropic/vLLM/Ollama-served discovery were implemented. Full offline suite, vet, and cross-builds passed; the mutation check confirmed the preservation tests catch the old defect. A live pseudo-terminal run of `collo setup --provider ollama` against the local Ollama 0.35.0, in a scratch HOME, kept all hand-set settings and produced a valid file. | W10a ready for user testing; W10b not started. |
| 2026-09-29 | W10a acceptance | User: "manual testing passed." Asked how to set reasoning effort; answered that it is config-only today (W10c adds setup, W10d in-session). | W10a accepted; W10b awaits go-ahead. |
| 2026-09-29 | W10b implementation | The user added `/effort` to W10c and approved W10b. Per-model `models` entries, `ForModel`/`ProviderForModel` precedence, the `/model` catalog cache, setup limit moves, validation, and doctor are implemented. Offline suite, race checks, and vet passed. | W10b ready for user testing; W10c not started. |
| 2026-09-29 | W10b acceptance / W10c implementation | User: "manual testing passed, start W10c." Contracts verified; per-model effort support, the setup effort screen with a one-request check, per-model writing, and `/effort` implemented. Full suite and vet passed; a live gemma4 `none` run in a scratch HOME passed. | W10b accepted; W10c ready for user testing. |
| 2026-09-30 | W10c acceptance | User: "manual testing passed." | W10c accepted; W10d awaits go-ahead. |
| 2026-09-30 | W10d1 implementation | The user committed W10a–c (`5dd9a8a`) and said "start W10d". W10d was split into W10d1/W10d2. `/providers` embedded setup with live reload is implemented. Full suite and vet passed; a live in-session pseudo-terminal run against local Ollama passed. | W10d1 ready for user testing; W10d2 planned. |
| 2026-09-30 | W10d1 acceptance | The user reported a `/effort` redraw defect (the panel appeared only on the next key), which was fixed with a regression test. The user asked how to change a provider's default model, then: "manual testing passed." | W10d1 accepted; W10d2 next, default-setting first. |
| 2026-09-30 | W10d2 implementation | The user committed W10d1 (`9c445db`) and said "start W10d2". Provider menu, direct edits, and learned-ceiling save implemented. A new test found a latent unmasked-secret render and a live run found unforwarded direct-edit results; both fixed with regression tests. Full suite, race, vet, and cross-builds passed. | W10d2 ready for user testing. |
| 2026-09-30 | W10d2 acceptance | User: "manual testing passed." | W10d2 accepted; W10 complete. No wave active. |
| 2026-09-30 | W2b split / W2b1 implementation | The user said "start W2b". A code map and contract check found no reasoning state carried anywhere, and a prefix-binding conflict with the volatile pinned-state message. W2b was split into W2b1–3. W2b1 is implemented; full suite, race, vet, and cross-builds passed, and a live reopen check passed. | W2b1 ready for user testing; W2b2 needs a prefix-binding decision. |
| 2026-09-30 | W2b1 acceptance | User: "manual testing passed." The user asked that future live tests use `deepseek-v4.1-flash:cloud` rather than local GPU models. | W2b1 accepted; W2b2 awaits the prefix-binding decision. |
| 2026-09-30 | W2b2 decision / implementation | The user chose option 1 (record plan updates) after confirming it breaks no provider, and supplied Bedrock Opus 5.5 for live testing. Replay, display, pinned recording, and the safety net are implemented. Tests passed; three live Bedrock runs (baseline, no plan, active plan) succeeded with no refusals. | W2b2 ready for user testing. |
| 2026-09-30 | W2b2 acceptance | User: "manual testing passed" (Bedrock Opus 5.5, including the plan, reopen, provider-switch, and compaction checks). | W2b2 accepted; W2b3 awaits go-ahead. |
| 2026-09-30 | MCP protocol upgrade | The user said "start the MCP protocol upgrade". SDK v1.8.0 / protocol 2026-07-28. The failures were traced to the test server's forbidden mid-call elicitation. Tests were added for the input round trip, a legacy pinned server, serialized concurrent elicitations, and the removed ping; mutation checks passed. Live `collo mcp test` of both configured servers passed. | Ready for user testing. |
| 2026-09-30 | MCP upgrade acceptance | User: "manual testing passed" (`/mcp status`, ping, and a `time` tool call on both configured servers). | Accepted; no wave active. |
| 2026-12-17 | Autonomy plan and v0.7.0 release preparation | After a gap since 2026-09-30, the user asked for a more autonomous, less gated Collomia; the plan and its record are in [AUTONOMY_PLAN.md](AUTONOMY_PLAN.md). Waves A, G and B merged in pull requests 36 and 37 with CI green on all three platforms. The user then chose a stable v0.7.0. `VERSION`, changelog, README, beta notes, features summary and User-Agent were updated on `release-v0.7.0`. | Waves A, G and B await user testing. Release PR prepared; merge, tag and publication are the user's steps. |
| 2026-12-20 | Wave C acceptance checks and v0.8.0 release preparation | The user ran three hands-on checks in the terminal UI on macOS in `workspace` mode (terminal hand-off with `sudo -v`; folder grant; one prompt per program) and reported "With the directory in place, all the tests passed". A missing outside folder is not created by the file tools; asked whether to fix it first, the user said "Release without it". | Wave C's hands-on checks passed. v0.8.0 release PR prepared with the limitation documented; merge, tag and publication are the user's steps. |
| 2026-12-21 | v0.9.0 work, acceptance and release preparation | The user asked for a branch, a full review, a plan and its implementation for v0.9.0; the items are in [V0_9_PLAN.md](V0_9_PLAN.md). After trying the build the user said "I've tested it an it's great". Merged in pull request 42 with CI green on all three platforms. A macOS failure on `main` afterwards led to the browser-terminal fix on the release branch. | v0.9.0 published on 2026-12-21. |

Record the exact test command and result, test-build path, material limitations,
and user acceptance or requested revisions here at each handoff.

### W4 automated evidence and test build

- `go test -count=1 ./...`: passed, 45 tested packages, including the offline
  evaluation suite (111.150s). Log: `/private/tmp/collomia-wave4-full.log`.
- `go test -race -count=1 ./cmd/collo ./internal/tools ./internal/agent ./internal/plan`:
  passed after capability regeneration and the bounded artifact-read change.
  Log: `/private/tmp/collomia-wave4-race-final.log`. The earlier race run's CLI
  documentation check caught the not-yet-regenerated capability row; no race
  was reported. Final effect-classification/notice changes received an
  additional `go test -race -count=1 ./internal/agent` run: passed in 25.392s
  (`/private/tmp/collomia-wave4-agent-final.log`).
- `go vet ./...`: passed again after final code edits; formatting and
  `git diff --check` passed. The Developer system-prompt golden was checked
  and remained unchanged; W4 guidance lives in the Work-only prompt branch.
- The `update_plan` input schema and persisted Plan gain optional `artifacts`;
  tests cover validation, round trips, snapshot isolation, and legacy plans.
  Runtime root identity is process-local and excluded from serialized evidence.
  No event-v1, run-result, configuration, or graph authority schema changes.
- Build: `collo v0.4.2-wave4 (f033b5d-wave4-dirty, unknown)`.
  Path: `/Users/rmcdermo/mycode/collomia/dist/collo-wave4`.
  SHA-256: `37ad47b7d83daa9ad67cd0abd617ce31123f0fd665ef258340e930bf525e9fd5`.
  Its capability output matches `docs/CAPABILITIES.md` byte for byte.
- macOS arm64, Go 1.26.6; fixture servers/platform tests used approved execution
  outside the sandbox. No live/paid provider calls, external writes, native
  Linux/Windows qualification, version bump, installation, or commit by the
  implementing agent. User acceptance is recorded above.

Rebuild from the repository root:

```sh
go build -o dist/collo-wave4 -ldflags '-X github.com/robert-mcdermott/collomia/internal/version.Version=v0.4.2-wave4 -X github.com/robert-mcdermott/collomia/internal/version.Commit=f033b5d-wave4-dirty' ./cmd/collo
```

### W3 automated evidence and test build

- `go test -count=1 ./...`: passed, 45 tested packages. The offline evaluation
  suite passed in 229.967s while other validation ran concurrently; this timing
  is test-run evidence, not a performance comparison.
- `go test -race -count=1 ./internal/provider ./internal/agent ./internal/tools ./cmd/collo`:
  passed. After the final empty-refusal history guard, the full agent package
  was rerun with `go test -race -count=1 ./internal/agent` and passed (56.342s).
- `go vet ./...`: passed; `go vet ./internal/agent` reran after that final guard
  and passed. `git diff --check` and formatting checks passed.
- Provider fixtures cover all four adapter families, including truncated tool
  arguments and Responses refusal/incomplete state. Two older assertions were
  corrected to supply exact retry identity and to reject tool calls from an
  incomplete response while retaining its diagnostics/usage.
- Capability Markdown regenerated and compared with the built binary; prompt
  golden updated deliberately. No persisted event/session/plan or configuration
  schema changes. Existing graph authority and graduation status are unchanged.
- Build smoke check: `collo v0.4.2-wave3 (05f698b-wave3-dirty, unknown)`.
  Binary: `/Users/rmcdermo/mycode/collomia/dist/collo-wave3`.
  SHA-256: `bb79ef33b178a7448982393063b0774db222af672e559fed90ece605c5d9773e`.
- Pagination fixture: `dist/wave3-fixtures/large.txt`, 100,001 lines and
  1,100,015 bytes; final line `W3_TAIL_MARKER`.
- Validation ran on macOS arm64 with Go 1.26.6 and a temporary build cache.
  HTTP/platform fixtures used approved execution outside the sandbox. No paid
  or live model calls, native Windows/Linux qualification, or release/version
  bump was performed by the implementing agent for W3. User live testing and
  acceptance are recorded above and in the feedback log.

### W1 automated evidence and test build

- `go test -count=1 ./internal/tui -run '^TestReasoning'`: passed; two new golden
  snapshots generated deliberately and visually inspected as terminal text.
- `go test -race -count=1 ./internal/tui ./cmd/collo`: passed; TUI 4.269s,
  CLI 3.535s. Existing terminal snapshots also passed unchanged.
- `go vet ./internal/tui ./cmd/collo`: passed.
- `git diff --check`: passed.
- Capability Markdown regenerated from its source; only the new live-thinking
  row changed. No event, provider, configuration, or session schema changed.
- Tests ran on macOS arm64 with Go 1.26.6 and an isolated temporary Go build
  cache. CLI fixture tests used approved execution outside the sandbox to allow
  loopback listeners. No live model calls, full-repository qualification, or
  native Linux/Windows qualification was performed for this UI-only wave.

The local test binary is at
`/Users/rmcdermo/mycode/collomia/dist/collo-wave1`. Launch that path from the
workspace you want to test, optionally with `--mode work`. It uses your ordinary
Collomia configuration and sessions. The build is separate from the installed
`collo`; it is not a release or an automatic installation.

```sh
/Users/rmcdermo/mycode/collomia/dist/collo-wave1 --mode work
```

Rebuild from the repository root if the ignored `dist` directory is removed:

```sh
go build -o dist/collo-wave1 -ldflags '-X github.com/robert-mcdermott/collomia/internal/version.Version=v0.4.1-wave1 -X github.com/robert-mcdermott/collomia/internal/version.Commit=f523696-wave1-dirty' ./cmd/collo
```

SHA-256 of the prepared binary:
`9a0ac6a6903cf80b1d02e50ae978f4ac5207865d4558b237f7374838a6c787bb`.
