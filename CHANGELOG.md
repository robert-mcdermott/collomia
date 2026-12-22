# Changelog

This file starts at v0.3.0. Earlier releases are not backfilled, because
reconstructing them after the fact would produce a plausible account rather than
an accurate one; their history is in the Git log and in
[docs/ROADMAP_HISTORY.md](docs/ROADMAP_HISTORY.md).

## v0.9.0

This release makes Collomia ask less, stop less, and be easier to use. It
came out of a review of the whole program; the
[plan](docs/V0_9_PLAN.md) lists every item and what was left out.

- Whole scripts that only read run without asking.
- The mouse selects, copies and pastes.
- Setup says what is wrong, and `/model` takes one step.
- A turn survives an overloaded provider, a dropped connection and a full
  context.
- The chat says what is happening and shows what changed.

**It fixes security problems in v0.8.0, so upgrading is recommended.** On macOS
a sandboxed command could change which folder the next one may write, and some
commands that write a file or start a program ran without asking. See Security
and the last entry under Fixed.

**One default is looser than in v0.8.0.** More commands count as only reading.
The upgrade notes below say how to be asked about all of them. The `hardened`
preset asks already.

### Changed

- **Far fewer prompts for commands that only read.** The check now follows
  whole scripts: loops, `if`, `cd`, variables, `$(…)`, `find -exec` and
  `xargs`. It also knows that an absolute path back into the workspace is
  inside it, and recognizes system facts such as `ps`, `top -l 1`, `lsof` and
  `sysctl`. Over 569 commands from real sessions, the number that run without
  asking went from 67 to 122; the rest write, build, use the network, or run
  a program the check cannot vouch for.

- **Select, copy and paste with the mouse.** Drag over text in the chat, the
  transcript, a diff or the activity list and it is copied when you let go.
  Double-click takes a word, triple-click a line, and dragging past the edge
  scrolls. What is copied is the text as it was written: no frame, no gutter,
  and no line breaks where the window folded a line. A right or middle click
  pastes into the prompt. `/copy` copies the last answer. `alt+m` still hands
  the mouse to the terminal, and shift-drag (option-drag on macOS) still
  selects with the terminal itself.
- **Setup is easier.** A refused key, a wrong address or a dead network is
  reported as that, where it used to say the endpoint "publishes no catalog"
  and ask for a model name. Going back keeps what you typed. The model list
  filters as you type and takes a name it does not show. A key can be left
  blank where none is needed, and changed from the provider's menu. `r` looks
  for local models again, and `OLLAMA_HOST` is honored.
- **Choosing a model takes one step.** `/model` lists every configured model
  with the one in use marked, and changes nothing until you pick one. A
  mistyped name is pointed out, `/model save` keeps the choice for new
  sessions, and a provider that fails during a turn tells you what to do.
- **Long sessions stay quick.** Only the message that changed is laid out
  again as text arrives: 0.6 ms instead of 30 ms for a session of 500
  messages.
- **Cancelling is clearer.** Esc shows "cancelling…" at once, a cancelled turn
  says so in one line, and ctrl+c works over any dialog. A second ctrl+c quits
  without waiting for a cancel that is stuck. With an unsent prompt, ctrl+c
  asks for a second press.
- **A failed command shows its last lines** after the agent moves on, and the
  transcript keeps the beginning and the end of long output. It used to keep
  only the first 1,200 bytes.
- **A turn survives a bad connection.** When the provider is overloaded, limits
  the rate, or drops the connection partway through a reply, the turn waits and
  tries again, up to five times over about two minutes, and says so. It used to
  end.
- **Long work does not run out of room.** Old tool results are shortened before
  anything is summarized, a summary can be made after a large batch of results,
  and a request the provider refuses as too long is shortened and sent again.
- **Less is sent with every request.** Tools that have nothing to act on yet are
  not described to the model. A new Work session offers 16 tools where it
  offered 25, and Developer 22 where it offered 37, about a third less text.
- **Reads run together.** Files, searches and web pages that the model asks for
  in one response are fetched at the same time.
- **Long output shows its end.** A long build or test log reaches the model with
  its beginning and its end; it used to get only the beginning. Background
  processes show their latest output; it used to stop at the first 64 KiB.
- `search_files` understands `**/*.go` and `*.{ts,tsx}`, reads files up to
  64 MB, and says what it left out. `edit_file` and `apply_patch` say where the
  nearest match is and handle Windows line endings.
- The model is told when a call has returned the same result three times.
- **You can see what is happening.** The status line says whether the agent is
  waiting for the model, thinking, preparing a file or running a command, and
  for how long. The window title shows when a turn is running or needs you.
- **The chat is easier to read.** A finished call takes one row with a short
  path. An edit shows its change. Lists and long lines line up, inline code is
  no longer red, and thinking takes one row once it is over.
- **An approval shows everything.** The whole command and the whole diff can be
  scrolled, the buttons fit in an 80x24 window, and the status line lists only
  the answers this request allows.
- The up arrow also recalls prompts from earlier sessions in the same folder.
- `/mode`, `/autonomy` and `/completion` on their own open a menu, `/effort`
  completes its levels, and `/theme save` keeps a theme.
- There is a `collomia-light` theme, used without being asked for in a light
  terminal, and code colors suit terminals without 24-bit color.
- `home` and `end` move within a draft. A mark says when there is new output
  below. On exit, Collomia says how to carry on.
- `/security` shows what the session may read, write, run and reach.

### Security

- On macOS, a sandboxed command could move its workspace, or another folder it
  may write, out of the way and leave a link in its place. The next command
  could then write wherever the link pointed. The sandbox now refuses that, and
  on every platform a command does not start if the workspace has become a
  link.
- `search_files` no longer reads through a link that leads out of the workspace
  when reading is confined to it.

### Fixed

- On macOS, a program in the `collo --web` terminal could fail to exit after the
  tab was closed, if its last output was never read. That output is now read
  to the end. Collomia itself was not seen to hang.
- Asking for more delegated tasks than one call runs is refused with the limit.
  The extra ones used to be dropped without a word.
- A failed tool call is marked as failed for Claude, on Anthropic and Bedrock.
- Typing an argument in full, such as `/model save`, could choose a different
  one that contained the same letters.
- Several lines pasted at once scrolled the first of them out of the prompt.
- The `@` picker did not find files beyond the first 4,000.
- Tool arguments that were not valid JSON ended the turn. The model now gets
  the error and corrects them.
