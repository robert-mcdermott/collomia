package tui

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/robert-mcdermott/collomia/internal/app"
	"github.com/robert-mcdermott/collomia/internal/session"
)

func (m *Model) slash(line string) (bool, tea.Cmd) {
	if m.busy && !busySlashAllowed(line) {
		m.addError(fmt.Errorf("%s is unavailable while the current turn is running", strings.Fields(line)[0]))
		return false, nil
	}
	parts := strings.Fields(line)
	command := strings.ToLower(parts[0])
	args := parts[1:]
	switch command {
	case "/quit", "/exit":
		return true, nil
	case "/review":
		if m.busy {
			m.addError(fmt.Errorf("wait for the current turn to finish first"))
			break
		}
		ref, instructions := "", ""
		if len(args) > 0 {
			ref = args[0]
			instructions = strings.Join(args[1:], " ")
		}
		return false, m.startTurn(app.ReviewPrompt(ref, instructions))
	case "/verify":
		if m.busy {
			m.addError(fmt.Errorf("wait for the current turn to finish first"))
			break
		}
		return false, m.startTurn(app.VerifyPrompt(strings.Join(args, " ")))
	case "/help":
		var lines []string
		for _, cmd := range slashCommands {
			label := cmd.name
			if cmd.args != "" {
				label += " " + cmd.args
			}
			lines = append(lines, fmt.Sprintf("%-26s %s", label, cmd.desc))
		}
		m.addPanel("Slash commands", strings.Join(lines, "\n")+"\n\nPress ctrl+t for the Session and Help tabs.")
	case "/status":
		m.addPanel("Status", m.runtime.Summary())
	case "/models":
		m.addPanel("Provider models", renderProviderStatuses(m.runtime.ConfiguredProviders()))
		runtime := m.runtime
		return false, func() tea.Msg {
			return providerStatusMsg{statuses: runtime.InspectProviders(context.Background())}
		}
	case "/model":
		if len(args) == 0 {
			m.openModelPicker()
			break
		}
		selection := strings.Join(args, " ")
		providerName, currentModel := m.runtime.Agent.Selection()
		model := selection
		if candidate, rest, ok := strings.Cut(selection, "/"); ok {
			if _, exists := m.runtime.Config.Providers[candidate]; exists {
				providerName = candidate
				model = rest
			}
		}
		if _, exists := m.runtime.Config.Providers[selection]; exists {
			providerName = selection
			model = ""
		}
		if err := m.runtime.Select(providerName, model); err != nil {
			m.addError(err)
			break
		}
		providerName, currentModel = m.runtime.Agent.Selection()
		m.addSystem(fmt.Sprintf("Switched to %s/%s", providerName, currentModel))
	case "/agent":
		if len(args) == 0 {
			m.openPrimaryAgentPicker()
			break
		}
		if len(args) != 1 {
			m.addError(fmt.Errorf("usage: /agent <name|default>"))
			break
		}
		if err := m.runtime.SelectAgent(args[0]); err != nil {
			m.addError(err)
			break
		}
		active := m.runtime.ActiveAgent
		if active == "" {
			active = "default"
		}
		providerName, model := m.runtime.Agent.Selection()
		m.addSystem(fmt.Sprintf("Primary agent switched to %s (%s/%s). Conversation and cumulative usage were preserved.", active, providerName, model))
	case "/providers", "/setup":
		return false, m.openProviderSetup(args)
	case "/effort":
		if len(args) == 0 {
			runtime := m.runtime
			return false, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				return effortStatusMsg{status: runtime.ResolveEffortSupport(ctx)}
			}
		}
		if len(args) != 1 {
			m.addError(fmt.Errorf("usage: /effort [level|default|reset]"))
			break
		}
		status, err := m.runtime.SetEffort(args[0])
		if err != nil {
			m.addError(err)
			break
		}
		m.addSystem(effortChangeMessage(status))
	case "/mode":
		if len(args) == 0 {
			m.addPanel("Task mode", fmt.Sprintf("Current: %s\n\nDeveloper — software and repository work; prefers code-aware tools and runs the project's build or tests after changes.\n\nWork — general-purpose tasks in any folder: analysis, research, documents, system administration. Git is optional.\n\n/completion shows who decides a turn is finished in each mode.", m.runtime.TaskMode))
			break
		}
		if len(args) != 1 {
			m.addError(fmt.Errorf("usage: /mode <developer|work>"))
			break
		}
		if err := m.runtime.SetTaskMode(args[0]); err != nil {
			m.addError(err)
			break
		}
		if m.runtime.TaskMode.String() == "work" {
			note := "Work mode enabled for general-purpose tasks. Git is optional."
			if m.runtime.ReadsAnywhere() {
				note += " Work reads files outside this folder without asking, except credential stores, and asks before writing outside it. File changes can be undone with /undo. /security shows what this session may read and write."
			} else {
				note += " Work is limited to this folder by your configuration. File changes can be undone with /undo."
			}
			m.addSystem(note)
		} else {
			m.addSystem("Developer mode enabled for software and repository work. Permissions are unchanged.")
		}
	case "/controls":
		return false, m.openControl(controlMenu)
	case "/completion":
		if len(args) == 0 {
			setting, effective := m.runtime.Completion()
			m.addPanel("Completion", fmt.Sprintf("Setting: %s · next turn uses: %s\n\ntrust — the turn ends when the model stops calling tools. A one-line summary under the answer says what changed and whether anything checked it.\n\nnudge — the same, with one reminder per turn when source files changed and nothing ran afterwards.\n\nstrict — the answer is held until plan steps, file receipts, and failed tool calls are all accounted for.\n\nauto — nudge in Developer mode, trust in Work mode.\n\nAn Orchestrated Goal always runs strict. /completion <value> changes this session; options.completion sets the default.", setting, effective))
			break
		}
		if len(args) != 1 {
			m.addError(fmt.Errorf("usage: /completion <trust|nudge|strict|auto>"))
			break
		}
		if err := m.runtime.SetCompletion(args[0]); err != nil {
			m.addError(err)
			break
		}
		_, effective := m.runtime.Completion()
		m.addSystem(fmt.Sprintf("Completion set to %s; the next turn uses %s. Permissions are unchanged.", strings.ToLower(args[0]), effective))
	case "/recovery":
		if len(args) == 0 {
			status, err := m.runtime.RecoveryStatus()
			if err != nil {
				m.addError(err)
			} else {
				m.addPanel("Recovery", status)
			}
			break
		}
		if m.busy || len(args) < 2 || (args[0] != "acknowledge" && args[0] != "keep") {
			m.addSystem("Use /recovery, /recovery acknowledge REASON, or /recovery keep REASON between turns. Reconciliation keeps current files and discards earlier workspace checkpoints; completion obligations remain.")
			break
		}
		if err := m.runtime.ReconcileRecovery(args[0] == "acknowledge", strings.Join(args[1:], " ")); err != nil {
			m.addError(err)
		} else {
			m.addSystem("Recovery inspection recorded. Current files kept; prior workspace checkpoint history discarded. Completion obligations still require fresh evidence. No action was replayed.")
		}
	case "/context":
		if len(args) > 0 {
			if len(args) != 1 || (args[0] == "clear" && m.busy) {
				m.addSystem("Use /context [task|clear]; clear is available between turns.")
				break
			}
			if m.runtime.Context == nil || m.runtime.Session == nil {
				m.addSystem("Session task context is unavailable.")
				break
			}
			switch args[0] {
			case "task":
				m.addPanel("Task context", m.runtime.Context.Pinned())
			case "clear":
				current := m.runtime.Session.TaskContext()
				if _, err := m.runtime.Session.ReplaceTaskContext(current.Revision, session.TaskContext{}); err != nil {
					m.addSystem(err.Error())
				} else {
					m.addSystem("Working notes cleared. Original user requests and session history are retained.")
				}
			default:
				m.addSystem("Usage: /context [task|clear]")
			}
			break
		}
		usage := m.runtime.Agent.Usage()
		estimate, window := m.runtime.Agent.ContextEstimate()
		// "unknown" is not a neutral report. A zero window makes automatic
		// compaction unreachable for the whole session, so the number nobody
		// configured is the reason a long session will end at a provider
		// context-length error instead of compacting — and the panel that
		// exists to explain the context window is where that has to be said.
		windowText := "unknown — context_window is not set for this provider, so automatic compaction is disabled; set it and /compact until then"
		if window > 0 {
			windowText = fmt.Sprintf("%d", window)
		}
		cacheLine := ""
		if summary := cacheSummary(usage, m.runtime.Agent.Capabilities()); summary != "" {
			cacheLine = "\nPrompt cache: " + summary
		}
		if summary := cacheLifetimeSummary(m.runtime.Agent.CacheGaps()); summary != "" {
			cacheLine += "\nCache lifetime: " + summary
		}
		reasoning := ""
		if usage.ReasoningTokens > 0 {
			reasoning = fmt.Sprintf(" (%d reasoning)", usage.ReasoningTokens)
		}
		cost := "\nEstimated cost: unavailable (configure provider pricing to enable it)"
		if usage.CostAvailable {
			cost = fmt.Sprintf("\nEstimated cost: $%.6f (from user-configured pricing)", usage.CostUSD)
		}
		graphBudget := ""
		if phase, used, limit, ok := m.runtime.OrchestratedGoalTokenBudget(); ok {
			graphBudget = fmt.Sprintf("\nOrchestrated Goal cumulative budget (%s): %d/%d tokens used across all provider calls; %d remain", phase, used, limit, max(0, limit-used))
		}
		sessionID := ""
		if m.runtime.Session != nil {
			sessionID = "\nSession: " + m.runtime.Session.Meta.ID
		}
		breakdown := m.runtime.Agent.ContextBreakdown()
		inspector := fmt.Sprintf("\n\nWhat the model sees each request (≈4 chars/token):\n  base system prompt ~%s tokens\n  project instructions ~%s tokens\n  pinned plan/state  ~%s tokens\n  skills summary     ~%s tokens\n  tool results       ~%s tokens across %d messages",
			formatTokens(breakdown.SystemPromptChars/4), formatTokens(breakdown.InstructionsChars/4), formatTokens(breakdown.PinnedStateChars/4), formatTokens(breakdown.SkillsSummaryChars/4), formatTokens(breakdown.ToolResultChars/4), breakdown.MessagesByRole["tool"])
		inspector += fmt.Sprintf("\n  conversation       %d user / %d assistant messages", breakdown.MessagesByRole["user"], breakdown.MessagesByRole["assistant"])
		if breakdown.Summaries > 0 {
			inspector += fmt.Sprintf("\n  compaction         %d summary block(s) replacing older history", breakdown.Summaries)
		} else {
			inspector += "\n  compaction         no summary blocks in the current conversation"
		}
		if breakdown.ArtifactCount > 0 {
			inspector += fmt.Sprintf("\n  retained results   %d artifact(s), %s on disk and outside the prompt", breakdown.ArtifactCount, formatByteCount(breakdown.ArtifactBytes))
		}
		if breakdown.ImageCount > 0 {
			inspector += fmt.Sprintf("\n  images             %d typed attachment(s); pre-usage estimate reserves ~1K tokens each", breakdown.ImageCount)
		}
		inspector += "\n\nctx estimates the current input prompt, not cumulative token spending or live reasoning output. Standard automatic compaction normally starts above 80% of the configured context window when enough history can be reclaimed. Orchestrated Goal can also compact at a node boundary or under aggregate token-budget pressure. Model prose claiming compaction is not a runtime event. /compact requests summarization; the full transcript survives in the session log."
		m.addPanel("Context & usage", fmt.Sprintf("Provider usage this session: %d input / %d output%s tokens%s%s%s\nEstimated current prompt for one request: ~%d tokens of %s\nMessages: %d%s%s", usage.InputTokens, usage.OutputTokens, reasoning, cacheLine, cost, graphBudget, estimate, windowText, m.runtime.Agent.MessageCount(), sessionID, inspector))
	case "/plan":
		enabled := !m.runtime.Agent.Plan()
		if len(args) > 0 {
			switch strings.ToLower(args[0]) {
			case "on", "true":
				enabled = true
			case "off", "false":
				enabled = false
			}
		}
		phase := m.runtime.OrchestratedGoalPhase()
		if phase == "proposal" && !enabled {
			status, err := m.runtime.CancelOrchestratedGoal(context.Background())
			if err != nil {
				m.addError(err)
				break
			}
			// `/plan off` is an explicit request for execution mode even when
			// the proposal began from an already-enabled ordinary plan mode.
			m.runtime.Agent.SetPlan(false)
			m.reloadActivities()
			m.addPanel("Orchestrated Goal proposal cancelled · execution mode restored", status)
			break
		}
		if phase != "" && phase != "proposal" {
			m.addError(fmt.Errorf("planning mode is separate from an attached Orchestrated Goal; inspect or cancel the graph instead"))
			break
		}
		m.runtime.Agent.SetPlan(enabled)
		if enabled {
			m.addSystem("Planning mode enabled. Only read-only discovery tools are exposed.")
		} else {
			m.addSystem("Planning mode disabled. Execution tools are available subject to permissions.")
		}
	case "/orchestrate":
		if len(args) == 0 || strings.EqualFold(args[0], "status") {
			nodeID := 0
			if len(args) > 0 {
				if len(args) > 2 {
					m.addError(fmt.Errorf("usage: /orchestrate status [node-id]"))
					break
				}
				if len(args) == 2 {
					var err error
					nodeID, err = strconv.Atoi(args[1])
					if err != nil || nodeID <= 0 {
						m.addError(fmt.Errorf("orchestrated goal node id must be a positive integer"))
						break
					}
				}
			}
			status, err := m.runtime.OrchestratedGoalStatus(nodeID)
			if err != nil {
				m.addError(err)
			} else {
				m.addPanel("Orchestrated Goal · experimental", status)
			}
			break
		}
		if len(args) == 1 && strings.EqualFold(args[0], "approve") {
			status, prompt, err := m.runtime.ApproveOrchestratedGoal(context.Background())
			if err != nil {
				m.addError(err)
				break
			}
			m.reloadActivities()
			m.addPanel("Orchestrated Goal approved · experimental", status)
			return false, m.startTurn(prompt)
		}
		if len(args) == 1 && strings.EqualFold(args[0], "pause") {
			status, err := m.runtime.PauseOrchestratedGoal(context.Background())
			if err != nil {
				m.addError(err)
				break
			}
			m.reloadActivities()
			m.addPanel("Orchestrated Goal pause requested · experimental", status)
			break
		}
		if len(args) == 1 && strings.EqualFold(args[0], "resume") {
			status, prompt, runnable, err := m.runtime.ResumeOrchestratedGoal(context.Background())
			if err != nil {
				m.addError(err)
				break
			}
			m.reloadActivities()
			m.addPanel("Orchestrated Goal resumed · experimental", status)
			if runnable {
				return false, m.startTurn(prompt)
			}
			break
		}
		if len(args) == 1 && strings.EqualFold(args[0], "extend") {
			status, prompt, runnable, err := m.runtime.ExtendOrchestratedGoal(context.Background())
			if err != nil {
				m.addError(err)
				break
			}
			m.reloadActivities()
			m.addPanel("Orchestrated Goal budget extended · experimental", status)
			if runnable {
				return false, m.startTurn(prompt)
			}
			break
		}
		if len(args) == 1 && strings.EqualFold(args[0], "verify") {
			runtime := m.runtime
			return false, m.startJob("Verifying", func(ctx context.Context) func(*Model) {
				status, err := runtime.VerifyOrchestratedIntegration(ctx, nil)
				if err != nil {
					return showError(err)
				}
				return func(m *Model) {
					m.reloadActivities()
					m.addPanel("Orchestrated Goal combined verification · experimental", status)
				}
			})
		}
		if len(args) >= 2 && strings.EqualFold(args[0], "waive") {
			status, err := m.runtime.WaiveOrchestratedVerification(context.Background(), strings.Join(args[1:], " "))
			if err != nil {
				m.addError(err)
				break
			}
			m.reloadActivities()
			m.addPanel("Orchestrated Goal verification waived by the user · experimental", status)
			break
		}
		if len(args) == 2 && strings.EqualFold(args[0], "integrate") {
			nodeID, convErr := strconv.Atoi(args[1])
			if convErr != nil || nodeID <= 0 {
				m.addError(fmt.Errorf("usage: /orchestrate integrate <node-id>"))
				break
			}
			runtime := m.runtime
			return false, m.startJob("Integrating", func(ctx context.Context) func(*Model) {
				status, err := runtime.IntegrateOrchestratedCandidate(ctx, nodeID)
				if err != nil {
					return showError(err)
				}
				return func(m *Model) {
					m.reloadActivities()
					m.addPanel("Orchestrated Goal candidate integrated · combined result unverified · experimental", status)
				}
			})
		}
		if len(args) == 1 && strings.EqualFold(args[0], "reconcile") {
			status, err := m.runtime.ReconcileOrchestratedWorktrees(context.Background())
			if err != nil {
				m.addError(err)
				break
			}
			m.reloadActivities()
			m.addPanel("Orchestrated Goal worktrees reconciled · experimental", status)
			break
		}
		if len(args) >= 2 && len(args) <= 3 && strings.EqualFold(args[0], "discard") {
			nodeID, convErr := strconv.Atoi(args[1])
			confirmed := len(args) == 3 && strings.EqualFold(args[2], "confirm")
			if convErr != nil || nodeID <= 0 || len(args) == 3 && !confirmed {
				m.addError(fmt.Errorf("usage: /orchestrate discard <node-id> [confirm]"))
				break
			}
			status, err := m.runtime.DiscardOrchestratedWorktree(context.Background(), nodeID, confirmed)
			if err != nil {
				m.addError(err)
				break
			}
			m.reloadActivities()
			m.addPanel("Orchestrated Goal worktree discarded · experimental", status)
			break
		}
		if len(args) == 2 && strings.EqualFold(args[0], "retry") {
			nodeID, convErr := strconv.Atoi(args[1])
			if convErr != nil || nodeID <= 0 {
				m.addError(fmt.Errorf("usage: /orchestrate retry <node-id>"))
				break
			}
			status, prompt, runnable, err := m.runtime.RetryOrchestratedNode(context.Background(), nodeID)
			if err != nil {
				m.addError(err)
				break
			}
			m.reloadActivities()
			m.addPanel("Orchestrated Goal node retry · experimental", status)
			if runnable {
				return false, m.startTurn(prompt)
			}
			break
		}
		if len(args) == 1 && (strings.EqualFold(args[0], "done") || strings.EqualFold(args[0], "release")) {
			notice, err := m.runtime.ReleaseOrchestratedGoal()
			if err != nil {
				m.addError(err)
				break
			}
			m.reloadActivities()
			m.addSystem(notice)
			break
		}
		if len(args) == 1 && strings.EqualFold(args[0], "cancel") {
			if m.busy && m.cancel != nil {
				m.cancel()
			}
			status, err := m.runtime.CancelOrchestratedGoal(context.Background())
			if err != nil {
				m.addError(err)
			} else {
				m.reloadActivities()
				m.addPanel("Orchestrated Goal cancelled · experimental", status)
			}
			break
		}
		goal := strings.TrimSpace(strings.Join(args, " "))
		prompt, err := m.runtime.BeginOrchestratedProposal(goal)
		if err != nil {
			m.addError(err)
			break
		}
		m.addSystem("Experimental Orchestrated Goal proposal started in read-only planning mode. Review the resulting graph with /orchestrate status; nothing executes until /orchestrate approve.")
		return false, m.startTurn(prompt)
	case "/autonomy":
		if len(args) == 0 {
			m.addSystem("Autonomy mode: " + m.runtime.Permissions.Mode() + " (ask, workspace, autopilot)")
			break
		}
		if err := m.runtime.Permissions.SetMode(strings.ToLower(args[0])); err != nil {
			m.addError(err)
			break
		}
		note := "Autonomy set to " + m.runtime.Permissions.Mode()
		if m.runtime.Permissions.Mode() == "autopilot" {
			note += ". Workspace tools can now run without prompts; hard safety denials still apply."
		}
		m.addSystem(note)
	case "/skills":
		if len(args) > 0 && args[0] == "list" {
			if len(m.runtime.Skills.Skills) == 0 && len(m.runtime.Skills.Disabled) == 0 {
				m.addPanel("Skills", "No skills installed. Create one with `collo skills new <name>` (project) or `collo skills new <name> --global`.")
				break
			}
			var lines []string
			for _, skill := range m.runtime.Skills.Skills {
				line := fmt.Sprintf("- %s (%s", skill.Name, skill.Source)
				if skill.Version != "" {
					line += " v" + skill.Version
				}
				line += "): " + skill.Description
				if n := skill.BundleCount(); n > 0 {
					line += fmt.Sprintf("  [%d bundled files]", n)
				}
				lines = append(lines, line)
			}
			for _, skill := range m.runtime.Skills.Disabled {
				lines = append(lines, fmt.Sprintf("- %s (%s, disabled): %s", skill.Name, skill.Source, skill.Description))
			}
			m.addPanel("Skills", strings.Join(lines, "\n"))
			break
		}
		m.openSkillPicker()
	case "/agents":
		if len(args) > 0 {
			switch args[0] {
			case "stop":
				if len(args) < 2 {
					m.addError(fmt.Errorf("usage: /agents stop <id-or-name>"))
					break
				}
				target := strings.Join(args[1:], " ")
				if err := m.runtime.Team.Stop(target); err != nil {
					m.addError(err)
				} else {
					m.addSystem("Cancellation requested for delegated agent " + target + ".")
				}
			case "steer":
				if len(args) < 3 {
					m.addError(fmt.Errorf("usage: /agents steer <id> <guidance…>"))
					break
				}
				guidance := strings.Join(args[2:], " ")
				if err := m.runtime.Team.Steer(args[1], guidance); err != nil {
					m.addError(err)
				} else {
					m.addSystem("Guidance queued for delegated agent " + args[1] + "; it will be delivered at the next model boundary and grants no permissions.")
				}
			case "apply":
				if len(args) != 2 {
					m.addError(fmt.Errorf("usage: /agents apply <id>"))
					break
				}
				if err := m.openAgentIntegration(args[1]); err != nil {
					m.addError(err)
				}
			case "verify":
				if len(args) != 2 {
					m.addError(fmt.Errorf("usage: /agents verify <id>"))
					break
				}
				cmd, err := m.startAgentVerification(args[1])
				if err != nil {
					m.addError(err)
				} else {
					return false, cmd
				}
			case "compare":
				if len(args) < 3 {
					m.addError(fmt.Errorf("usage: /agents compare <id> <id> [id…]"))
					break
				}
				candidates, err := m.runtime.CompareDelegateCandidates(context.Background(), args[1:])
				if err != nil {
					m.addError(err)
				} else {
					m.addPanel("Delegated candidate comparison", m.renderDelegateComparison(candidates))
				}
			default:
				m.addError(fmt.Errorf("usage: /agents [stop <id-or-name>|steer <id> <guidance…>|verify <id>|compare <id> <id> [id…]|apply <id>]"))
			}
			break
		}
		m.openAgentPicker()
	case "/prompt":
		path, err := promptPathArgument(line)
		if err != nil {
			m.addError(fmt.Errorf("usage: /prompt [workspace-file]: %w", err))
			break
		}
		if path == "" {
			m.openPromptFilePicker()
			break
		}
		if err := m.loadPromptFile(path); err != nil {
			m.addError(err)
		}
	case "/attach":
		path, err := promptPathArgument(line)
		if err != nil {
			m.addError(fmt.Errorf("usage: /attach [workspace-image]: %w", err))
			break
		}
		if path == "" {
			m.openImagePicker()
			break
		}
		if err := m.addImageAttachment(path); err != nil {
			m.addError(err)
		}
	case "/attachments":
		m.showPendingAttachments()
	case "/detach":
		if err := m.detachImage(args); err != nil {
			m.addError(err)
		}
	case "/mcp":
		if len(args) > 0 {
			return false, m.mcpCommand(args)
		}
		m.openMCPPicker()
	case "/tools":
		m.addPanel("Tools", strings.Join(m.runtime.Registry.Names(), ", "))
	case "/theme":
		if len(args) == 0 {
			m.openThemePicker()
			break
		}
		t, ok := themeByName(args[0])
		if !ok {
			m.addError(fmt.Errorf("unknown theme %q; use /theme to list themes", args[0]))
			break
		}
		m.applyTheme(t)
		m.addSystem("Theme switched to " + t.Name + ".")
	case "/diff":
		m.openDiffView()
	case "/transcript":
		m.openTranscriptView()
	case "/activity":
		m.openActivityView()
	case "/undo":
		snapshot, err := m.runtime.Changes.Undo()
		if err != nil {
			m.addError(err)
			break
		}
		operation := "edit"
		if snapshot.Before == nil {
			operation = "delete"
		} else if snapshot.After == nil {
			operation = "write"
		}
		m.runtime.LogFileChange(snapshot.Path, operation)
		m.addSystem(fmt.Sprintf("Undid %s of %s. Run /undo again to revert earlier changes.", snapshot.Op, snapshot.Path))
	case "/tasks":
		if m.runtime.GoalGraph != nil {
			status, err := m.runtime.OrchestratedGoalStatus(0)
			if err != nil {
				m.addError(err)
			} else {
				m.addPanel("Orchestrated Goal · experimental", status)
			}
			break
		}
		m.addPanel("Task plan", m.runtime.Plan.Current().Render())
	case "/ps":
		if len(args) == 2 && args[0] == "stop" {
			id, convErr := strconv.Atoi(args[1])
			if convErr != nil {
				m.addError(fmt.Errorf("usage: /ps stop <id>"))
				break
			}
			out, err := m.runtime.Registry.Execute(context.Background(), "stop_process", []byte(fmt.Sprintf(`{"id":%d}`, id)))
			if err != nil {
				m.addError(err)
				break
			}
			m.addSystem(out)
			break
		}
		procs := m.runtime.Processes.Snapshot()
		if len(procs) == 0 {
			m.addPanel("Background processes", "No background processes have been started this session.")
			break
		}
		var lines []string
		for _, p := range procs {
			lines = append(lines, fmt.Sprintf("[%d] %s — %s (started %s ago)", p.ID, p.Command, p.Status, time.Since(p.Started).Round(time.Second)))
		}
		m.addPanel("Background processes", strings.Join(lines, "\n")+"\n\n/ps stop <id> stops one; all are stopped at exit.")
	case "/sessions", "/resume":
		m.openSessionPicker()
	case "/rewind":
		if m.busy {
			m.addError(fmt.Errorf("wait for the current turn to finish first"))
			break
		}
		if len(args) == 0 {
			m.openRewindPicker()
			break
		}
		if len(args) != 1 {
			m.addError(fmt.Errorf("usage: /rewind [completed-turn-number]"))
			break
		}
		turn, err := strconv.Atoi(args[0])
		if err != nil || turn < 0 {
			m.addError(fmt.Errorf("rewind target must be a non-negative completed turn number"))
			break
		}
		m.rewindTo(turn)
	case "/restore":
		if m.busy {
			m.addError(fmt.Errorf("wait for the current turn to finish first"))
			break
		}
		if len(args) == 0 {
			m.openRestorePicker()
			break
		}
		if len(args) == 1 && strings.EqualFold(args[0], "integration") {
			summary := m.runtime.DescribeInterruptedIntegrations()
			if summary == "" {
				m.addSystem("No integration was interrupted in this workspace.")
				break
			}
			m.addPanel("Interrupted integrations", summary)
			break
		}
		if len(args) == 3 && strings.EqualFold(args[0], "integration") && strings.EqualFold(args[2], "keep") {
			if err := m.runtime.AcceptIntegrationCheckpoint(args[1]); err != nil {
				m.addError(err)
				break
			}
			m.addSystem(fmt.Sprintf("Kept the workspace as the interrupted publication left it and recorded %s as accepted. No file was changed.", args[1]))
			break
		}
		if len(args) == 2 && strings.EqualFold(args[0], "integration") {
			restored, err := m.runtime.RestoreIntegrationCheckpoint(context.Background(), args[1])
			if err != nil {
				m.addError(err)
				break
			}
			m.addSystem(fmt.Sprintf("Restored %d file(s) to the state recorded before the interrupted publication: %s", len(restored), strings.Join(restored, ", ")))
			break
		}
		if len(args) != 1 {
			m.addError(fmt.Errorf("usage: /restore [completed-turn-number | integration [checkpoint-id [keep]]]"))
			break
		}
		turn, err := strconv.Atoi(args[0])
		if err != nil || turn < 0 {
			m.addError(fmt.Errorf("restore target must be a non-negative completed turn number"))
			break
		}
		m.restoreTo(turn)
	case "/retry":
		if m.busy {
			m.addError(fmt.Errorf("wait for the current turn to finish first"))
			break
		}
		if len(m.promptHistory) == 0 {
			m.addError(fmt.Errorf("there is no previous prompt in this session"))
			break
		}
		m.setComposerValue(m.promptHistory[len(m.promptHistory)-1])
		m.addSystem("Loaded the previous prompt into the composer for review. Nothing has been sent; edit it or press enter when ready.")
	case "/new":
		if m.busy {
			m.addError(fmt.Errorf("wait for the current turn to finish first"))
			break
		}
		m.saveSessionDraft()
		if err := m.runtime.NewSession(); err != nil {
			m.addError(err)
			break
		}
		m.rebuildTranscript()
		m.addSystem("Started a fresh session (" + m.runtime.Session.Meta.ID + "). The previous conversation is saved — /sessions to return to it.")
	case "/compact":
		runtime, focus := m.runtime, strings.Join(args, " ")
		return false, m.startJob("Compacting", func(ctx context.Context) func(*Model) {
			count, err := runtime.Agent.CompactWithEmit(ctx, focus, runtime.LogEvent)
			if err != nil {
				return showError(err)
			}
			return func(m *Model) {
				estimate, window := runtime.Agent.ContextEstimate()
				m.addSystem(fmt.Sprintf("Compacted %d messages into a summary. Estimated context is now ~%d tokens (window %d). The full transcript remains in the session log.", count, estimate, window))
			}
		})
	case "/limits":
		if len(args) != 0 && len(args) != 1 && len(args) != 2 {
			m.addError(fmt.Errorf("usage: /limits [total [no-progress]]"))
			break
		}
		noProgress, total := m.runtime.Agent.ExecutionLimits()
		if len(args) > 0 {
			var err error
			total, err = strconv.Atoi(args[0])
			if err == nil && len(args) == 2 {
				noProgress, err = strconv.Atoi(args[1])
			}
			if err != nil {
				m.addError(fmt.Errorf("limits must be integers"))
				break
			}
			if err = m.runtime.Agent.SetExecutionLimits(noProgress, total); err != nil {
				m.addError(err)
				break
			}
		}
		m.addSystem(fmt.Sprintf("Standard execution: %d total provider cycles per user turn; %d consecutive cycles without novel progress. Changes take effect at the next cycle and last until profile switch or restart. Continue a paused task with another message.", total, noProgress))
	case "/config":
		showAll := len(args) == 1 && strings.EqualFold(args[0], "all")
		if len(args) > 0 && !showAll {
			m.addError(fmt.Errorf("usage: /config [all]"))
			break
		}
		m.addPanel("Configuration", configPanel(m.runtime.Config, showAll))
	case "/clear":
		m.runtime.Agent.Clear()
		m.blocks = nil
		m.addSystem("Conversation context cleared.")
	case "/copy":
		return false, m.copyLastAnswer()
	case "/security":
		m.addPanel("Security", m.securityContent(min(panelMaxWidth, m.bodyWidth())-10))
	default:
		// The line goes back where it came from. It may be a long prompt with
		// one wrong character at the front.
		m.setComposerValue(line)
		m.addError(fmt.Errorf("unknown command %s; your text is back in the prompt. /help lists the commands", command))
	}
	return false, nil
}

