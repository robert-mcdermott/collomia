# v0.9.0 plan — fewer prompts, a better terminal, a loop that keeps going

**Status:** built on `wave44-v0.9.0`, started 2026-12-21 from v0.8.0
(`c206f76`), and merged in pull request 42. The maintainer tried it and
accepted it. Being released as v0.9.0 from `release-v0.9.0`. This plan covers
one release. The longer direction stays in
[AUTONOMY_PLAN.md](AUTONOMY_PLAN.md); items below that finish part of its waves
D and E say so. The [orchestration strategy](ORCHESTRATION_STRATEGY.md) is
unchanged and out of scope.

Each item has a box. A box is ticked only when the code and its tests are on
the branch.

## What the review looked at

- The code: permissions and shell analysis, the terminal UI, setup and
  provider handling, the agent loop, providers, tools, sessions and sandbox.
- The 569 different shell commands in the maintainer's own saved sessions, run
  through the command analysis offline. **67 ran without asking.** Of the 502
  that asked, about 100 only read things.
- Recent published work on agent harnesses (sources at the end).

## What the published work says

- For a fixed model, the choice of harness barely moves the success rate, but
  it moves cost a lot: a median of 1.33x and up to 5.1x in one study. The
  extra cost came mostly from tool definitions that were never used and from
  old tool output that is sent again on every call.
- Harnesses fail in characteristic ways: stopping when stuck, running out the
  clock, or spending turns that take no action. Those are properties of the
  loop, not the model.
- Compacting too early is harmful. A low threshold made runs longer, dearer
  and less successful. Clearing old tool results is the lightest form.
- Long tasks need notes outside the context, which Collomia already has.
- A separate reviewer beats self-checking, but only earns its cost on tasks
  beyond what the model can do alone.

None of these studies tested a flash-class open model, so they set direction
here and prove nothing about Collomia.

## 1. Fewer prompts for commands that only read

- [x] A strict parser for the shell subset the read-only decision can follow:
  loops, `if`, groups, variables with known values, `$(…)`, `cd`. Anything
  else still asks.
- [x] An absolute path inside the workspace counts as inside. This was the
  single most common reason for a needless prompt.
- [x] `cd` to a folder the session may read, then reading in it (Work).
- [x] `awk` comparisons, ordinary `sed` programs, `find -exec` and `xargs` with
  a program that only reads.
- [x] Facts about the machine: `ps`, `top -l 1`, `sysctl`, `lsof`,
  `system_profiler`, `diskutil list` and similar.
- [x] **Close holes.** These ran without asking and should not have:
  `sort -ro out in` and `sort --outp=out` (write a file), `fd -Hx rm`,
  `ag --pager`, `rg --hostname-bin`, `go list -toolexec` (run a program),
  `printf -v PATH ./bin; ls` (runs a program from the folder), `sed --in-pl`
  (edits in place), `awk` with `ARGV`, and a bare `cd` or `cd -` (leave the
  workspace). The OS sandbox still applied to all of them.

## 2. Bugs the review found in the terminal UI

- [x] `/agents verify <id>` quits Collomia.
- [x] `/compact`, `/orchestrate verify`, `/orchestrate integrate` and `/mcp`
  actions block the whole interface; the two orchestrate commands can hang it
  for good when they need an approval.
- [x] An approval accepts keys the user was already typing for something else.
- [x] A cancelled turn can be reported as complete; esc gives no feedback;
  ctrl+c cannot quit while a cancel is stuck, and quits an idle session at
  once with an unsent draft.
- [x] Typing `/mode` and Enter opens the model picker.
- [x] The Session tab swallows every `r` typed in the prompt.
- [x] `/security` is documented and does not exist.
- [x] Terminal control sequences in tool output reach the terminal.
- [x] Live tool output keeps only its first 1,200 bytes, so a failing test
  run loses the failure.
- [x] A prompt that starts with a file path is treated as an unknown command
  and lost.
- [x] Sending a prompt while scrolled up leaves it off screen.

## 3. Mouse: select, copy and paste

- [x] Drag in the chat to select; releasing copies. Double-click selects a
  word, triple-click a line. Esc or a click clears it.
- [x] Copied text is what was written: no gutter characters, no rail.
- [x] Copy uses the system clipboard on a local machine and the terminal's
  own clipboard sequence over SSH.
- [x] Right-click or middle-click pastes into the prompt, also in setup
  fields. Ctrl+V works in setup.