- `search_files` answered "no matches" for a pattern such as `**/*.go`, for
  files over 1 MiB, and for a folder named `build` that was asked for by name.
- Cancelling did not stop the rest of a batch of tool calls.
- A session that ended partway through a batch of tool calls could not be
  continued.
- A file could not be written into a folder that did not exist yet outside the
  workspace, and allowing such a folder for the session had no effect.
- Sandboxed builds failed on a new account whose cache folders did not exist.
- Servers that number every parallel tool call the same had their calls joined
  into one.
- `/agents verify <id>` quit Collomia.
- `/compact`, `/orchestrate verify`, `/orchestrate integrate` and the `/mcp`
  actions stopped the whole interface until they finished. The two
  `/orchestrate` commands could stop it for good, because they waited for an
  approval that could not be drawn. They now run in the background and esc
  cancels them.
- An approval that opened while you were typing took the next letters as its
  answer. They now go to your prompt until you pause.
- A cancelled turn could be reported as complete.
- An approval could stay on screen after its turn had ended.
- Typing `/mode` and Enter opened the model picker.
- The Session tab swallowed every `r` typed in the prompt.
- A prompt that starts with a path, such as `/var/log/app.log is growing`, was
  rejected as an unknown command and lost.
- Sending a prompt while scrolled up left the answer off screen.
- After "Switch model without re-verifying", the next provider chosen in the
  same run was written without being tried.
- Ctrl+V did nothing in setup's fields.
- Esc while a model was being verified closed setup.
- The starter configuration read an OpenRouter key from `OR_API_KEY`, and setup
  read it from `OPENROUTER_API_KEY`. Both now use the second; setup still
  accepts the first.
- A paste of more than ten lines into the prompt lost the rest.
- The full-screen transcript opened further from the chosen message the more
  messages there were.
- Control sequences printed by a command or the model reached the terminal.
  The approval dialog now spells out hidden characters.
- **Commands that ran without asking and should not have.** Some spellings of
  a flag that writes or runs something were missed: `sort -ro out in`,
  `sort --outp=out in`, `sed --in-pl`, `tree -ao`, `git diff --outp`,
  `fd -Hx rm`, `ag --pager`, `rg --hostname-bin`, `go list -toolexec`. So were
  wildcards that match a file named like a flag (`sort *`), `uniq *` (its
  second operand is overwritten), `printf -v PATH`, awk's `ARGV`, a bare `cd`,
  and `launchctl print`. The command sandbox, on by default, already kept
  their writes inside the workspace.

### Upgrade notes

- To be asked about every command, also the ones that only read, set
  `"permissions": {"read_only_commands": "prompt"}`.
- A few commands that ran without asking now ask, such as `sort *`. Writing
  `sort ./*` avoids it.
- Dragging now selects in Collomia. To give the mouse back to the terminal,
  press `alt+m`, or set `"options": {"mouse": false}`.
- In a terminal with a light background and no theme configured, Collomia
  starts with `collomia-light`. To keep the dark one, set
  `"options": {"theme": "collomia"}`.
- With text in the prompt, `ctrl+c` asks for a second press before it quits,
  and `home` and `end` move within the text. `ctrl+home` and `ctrl+end` always
  scroll.
- Tools with nothing to act on are not described to the model until they have
  something. To have one described from the start, name it in an agent
  profile's `tools`.

## v0.8.0

This release makes Work a general-purpose agent for the machine it runs on,
not only for the folder it was started in. It is the fourth wave of the
[autonomy plan](docs/AUTONOMY_PLAN.md).

- Work reads outside its folder without asking, except credential stores.
- Work writes outside its folder after asking, once per folder.
- A step that needs your password runs in your own terminal.
- A command that outlives its timeout keeps running in the background.
- A read-only delegate can run commands that only read.
- Every message tells the model the date and what the session may do.

**Two defaults are looser than in v0.7.0.** Work reads outside its workspace,
and read-only delegates run read-only commands. The upgrade notes below say
how to turn each back. The `hardened` preset keeps Work in its folder.

**Known limitation.** Work writes a file outside its workspace only into a
folder that already exists. A write into a missing folder fails with
"no such file or directory"; create the folder first.

### Changed

- **Work reads outside its folder without asking.** System administration
  reads `/etc` and logs, and data work pulls from `~/Downloads`. In the Work
  task profile, `read_file`, `list_files`, `search_files`, `view_image` and
  `validate_artifact` now take any path, and a shell command that only prints
  may name one: `cat /etc/hosts`, `ls ~/Downloads`,
  `grep -rn error /var/log/app`.
  - A credential store still asks: an SSH key, a cloud token file, a `.env`.
    A search started outside the workspace skips those files and says how
    many.
  - A command that prints file contents still asks when pointed at a folder
    that holds a credential store, such as `grep -r token ~`. `ls ~` does
    not.
  - Developer is unchanged.
  - It follows `sandbox_allow_read_outside_workspace`: with that `false`,
    Work stays in its folder.
  - `"permissions": {"work_reach": "workspace"}` turns it off; the `hardened`
    preset does.
- **Read-only delegates can run commands that only read.** A delegated
  investigation used to have the file tools and nothing else. It can now
  call `run_command` for what the shell analysis marks read-only: `ls`,
  `cat`, `grep`, `find`, `wc`, `git log` and the like.
  - Anything else is refused without a prompt, with the reason.
  - Your settings apply as they do to the primary agent:
    `read_only_commands: "prompt"` asks, and `deny` rules, the `allowlist`
    posture and credential protection all hold.
  - A delegate started from a Work session that reads outside its folder
    does too.
  - An Orchestrated Goal worker and `/plan` are unchanged: neither runs
    commands.
  - Not on Windows, where no command is classified read-only.
  - An agent profile with a `tools` list gets `run_command` only if the list
    names it.
- **Work can write outside its folder, asking once per folder.** A file tool
  given a path outside the workspace used to fail. In Work it now asks, in
  every autonomy mode, and the dialog's `G` answer allows that folder for the
  session, for the file tools and for sandboxed commands.
  - The home directory itself, a filesystem root and a folder holding a
    credential store are never offered; those writes are approved one at a
    time.
  - `/security` lists the folders a session may write.
  - The folder must already exist. A file tool does not create a missing
    folder outside the workspace, as it does inside it.