// isCommandLine tells a slash command from a prompt that starts with a path:
// "/var/log/app.log is growing, why?".
func isCommandLine(value string) bool {
	if !strings.HasPrefix(value, "/") {
		return false
	}
	first := strings.Fields(value)[0]
	for _, command := range slashCommands {
		if strings.EqualFold(command.name, first) {
			return true
		}
	}
	if strings.Contains(first[1:], "/") {
		return false
	}
	_, err := os.Stat(first)
	return err != nil
}

// busySlashAllowed defines the deliberately small local-control lane that is
// available while a provider turn is active. These commands inspect local
// state or control a child; they never submit another model prompt, switch the
// session/provider, change autonomy, or integrate workspace bytes.
func busySlashAllowed(line string) bool {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) == 0 {
		return false
	}
	switch strings.ToLower(fields[0]) {
	case "/context":
		return len(fields) == 1 || (len(fields) == 2 && fields[1] == "task")
	case "/limits":
		return len(fields) <= 3
	case "/recovery", "/help", "/status", "/security", "/copy", "/tasks", "/tools", "/attachments", "/transcript", "/activity", "/diff":
		return len(fields) == 1
	case "/orchestrate":
		return len(fields) == 1 || (len(fields) == 2 && (strings.EqualFold(fields[1], "status") || strings.EqualFold(fields[1], "pause") || strings.EqualFold(fields[1], "cancel"))) || (len(fields) == 3 && strings.EqualFold(fields[1], "status"))
	case "/config":
		// Both forms only read local state, so neither belongs behind the
		// running-turn gate.
		return len(fields) == 1 || (len(fields) == 2 && strings.EqualFold(fields[1], "all"))
	case "/ps":
		return len(fields) == 1
	case "/agents":
		if len(fields) == 1 {
			return true
		}
		return fields[1] == "stop" || fields[1] == "steer"
	default:
		return false
	}
}

func (m *Model) addSystem(value string) {
	m.blocks = append(m.blocks, block{role: "system", content: value})
}
func (m *Model) addError(err error) {
	m.blocks = append(m.blocks, block{role: "error", content: err.Error()})
}

func formatByteCount(value int) string {
	if value < 1024 {
		return fmt.Sprintf("%d B", value)
	}
	if value < 1024*1024 {
		return fmt.Sprintf("%.1f KiB", float64(value)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(value)/(1024*1024))
}