- [x] `/copy` copies the last answer. `alt+m` and shift/option-drag still hand
  selection to the terminal.

## 4. Easier setup and model choice

- [x] A wrong key, wrong address or dead network is reported as that, not as
  "publishes no catalog".
- [x] A blank API key is accepted where none is needed.
- [x] Choosing another provider after "switch model" no longer skips
  verification.
- [x] Going back keeps what was typed; esc during verification goes back
  instead of quitting; late results from an abandoned attempt are ignored.
- [x] Type to filter the model list; page keys and the wheel work.
- [x] Change an API key from the provider menu.
- [x] Rescan for local runtimes, with the command to pull a model when Ollama
  has none; `OLLAMA_HOST` is honored; embedding models sort last; cloud models
  are labelled.
- [x] `/model` offers every configured provider's saved models directly, marks
  the current one, changes nothing until a model is chosen, and reports a
  failed lookup.
- [x] `/model save` keeps the choice for the next session.
- [x] A provider failure in a session says what to do next.

## 5. A loop that keeps going

- [x] Read-only tool calls in one response run at the same time (autonomy
  wave D).
- [x] A dropped connection or an overloaded provider is retried with a visible
  countdown instead of ending the turn (wave D).
- [x] Malformed tool arguments go back to the model as an error instead of
  ending the turn.
- [x] A context-length error trims or compacts and tries again, once (wave E).
- [x] Compaction works after a large batch of tool results. Old, large tool
  results are trimmed before anything is summarized.
- [x] Long output shows its beginning and its end; the failure is usually at
  the end.
- [x] The same call with the same result three times draws a notice (wave E).
  It does not end the turn: a command that polls looks the same, and the limit
  on iterations without progress already stops a real loop. The output-limit
  counter starts again after five good responses (wave E).
- [x] Cancelling stops the rest of a batch of calls.
- [x] A crash in the middle of a batch leaves a session that can be resumed.
- [x] `search_files` understands `**/*.go` and `*.{ts,tsx}`, and says when it
  skipped or cut something. `edit_file` says where the near miss is and
  handles Windows line endings.
- [x] Work can write into a folder that does not exist yet once it is approved,
  and sandboxed builds work on a new account with no cache folder.
- [x] Background process output shows the most recent output, not the first.
- [x] Stopping background processes allows enough time on Windows.
- [x] More delegated tasks than one call runs are refused and not dropped, and
  a failed tool call is marked as failed for the providers that have a field
  for it.
- [x] Fewer tool definitions on every request (wave D). Work: 25 tools and
  19.5 KB before, 16 and 13.1 KB after. Developer: 37 and 26.8 KB before, 22
  and 17.3 KB after.
- [x] Found on the way: a sandboxed command on macOS could swap its folder for
  a link and so choose what the next command may write. Closed.

## 6. Appearance

- [x] Say what is happening: waiting for the model, thinking, preparing a
  file, running a command and for how long.
- [x] An edit shows its change in the chat, with `+12 −3`.
- [x] One row for a finished tool call, with short relative paths.
- [x] The approval dialog shows the whole command and scrolls a long diff.
- [x] Work mode wording in Work mode.
- [x] Answers line up; code colours suit the terminal; a light terminal gets a
  light theme.
- [x] Help fits the window.
- [x] Long sessions stay quick: only the text that changed is laid out again.
- [x] Prompts from earlier sessions are recalled; bare `/mode`, `/autonomy` and
  `/completion` open menus; `/theme save` keeps a theme.

## Not in this release

- Running unreadable commands such as `python3 -c` without asking in
  `workspace` mode. The rule that only `autopilot` lets the sandbox stand in
  was the maintainer's decision and stands.
- Prompt caching on Bedrock. It needs a live Bedrock account to check.
- `/goal`, `/review` after a turn, and the rest of autonomy wave E.
- Deleting the strict controller (wave F).
- Windows read-only classification.

## Sources

- [HarnessTax: How Much Does the Harness Matter for Coding Agents?](https://arxiv.org/abs/2612.05657)
- [The Scaffold Effect in Coding Agents](https://arxiv.org/abs/2607.22585)
- [Effective harnesses for long-running agents](https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents)
- [Harness design for long-running application development](https://www.anthropic.com/engineering/harness-design-long-running-apps)
- [Effective context engineering for AI agents](https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents)
- [Harness engineering](https://openai.com/index/harness-engineering/)