- **Work keeps scratch files out of your folder.** A Work session gets
  `~/.collomia/scratch/<session>` for helper scripts and intermediate files,
  in place of `.collomia-tmp/` in the workspace. It is removed at the end of
  the session if empty, and otherwise once nothing in it has been written for
  30 days.
- **A command that outlives its timeout keeps running.** `run_command` used
  to kill a command at its timeout, which left its effects unknown. It now
  hands the command to the background-process tools and tells the model it
  has not finished, with the id for `process_output` and `stop_process`.
  - It shows in `/ps`, and ends with the session like any background process.
  - A test run in that state is not reported as passed.
  - Commands run with `pty: true`, and every command under
    `options.completion: "strict"`, are still terminated at the timeout.
- **Work offers fewer tools.** The Git wrappers, the language-server tools,
  `detect_verification` and `search_symbols` are left out of Work: 12 fewer
  tool definitions in every request. `git status` through `run_command` still
  works. An agent profile that names one of them in `tools` keeps it.

### Added

- **Each message tells the model the date and what it may do.** A short
  block travels with every message you send: the date and time, the folder,
  the platform and shell, the autonomy level, and whether commands are
  sandboxed. Models otherwise guess the year they were trained in. It is not
  shown in the transcript, it is saved with the session so a resumed
  conversation repeats it exactly, and it is left out under
  `options.completion: "strict"` and for delegated agents.
- **Steps that need your password can be handed to you.** A new tool,
  `run_in_user_terminal`, lets the model propose one command for you to run
  in your own terminal: `sudo`, an interactive sign-in. You see the exact
  command and approve it every time; it runs outside the sandbox as you;
  what you type goes to the program; and the model gets the output and exit
  status. Interactive sessions on macOS and Linux only.
- **`send_input` answers a background program's questions.** Start a process
  with `stdin: true` and the model can reply to "Proceed? [y/N]" with
  `send_input`. Standard input stays closed unless asked for.
- A session running on a machine reached over SSH tells the model so, with
  the host name, in the per-message context block.
- `collo work` starts the interactive session in the Work task profile in the
  current folder. It is `collo --mode work`.

### Fixed

- **A failed writer no longer takes its sibling down with it.** When one of
  two write-capable delegates failed while the other's Git worktree was
  being created, the healthy one could fail too, with
  `could not create directory of '.git/worktrees/…'`. In an Orchestrated
  Goal writer wave it was then reported as blocked because its "Git base
  commit moved". Removing a worktree now waits for one being created.
- A write-capable delegate whose worktree could not be created no longer
  leaves a `collomia/…` branch behind in your repository.
- `list_files` no longer fails because one folder beneath the one listed
  cannot be read. It skips that folder.

### Upgrade notes

- To keep Work reading only its own folder, set
  `"permissions": {"work_reach": "workspace"}`. That also turns off writing
  outside the folder and the scratch directory.
- To keep read-only delegates on the file tools alone, add `run_command` to
  the agent profile's `disabled_tools`, or leave it out of its `tools`. To be
  asked about each of their commands, set
  `"permissions": {"read_only_commands": "prompt"}`, which applies to the
  primary agent too.
- Under `options.completion: "strict"`, commands are still terminated at
  their timeout and the per-message context block is left out.
- A Work session that relied on `git_status`, `git_diff` or another
  repository tool should use `run_command`, switch to Developer with
  `/mode developer`, or name the tool in an agent profile.

## v0.7.0

This release makes Collomia faster and harder to get stuck: the model decides
when a turn is finished, and far fewer actions stop to ask. It is the first
three waves of the [autonomy plan](docs/AUTONOMY_PLAN.md).
- A turn ends when the model stops calling tools. The completion controller
  of earlier releases is now `options.completion: "strict"`.
- Commands that only read run without a prompt in every mode.
- In autopilot, the OS sandbox answers for commands that cannot be read, and
  the web tools are approved.
- Sandboxed commands can write the usual tool caches, and see your
  environment without what looks like a secret.
- The approval dialog can deny with guidance, run an edited command, and
  approve a whole MCP server.
- Status-bar badges are clickable controls.

**Six defaults are looser than in v0.6.0.** Completion, read-only commands,
unanalyzed commands and web tools in autopilot, tool caches, and the command
environment each have a setting or rule that restores the earlier behavior;
see the upgrade notes below. The `hardened` preset keeps the v0.6.0 values of
`read_only_commands`, `unanalyzed_commands`, `sandbox_tool_caches` and
`command_env`.

It also clears 19 advisories `govulncheck` had started reporting, by moving
to Go 1.26.12 and `golang.org/x/net` v0.64.0, and fixes menus and approval
buttons that overflowed a small terminal.

### Changed

- **A turn ends when the model stops calling tools.** The completion
  controller that held each answer and sent the model back to repair plan
  steps, file receipts and failed tool calls is no longer the default. It
  remains available as `options.completion: "strict"`, and an Orchestrated
  Goal still always uses it.
  - `trust` (the Work default) adds nothing to the turn.
  - `nudge` (the Developer default) adds at most one reminder, when source
    files changed, nothing ran afterwards, and the project has a build or test
    to run.
  - `--completion-policy` sets it for a run and `/completion` for a session.
- **Answers stream as they are written.** They were held until the controller
  accepted them.
- **A failed tool call is a tool result.** Failures, permission denials and
  hook blocks are no longer debts to be resolved through
  `update_plan.resolved_failures`.
- **A timed-out command no longer locks the session.** It returns "The outcome
  is unknown: check the current state before repeating this." and work
  continues. `/recovery acknowledge` is only needed under `strict`.
- **The plan is a task list.** Outside `strict`, a done step needs no evidence,
  steps need no dependency order, and a goal is optional.
- **In autopilot, the sandbox answers for commands that cannot be read.**
  `python3 -c "…"`, `bash -c "…"`, `$(…)` and `curl … | sh` always stopped
  for approval, even in autopilot, and failed outright in headless runs. They
  now run without a prompt when the OS sandbox will confine them.
  - A credential store or a publishing operation named anywhere in the
    command, and a destructive operation, still prompt. Credential names are
    now read out of inline Python, Node, Perl and Ruby code as well as shell
    payloads.
  - Nothing changes in `ask` or `workspace`, when the sandbox is off or
    unavailable, under the `allowlist` or `scoped` postures, or for
    `osascript`.
  - If the sandbox cannot be applied, the command is refused.
  - The sandbox confines writes. Unless you have turned off
    `sandbox_allow_network` and `sandbox_allow_read_outside_workspace`, such a
    command can still reach the network and read files outside the workspace,
    as any script run in autopilot already could.
  - `"permissions": {"unanalyzed_commands": "prompt"}` restores the prompt.
