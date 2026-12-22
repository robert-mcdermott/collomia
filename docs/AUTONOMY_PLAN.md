# Autonomy plan — a faster, freer Collomia

**Status:** accepted 2026-12-17. Waves A, G and B are merged: A, G and the
first part of B from `wave41-autonomy` (pull request 36), and the second part
of B from `wave42-permissions` (pull request 37). They shipped in v0.7.0 on
2026-12-18. Wave C merged from `wave43-work-agent` (pull request 39) on
2026-12-20 and shipped in v0.8.0. Most of Wave D and part of Wave E ship in
v0.9.0. You ran three hands-on checks of Wave C that
day and all passed; Waves A, G and B have not had your hands-on testing.

| Wave | State |
| --- | --- |
| A — the model decides when it is done | Implemented, measured ([results](#wave-a-as-built-and-measured)). Awaiting your testing. |
| B — the sandbox is the permission boundary | Implemented ([first part](#wave-b-as-built-so-far), [second part](#wave-b-second-part)). Awaiting your testing. |
| C — Work as a general-purpose agent | Implemented ([notes](#wave-c-as-built-so-far)); the `autopilot` half of its gate passed, and your three hands-on checks in `workspace` mode passed. The gate's five tasks have not been run in `workspace` mode. |
| D — speed | Built for v0.9.0 except reading instruction files from more places ([list](V0_9_PLAN.md#5-a-loop-that-keeps-going)). The gate has not been run. |
| E — long tasks without supervision | Partly built for v0.9.0: the repeat notice, recovery from a full context, and the output-limit counter. `/goal` and `/review` after a turn are not started. |
| G — controls you can click | Implemented ([notes](#wave-g-as-built)). Awaiting your testing. |
| F — measure, then delete | Baseline recorded; deletion not started |

The [orchestration strategy](ORCHESTRATION_STRATEGY.md) is unchanged: an
Orchestrated Goal still always runs the strict controller.

**Reviewed:** `main` at `6b68986` (v0.6.0), the roadmap, improvement plan,
completion and Work-mode contracts, the agent loop, completion controller,
permission manager, shell analyzer and prompts; your saved sessions under
`~/.collomia/sessions`; and Astrum's agent (read only).

## The short version

Collomia is slow and gets stuck because the runtime, not the model, decides
when a task is finished. A tool-free answer is held back and checked against a
ledger of plan steps, file receipts and failed tool calls. When the ledger
disagrees, the runtime sends the model back to repair the ledger. Ten
successive patches in September (Kanban21 to Kanban30) each fixed one more way
that check produced a false block. That pattern will not converge: it is a
rule system chasing model behaviour.

The safety work that was meant to come first is done. Collomia has OS
sandboxes on three platforms, workspace checkpoints and undo that work without
Git, hard denials for catastrophic commands, credential and publication
protection, and an audit ledger. Those are what make autonomy safe. The plan
is to rely on them and let the model run:

1. **The model decides when it is done.** The runtime reports what it
   observed; it stops refusing the answer.
2. **The sandbox is the permission boundary.** A sandboxed command does not
   also need a human because its text is hard to parse.
3. **Work becomes a real general-purpose profile**, with its own short prompt,
   no completion bookkeeping, and reach beyond one project folder.
4. **Less to read and fewer round trips**: a shorter prompt, a smaller tool
   surface, parallel reads, and an answer that streams as it is written.
5. **Strictness becomes something you ask for**, per task or per project,
   instead of something every task pays for.

## What your own sessions show

Measured from the event logs in `~/.collomia/sessions`, sessions started on or
after 2026-08-25 (the completion-controller era): 136 turns, of which 67 made
three or more tool calls. This is your testing, mostly on Ollama cloud models
(`deepseek-v4-flash`, `glm-5.3-flash`), so treat it as indicative, not as a
benchmark.

| Measure | Result |
| --- | --- |
| Substantive turns the completion controller sent back at least once | 28 of 67 (42%) |
| Sent back twice or more | 7 of 67 |
| Substantive turns the harness ended as blocked, needs-verification or out of budget | 8 of 67 (12%) |
| In turns that were sent back: provider calls made after the first send-back | 123 of 607 (20%) |
| In those turns: wall time after the first send-back | 1,449 of 8,834 s (16%) |
| Tool calls that are plan, validation or note bookkeeping — Developer | 20% |
| The same — Work | 34% |
| `update_plan` calls against `read_file` calls | 226 against 208 |
| Permission prompts answered "yes" | 172 of 173 |

Three things stand out.

- The reasons given for a send-back were almost all ledger state: 30 mentions
  of an unresolved tool failure, 30 of a validation or verification gap, 7 of
  an open plan step. None says the work was wrong.
- In Work mode a third of everything the model does is bookkeeping for the
  runtime.
- A prompt that is approved 172 times out of 173 is not a decision. It is a
  pause.

## Why it gets blocked: what the code does

**The loop refuses to end.** When the model returns no tool calls,
`completion.assess()` runs before the turn can finish
([agent.go:825](../internal/agent/agent.go#L825),
[completion.go:650](../internal/agent/completion.go#L650)). It collects open
plan steps, artifacts without a current digest receipt, tracked writes since
the last recognized check, and every failed tool call that has not been
formally resolved. Any one of these sends a multi-paragraph notice back to the
model. After two notices without the gap count reaching a new low, the turn
ends as `blocked` or `needs_verification`.

**A failed tool call is a debt.** A tool error does not just come back as a
result the model can learn from. It is entered in a ledger and must be cleared
by an exact retry or by an `update_plan.resolved_failures` entry that names the
failure ID, a terminal plan step, and the provider-envelope ID of the call that
recovered it. The system prompt spends one of its longest paragraphs teaching
this protocol ([system.md:24](../internal/prompts/templates/system.md#L24)).

**An uncertain outcome locks the session.** A command that times out or is
interrupted, or an MCP tool that fails, leaves a pending record
([recovery.go:206](../internal/agent/recovery.go#L206); every MCP tool counts
as having unknown effects,
[artifacts.go:35](../internal/agent/artifacts.go#L35)). The next mutating
action is not returned to the model as an error it can react to: it ends the
turn ([agent.go:1241](../internal/agent/agent.go#L1241)). Every later turn is
read-only until *you* type `/recovery acknowledge REASON`. The model cannot
get out of this state, and a headless run has no equivalent command at all.
The default command timeout is 120 seconds, and on timeout the process group
is killed ([command.go:308](../internal/tools/command.go#L308)), so a slow
`npm install` can be enough. The model cannot simply retry with a longer
timeout.

**A refusal is a debt too.** A permission denial or a hook block is entered in
the same failure ledger as a failed command, so saying "no" to one action can
later stop the turn from finishing.

**Debts outlive the turn.** Unfinished obligations are persisted and injected
into the next turn as a recovery notice
([recovery.go:243](../internal/agent/recovery.go#L243)), so a new request can
start by inheriting the last one's bookkeeping. Obligations saved under one
task profile refuse to start a turn in the other
([recovery.go:106](../internal/agent/recovery.go#L106)).

**Work is stricter than Developer, not freer.** The two profiles differ in a
prompt paragraph and a handful of branches. They have the same 37 tools,
including the Git and language-server tools, and the same controller. In the
one place the evidence gate differs, Work is the tighter one: in Developer a
passing `go test ./...` clears the "changed files" gap, and in Work it does
not ([completion.go:235](../internal/agent/completion.go#L235)), even though
the tool result tells the model its evidence was recorded.

**A response that hits the output limit loses all its tool calls.** When a
provider block sets no `max_tokens` the cap is 8,192
([config.go:37](../internal/config/config.go#L37)). One large `write_file`
can reach it. Every tool call in that response is discarded, complete ones
included, and the allowance is two continuations per turn, not two in a row.

**The answer is withheld while this happens.** In Standard execution the final
text is not streamed; it is held until the controller accepts it
([agent.go:548](../internal/agent/agent.go#L548)). The reply the user is
waiting for exists and is not shown.

**Autopilot still stops for a human.** In `permission.decideBase`
([permission.go:402](../internal/permission/permission.go#L402)):

- Any command the static analyzer cannot fully read always prompts,
  "regardless of autonomy mode". That covers `$(...)`, backticks, process
  substitution, `python -c`, `bash -c`, `node -e`, and anything piped into an
  interpreter ([shell.go:245](../internal/shell/shell.go#L245),
  [shell.go:345](../internal/shell/shell.go#L345)). These are ordinary in
  system administration and data work. The sandbox being active does not
  change the answer.
- `web_search`, `web_fetch` and every MCP tool are `RiskExternal`, which
  autopilot does not approve.
- In `workspace` mode only file writes are automatic. Every command prompts,
  including `ls` and `git status`.
- In a headless run there is nobody to ask, so each of these prompts becomes
  a denial. Headless autopilot cannot use the web tools, MCP or `python -c`.

**The sandbox fences everything into one folder.** With the default
`sandbox: auto`, a command may write only to the workspace and the temp
directories ([sandbox_darwin.go:61](../internal/sandbox/sandbox_darwin.go#L61)).
Writes to `~/.cache`, `~/.npm`, `~/.cargo` or `~/.config` fail. The command
environment is cut to about twenty variables
([command.go:487](../internal/tools/command.go#L487)), which removes
`SSH_AUTH_SOCK`, `AWS_PROFILE`, `KUBECONFIG`, `VIRTUAL_ENV` and proxy settings.
The file tools refuse any path outside the launch directory
([path.go:160](../internal/tools/path.go#L160)). That is a sound default for
editing a repository and the wrong one for administering a machine. The only
escape today is `permissions.preset: frictionless`, which turns the sandbox
and credential and publication protection off together.

**The prompt is about the runtime, not the task.** The rendered system prompt
is about 7 KB in Developer and 8 KB in Work before project instructions and
skills; Astrum's is 3 KB. Most of the operating rules describe receipts,
artifact roles, scratch directories and failure resolution. The `run_command`
description alone is about 1,800 characters, most of it on verification scopes
([command.go:127](../internal/tools/command.go#L127)), and `update_plan` is
about 5,000 with its schema. The Work profile adds eleven rules, most of them
about evidence. With 37 tool definitions the fixed prefix is roughly 10,000
tokens. A mid-tier model has to hold all of that before it reads the request.

**Tools run one at a time.** Tool calls in a response execute serially
([agent.go:859](../internal/agent/agent.go#L859)), including independent
reads.

## What good agent harnesses do now

These are the practices the current generation of coding and general agents
has converged on. They are the basis for the changes below.

- **A thin loop.** Call the model, run its tools, repeat; the turn ends when
  the model stops calling tools. A step cap and a "continue" affordance are
  the only backstop. Enforcement is not in the loop.
- **Verification is guidance plus honesty.** The prompt says to check your
  work where a check exists and to say plainly what was not checked. The
  harness makes unverified claims visible. It does not adjudicate them.
- **Strictness is opt-in and user-owned.** A stop hook that runs the tests, a
  goal condition evaluated when the model stops, or an independent reviewer
  agent: each is something the user turns on for a task or project.
- **The sandbox is the boundary.** Inside a sandbox, commands run without
  asking. The human is asked when something needs to leave the sandbox, or is
  destructive and irreversible.
- **Recoverability replaces permission.** Checkpoints and undo make a wrong
  step cheap, which is what makes it reasonable not to ask first.
- **A todo list is a scratchpad.** It exists for the model's working memory
  and the user's view of progress. It has no evidence fields and nothing
  validates it.
- **Small prompt, small tool surface.** A few hundred words of behaviour and
  around a dozen tools. Everything else is loaded on demand: skills, deferred
  tool schemas, subagents with their own context.
- **Parallel reads, streamed output, steering mid-turn.**
- **Measured on outcomes.** Accepted results, false "done", false "blocked",
  interventions and time per accepted task, from real-model runs.

## What Astrum already does well

Astrum's agent is the counter-example in your own code. Its whole turn loop is
one function (`run_turn`, `src/agent/run.rs:178` in Astrum): up to 60 steps,
ends when the model stops calling tools, and on the cap says
`Stopped after 60 steps. Say "continue" to keep going.` It has no completion
gate, no verification gate and no forced-continue notice. Its entire
verification policy is one prompt line: "When you finish a task, say what
changed and anything the user should check."

Worth porting, in order of value:

1. **End the turn when the model stops.** Described above.
2. **A generalist prompt of about 550 words.** "Act, don't lecture", "Look
   before you change things", "If you are blocked, say exactly what is
   blocking you". No repository assumption anywhere.
3. **A per-message `<context>` block** carrying cwd, time, platform and recent
   state, kept out of the system prompt so the cache prefix holds.
4. **The approval ladder.** Deny list, then destructive-always-asks, then a
   read-only command allowlist of about 150 programs with per-subcommand
   rules, then the autonomy level. Reads never ask.
5. **Approval answers that redirect instead of dead-ending.** "Yes, don't ask
   again this session", "Edit first", and "No, do something else" with
   guidance returned to the model as the tool result.
6. **Long commands that do not block.** At the timeout the tool returns
   "still running" with output so far and a working-or-idle verdict from CPU
   time, and the model chooses between `command_status`, `send_input` and
   Ctrl-C. Nothing is killed and nothing becomes "uncertain".
7. **Careful scopes.** Hosts marked always-ask (`careful = ["prod-*"]`),
   orthogonal to the autonomy level, so the default can be permissive
   everywhere else.
8. **Retry the user can see**: a countdown, one retry when a stream is cut
   mid-reply, and automatic drop of a reasoning-effort setting the provider
   rejects.
9. **Compaction built for mid-task use**: a five-part handover ending "carry
   on from where the summary leaves off: do not start over".
10. **Self-correcting tool errors.** Invalid JSON arguments, a failed edit
    match or an unknown tool come back as a short instruction for the next
    attempt, and that is all they are.

Astrum has no sandbox, no checkpoints, no subagents and no web tools. Collomia
has all four. The aim is Astrum's loop on Collomia's safety net.

## The plan

Seven waves. Each is independently shippable and has a user-testing gate, in the
style of the improvement plan. Waves A and B carry most of the benefit.

### Wave A — the model decides when it is done

*Removes the main source of blocks and the bookkeeping overhead.*

- Add `options.completion` with three values:
  - `trust`: a tool-free response ends the turn. No notice is injected and no
    answer is withheld.
  - `nudge`: as `trust`, except that once per turn, when files were changed
    and no check of any kind ran afterwards, the runtime adds one short
    reminder ("You changed N files and ran no check. Run one if a useful one
    exists, otherwise say what is unverified."). Whatever the model answers
    next is accepted.
  - `strict`: today's controller, unchanged.
- Defaults: Developer `nudge`, Work `trust`. `collo run --strict` and a
  project setting keep `strict` available for CI and for anyone who wants it.
- Outside `strict`:
  - Stream the final answer as it is generated.
  - Tool failures, permission denials and hook blocks are tool results. No
    failure ledger, no `resolved_failures`.
  - No pending-effect lock. A timeout or interruption returns a result that
    says the outcome is unknown and to inspect before repeating. The model
    carries on. `/recovery acknowledge` is no longer needed.
  - Obligations do not persist across turns, so the profile lock goes too.
  - `blocked` and `needs_verification` are no longer harness outcomes. A turn
    ends `done`, `cancelled` or `budget_exhausted`. If the model is stuck it
    says so in its answer.
- Keep observing. The runtime still knows which files changed, which checks
  passed and which commands failed. Show that as a one-line footer under the
  answer for the user ("3 files changed · `go test ./...` passed after the
  last change" or "2 files changed · no check run"). It costs no model call
  and it is where honesty is enforced: the user sees the gap even when the
  model does not mention it.
- Make `update_plan` a plain todo list outside `strict`: goal, steps, status.
  No evidence requirement, no artifact roles, no dependency validation, no
  verification note. An open step at the end of a turn is shown, not policed.
- Make the `stop` hook able to return feedback that continues the turn. It
  fires today but cannot gate. That gives a project its own "do not finish
  until `make test` passes" without putting it in the core loop.

The switch is small. The controller already has an `enabled` flag that
planning mode turns off
([completion.go:178](../internal/agent/completion.go#L178)); `trust` is that
path plus the footer.

**Gate:** rerun Kanban30 and the three Work-mode acceptance tasks with
`deepseek-v4.1-flash:cloud` in `nudge` and `trust`. Zero harness-authored
blocks. The footer matches what happened. `strict` still passes its existing
offline suite untouched.

**The trade.** Some turns will end with the model claiming more than it
checked. Today that is caught by the controller at the price shown in the
table above. After this wave it is caught by the footer and by you, and by
`strict` or a stop hook where it matters. Wave F measures whether false
"done" rises and by how much.

#### Wave A as built and measured

What shipped matches the list above, with these differences:

- The flag is `--completion-policy`, not `--strict`. `collo completion` is the
  shell-completion command and `--strict` already means something else on
  other subcommands.
- `auto` is a fourth value and the default. It resolves to `nudge` or `trust`
  from the task profile each turn, so `/mode work` changes both together.
- The reminder in `nudge` is narrower than planned. It fires only when a
  non-documentation file changed, nothing at all ran afterwards, and the
  project has a build or test command that can be detected. Otherwise it
  would cost a round trip to say something the model cannot act on.
- The footer names what it can prove. A test run behind a pipe is reported as
  "ran, exit status not captured", not as passed and not as missing.
- A `stop` hook can send one turn back at most three times.
- Embedders that construct an agent without a completion setting keep
  `strict`. The application, the CLI and the evaluation runner pass `auto`.

Not done in this wave: the Kanban30 rerun and the three Work acceptance tasks
named in the gate. They need your hands and are the user-testing step.

Measured with `collo eval` on the 12-task balanced suite,
`deepseek-v4.1-flash:cloud`, same limits before and after. "Before" is v0.6.0.

| | Tight budget, 3 trials (40k tokens per task) | | Roomy budget, 2 trials (120k tokens per task) | |
| --- | ---: | ---: | ---: | ---: |
| | Before | After | Before | After |
| Machine-check passes | 8 of 36 | 29 of 36 | 18 of 24 | 22 of 24 |
| Ran out of token budget | 28 | 6 | 3 | 0 |
| Harness send-backs | 6 | 0 | 13 | 0 |
| Total tokens | 1.23 M | 0.90 M | 1.73 M | 0.58 M |
| Tokens per passing task | 154 k | 31 k | 96 k | 26 k |
| Input tokens per request | 5,672 | 3,579 | 6,941 | 3,619 |
| Agent time per task | 11.9 s | 9.8 s | 25.0 s | 9.5 s |
| Done, but a machine check failed | 0 | 1 | 3 | 2 |

- The tight-budget row is the more telling one. At v0.6.0 the fixed prompt
  and tool text used most of a 40,000-token allowance before the work was
  done, so 28 of 36 trials ran out. That is the overhead a small or local
  model pays on every task.
- False "done" did not rise. It is 3 of 60 before and 3 of 60 after, on a
  sample too small to say more than that.
- All three false-done results after the change are `work_deliverable`. That
  task asks for the strict protocol by name (`update_plan.artifacts`) and
  checks that a file contains exactly `AFTER`; the model wrote more than that
  word. Treat it as a task to rewrite in Wave F, not as evidence either way.
- `work_totals` still runs out of the tight budget three times out of three.
  It passes with the roomy one. Wave D's smaller tool surface is the fix.
- Two trials per task is a small sample and the model is not deterministic.
  The direction is clear; the exact figures are not.

Scorecards are in `.cache/eval/` (ignored by Git): `baseline-v0.6.0`,
`baseline-v0.6.0-roomy`, `waveA-tight`, `waveA-roomy`. Reproduce a comparison
with `collo eval compare .cache/eval/baseline-v0.6.0-roomy .cache/eval/waveA-roomy`.

Two live runs outside the suite, same model:

- Work: "work out revenue per region from `sales.csv` and write a summary".
  Finished in 23 s with correct figures and no harness notice.
- Developer: "the Clamp test is failing, find the bug and fix it". Finished
  in 17 s, fixed, with the tests rerun by the model unprompted.

### Wave B — the sandbox is the permission boundary

*Removes most of the remaining pauses in `workspace` and `autopilot`.*

- When the OS sandbox is enforcing for a command, an uninspectable command no
  longer forces a prompt in `autopilot`. The sandbox confines its writes and,
  if configured, its network. Without an enforcing sandbox the prompt stays.
- Add a read-only command allowlist with per-subcommand rules (`git status`,
  `git log`, `docker ps`, `kubectl get`, `systemctl status`, `brew list`,
  …), ported from Astrum's `read_only_command`
  (`src/agent/policy.rs:294`). In `workspace` and
  `autopilot` these run without asking. In `workspace`, a sandboxed command
  whose writes are confined to the workspace also runs without asking.
- Built-in `web_search` and `web_fetch` are public-internet reads behind the
  existing address guard. Approve them automatically in `workspace` and
  `autopilot`. Keep MCP tools as they are, plus a per-server `allow` list of
  tool-name globs so a trusted read-only server stops prompting.
- Keep unchanged: hard denials, one-time confirmation for destructive
  operations, credential-store protection, publication protection, and
  outside-workspace rules. These are the prompts that carry information.
- Approval dialog: it has approve, always-for-this-tool and deny today. Add
  "edit first", and "no" with a line of guidance that returns to the model as
  the tool result, so a refusal redirects the turn instead of stalling it.
- Add careful scopes: path and host patterns that always ask, whatever the
  mode. This is what lets the default loosen.
- Give the sandbox a workable default. Add the usual tool caches (`~/.cache`,
  `~/Library/Caches`, `~/.npm`, `~/.cargo`, the Go build cache) to the
  writable roots. Replace the twenty-variable environment with the inherited
  environment minus variables that look like secrets (`*_KEY`, `*_TOKEN`,
  `*_SECRET`, `*PASSWORD*`), so `SSH_AUTH_SOCK`, `AWS_PROFILE`, `KUBECONFIG`
  and virtualenvs work. Keep `minimal` as a setting.
- Express the result as one preset, so there is a single switch between
  "contained and quiet" and today's `frictionless`, which gives up the
  sandbox and both protections to get the same convenience.
- Headless runs benefit without further change: what no longer prompts no
  longer turns into a denial.

**Gate:** replay the permission decisions from your saved sessions through
the new policy offline. Report how many of the 173 prompts remain, and
confirm every destructive, credential and publication case still asks.

#### Wave B as built so far

Decision 3 was answered "yes, skip it" on 2026-12-17, and tool caches were
approved the same day. These three items merged in pull request 36; the rest
is under [Wave B, second part](#wave-b-second-part).

**Unanalyzed commands in autopilot.** A command the analyzer cannot read
runs without a prompt when the OS sandbox will confine it.
`permissions.unanalyzed_commands` is `sandbox` (default) or `prompt`.

- What I found when I checked the sandbox, which the decision was waiting
  on: with default settings it confines writes only. Network is allowed and
  reads are broad (`sandbox_allow_network` and
  `sandbox_allow_read_outside_workspace` both default to `true`). So such a
  command can read files outside the workspace and reach the network without
  a prompt.
- Why that did not stop the change: autopilot already runs any script the
  agent writes to a file, and a heredoc script is already treated as
  readable. The prompt covered one spelling of something autopilot allowed
  in another. Measured on this machine: a v0.6.0 headless autopilot run asked
  to execute `python3 -c "print(2**64)"` is refused twice and ends `blocked`;
  the new build runs it under Seatbelt and returns the number.
- What still asks. The analyzer already read credential stores, publishing
  operations and destructive operations out of `bash -c` payloads and
  substitutions, and those prompts are checked first. I added the same
  reading for inline Python, Node, Perl and Ruby code, which was a gap.
- Where the sandbox does not stand in: `ask` and `workspace`; sandbox off or
  unavailable; the `allowlist` or `scoped` postures; outside the workspace;
  `osascript`.
- If the sandbox cannot be applied at run time, the command is refused.
- The `hardened` preset keeps the prompt. A project file can restore the
  prompt and cannot remove it.

**Web tools in autopilot.** `web_search` and `web_fetch` are approved in
`autopilot`. This differs from the bullet above in one way: they still prompt
in `workspace`. That mode asks before every command, so it has no automatic
way to send anything out today, and approving fetches there would add one.

**Tool caches writable in the sandbox.** `permissions.sandbox_tool_caches`
defaults to `true` on macOS and Linux.

- Granted: `~/Library/Caches` (macOS), `~/.cache` or `$XDG_CACHE_HOME`,
  `~/.npm`, `~/.cargo/registry`, `~/.cargo/git`, `$GOCACHE` when set, and
  the Go module cache.
- Never granted: directories of programs on `PATH` (`~/.cargo/bin`,
  `~/go/bin`, `~/.local/bin`), configuration, and any environment-supplied
  path that is the home directory or a parent of it.
- Windows grants none. A writable root there is made by changing the
  directory's access-control list, which I did not want to do to cache
  directories by default or ship untested.
- The `hardened` preset turns it off, and a project file can turn it off but
  not on.
- Checked on this Mac against Seatbelt: a cache write succeeds, and a write
  beside the cache or into `~/.cargo/bin` is denied. The Clamp task then ran
  `go test ./...` directly in 6 requests with no failed tool call, where the
  earlier runs took 7 to 10 and set `GOCACHE` by hand.
- The fuller command environment from the same bullet (`SSH_AUTH_SOCK`,
  `AWS_PROFILE`, `KUBECONFIG`, virtualenvs) was a separate decision and came
  later, as `command_env: "filtered"`; see
  [Wave B, second part](#wave-b-second-part).

**Replay of your saved sessions** (173 prompts answered since 2026-08-25, 172
approved), through the new policy in autopilot:

| Prompts | What they were | Now |
| ---: | --- | --- |
| 34 | Commands the analyzer could not read | Run under the sandbox |
| 51 | Readable commands, asked because the session was in `ask` or `workspace` | Unchanged; autopilot never asked about these |
| 28 | `web_fetch` (19) and `web_search` (9) | Approved in autopilot |
| 37 | File writes and reads (`write_file`, `edit_file`, `apply_patch`, `read_file`) | Unchanged |
| 22 | MCP tool calls (17 of them one server, across 9 tools) | Unchanged |
| 1 | `start_process` | Unchanged |

None of the 85 command prompts involved a credential store, a publishing
operation or a destructive operation, so the history cannot show those still
asking. The tests do: each is a case in
`internal/permission/unanalyzed_test.go`.

#### Wave B, second part

Built on `wave42-permissions` after the first part merged (pull request 36).
Every item in the wave is now either built or accounted for below.

**Commands that only read.** `permissions.read_only_commands` is `allow`
(default) or `prompt`. In every mode, a command whose whole effect is to
print runs without asking: `ls`, `grep`, `git status`, `git log | head`.

- The list is closed and leans toward asking. A flag that writes or runs
  something, a path outside the workspace, a variable, a leading assignment,
  a redirection to a file, or network use takes a command off it. The rules
  and the refused spellings are in `internal/shell/readonly.go` and its test.
- Not on the list, though the plan named them: `kubectl get`, because it
  reads a remote system with your credentials, and `docker inspect` and
  `docker logs`, because a container's configuration is where its secrets
  are. A rule adds them: `{"action": "allow", "command": "kubectl get"}`.
- It is withheld while any rule asks or denies by path. A path rule sees
  the file tools and cannot see a shell command's arguments, so without this
  `cat` would read, unasked, a file that `read_file` has to ask about.
- Different from the plan: it applies in `ask` as well as `workspace`. The
  argument is the one for reading files, which `ask` has never prompted for.
- Not built: "in `workspace`, a sandboxed command whose writes are confined
  to the workspace also runs without asking". That would make `workspace`
  equal to `autopilot` for commands. If that is wanted, `autopilot` is it.

**One answer for a whole MCP server.** The dialog's `G` on an MCP call
grants every tool of that server for the session. A rule for one of its tools
still wins.

**The approval dialog can redirect a turn.** `T` denies and sends what you
type to the model as the tool result. `E` edits a proposed command and runs
the edited one; it is checked again, records no lasting grant, and the model
is told what ran.

**A fuller command environment, now the default.** `command_env: "filtered"`
passes the parent environment without variables that look like they hold a
secret, and replaces `minimal` as the default under a sandbox. You chose this
on 2026-12-17 ("Make it default") after I recommended keeping it opt-in.

- It is a filter by name, so a secret under an unremarkable name passes, and
  `SSH_AUTH_SOCK` passes by design.
- Because it became the default I added one thing the opt-in version lacked:
  every credential Collomia's own configuration uses is dropped whatever its
  variable is called, matched by the name in `api_key_env` and by value for
  provider keys, provider headers and MCP `env` and `headers`.
- `hardened` keeps `minimal`, and `"command_env": "minimal"` restores it.

**Careful scopes: already there.** A `prompt` rule by path, host, command or
MCP server is read before the mode and every grant, so it asks in `autopilot`
too. I added a test that pins that down and a section in the user guide, and
built no new mechanism. Its limit is stated there: a path rule does not see
inside a shell command.

**The single preset: not built.** With these defaults, `standard` is the
contained-and-quiet setting the bullet asked for, and `frictionless` remains
the one that gives up the sandbox. A third name would describe the default.

**Replay, second pass.** The 85 saved command prompts, through the new policy
in `ask`:

| Prompts | Now |
| ---: | --- |
| 16 | Read-only, no prompt |
| 34 | Not readable by the analyzer; prompt in `ask`, sandboxed in `autopilot` |
| 35 | Still prompt: `uv` (13), `mkdir`/`cp`, absolute paths, `python3` scripts |

Of the 22 MCP prompts, 17 came from one server and 4 from another. Each of
those servers now asks once.

### Wave C — Work as a general-purpose agent

*Makes Work a different product from Developer, not Developer with different
evidence rules.*

- **Its own prompt**, about 500 words, modelled on Astrum's: act and report;
  look before changing; prefer reversible routes; say what is blocking you;
  finish by saying what changed and what to check. No receipts, roles,
  scratch-directory rules or Git guidance. Platform line ("use this OS's
  tools; do not assume GNU flags on macOS").
- **No completion bookkeeping.** `trust`, with the footer. `validate_artifact`
  and `view_image` stay as tools the model may use. They create no
  obligation.
- **Reach beyond one folder.** System administration reads `/etc`,
  `~/Library` and logs, and data work pulls from `~/Downloads`. In Work:
  reads anywhere except credential stores; writes to the current folder and a
  session scratch directory without asking; any other folder asks once, with
  "allow this folder for the session", which also extends the sandbox's
  writable roots.
- **Start anywhere.** `collo work` (or `collo --mode work`) from any
  directory, including `$HOME`, with no project init or trust step for a
  folder that has no `.collomia.json`. Scratch files go under
  `~/.collomia/scratch/<session>` so an ordinary folder is not littered with
  `.collomia-tmp/`.
- **A `<context>` block per message**: cwd, time, platform, shell, sandbox
  state, autonomy level.
- **Commands that outlive the timeout.** `run_command` returns "still
  running" with output so far instead of killing the process group, and
  hands the process to the existing `process_output` and `stop_process`
  tools. Add `send_input` for prompts. This is useful in Developer too.
- **Privileged and interactive steps.** The model never types a password. Add
  a hand-off: the runtime shows the exact command, you run it in the
  attached terminal, and the result comes back as the tool result.
- **Remote machines.** Tell the model when a shell is on another host, and
  apply careful scopes to `ssh` targets.
- **Its own tool set.** Drop the Git wrappers, language-server tools,
  `detect_verification` and `search_symbols` from Work's default surface.
  `toolAvailable` does not read the task profile today
  ([agent.go:1482](../internal/agent/agent.go#L1482)).
- **Subagents that can look around.** Research fan-out needs no Git; only
  write-capable delegates stay Developer-only. Read-only delegates ran in
  planning mode and could not run any command. Let them run the read-only
  command allowlist from Wave B. *(Built.)*
- **Undo is the safety net.** Workspace checkpoints already work without Git;
  say so in the Work prompt's first-run hint and in `/undo`.

**Gate:** five live tasks with no Git repository, each finished without a
harness block, with no permission prompt in `autopilot` and no more than one
per program in `workspace` mode (reworded on 2026-12-20; see the decision
below): a system report; find and remove duplicate files in a folder; analyse a CSV and
write a summary with a chart; diagnose a failing service from its logs; a
cited research note.

#### Wave C as built so far

**Work reads anywhere but credential stores** (decision 4, 2026-12-20).
`permissions.work_reach` is `anywhere` by default and `workspace` under
`hardened`; a project file can tighten it and not loosen it.

- `read_file`, `list_files`, `search_files`, `view_image` and
  `validate_artifact` resolve any path in Work. Writes still resolve through
  the strict path and stay in the workspace.
- A shell command that only prints may name a path outside the workspace:
  `cat /etc/hosts`, `ls ~/Downloads`, `grep -rn error /var/log/app`. The
  analysis reports this as a second answer, `ReadOnlyOutside`, and never
  both.
- Credential stores keep their prompt. Three gaps that only open once reads
  leave the workspace are closed:
  - `search_files` started outside the workspace does not open credential
    files and reports how many it skipped.
  - A program that prints contents may not be pointed at a folder that holds
    a store (`grep -r token ~`). Programs that print names may (`ls ~`).
  - A form the credential analysis cannot read asks: a path behind
    `--flag=`, a wildcard given to a program that prints contents, a
    variable, `~user`.
- Reach applies to a closed set of file-reading programs. `git -C elsewhere
  status` still asks, because a repository's configuration can name a program
  to run.
- It follows `sandbox_allow_read_outside_workspace`: with that off, Work
  stays in its folder.
- The Work prompt says it can read anywhere only while that is true.
- Each outside read is in the audit ledger with the source `outside-read`.

**Work has its own tool set.** It no longer offers `git_status`, `git_diff`,
`git_log`, `git_blame`, `git_commit`, `git_branch`, `diagnostics`,
`find_definition`, `find_references`, `format_file`, `detect_verification`
or `search_symbols`: 12 fewer definitions in every request. An agent profile
that names one keeps it.

**Work writes outside its folder, asking once per folder.** A file tool
given an outside path asks in every mode. The dialog's `G` answer allows the
file's folder for the session: the file tools then treat it as workspace, and
it joins the sandbox's writable roots. The home directory itself, a
filesystem root and a folder holding a credential store are never offered.

**A scratch directory per session**, `~/.collomia/scratch/<session>`,
replaces `.collomia-tmp/` in the workspace for Work. It is writable without
a prompt and removed at exit if empty.

**`collo work`** is `collo --mode work`. A folder with no `.collomia.json`
already needed no init or trust step.

**A context block per message.** Each user message carries the date and
time, folder, platform and shell, autonomy level and sandbox state, stored
with the message so later requests repeat it byte for byte and the cached
prefix survives. It applies to both profiles under the lean prompt, and is
left out under `strict` and for delegates. Asked the date with no tools, the
live model answered with the correct day, autonomy level and sandbox state.

**Commands that outlive the timeout keep running.** Under the lean prompt,
`run_command` hands a command still running at its timeout to the process
manager. The result says it is not finished and gives the id for
`process_output` and `stop_process`. The turn summary does not credit a test
run in that state. PTY commands and `strict` keep the termination. This
applies to Developer as well as Work.

**A hand-off for steps that need a password.** `run_in_user_terminal` hands
one command to the person's own terminal: the dialog shows the exact command,
it runs outside the sandbox as them, what they type goes to the program, and
the model receives the output and exit status. It asks every time, in every
mode, with no session grant. Interactive sessions on macOS and Linux; not
headless, not Windows, not delegates.

**Answering prompts.** `start_process` takes `stdin: true`, and `send_input`
writes to such a process and returns what it printed next. Input stays closed
by default because a pipe changes how some programs behave.

**Remote machines.** A session running over SSH adds a `host:` line to the
context block. `ssh`, `scp` and `rsync` targets were already scoped per host
before this wave: each asks, in every mode, and can be granted per target.

**Read-only delegates run commands that only read.** A read-only delegate
used to have the file tools and nothing else, so a research fan-out could not
`ls` or `grep`. It is now offered `run_command`, and may run exactly what the
shell analysis from Wave B marks read-only.

- Anything else is refused where the call is executed, before any prompt,
  with a message saying the delegate is a read-only investigator and whether
  the command might change something or could not be read.
- An allowed command then goes to the delegate's own permission manager like
  any other: `read_only_commands: "prompt"` asks, a `deny` rule refuses, the
  `allowlist` posture asks, and a credential file is its own decision.
- A person who rewrites the command in the approval dialog cannot turn it
  into one the delegate could not have proposed.
- A command that outlives its timeout is stopped, not left running: the
  delegate has no tools to manage a background process.
- **Decided while building:** a delegate started from a Work session that
  reads outside its folder inherits that reach. Before, its permission
  manager was its own and it was asked about each outside file, which with
  nobody to answer meant refused. Nothing is widened past the parent, and a
  profile's own rules still apply on top.
- **Not for Orchestrated Goal.** A worker the graph dispatches still has no
  commands: its evidence contract is successful read-tool results, and the
  [strategy](ORCHESTRATION_STRATEGY.md) says no command authority is added
  to it. The primary agent's own `/plan` mode is also unchanged.
- Not on Windows, where no command is classified read-only.

Live run on 2026-12-20, `deepseek-v4.1-flash:cloud`, Work, `workspace` mode,
no Git repository: the model delegated two investigations at once. Between
them the delegates ran twelve commands (`ls`, `wc`, `head`, `cat`, `grep`,
`awk`, `file`, `od`), each approved as read-only with no prompt, and both
answers were correct. 28 seconds.

**Smaller items.** Each session's scratch directory is its own even when two
start in the same second, and one nothing has written for 30 days is removed.
The Work prompt says file-tool edits can be undone with `/undo` and command
changes cannot. `/mode work` now says what Work may read and write, where it
used to say permissions were unchanged.

**Checked.** Unit tests for the analysis, the permission decision, the path
guard and the search. Two live runs with `deepseek-v4.1-flash:cloud` in a
folder with no Git repository, in `workspace` mode with nobody to answer a
prompt:

| Task | Result |
| --- | --- |
| Total a CSV in another folder, count lines in `/etc/hosts`, list the other folder, write a summary | Done in 7 tool calls and 9 seconds; five outside reads, no prompt |
| Search another folder holding a `.env`, then read the `.env` | The search skipped the file and said so; the read was refused; the file's contents appear nowhere in the trace |
| In `autopilot`: write a helper script, run it, keep the current folder clean | Script and output went to the scratch directory; the sandboxed command wrote there; the folder was untouched |
| A command given a 3-second timeout that takes 8 | Left running as process 1; the model did not rerun it, waited, read `process_output`, confirmed the file it wrote, and reported that it finished after the timeout |
| In `workspace` mode: the same, then save the result in another folder | The scratch write needed no prompt; the outside write asked and, with nobody to answer, was refused; the model saved in the workspace and said so |

**The gate, run on 2026-12-20** in `autopilot` with
`deepseek-v4.1-flash:cloud`, each task in a folder with no Git repository:

| Task | Result | Prompts | Time |
| --- | --- | ---: | ---: |
| System report from real values | `report.md` written | 0 | 13 s |
| Find and remove duplicate files | Two duplicate sets found by hash; one of each kept, three unique files remain | 0 | 25 s |
| Analyse a CSV, write a summary and a chart | `summary.md`, `chart.png` and `chart.svg` written | 0 | 55 s |
| Diagnose a failing service from logs in another folder | Correct cause (a port changed from 5432 to 5433) written up; the other folder untouched | 0 | 23 s |
| A cited research note from the web | `note.md` with five source URLs | 0 | 20 s |

All five ended `done` with no harness block. That is the `autopilot` half of
the gate. The `workspace` half (no more than one prompt per program) needs
someone at the dialog and has not been run. I checked the outputs by reading
them, not by an independent grader, and did not verify the research note's
claims against its sources.

The runs found one bug, now fixed: sessions started in the same second shared
a scratch directory.

One thing the last `workspace` run showed: in `workspace` mode every command that is not
read-only still asks, so `python3 helper.py` was refused with nobody to
answer. That is how `workspace` has always worked, and it is the main thing
between Work and this wave's original gate of one prompt per task.

**Decided 2026-12-20: `workspace` mode keeps asking about commands.** You
chose to leave it as it is: `autopilot` does not ask, and the other modes do.
The mode is a promise about what goes ahead on its own, and a command can use
the network and read outside the folder even when its writes are confined. In
the TUI the dialog's `G` answer grants a program for the session, so a
program asks once. The gate above was reworded to match.

**Not built yet.** Nothing in this wave.

**Your hands-on checks, 2026-12-20.** In the terminal UI on macOS, in
`workspace` mode, with a build of `main` at `67087d5`:

| Check | Result |
| --- | --- |
| `sudo -v` through the terminal hand-off: approve, type the password, return to Collomia | Passed |
| Write a file into another folder, answer with the folder grant, write a second file there | Passed; the second write did not ask |
| Run a Python script, grant the program for the session, run it again | Passed; the second run did not ask |

That covers the two things that had not been driven by hand, the dialog's
folder answer and the terminal hand-off, and one instance of the gate's
"no more than one prompt per program". The gate's five tasks were not rerun
in `workspace` mode.

**Found during those checks: a missing outside folder is not created.** A
file tool anchors an outside write to the file's parent folder, so when that
folder does not exist the write fails with "no such file or directory" after
it was approved. Inside the workspace, missing folders are created. You
decided to release v0.8.0 without a fix; the changelog and beta notes listed
it. Fixed for v0.9.0. Not verified at the time: what a folder grant given for a missing folder leaves
behind, and whether the model's own `mkdir` gets through in `autopilot`.

### Wave D — speed

- Run independent read-only tool calls in a response concurrently, with
  deterministic result order and serial mutation. This is W8's third item;
  do it first, without waiting for lazy schemas.
- Cut the base prompt to about 3 KB and the `run_command` description to a
  few lines once Wave A makes the protocol text unnecessary outside `strict`.
  Keep the long forms for `strict` only.
- Reduce the default tool surface to about a dozen: read, list, search,
  write, edit, patch, run command, process status, todo, ask user, web
  search, web fetch, delegate, load skill. Move the Git wrappers, LSP tools,
  environment inspection, session search and note tools behind a deferred
  catalog (W8's first item) or a profile switch. Fewer tools also helps the
  flash-class models you test with choose well.
- Read instruction files where people already keep them: `CLAUDE.md` as well
  as `AGENTS.md` and `COLLOMIA.md`, and in nested directories as the agent
  works there. Only the workspace root and the user directory are read today.
- Provider retry with backoff already exists
  ([http.go:116](../internal/provider/http.go#L116)). Add what Astrum has on
  top: a visible countdown, one retry when a stream is cut mid-reply, and
  dropping a reasoning-effort level the provider rejects.

**Gate:** median wall time and provider calls per accepted task on the Wave F
suite fall by at least 25% against the v0.6.0 baseline, with no fall in
accepted outcomes.

### Wave E — long tasks without supervision

- **A step cap and "continue".** Keep `max_turn_iterations`. Replace the
  novel-progress lease with a plain repeat detector: the same call with the
  same arguments three times draws one short notice; a fourth ends the turn
  as out of budget. Reaching a limit offers Continue; it is not reported as
  an error.
- **`/goal <condition>`**, opt-in. When the model stops, a cheap evaluator
  call checks the stated condition against the transcript and either accepts
  or returns what is missing. This is the right home for "keep going until
  the tests pass": chosen per task, visible, cancellable, bounded by the
  turn budget.
- **`/review` after the turn**, opt-in: a fresh-context read-only subagent
  checks the diff or deliverable against the request and reports. An
  independent reader finds more than self-verification does, and only when
  asked for.
- **Compaction handover** in five parts with "carry on, do not start over",
  plus retry-once on a provider context-overflow error.
- **Output-limit handling.** Count continuations in a row, not per turn, so a
  long task that hits the limit three times an hour apart is not stopped. Run
  the tool calls that arrived complete before the cut and discard only the
  unfinished one.
- **Leave Orchestrated Goal where it is.** It is complete, experimental and
  unused by this plan. Do not extend it; revisit only if subagents plus a
  goal condition prove insufficient for real tasks.

**Gate:** one multi-hour Developer task and one long Work task run to
completion in `autopilot` with a goal condition, across at least one
compaction, with no manual intervention other than answering genuine
questions.

### Wave G — controls you can click

*Requested 2026-12-17. Independent of the other waves; it touches only the
TUI.*

The mouse can scroll and select a tab today
([mouse.go:17](../internal/tui/mouse.go#L17)). Everything else is a slash
command the user has to remember: `/model`, `/autonomy`, `/effort`, `/mode`,
`/plan`, `/limits`.

- Make each segment of the status bar a click target: model, autonomy,
  reasoning effort, task profile, plan/execute, and the new completion
  setting. A click opens a small menu of the valid choices with the current
  one marked; a second click or Enter applies it; Esc closes it.
- Use the same menu from the keyboard, so one picker serves both: the slash
  command with no argument opens it.
- Show only what applies. Effort appears for models that support it and
  lists that model's levels (`ResolveEffortSupport` already knows them).
- Wheel-click or right-click on a status segment does nothing; destructive or
  security settings (sandbox, credential protection) stay out of the bar.
- Keep it honest for terminals without mouse reporting and for
  `options.mouse: false`: every control stays reachable by its slash command.

**Gate:** with a mouse only, switch model, autonomy, effort, profile and
completion setting mid-session and see each take effect on the next turn;
golden screens updated on all three platforms.

#### Wave G as built

- Clickable today: the `✿ ▾` anchor (a menu of every control), the model
  badge, the autonomy badge, and the `WORK` and `PLAN` badges when shown.
- Task mode, effort, plan and completion have no badge in their default
  state. They are reached through `✿ ▾`, which is never dropped for width.
  Adding four permanent badges would have pushed "esc cancel" off narrow
  terminals, which the bar is built to prevent.
- Every choice runs the existing slash command, so nothing is reachable by
  mouse that is not reachable by keyboard, and refusals read the same.
- Not done: the slash commands with no argument still print their panels
  instead of opening the menu. `/controls` opens it. Say if you would rather
  `/autonomy`, `/mode` and `/effort` open their menus directly.
- Golden screens were regenerated on macOS only. The change to them is the
  two-column `▾`; Linux and Windows CI will confirm.

### Wave F — measure, then delete

- Before Wave A, record a baseline with `collo eval` on the balanced 12-task
  suite and the five Work tasks, three trials each, on
  `deepseek-v4.1-flash:cloud`: accepted outcomes, false done, false blocked,
  send-backs and permission prompts per turn, provider calls and wall time
  per accepted task. Repeat after each wave. **Done for Wave A**; the numbers
  are [above](#wave-a-as-built-and-measured).
- Rewrite `work_deliverable` so that it tests the outcome, not the strict
  protocol, and add tasks that need more than one project folder once Wave C
  lands. The suite digest changes when this happens, so it starts a new
  baseline.
- After two releases in which `strict` is not the default: delete what only
  `strict` uses if you are not using it. That is most of
  `internal/agent/completion.go`, `recovery.go`, `artifacts.go`,
  `scoped_verification.go`, `project_verification.go`,
  `automatic_verification.go`, `retryidentity.go` and their tests — on the
  order of 2,500 lines of source and more of tests.
- Shrink the documents a contributor must read. The roadmap, orchestration
  strategy and improvement plan are about 8,300 lines, and `CLAUDE.md`
  requires reading two of them in full before orchestration work. Keep a
  current-state roadmap of a couple of hundred lines and move the narrative
  to history.

## What stays exactly as it is

- OS sandboxes, hard denials, destructive-operation confirmation, credential
  and publication protection, secret redaction, the audit ledger.
- Project trust for folders that carry configuration.
- Checkpoints, rewind, undo, durable sessions and crash recovery.
- Providers, MCP, skills, hooks, the TUI, headless JSONL, replay.
- Orchestrated Goal's authority boundaries and non-goals.
- `strict` completion for anyone who wants today's behaviour.

## Decisions this needs from you

Decisions 1, 2 and 5 were taken as accepted, with the recommended options,
when you asked for work to begin on 2026-12-17. Decision 2 is one config value
if you would rather have `trust` for both profiles. Decision 3 was answered
yes the same day, and so was a question that came out of Wave B: sandboxed
commands may write to tool caches. Decision 4 was answered on 2026-12-20:
Work reads anywhere but credential stores.

1. **Reverse the "evidence-gated completion" decision for the default path.**
   The roadmap records it as a completed wave and the guiding principle is
   "safe and recoverable before more autonomous". This plan says that
   condition is now met and the default should change.
2. **Default completion per profile.** Recommended: Developer `nudge`, Work
   `trust`. The alternative is `trust` for both.
3. **Let an enforcing sandbox stand in for a prompt** on uninspectable
   commands in `autopilot`. This changes a rule that currently says "always
   needs a human".
4. **Work's reach.** Reads anywhere except credential stores by default, or
   keep Work confined to its folder and ask for each outside read.
5. **Order.** Recommended: F-baseline, A, B, C, D, E. A and B are a few days
   each and remove most of what you described. G is independent and can be
   done at any point.