- **Sandboxed commands can write the usual tool caches.** On macOS and
  Linux the sandbox now admits `~/Library/Caches`, `~/.cache`, `~/.npm`, the
  Cargo registry and Git caches, and the Go build and module caches, so
  `go test`, `uv run` and `npm install` work without a per-tool cache
  variable.
  - Directories holding programs on `PATH` (`~/.cargo/bin`, `~/go/bin`,
    `~/.local/bin`) and configuration are not included.
  - The cost is that a sandboxed command could tamper with a cache a later
    build outside the sandbox uses.
  - `"permissions": {"sandbox_tool_caches": false}` turns it off; the
    `hardened` preset does. No change on Windows.
- **Commands that only read run without a prompt, in every mode.** `ls`,
  `grep`, `git status`, `git log | head` and the like no longer ask in `ask`
  and `workspace`, the way `read_file` never has.
  - The list is closed and conservative. A flag that writes or runs something
    (`find -exec`, `sed -i`, `git -c`), a path outside the workspace, a
    variable, a redirection to a file, or network use takes a command off it.
  - Nothing that prints the environment is on it, and `cat .env` still gets
    the credential prompt.
  - It is withheld while any rule asks or denies by `path`, since a path
    rule cannot see inside a shell command.
  - `"permissions": {"read_only_commands": "prompt"}` turns it off; the
    `hardened` preset does. Not on Windows.
- **The approval dialog can redirect a turn.** Two new answers:
  - `T` denies and sends what you type to the model as the result of the
    refused call, so it knows what to do instead of guessing why it was
    refused.
  - `E` lets you edit a proposed command and runs the edited one. It is
    still checked for catastrophic outcomes and `deny` rules, it records no
    lasting grant, and the model is told what actually ran.
- **Sandboxed commands see your environment, minus what looks like a
  secret.** `command_env` has a new value, `filtered`, and it replaces
  `minimal` as the default under a sandbox. Proxies, `AWS_PROFILE`,
  `KUBECONFIG`, `SSH_AUTH_SOCK`, `GOPATH` and virtualenvs now work as they
  do in your terminal.
  - Removed: variables whose names contain `KEY`, `TOKEN`, `SECRET`,
    `PASSWORD`, `CREDENTIAL`, `AUTH` and similar, URLs with a password in
    them, and every credential Collomia's own configuration uses, whatever
    its variable is called.
  - It is a filter by name, not a boundary: a secret under an unremarkable
    name passes, and `SSH_AUTH_SOCK` passes by design.
  - `"permissions": {"command_env": "minimal"}` restores the allowlist; the
    `hardened` preset keeps it.
- **One answer can approve every tool of an MCP server for the session.**
  The approval dialog's `G` answer for an MCP call now covers the whole
  server, so a server with nine tools asks once and not nine times. A rule
  for one of its tools still wins, and the dialog shows the one-line rule
  that makes the answer permanent.
- **Autopilot approves `web_search` and `web_fetch`.** They prompt in `ask`
  and `workspace` as before. A `{"action": "prompt", "tool": "web_fetch"}`
  rule restores the prompt in autopilot.
- **The prompt is under half the size.** Outside `strict` the system prompt is
  3 KB instead of 7 to 8 KB, and the `run_command` and `update_plan`
  descriptions no longer teach the evidence protocol.

### Added

- **Status-bar badges are controls.** With the mouse on, click the model or
  autonomy badge to change it, or `✿ ▾` for a menu of every session control:
  model, task mode, autonomy, reasoning effort, plan mode, completion, and
  mouse. Menu rows accept clicks and the wheel. `/controls` opens the same
  menu from the keyboard.
- **A one-line summary under each answer** says what the runtime observed:
  files changed, and whether a build or test passed, ran, failed or was not
  run afterwards. It is on the `turn.end` event's `text` for automation and is
  never sent to the model.
- **A `stop` hook can send a finished turn back to work.** Exit `2` with a
  reason, as for `tool_start`. One turn can be sent back at most three times.
- `collo eval run --completion-policy` records which policy a scorecard used.
  Scorecards that differ only in this can still be compared.

### Fixed

- **The Go baseline moves from 1.26.8 to 1.26.12, and `golang.org/x/net`
  from v0.59.0 to v0.64.0.** `govulncheck` had started reporting 19 reachable
  advisories in the Go standard library (mostly `net/http`) and
  `golang.org/x/net`, published since the scan last passed on `main` on
  2026-10-01. It now reports none.
  - `golang.org/x/crypto`, `sys`, `term`, `text` and `sync` move with it.
  - The newer `golang.org/x/sys` renames the Landlock ruleset fields and
    lengthens the struct; the Linux sandbox is updated to match, and its
    tests pass on a 6.15 kernel.
  - Building from source needs Go 1.26.12; `GOTOOLCHAIN=auto` fetches it.
- **Approval buttons no longer split across lines.** On a narrow terminal a
  button's key could end one row and its label start the next.
- **Menus fit the terminal.** A picker whose rows or hint were wider than the
  terminal wrapped, and one with more rows than the terminal had room for was
  drawn anyway. Either pushed the screen past its height and scrolled the
  header away. Lines are now cut to the box and the row count follows the
  space available, with "N more" shown for the rest.

### Upgrade notes

- To keep the previous behavior, set `"options": {"completion": "strict"}`.
- To keep sandboxed writes to the workspace and temporary directories only,
  set `"permissions": {"sandbox_tool_caches": false}`.
- To keep the previous command environment, set
  `"permissions": {"command_env": "minimal"}`. Under the new default,
  commands that relied on a variable being absent now see it, and a secret
  kept under a name the filter does not recognize reaches commands.
- To be asked about read-only commands as before, set
  `"permissions": {"read_only_commands": "prompt"}`.
- To keep the approval prompt for unanalyzed commands in autopilot, set
  `"permissions": {"unanalyzed_commands": "prompt"}`. The `hardened` preset
  already does.
- To be asked before the web tools in autopilot, add the rules
  `{"action": "prompt", "tool": "web_search"}` and
  `{"action": "prompt", "tool": "web_fetch"}` to `permissions.rules`.
- A `stop` hook that exits `2` used to be reported as a failed hook and
  ignored. It now continues the turn with the hook's output as feedback.
- Headless consumers: outside `strict`, `run.result.outcome` is no longer
  `blocked` or `needs_verification` for a turn the model ended itself, and
  `text.delta` events for the answer now precede that response's `usage` event.

## v0.6.0

This release makes provider and model configuration something you do inside
Collomia rather than in a JSON file.
- Setup shows and asks for token limits and reasoning effort.
- `/providers` manages providers and models inside a session, with changes
  applied live.
- Limits and effort are per model, and `/effort` changes effort for a session.
- Claude keeps and shows its reasoning across tool calls.
- Thinking survives reopening a session.
- MCP protocol 2026-07-28 is supported.

It also fixes re-running setup silently deleting hand-set provider settings,
and `/model` running a model with another model's limits.

### Added

- **Setup shows both token limits and lets you change them.** After
  verification, a Token limits screen shows the context window and max output
  with where each came from. You can accept either or type your own; typed
  values are labelled `configured`, and thousands separators are accepted.
  - When nothing established a value, the field opens empty and focused rather
    than 32768/8192 being written silently. A blank answer accepts the stated
    assumption, which stays labelled "assumed".
  - Pairs the loader would refuse are refused on the screen, in the same words.
  - Re-running setup on the same model opens on the file's values, with the
    detected ones beside them. A different model starts from its own detected
    limits.
  - `l` on the confirmation returns to the screen.
- **More limits are discovered.**
  - Anthropic's model catalog (`max_input_tokens` and `max_tokens`).
  - vLLM's `max_model_len`, with LoRA adapters inheriting their base model's
    window.
  - For Ollama, the context the loaded model is actually serving (`/api/ps`),
    which setup prefers over the trained maximum. When the runtime serves less
    than the model supports, the screen says so and names
    `OLLAMA_CONTEXT_LENGTH`.
  - The built-in table now covers gpt-oss, Llama 4, and Gemini.

- **Per-model settings.** A provider's `models` map holds `max_tokens`,
  `context_window`, `reasoning`, and `pricing` for individual models, each
  overriding the provider-level field for that model only.
  - They apply at startup, with `--model`, on `/model`, and when an agent
    profile selects a model. An agent profile's reasoning still wins.
  - Setup maintains them. Changing a provider's model moves the old model's
    limits into its own entry, so `/model` back to it keeps them.
  - `collo doctor` lists models with their own settings, and
    `collo config validate` checks every entry.
  - Existing files load unchanged.

- **Claude keeps its reasoning across tool calls, and shows it.** This applies
  on the Anthropic, Azure Foundry-Claude, and Bedrock-Claude routes.
  - Each response's signed thinking blocks are replayed verbatim to the
    endpoint or region that issued them, in their original order around the
    text and tool calls, so the model continues its reasoning after each tool
    call instead of starting again.
  - Claude models that think by default are asked for summarized display, so
    their thinking is visible. Before this, Claude 5.x showed none.
  - While such a provider is selected, the live plan is recorded into the
    conversation once per change, because Anthropic rejects replayed thinking
    if anything before it changed. Compaction drops replayed thinking, and
    recorded plan snapshots are hidden from the transcript, prompt history,
    and rewind labels.
  - Safety net: a refused replay or display request is retried without it,
    warns once, and is not attempted again for the session, so the worst case
    is the previous behavior.
  - Verified live on Bedrock with `us.anthropic.claude-opus-5-5`, with and
    without an active plan. Other providers are unchanged.
- **Thinking survives reopening a session.** Each response's readable thinking
  is kept with the answer it preceded (64 KiB per response), so a resumed or
  reopened session shows it collapsed above that answer. Kept thinking is
  display text only and is never sent back to a provider.
  - The synchronous fallbacks extract thinking too: OpenAI-compatible
    `reasoning_content`/`reasoning`, Anthropic `thinking` blocks, Responses
    reasoning summaries, and Bedrock `reasoningContent`.
  - Sessions no longer store thinking as one record per streamed chunk.
  - `/models` now reports reasoning effort, readable summaries, and continuity
    between requests as separate capabilities. Continuity is unsupported on
    every adapter today.
- **A menu for each configured provider in `/providers`.** It offers these
  actions:
  - Re-verify.
  - Make default.
  - Switch model without re-verifying.
  - Add a verified model as its own entry, without changing the provider's
    model.
  - Edit the connection (with re-verification, keeping settings).
  - Edit temperature and headers (credential-looking values are never shown).
  - Rename (a stored key moves with it).
  - Remove (refused for the default and the active provider).

  After a provider rejects `max_tokens` and states its ceiling, the session
  offers to save it with `/providers save-ceiling`. `collo setup --provider`
  keeps its direct re-verification.
- **`/providers` runs setup inside a session.** Add a provider, or change one's
  model, limits, or effort, without leaving the conversation (alias `/setup`,
  or `/providers <name>`).
  - The change is saved to your user configuration and applied from the next
    turn, without a restart.
  - Only providers and defaults are reloaded; permissions and other settings
    are untouched.
  - The session says whether it switched, kept another model, or was
    overridden by a project configuration.
  - It is unavailable while a turn is running, and ctrl+c closes the flow, not
    Collomia.
- **Reasoning effort in setup and in the session.**
  - After the token limits, setup offers the efforts the chosen model accepts.
    The levels come from Anthropic's catalog, Ollama's advertised thinking
    levels, or a published OpenAI/Anthropic/gpt-oss table.
  - A chosen level is checked with one request, and a refusal is shown rather
    than saved. The choice is written to that model's own entry.
  - "Model default" writes nothing, and a model without effort control is not
    asked. `e` on the confirmation returns to the screen.
  - `/effort [level|default|reset]` shows the effective effort, which setting
    decided it, and the accepted levels, or changes it for the rest of the
    session. It outranks configuration and agent profiles until
    `/effort reset` and is never saved.
  - The effort vocabulary adds `none` and `minimal`, matching OpenAI's
    current values.

### Fixed

- **`/model` no longer runs a model with another model's limits.** Switching
  models within a provider kept the context window and output cap written for
  the provider's own model, so a small model could inherit a million-token
  window and never compact.
  - A model without its own limits now uses what the endpoint's catalog
    reported for it, then its published limits.
  - The inherited value is used only when nothing is known about the model.
  - The `/model` picker now reports each model's own window.
- **Re-running setup no longer deletes provider settings it never asked
  about.**
  - Reconfiguring a provider used to rewrite its whole entry, silently dropping
    `headers`, `temperature`, `reasoning`, `pricing`, timeouts, and unknown
    keys. It also replaced a `${VAR}` reference in `base_url` with its expanded
    value.
  - Setup now updates only the fields it verifies, keeps everything else, and
    names the kept settings on the confirmation.
  - A name that now points at a different endpoint is still replaced whole, so
    headers that may carry a gateway credential never follow it to a new host.
    The confirmation names what is dropped.

### Changed

- **MCP protocol 2026-07-28.** The MCP Go SDK moves from v1.6.1 to v1.8.0 and
  now offers protocol 2026-07-28, negotiating down to 2025-11-25 and earlier
  for servers that do not support it.
  - Elicitation works both ways: as the new input round trip, where a tool
    returns its questions and is called again with the answers, and as the
    mid-call request older servers still send.
  - When a server asks for several inputs at once, the questions of one
    request are asked together rather than interleaved.
  - `/mcp ping` no longer marks a current server failed because the revision
    removed `ping`: an answer of "method not found" proves the server is
    responding.
  - Verified against the configured `time` (2025-03-26) and `proteoscope`
    (2025-11-25) servers. See [MCP protocol](docs/MCP_PROTOCOL.md).
- **The Go baseline moves from 1.26.6 to 1.26.8, with a dependency refresh.**
  `govulncheck` reported no reachable findings before or after; the refresh
  clears 17 unreachable advisories in `golang.org/x/crypto` and
  `golang.org/x/net` (one remaining `x/crypto` advisory has no upstream fix).
  Updated direct dependencies include the AWS and Azure SDKs, chroma, and the
  terminal width libraries. CI and release builds consume the version from
  `go.mod`.

### Release process

- The release workflow rejects a tag whose source commit lacks a verified
  GitHub signature before qualification begins, and the
  [release guide](docs/RELEASING.md) requires that check before tagging. The
  published v0.5.1 release is unchanged.

## v0.5.1

The v0.5.0 tag failed Windows release qualification and was never published.
v0.5.1 is the first published 0.5 release: it contains everything listed under
v0.5.0 below plus these fixes.

### Fixed

- **Unix PTY commands no longer lose their final output.** The terminal master
  was closed after the command exited but before the output reader finished,
  discarding unread bytes. Output is now drained before close; if a descendant
  keeps the terminal open, the drain is limited to five seconds, remains
  cancellable, and reports incomplete output rather than presenting the
  captured prefix as the full result.
- **Windows sandbox grants no longer overwrite each other.** Concurrent
  AppContainer shims read, merged, and wrote ACLs on shared SDK and temp
  directories without coordination, so one workspace's grant could erase
  another's. A per-user named mutex now serializes only the ACL update;
  commands still run concurrently, and a 30-second lock wait fails closed. See
  [Security](docs/SECURITY.md).

### Release process

- PR, main, and release workflows share one composite qualification action,
  so release builds inherit CI's test timeouts, serialized Windows race-test
  packages, and fuzz smoke settings.

## v0.5.0

### Added

- Live, collapsible thinking summaries for reasoning events emitted by provider
  adapters. Provider-side enablement and reasoning display in reopened sessions
  remain separate follow-up work.
- Retained task notes, original-request previews and session evidence retrieval
  across compaction/resume. See [Task context](docs/TASK_CONTEXT.md).
- Durable Standard completion obligations, bounded workspace checkpoints and
  `/recovery` inspection/reconciliation. Interrupted actions require inspection;
  external effects cannot be rolled back or automatically replayed. See
  [Recovery](docs/RECOVERY.md).
- Opt-in `collo eval` with 12 balanced coding/Work tasks, contained workspaces,
  budgets, traces, independent checks, human review and matched comparisons.
  An initial 24-trial baseline is recorded separately from prose-quality review.
  See [Quality evaluations](docs/QUALITY_EVALUATIONS.md).
- Task-specific `run_command.verification` in Standard Developer and Work.
  Supported plain project builds automatically capture input scope when explicit
  verification metadata is absent. Explicit scopes remain authoritative, and
  passing checks certify only their recorded scope. See [Completion](docs/COMPLETION.md).
- General-purpose local PNG/JPEG/GIF inspection with `view_image`, and bounded
  XLSX/Open XML structural validation. Pixel delivery depends on model support;
  structural checks do not prove calculation or visual correctness.
- Separate total-turn and no-progress limits, `--max-turns`, `--max-no-progress`
  and live `/limits` controls. Standard execution defaults to 256 total turns.

### Fixed

- Standard completion distinguishes requested deliverables from disposable
  helpers, accepts scoped project evidence, and preserves receipts across
  unrelated edits. Final bytes, target identity and input freshness remain
  checked. HTML/source validation checks text rather than claiming execution.
- Verification-only gaps report “Verification incomplete”; final success text
  is held until accepted. Diagnostics identify uncovered paths and narrower
  receipts, and routine verification details are collapsed in the TUI.
- Observed ordinary native shell exits allow diagnosis and repair without manual
  recovery acknowledgement. Actual failed work still needs resolution;
  interruptions and opaque external-tool failures retain uncertainty guards.
- Housekeeping errors and native input rejected before execution no longer
  create task-failure obligations. Malformed file replacements are rejected
  before mutation, including patch-batch preflight.
- Recovery uses exact operation arguments or supported alternative evidence.
  Verification guidance preserves working directories and environment context;
  non-signal exit statuses such as npm's 254 are classified correctly.
- Output/context limits allow up to two bounded continuations per turn; incomplete
  tool calls are discarded without execution. Persistent limits pause resumably.
  Empty completed responses receive bounded retries. Refused or failed responses
  cannot become successful completion, and incomplete compaction cannot replace
  conversation context.
- Native command execution inherits the caller's PATH through a non-login shell;
  executable discovery and Orchestrated Goal scheduling, wall accounting and
  explicit budget continuation are repaired.
- Partial plan updates preserve omitted steps. Terminal output stalls and UI
  teardown are bounded; real-PTY startup and resize regressions are covered.
  Context reporting distinguishes current input occupancy from cumulative usage.
- `read_file` pagination reaches beyond the first MiB with bounded pages,
  EOF/continuation metadata and guidance for oversized lines.
- Evaluation failure traces include classification/correlation metadata, and
  scorecards distinguish task passes from individual artifact checks.

### Documentation and acceptance

- Work remains general-purpose: no bundled reporting workflow or example-project
  initializer is required. Tools and user-installed skills support model-selected
  methods. The proposed prescriptive workflow was withdrawn.
- Updated usage, completion, recovery and evaluation guides, and consolidated
  current release status separately from historical candidate records.
- Standard Developer acceptance was verified through Kanban30 on September 6;
  Work acceptance was reported by the user on September 7. Orchestrated Goal's
  continuation follow-up passed manual testing through Kanban21. These results
  do not establish universal model/platform reliability; exact-tag release CI
  remains required. See the [improvement plan](docs/IMPROVEMENT_PLAN.md).

## v0.4.1

### Fixed

- **The minimum Go toolchain now includes the current standard-library
  security fixes.** The build baseline moves from Go 1.26.5 to Go 1.26.6,
  resolving six reachable `govulncheck` findings in `net/url`, `crypto/tls`,
  `net/http`, `encoding/xml`, and `encoding/asn1`. CI and release builds both
  consume the version from `go.mod`, so the quality gate and shipped binaries
  now use the corrected standard library.

- **Windows AppContainer commands can execute junction-backed toolchains.**
  GitHub Actions exposes Go on a `C:` directory junction whose bytes live on
  `D:`. The sandbox correctly granted the resolved SDK target but left the
  child `PATH` on the inaccessible alias, so `cmd.exe` reported that `go` did
  not exist and every command-backed evaluation failed downstream. The
  AppContainer shim now resolves absolute `PATH` entries before launch, making
  executable lookup use the same spelling as the existing read-only ACL
  without granting any additional root.

- **Work completion notices now name the artifact that is actually still
  outstanding.** A transcript changed an analysis script and a Markdown
  report, successfully validated the report, then received only the generic
  warning that "one or more artifacts" still needed evidence. Because the
  notice hid the remaining script path, the model revalidated the already
  accepted report and spent both interventions before a validation note closed
  the gap. Work notices now list a bounded, deterministic set of
  workspace-relative paths still in the dirty ledger, explicitly omit paths
  with current accepted receipts, and preserve a separate fail-closed warning
  when a mutating tool did not report paths.

- **Developer and Work completion recovery no longer loops on web-result
  provenance IDs.** A real Developer transcript copied an opaque
  `COLLOMIA_EXTERNAL_WEB_DATA` marker into `recovery_tool_call_id` instead of
  the successful `web_fetch` call's provider-envelope ID. The completion
  notice now lists bounded, exact successful current-turn receipt candidates,
  distinguishes those IDs from identifiers printed inside tool output, and
  points a mistaken marker back to the actual successful call. Changing one
  invalid guessed ID into another no longer resets the two-intervention bound;
  the allowance renews only when the number of real completion gaps reaches a
  new low. A metadata-only correction still releases the already-generated
  answer without another provider call.

## v0.4.0

### Added

- **Work mode makes non-software outcomes first-class.** `--mode work` and
  `/mode work` select a persisted task profile for direct Q&A, research,
  analysis, automation, knowledge retrieval, document/data artifacts, and
  governed external actions in ordinary non-Git folders. Developer remains the
  default, and switching profiles changes neither provider nor permissions.
  Work matches evidence to the result instead of demanding a development test:
  the new `validate_artifact` tool emits a typed path- and SHA-256-bound receipt
  for bounded text, Markdown, JSON, CSV/TSV, DOCX, PPTX, PDF, and binary
  structure/content checks; calculations, sources, external receipts/read-back,
  and an explicitly model-authored `validation_note` cover other outcomes.
  Structural validation does not claim factual correctness or visual polish.
  The initial profile uses Standard execution and refuses Orchestrated Goal and
  write-capable delegation while their state/isolation contracts remain
  Git-backed. See [the Work contract](docs/WORK_MODE.md).

- **`/orchestrate done` ends a goal that has finished.** A terminal graph stays
  attached so it remains inspectable, which also means it keeps owning the
  session until something releases it. Until now the only command that did so
  was `/orchestrate cancel`, which on a terminal graph had always archived
  rather than cancelled — so finishing successfully and abandoning work in
  flight shared one word, and the word was the wrong one. `/orchestrate done`
  (also spelled `release`) returns the session to Standard mode and deletes
  nothing: the transcript, evidence, and graph snapshots stay in the session
  log.

  Mostly you will not type it. A graph that finished with nothing left to run —
  `done`, or one you cancelled — is released by your next ordinary prompt,
  which then runs. `/orchestrate cancel` on a terminal graph still releases it,
  so nothing that worked before stops working.

  Release is narrower than cancellation on purpose. It refuses a running graph
  (`/orchestrate pause` or `/orchestrate cancel`), refuses one stopped at
  `awaiting_review` or `awaiting_verification` because each is holding a
  decision that is yours to make, and still refuses any graph that is the only
  record of a worktree nobody has reconciled.

### Fixed

- **Work no longer reports a completed answer as blocked because an abandoned
  tool call used a different recovery mechanism.** Failed calls now carry
  controller-visible IDs, and `update_plan.resolved_failures` binds a retry or
  alternative to its exact successful tool-call receipt while retaining
  distinct unnecessary-skipped and genuinely-blocked dispositions. The
  controller no longer guesses cross-tool recovery from permission-risk
  labels, counts interventions against unchanged gaps, and reuses an answer
  intercepted solely for metadata repair instead of paying the provider to
  repeat it. Sandboxed `uv` failures now receive the concrete
  `UV_CACHE_DIR="$PWD/.uv-cache"` recovery form, and file-tool errors explain
  why command access to `/tmp` does not grant `edit_file` access there.

- **Standard mode no longer burns its remediation attempts guessing why a
  passing check did not count.** Once the completion controller has named a
  verification gap, an ineligible heredoc, shell compound, or unrecognized
  check explains the exact reason in its tool result and points to detected
  direct verifiers or a fresh `verification_note`. A recognized verifier emits
  a positive receipt for the current tracked-write state. If verification is
  the only remaining gap after both bounded interventions, the result is now
  `needs_verification` instead of the false claim `blocked`.
- **Productive Standard turns are no longer cut off at cycle 24.**
  `max_iterations` now measures consecutive provider cycles without novel
  progress in Standard mode, matching its Orchestrated Goal meaning. Repeated
  equivalent evidence still exhausts the lease, and a hard envelope at twice
  the configured value bounds continuous write churn.

- **A finished run could report itself as blocked.** The completion
  controller's notice offered one way to record an unfinished step — mark it
  `blocked` — and any blocked step ends the turn as blocked. A run that built
  and verified its deliverable therefore came back as a failure because the
  agent had abandoned a side attempt (a reference it turned out not to need, a
  tool call it replaced with a better one) and had only that word to record it
  with. The notice and the system prompt now distinguish `skipped` — the action
  proved unnecessary or was accomplished another way — from `blocked`, which is
  for work that genuinely cannot be completed, and say that blocked ends the
  turn.
- **A skill's own reference files could not be read.** `load_skill` tells the
  model that a skill's references are read with `read_file` and lists their
  paths, but the read was denied for being outside the workspace. An active
  skill's directory is now readable by `read_file`, `list_files`, and
  `search_files` regardless of `allow_outside_workspace`. Reads only: writes
  still resolve against the workspace, so no tool can modify a skill bundle;
  symlinks are contained against the resolved path; and disabled or
  untrusted-project skills are excluded, so the project-trust quarantine is
  unchanged.
- **Orchestrated Goal could not verify a Node project that had no
  `package.json`.** `node` was missing from the verification recognizer, so
  `node --test` and `node tests/smoke.js` were not accepted as proof — while
  the proposal contract requires the first mutating node to create a focused
  test exactly when a project has no test surface. A node could therefore be
  required to write a test and then refused every way of running it, blocking
  with its own passing suite recorded in evidence. Node's entry points are now
  recognized, by entry point rather than by interpreter: `node --test` and a
  script in a conventional test location qualify, `node index.js` and
  `node -e "..."` do not.
- **A passing command the recognizer does not cover is no longer silent.**
  While a node is waiting on verification, a declined command's tool result now
  names it and gives either the project's detected verification commands or, if
  the project has no recognized manifest, what declaring a test entry point
  would achieve. The blocker names it too, instead of reporting that no
  verification exists directly beneath a check you watched pass.

### Changed

- Terminal Orchestrated Goal messages name the commands that apply to them. A
  completed graph pointed at `/new`, which ends the whole session, instead of
  the command that ends the goal; blocked and budget-exhausted graphs named no
  exit at all. They now name `/orchestrate status`, `retry`, `extend`, and the
  release as applicable.

## v0.3.0

A minor rather than a patch release. Most of it is one new opt-in mode, but one
change reaches people who never touch that mode — see **Changed** first if you
are deciding whether to upgrade.

### Changed

- **Delegate integration is now authorized against the same resolved path the
  write tools are judged against.** This affects `/agents apply` and the
  delegate integration tool, not only the new mode. On a workspace reached
  through a symlink — which on macOS includes anything under `/tmp` or `/var`,
  and generally any symlinked checkout — a scoped `deny` rule written in the
  resolved form the configuration documents stopped `write_file` but did not
  match at integration. Publishing a delegate's candidate was therefore a way
  around a rule that had already been obeyed.

  If you have such a rule *and* a symlinked workspace, an integration that
  previously succeeded is now refused, and the refusal names the rule. That is
  the defect being fixed. On a workspace with no symlink in its path, nothing
  changes.
- The capability matrix reports Orchestrated Goal as two rows rather than one —
  end-to-end graphs with governed read fan-out as implemented, isolated-writer
  candidate waves as experimental. A consumer keying on the previous single row
  title will not find it.

### Added

- **Orchestrated Goal**, an opt-in TUI-only execution mode in which the model
  proposes a bounded dependency graph and the runtime owns readiness, attempts,
  evidence freshness, recovery, budgets, and the terminal outcome. Standard mode
  remains the default and always will be; this is selected per session, never
  entered on your behalf.

  Two shapes, with different maturity:
  - *End-to-end graphs with governed read fan-out* — supported. At most two
    read-only workers run for independently ready nodes before the serial
    primary lane.
  - *Isolated-writer candidate waves* — still experimental. Writers work in
    separate Git worktrees, each candidate is verified in its own tree, and the
    run stops with your workspace unchanged until you publish a candidate
    yourself.

  New commands: `/orchestrate [goal | approve | status [node] | pause | resume |
  retry <node> | extend | integrate <node> | verify | waive <reason> |
  reconcile | discard <node> [confirm] | cancel]`.
- `/restore integration [<id> [keep]]` — inspect an integration that never
  recorded an outcome, put the prior bytes back, or record that you are keeping
  the workspace as it stands.
- **Evidence-gated goal completion** in Standard mode: a tool-free response is
  checked against the active plan, terminal-step evidence, successful
  conventional verification after tracked writes, and unresolved tool failures.
- Guidance on when to reach for Orchestrated Goal and when not to, in the user
  guide. Every case it names cites the evaluation that measured it.
- First launch continues into a verified session rather than ending at setup.

### Fixed

Most of these are ways a run could have told you something untrue about its own
result. They are listed because a completion message is the thing people act on.

- A graph that had integrated a candidate could not be reopened after a
  restart: two evidence statuses were missing from the snapshot validator, so
  resuming or archiving such a session reported it as structurally false. Any
  session left in that state can now be read again with no action from you.
- A completed graph no longer claims every required node passed its acceptance
  gates when that is not what happened. It now says so when a revision retired
  an unfinished node, when nodes finished on your written waiver rather than
  machine-observed verification, and when an earlier node's passing checks were
  superseded by later work that changed the workspace.
- A candidate wave that could not take every approved node reports which ones it
  never started, says they are waiting on your review rather than blocked, and
  warns that releasing the graph would abandon them. It previously reported
  itself as finished.
- A node blocked by a failing candidate names the check that failed rather than
  reporting an exit code, and distinguishes a failed check from absent
  verification and from verification not bound to one settled state.
- A candidate rejected because the parent workspace or its Git base moved names
  which of the two changed, and says the candidate survived and where it is
  retained — it previously read as though the work had been lost.
- Integration refused because its retained worktree no longer exists says so,
  rather than reporting the wording used for a genuine path mismatch.
- An integration, combined verification, or waiver is refused while an earlier
  publication into the workspace never recorded an outcome, naming the
  checkpoint and both ways to resolve it.

### Notes

- Orchestrated Goal persists under graph schema 1 with additive fields only.
  Sessions written by earlier versions load unchanged.
- The isolated-writer wave runs the repository's detected verification set once
  per candidate worktree and again over the combined result — three rounds
  against one. It suits a change you would rather not have land if it turns out
  wrong, and suits work whose steps touch the same files badly. The user guide
  covers this.
