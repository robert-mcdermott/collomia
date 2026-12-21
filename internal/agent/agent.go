package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/robert-mcdermott/collomia/internal/audit"
	"github.com/robert-mcdermott/collomia/internal/completionpolicy"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/failureid"
	"github.com/robert-mcdermott/collomia/internal/goalgraph"
	"github.com/robert-mcdermott/collomia/internal/hooks"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/plan"
	"github.com/robert-mcdermott/collomia/internal/prompts"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/session"
	"github.com/robert-mcdermott/collomia/internal/shell"
	"github.com/robert-mcdermott/collomia/internal/skills"
	"github.com/robert-mcdermott/collomia/internal/taskmode"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// maxDelegateConcurrency bounds how many delegated tasks run at once,
// regardless of how many the model requests in one call.
const maxDelegateConcurrency = 4

// maxDelegateTasks bounds how many tasks a single delegate call may spawn.
const maxDelegateTasks = 6

// ErrTokenBudgetExceeded is returned before another provider request or tool
// execution when a delegated agent's configured token budget is exhausted.
var ErrTokenBudgetExceeded = errors.New("delegated-agent token budget exhausted")

// ErrCostBudgetExceeded is returned before another provider request or tool
// execution when an agent's configured estimated-cost budget is exhausted.
var ErrCostBudgetExceeded = errors.New("agent cost budget exhausted")

// ErrPersistenceUnavailable marks a fail-stop run: the durable session could
// no longer accept records, so starting another provider call or tool would
// make recovery ambiguous.
var ErrPersistenceUnavailable = errors.New("durable session persistence unavailable")

var delegateIDCounter atomic.Uint64

// Emit receives the typed runtime events defined in internal/event.
type Emit = event.Emit

type Agent struct {
	// lastPinned is the pinned state most recently recorded into the
	// conversation for a provider that binds reasoning (see withPinnedState).
	lastPinned string
	// ceiling is the latest output ceiling a provider stated when rejecting
	// max_tokens, which the session offers to save.
	ceilingMu           sync.Mutex
	ceiling             learnedCeiling
	mu                  sync.RWMutex
	worktreeMu          sync.Mutex
	client              provider.Client
	providerName        string
	model               string
	providerConfig      appconfig.Provider
	registry            *tools.Registry
	permissions         *permission.Manager
	workspace           string
	catalog             skills.Catalog
	projectInstructions string
	messages            []provider.Message
	usage               provider.Usage
	providerIterations  int
	cacheGaps           *cacheGapStats
	lastInputTokens     int
	// lastCompactionEstimate is the context size compaction last achieved. It
	// bounds how often paying for another summary can be worthwhile.
	lastCompactionEstimate int
	// compactionRetryAt holds off another automatic compaction after one
	// failed, until the context has grown to this size.
	compactionRetryAt int
	// definitionChars is the size of the tool definitions last sent.
	definitionChars int
	// notesOffered is set once the session is long enough for the tools that
	// keep notes and look back. See toolOffered.
	notesOffered bool
	// pause waits between provider retries. Tests replace it.
	pause               func(context.Context, time.Duration) error
	usageWatermark      int
	maxIterations       int
	maxTurnIterations   int
	maxToolOutput       int
	tokenBudget         int
	costBudgetUSD       float64
	disabled            map[string]bool
	allowedTools        map[string]bool
	allowedSkills       map[string]bool
	profileName         string
	profileInstructions string
	taskMode            taskmode.Mode
	// scratchDir is a directory outside the workspace for throwaway files,
	// or empty to use the workspace's .collomia-tmp/.
	scratchDir      string
	planMode        bool
	subagent        bool
	onMessage       func(provider.Message)
	onCompaction    func(summary provider.Message, replaced int)
	pinnedContext   func() string
	onUserPrompt    func()
	completionStore CompletionStore
	completionPlan  *plan.Board
	// completionSetting selects who decides that a Standard turn is finished.
	// Empty keeps the strict controller for embedders that predate the
	// setting; the application passes Auto or an explicit choice.
	completionSetting completionpolicy.Policy
	goalGraph         *goalgraph.Graph
	graphWorker       bool
	// readCommands lets this agent, in planning mode, run shell commands
	// the analysis shows only read. See Options.ReadOnlyCommands.
	readCommands bool
	// goalSteering retains the user's mid-graph guidance so a node-boundary
	// handoff cannot silently discard an instruction they were told applies to
	// the remaining task.
	goalSteering        []provider.Message
	goalBoundaryCompact bool
	goalStateToken      func(context.Context) (string, error)
	delegateConfig      appconfig.Config
	delegateApprover    permission.Approver
	delegateTeam        *Team
	delegateBoard       *plan.Board
	delegateScheduler   *Scheduler
	goalWriterVerifier  func(context.Context, string) ([]DelegateVerification, error)
	// refusedVerification counts, per attempt, the checks the runtime read as
	// verification but could not accept, so a stalled node can name them.
	refusedVerification map[string]refusedVerification
	artifacts           *session.ArtifactManager
	attachments         *session.AttachmentManager
	lifecycle           *hooks.Runner
	auditRedact         func(string) string
	auditFailure        func(error)
	sessionID           string
	onUsage             func(provider.Usage)
	onAction            func(string)
	takeSteering        func() []string
	persistenceError    func() error
}

type Options struct {
	Client                                          provider.Client
	ProviderName, Model, Workspace                  string
	ProviderConfig                                  appconfig.Provider
	Registry                                        *tools.Registry
	Permissions                                     *permission.Manager
	Catalog                                         skills.Catalog
	ProjectInstructions                             string
	MaxIterations, MaxTurnIterations, MaxToolOutput int
	// TokenBudget bounds cumulative provider-reported input plus output tokens.
	// Zero disables this additional bound.
	TokenBudget int
	// CostBudgetUSD bounds estimated provider spend. It requires explicit
	// pricing on the selected provider.
	CostBudgetUSD      float64
	DisabledTools      []string
	TaskMode           taskmode.Mode
	PlanMode, Subagent bool
	// OnMessage observes every message appended to the conversation, for
	// durable session persistence.
	OnMessage func(provider.Message)
	// OnUserPrompt observes genuine primary prompt/steering entry points,
	// after OnMessage persisted them. Runtime role=user notices do not call it.
	OnUserPrompt    func()
	CompletionStore CompletionStore
	// OnCompaction observes context compactions (summary + replaced count).
	OnCompaction func(summary provider.Message, replaced int)
	// PinnedContext returns authoritative session state that must survive
	// compaction, such as the current structured plan.
	PinnedContext func() string
	// CompletionPlan supplies the structured plan to the deterministic
	// completion controller. Nil preserves the legacy ungated loop for
	// specialized embedders; the application runtime always provides its board.
	CompletionPlan *plan.Board
	// Completion selects who decides that a Standard turn is finished: the
	// runtime (Strict), or the model (Trust, Nudge). Auto resolves from the
	// task profile each turn. The zero value keeps Strict so embedders and
	// tests written before the setting existed behave as they did.
	Completion completionpolicy.Policy
	// GoalGraph enables the runtime-owned primary execution controller. OG-1
	// evaluations provide it at construction; the OG-2A TUI preview may attach
	// one explicitly between turns after proposal approval.
	GoalGraph *goalgraph.Graph
	// GraphWorker marks a delegate the runtime dispatched for an Orchestrated
	// Goal node. It withholds the tools an automatic worker must never reach,
	// independently of which registry the child was built from.
	GraphWorker bool
	// ReadOnlyCommands lets an agent in planning mode call run_command for a
	// command the shell analysis classifies as read-only, and nothing else.
	// It is set for a read-only delegate the model asked for, so a research
	// fan-out can list, search and count. It is never set for the primary
	// agent's own planning mode, an Orchestrated Goal proposal, or a worker
	// the graph dispatched: those stay without commands.
	ReadOnlyCommands bool
	// GoalStateToken returns the current combined-workspace token. A nil
	// function makes write-bearing graph nodes fail closed while allowing
	// read-only graph evaluation.
	GoalStateToken func(context.Context) (string, error)
	// Artifacts retains bounded oversized tool results for on-demand reads.
	Artifacts *session.ArtifactManager
	// Attachments resolves session-local image references immediately before
	// provider requests and retains rich image results from tools.
	Attachments *session.AttachmentManager
	// Hooks runs configured lifecycle-hook commands; nil disables hooks.
	Hooks *hooks.Runner
	// AuditRedact scrubs configured secrets from delegated-agent audit entries.
	AuditRedact func(string) string
	// OnUsage observes cumulative usage after each completed provider request.
	OnUsage func(provider.Usage)
	// OnAction observes the child's current provider-side activity.
	OnAction func(string)
	// TakeSteering returns parent guidance queued for the next provider
	// boundary. It is used only by delegated agents.
	TakeSteering func() []string
	// PersistenceError reports a latched durable-session failure. The agent
	// checks it before provider and tool boundaries so a failed session log
	// cannot be followed by another external or mutating action.
	PersistenceError func() error
	// AuditFailure reports that a ledger could not be opened or written. A
	// delegated agent whose ledger is unavailable would otherwise act
	// completely unaudited while the primary session's identical failure was
	// reported, so both routes end here.
	AuditFailure func(error)
	// SessionID identifies the durable session on every ledger entry, so a
	// workspace file shared by concurrent sessions stays separable.
	SessionID string
}

func New(opts Options) *Agent {
	disabled := map[string]bool{}
	for _, name := range opts.DisabledTools {
		disabled[name] = true
	}
	if opts.MaxIterations <= 0 {
		opts.MaxIterations = 24
	}
	if opts.MaxTurnIterations <= 0 {
		opts.MaxTurnIterations = standardHardIterationLimit(opts.MaxIterations)
	}
	if opts.MaxToolOutput <= 0 {
		opts.MaxToolOutput = 64 * 1024
	}
	if opts.TaskMode == "" {
		opts.TaskMode = taskmode.Developer
	}
	return &Agent{client: opts.Client, providerName: opts.ProviderName, model: opts.Model, providerConfig: opts.ProviderConfig, registry: opts.Registry, permissions: opts.Permissions, workspace: opts.Workspace, catalog: opts.Catalog, projectInstructions: opts.ProjectInstructions, maxIterations: opts.MaxIterations, maxTurnIterations: opts.MaxTurnIterations, maxToolOutput: opts.MaxToolOutput, tokenBudget: opts.TokenBudget, costBudgetUSD: opts.CostBudgetUSD, disabled: disabled, taskMode: opts.TaskMode, planMode: opts.PlanMode, subagent: opts.Subagent, graphWorker: opts.GraphWorker, readCommands: opts.ReadOnlyCommands && opts.Subagent && !opts.GraphWorker && shell.ClassifiesReadOnly(), onMessage: opts.OnMessage, onUserPrompt: opts.OnUserPrompt, completionStore: opts.CompletionStore, onCompaction: opts.OnCompaction, pinnedContext: opts.PinnedContext, completionPlan: opts.CompletionPlan, completionSetting: opts.Completion, goalGraph: opts.GoalGraph, goalStateToken: opts.GoalStateToken, artifacts: opts.Artifacts, attachments: opts.Attachments, lifecycle: opts.Hooks, auditRedact: opts.AuditRedact, onUsage: opts.OnUsage, onAction: opts.OnAction, takeSteering: opts.TakeSteering, persistenceError: opts.PersistenceError, auditFailure: opts.AuditFailure, sessionID: opts.SessionID}
}

func standardHardIterationLimit(noProgressLimit int) int {
	if noProgressLimit <= 0 {
		noProgressLimit = 24
	}
	if noProgressLimit > math.MaxInt/2 {
		return math.MaxInt
	}
	return noProgressLimit * 2
}

// attachLedger is the single site that gives a permission manager its audit
// ledger. Both delegated-agent construction paths route through it, because
// two of them is how one path ends up unaudited: the identity fields and the
// failure report each have to be remembered, and the copy that forgets them
// is silent by construction. TestAuditLedgerHasOneAttachmentSite fails on a
// third caller of audit.Open.
func (a *Agent) attachLedger(manager *permission.Manager, workspace, actor, task string) {
	a.mu.RLock()
	redact, failure, sessionID := a.auditRedact, a.auditFailure, a.sessionID
	a.mu.RUnlock()
	ledger, err := audit.Open(workspace)
	if err != nil {
		if failure != nil {
			failure(fmt.Errorf("audit ledger unavailable for %s: %w", actor, err))
		}
		return
	}
	ledger.Redact = redact
	ledger.OnFailure = failure
	ledger.Identify(sessionID, actor, task)
	manager.SetLedger(ledger)
}

// appendMessage adds to the conversation and notifies the persistence hook.
func (a *Agent) appendMessage(message provider.Message) {
	a.mu.Lock()
	a.messages = append(a.messages, message)
	observe := a.onMessage
	a.mu.Unlock()
	if observe != nil {
		observe(message)
	}
}

func (a *Agent) recordUserPrompt() {
	a.mu.RLock()
	hook := a.onUserPrompt
	a.mu.RUnlock()
	if hook != nil {
		hook()
	}
}

// SetHooks rebinds the persistence callbacks, used when switching durable
// sessions at runtime.
func (a *Agent) SetHooks(onMessage func(provider.Message), onCompaction func(provider.Message, int)) {
	a.mu.Lock()
	a.onMessage = onMessage
	a.onCompaction = onCompaction
	a.mu.Unlock()
}

// SetPersistenceGuard rebinds fail-stop persistence checking when the active
// durable session changes.
func (a *Agent) SetPersistenceGuard(check func() error) {
	a.mu.Lock()
	a.persistenceError = check
	a.mu.Unlock()
}

func (a *Agent) checkPersistence() error {
	a.mu.RLock()
	check := a.persistenceError
	a.mu.RUnlock()
	if check == nil {
		return nil
	}
	if err := check(); err != nil {
		return fmt.Errorf("%w; refusing further provider or tool actions: %w", ErrPersistenceUnavailable, err)
	}
	return nil
}

// SetMessages replaces the active conversation, used when resuming a
// durable session. The persistence hook is not notified (the messages are
// already stored).
func (a *Agent) SetMessages(messages []provider.Message) {
	a.mu.Lock()
	a.messages = append([]provider.Message(nil), messages...)
	a.usageWatermark = len(a.messages)
	a.lastInputTokens = 0
	a.lastPinned = ""
	for i := len(a.messages) - 1; i >= 0; i-- {
		if a.messages[i].Pinned {
			a.lastPinned = a.messages[i].Content
			break
		}
	}
	a.mu.Unlock()
}

func (a *Agent) Run(ctx context.Context, prompt string, emit Emit) (string, error) {
	return a.RunWithParts(ctx, prompt, nil, emit)
}

// RunWithParts submits a prompt with optional typed content. Existing
// text-only callers use Run and retain identical request/session shapes.
func (a *Agent) RunWithParts(ctx context.Context, prompt string, parts []provider.ContentPart, emit Emit) (string, error) {
	if strings.TrimSpace(prompt) == "" {
		return "", errors.New("prompt is empty")
	}
	if len(parts) > session.AttachmentTurnLimit {
		return "", fmt.Errorf("a turn may contain at most %d attachments", session.AttachmentTurnLimit)
	}
	for _, part := range parts {
		if part.Type != provider.ContentImage {
			return "", fmt.Errorf("unsupported prompt content type %q", part.Type)
		}
	}
	a.mu.RLock()
	graph := a.goalGraph
	a.mu.RUnlock()
	if graph != nil {
		if outcome, reason := graph.Outcome(); outcome != "" {
			return "", goalGraphTerminalError(outcome, reason)
		}
		if remaining := graph.BudgetStatus(time.Now()).RemainingActiveWall; remaining > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, remaining)
			defer cancel()
		}
	}
	send := func(e event.Event) {
		if emit != nil {
			emit(e)
		}
	}
	send(event.New(event.KindTurnStart))
	if err := a.checkPersistence(); err != nil {
		return "", reportError(send, err)
	}
	if err := a.lifecycle.Gate(ctx, hooks.Payload{Event: "user_prompt", Workspace: a.workspace, Subject: "user_prompt", Prompt: prompt}); err != nil {
		blocked := fmt.Errorf("prompt blocked by hook: %w", err)
		blocked = reportError(send, blocked)
		return "", blocked
	}
	retainedParts, err := a.retainPromptParts(parts)
	if err != nil {
		wrapped := fmt.Errorf("retain prompt attachments: %w", err)
		wrapped = reportError(send, wrapped)
		return "", wrapped
	}
	a.appendMessage(provider.Message{Role: "user", Content: prompt, Parts: retainedParts, Context: a.messageContext()})
	a.recordUserPrompt()
	if err := a.checkPersistence(); err != nil {
		return "", reportError(send, err)
	}
	// Under Trust and Nudge the model decides when the turn is finished. The
	// strict controller is constructed disabled, exactly as planning mode has
	// always done, so it still measures progress for the no-progress lease but
	// holds no obligations, restores none and refuses nothing. A ledger takes
	// over the observing half so the runtime can still say what happened.
	policy := a.CompletionPolicy()
	lean := policy != completionpolicy.Strict
	a.mu.RLock()
	completion := newCompletionController(a.completionPlan, a.workspace, a.planMode || lean, a.taskMode)
	completion.ctx = ctx
	store := a.completionStore
	board := a.completionPlan
	var ledger *turnLedger
	if lean && board != nil && !a.planMode && !a.subagent {
		ledger = newTurnLedger(a.workspace, a.taskMode)
		ledger.scratchDir = a.scratchDir
	}
	a.mu.RUnlock()
	if !a.graphEnabled() {
		if board != nil {
			board.SetLenient(lean)
		}
		if lean {
			if err := discardCompletionState(store); err != nil {
				return "", reportError(send, err)
			}
		}
		if err := completion.restoreCompletion(store); err != nil {
			return "", reportError(send, err)
		}
		if notice := completion.recoveryNotice(); notice != "" {
			a.appendMessage(provider.Message{Role: "user", Content: notice})
		}
	}
	stopContinuations := 0
	standardLastProgressIteration := 0
	standardProgressVersion := completion.progressVersion
	// A controller-intercepted final answer is already visible and already paid
	// for. If the model repairs only completion metadata, retain that candidate
	// and release it as soon as the controller is satisfied instead of asking the
	// provider to generate the same answer again.
	emptyResponseRetries := 0
	// Per-turn, not consecutive: intermittent successes must not make a model
	// that repeatedly hits its output limit consume unbounded continuations.
	// Enough good responses in between do earn it back: a long turn is not
	// the same as one that is stuck.
	responseLimitContinuations := 0
	responsesSinceLimit := 0
	var recovery turnRecovery
	repeats := repeatWatch{}
	pendingFinal := ""
	pendingFinalReusable := false
	// Ordinary turns use max_iterations as a consecutive no-progress lease and
	// a separate, larger hard envelope. An Orchestrated Goal applies the lease
	// to each primary attempt while the graph's
	// smaller aggregate envelope remains the cross-node/cross-worker ceiling.
	// Progress can therefore extend useful Standard work without permitting
	// unbounded write churn or repeated identical inspection.
	for iteration := 1; ; iteration++ {
		if !a.graphEnabled() {
			noProgressLimit, maxTurnIterations := a.ExecutionLimits()
			if iteration > maxTurnIterations {
				advice := "Raise /limits (or --max-turns) and continue to give this task more time"
				if a.graphWorker {
					advice = "The graph retains this attempt; /orchestrate extend grants another execution allowance"
				} else if a.subagent {
					advice = "The parent retains the worker result and can arrange further bounded work"
				}
				budgetErr := reportError(send, fmt.Errorf("%w after the hard limit of %d provider iterations; work is saved. %s", ErrIterationBudgetExceeded, maxTurnIterations, advice))
				a.endTurn(ctx, send, iteration-1, GoalBudgetExhausted)
				return "", budgetErr
			}
			if iteration > 1 && iteration-1-standardLastProgressIteration >= noProgressLimit {
				budgetErr := reportError(send, fmt.Errorf("%w: no novel progress for %d consecutive provider iterations; work remains", ErrIterationBudgetExceeded, noProgressLimit))
				a.endTurn(ctx, send, iteration-1, GoalBudgetExhausted)
				return "", budgetErr
			}
		}
		if err := a.checkPersistence(); err != nil {
			return "", reportError(send, err)
		}
		a.makeRoom(ctx, send)
		if err := a.checkPersistence(); err != nil {
			return "", reportError(send, err)
		}
		select {
		case <-ctx.Done():
			if budgetErr := a.aggregateBudgetError(send); budgetErr != nil {
				return "", reportError(send, budgetErr)
			}
			a.cancelGoalGraph(ctx.Err().Error(), send)
			err := reportError(send, ctx.Err())
			return "", err
		default:
		}
		a.applySteering()
		if a.graphEnabled() {
			if graphErr := a.ensureGoalAttempt(ctx, send); graphErr != nil {
				if errors.Is(graphErr, goalgraph.ErrGraphPaused) {
					a.endTurn(ctx, send, iteration, GoalPaused)
					return "Orchestrated Goal paused at a safe scheduling boundary. Use /orchestrate resume to continue.", nil
				}
				// A verified candidate wave is a successful stop. Reporting it as a
				// turn error would make the feature working look like the feature
				// failing.
				if errors.Is(graphErr, ErrGoalAwaitingReview) {
					a.endTurn(ctx, send, iteration, GoalAwaitingReview)
					return goalAwaitingReviewAnswer(graphErr, a.goalGraph), nil
				}
				graphErr = reportError(send, graphErr)
				a.endTurn(ctx, send, iteration, GoalOutcomeFor(graphErr))
				return "", graphErr
			}
			if node, attempt, exhausted := a.goalCompletionGapBudget(); exhausted {
				blockedErr := reportError(send, a.blockStalledGoalCompletion(ctx, node, attempt, send))
				a.endTurn(ctx, send, iteration-1, GoalBlocked)
				return "", blockedErr
			}
			if node, attempt, exhausted := a.goalAttemptNoProgressBudget(); exhausted {
				reason := fmt.Sprintf("goal graph node %d attempt %d made no novel durable progress for %d provider iterations", node.ID, attempt.Number, a.maxIterations)
				a.exhaustGoalGraph(reason, send)
				budgetErr := reportError(send, fmt.Errorf("%w: no novel durable progress for %d iterations in node %d attempt %d", ErrIterationBudgetExceeded, a.maxIterations, node.ID, attempt.Number))
				a.endTurn(ctx, send, iteration-1, GoalBudgetExhausted)
				return "", budgetErr
			}
		}
		a.mu.RLock()
		messages := append([]provider.Message(nil), a.messages...)
		client := a.client
		model := a.model
		plan := a.planMode
		a.mu.RUnlock()
		if a.attachments != nil {
			var resolveErr error
			messages, resolveErr = a.attachments.ResolveMessages(messages)
			if resolveErr != nil {
				wrapped := fmt.Errorf("prepare provider attachments: %w", resolveErr)
				wrapped = reportError(send, wrapped)
				return "", wrapped
			}
		}
		// After attachment resolution, because the trailing state is
		// generated here rather than retained in the session and so has no
		// attachment to resolve.
		messages = a.withPinnedState(messages)
		messages = withMessageContext(messages)
		if client == nil {
			err := reportError(send, errors.New("no provider client configured"))
			return "", err
		}
		a.mu.RLock()
		onAction := a.onAction
		providerName := a.providerName
		a.mu.RUnlock()
		if onAction != nil {
			onAction("calling " + providerName + "/" + model)
		}
		defs := a.toolDefinitions(plan)
		a.noteDefinitions(defs)
		requestMaxTokens, budgetErr := a.nextRequestMaxTokens()
		if budgetErr != nil {
			a.exhaustGoalGraph(budgetErr.Error(), send)
			budgetErr = reportError(send, budgetErr)
			return "", budgetErr
		}
		reasoningEffort := ""
		if a.providerConfig.Reasoning != nil {
			reasoningEffort = a.providerConfig.Reasoning.Effort
		}
		req := provider.Request{Model: model, System: a.systemPrompt(plan), Messages: messages, Tools: defs, MaxTokens: requestMaxTokens, Temperature: a.providerConfig.Temperature, ReasoningEffort: reasoningEffort}
		if reporter, ok := client.(provider.CapabilityReporter); ok {
			if err := provider.ValidateRequest(reporter.Capabilities(), req); err != nil {
				wrapped := fmt.Errorf("provider capability preflight: %w", err)
				wrapped = reportError(send, wrapped)
				return "", wrapped
			}
		}
		// Recorded here rather than after the response, because what decides
		// whether a cached prefix survived is when the request arrives, not
		// how long the model then took to answer it.
		a.cacheGapStatsOrInit().observeRequest()
		var streamedUsage, streamedToolCall, streamedText atomic.Bool
		// Standard final prose is a candidate until completion accepts it.
		// Reasoning and tool progress still stream; graph rendering is unchanged.
		holdText := completion.enabled && !a.graphEnabled()
		publishText := func(content string) {
			if content != "" {
				e := event.New(event.KindTextDelta)
				e.Text = content
				send(e)
			}
		}
		if err := a.beginProviderIteration(); err != nil {
			a.endTurn(ctx, send, iteration-1, GoalBudgetExhausted)
			return "", reportError(send, err)
		}
		// reasoning keeps this response's readable thinking with the
		// assistant message it belongs to, so a reopened session can show it.
		// Display only: adapters never send it back to a provider.
		var reasoning boundedText
		response, err := client.Chat(ctx, req, func(delta provider.Delta) {
			if delta.Text != "" && !holdText {
				streamedText.Store(true)
				e := event.New(event.KindTextDelta)
				e.Text = delta.Text
				send(e)
			}
			if delta.Reasoning != "" {
				reasoning.add(delta.Reasoning)
				e := event.New(event.KindReasoningDelta)
				e.Text = delta.Reasoning
				send(e)
			}
			if delta.ToolCall != nil {
				streamedToolCall.Store(true)
				e := event.New(event.KindToolCallDelta)
				e.ToolCall = &event.ToolCallDelta{Index: delta.ToolCall.Index, ID: delta.ToolCall.ID, Name: delta.ToolCall.Name, ArgumentsDelta: delta.ToolCall.Arguments, Done: delta.ToolCall.Done}
				send(e)
			}
			if delta.Usage != nil {
				streamedUsage.Store(true)
				streamUsage := estimateCost(*delta.Usage, a.providerConfig.Pricing)
				e := event.New(event.KindUsage)
				e.Usage = eventUsage(streamUsage)
				send(e)
			}
			if delta.Warning != "" {
				e := event.New(event.KindWarning)
				e.Text = delta.Warning
				send(e)
			}
			if delta.OutputCeiling > 0 {
				a.ceilingMu.Lock()
				a.ceiling = learnedCeiling{provider: providerName, model: model, value: delta.OutputCeiling}
				a.ceilingMu.Unlock()
			}
		})
		response.Usage = estimateCost(response.Usage, a.providerConfig.Pricing)
		if graphErr := a.recordGoalProviderUsage(context.WithoutCancel(ctx), response.Usage, 1); graphErr != nil {
			a.emitGoalUpdates(send)
			return response.Content, reportError(send, graphErr)
		}
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				if budgetErr := a.aggregateBudgetError(send); budgetErr != nil {
					return response.Content, reportError(send, budgetErr)
				}
				cancelErr := err
				if ctx.Err() != nil {
					cancelErr = ctx.Err()
				}
				a.cancelGoalGraph(cancelErr.Error(), send)
				cancelErr = reportError(send, cancelErr)
				return "", cancelErr
			}
			// An Orchestrated Goal has its own rules for a failed attempt, and
			// they stay in charge of its workers too.
			if !a.graphEnabled() && !a.graphWorker {
				if a.recoverFromLength(ctx, &recovery, err, send) || a.retryProvider(ctx, &recovery, err, streamedText.Load(), send) {
					iteration--
					continue
				}
				if ctx.Err() != nil {
					return "", reportError(send, ctx.Err())
				}
			}
			if a.graphEnabled() {
				decision, graphErr := a.recordProviderFailure(ctx, err, send)
				if graphErr != nil {
					return "", reportError(send, graphErr)
				}
				if decision.Kind == goalgraph.DecisionRetry {
					if strings.TrimSpace(decision.Notice) != "" {
						warning := event.New(event.KindWarning)
						warning.Text = decision.Notice
						send(warning)
						a.appendMessage(provider.Message{Role: "user", Content: decision.Notice})
					}
					continue
				}
				if decision.Kind == goalgraph.DecisionBlocked {
					blocked := fmt.Errorf("%w: %s", ErrGoalBlocked, decision.Reason)
					a.endTurn(ctx, send, iteration, GoalBlocked)
					return "", reportError(send, blocked)
				}
			}
			err = reportError(send, recovery.spent(err))
			return "", err
		}
		a.mu.Lock()
		a.usage.InputTokens += response.Usage.InputTokens
		a.usage.OutputTokens += response.Usage.OutputTokens
		a.usage.CachedTokens += response.Usage.CachedTokens
		a.usage.CacheWriteTokens += response.Usage.CacheWriteTokens
		a.usage.ReasoningTokens += response.Usage.ReasoningTokens
		a.usage.CostUSD += response.Usage.CostUSD
		a.usage.CostAvailable = a.usage.CostAvailable || response.Usage.CostAvailable
		a.usage.CostEstimated = a.usage.CostEstimated || response.Usage.CostEstimated
		if response.Usage.InputTokens > 0 {
			a.lastInputTokens = response.Usage.InputTokens
			a.usageWatermark = len(a.messages)
		}
		usage := a.usage
		onUsage := a.onUsage
		budget := a.tokenBudget
		costBudget := a.costBudgetUSD
		a.mu.Unlock()
		if onUsage != nil {
			onUsage(usage)
		}
		if response.Interrupted() && !a.graphEnabled() && !a.graphWorker {
			dropped := &provider.Error{Provider: providerName, Operation: "completion", Kind: provider.ErrorProtocol, Err: provider.ErrStreamInterrupted}
			if a.retryProvider(ctx, &recovery, dropped, streamedText.Load(), send) {
				iteration--
				continue
			}
			if ctx.Err() != nil {
				return "", reportError(send, ctx.Err())
			}
		} else {
			recovery.succeeded()
		}
		if holdText && len(response.ToolCalls) > 0 {
			publishText(response.Content)
		}
		terminationErr := response.CompletionError(a.providerName)
		if terminationErr != nil {
			terminationErr = recovery.spent(terminationErr)
		}
		assistant := provider.Message{Role: "assistant", Content: response.Content, ToolCalls: response.ToolCalls,
			Reasoning: reasoning.String(), ReasoningState: response.ReasoningState}
		if terminationErr != nil {
			// Keep partial prose, but never persist unaccepted calls as pending
			// execution that session recovery would need to reconcile later.
			// The signed blocks described a response that is no longer the
			// one kept, so they go too.
			assistant.ToolCalls = nil
			assistant.ReasoningState = nil
		}
		if terminationErr == nil || strings.TrimSpace(assistant.Content) != "" {
			a.appendMessage(assistant)
		}
		if err := a.checkPersistence(); err != nil {
			return response.Content, reportError(send, err)
		}
		if !streamedUsage.Load() && (response.Usage.InputTokens > 0 || response.Usage.OutputTokens > 0) {
			e := event.New(event.KindUsage)
			e.Usage = eventUsage(response.Usage)
			send(e)
		}
		if budget > 0 && usage.InputTokens+usage.OutputTokens > budget {
			err := fmt.Errorf("%w: provider reported %d tokens after a limit of %d", ErrTokenBudgetExceeded, usage.InputTokens+usage.OutputTokens, budget)
			a.exhaustGoalGraph(err.Error(), send)
			err = reportError(send, err)
			return response.Content, err
		}
		if costBudget > 0 {
			if !response.Usage.CostAvailable {
				err := fmt.Errorf("%w: provider did not return usable token accounting for configured pricing", ErrCostBudgetExceeded)
				a.exhaustGoalGraph(err.Error(), send)
				return response.Content, reportError(send, err)
			}
			if usage.CostUSD > costBudget {
				err := fmt.Errorf("%w: estimated spend $%.6f exceeded $%.6f", ErrCostBudgetExceeded, usage.CostUSD, costBudget)
				a.exhaustGoalGraph(err.Error(), send)
				return response.Content, reportError(send, err)
			}
		}
		if !a.graphEnabled() && response.EmptyCompleted() && !streamedToolCall.Load() {
			if emptyResponseRetries < 2 {
				emptyResponseRetries++
				warning := event.New(event.KindWarning)
				warning.Text = fmt.Sprintf("Provider returned an empty completed response (stop=%q, input=%d, output=%d). Retrying response %d of 2; completed tools will not be replayed.", response.Stop, response.Usage.InputTokens, response.Usage.OutputTokens, emptyResponseRetries)
				send(warning)
				continue
			}
			terminationErr = fmt.Errorf("provider response unavailable after 3 empty responses; work and recovery state are retained. Check the provider/proxy or switch provider before continuing: %w", terminationErr)
		} else {
			emptyResponseRetries = 0
		}
		if terminationErr == nil {
			if responsesSinceLimit++; responsesSinceLimit >= responsesToEarnContinuation {
				responseLimitContinuations = 0
			}
		}
		if terminationErr != nil {
			if errors.Is(terminationErr, provider.ErrResponseTruncated) {
				if responseLimitContinuations < 2 {
					responseLimitContinuations++
					responsesSinceLimit = 0
					notice := fmt.Sprintf("[Runtime response continuation %d of 2] The provider reached a response limit (stop=%q, input=%d, output=%d). This response's tool calls were discarded and none were executed. Prior completed tools and their results remain valid. Continue from the recorded state with one small next step: keep reasoning brief, issue a small complete tool call when needed, and split large file writes into smaller edits. Do not restart the task, repeat completed actions, or treat partial prose as evidence of completed work. If only an answer remains, give a concise complete answer.", responseLimitContinuations, response.Stop, response.Usage.InputTokens, response.Usage.OutputTokens)
					a.appendMessage(provider.Message{Role: "user", Content: notice})
					if err := a.checkPersistence(); err != nil {
						return response.Content, reportError(send, err)
					}
					warning := event.New(event.KindWarning)
					warning.Text = fmt.Sprintf("Model reached its response limit; continuing with a smaller next step (%d of 2). Prior work retained; incomplete tool calls discarded.", responseLimitContinuations)
					send(warning)
					continue
				}
				advice := "Continue to try another bounded turn, or switch model/adjust its response settings if this persists"
				if a.graphEnabled() || a.graphWorker {
					advice = "Use /orchestrate extend to resume with another allowance; switch model/adjust its response settings if this persists"
				}
				terminationErr = &provider.Error{Provider: a.providerName, Operation: "completion", Kind: provider.ErrorProtocol, Message: fmt.Sprintf("model response limit persisted after 2 automatic continuations (stop=%q, input=%d, output=%d); work is retained and incomplete tool calls were discarded. %s", response.Stop, response.Usage.InputTokens, response.Usage.OutputTokens, advice), Err: provider.ErrResponseTruncated}
				if a.graphEnabled() {
					if err := a.goalGraph.ExhaustBudget(context.WithoutCancel(ctx), terminationErr.Error()); err != nil {
						return response.Content, reportError(send, err)
					}
					a.emitGoalUpdates(send)
				}
			}
			a.appendMessage(provider.Message{Role: "user", Content: "[Runtime response status] " + terminationErr.Error()})
			if err := a.checkPersistence(); err != nil {
				return response.Content, reportError(send, err)
			}
			if a.graphEnabled() && !errors.Is(terminationErr, provider.ErrResponseTruncated) {
				if _, graphErr := a.recordProviderFailure(context.WithoutCancel(ctx), terminationErr, send); graphErr != nil {
					terminationErr = errors.Join(terminationErr, graphErr)
				}
			}
			terminationErr = reportError(send, terminationErr)
			a.endTurn(ctx, send, iteration, GoalOutcomeFor(terminationErr))
			return response.Content, terminationErr
		}
		if len(response.ToolCalls) == 0 {
			if a.graphEnabled() {
				decision, graphErr := a.assessGoalCompletion(ctx, response.Content, send)
				if graphErr != nil {
					graphErr = reportError(send, graphErr)
					return response.Content, graphErr
				}
				switch decision.Kind {
				case goalgraph.DecisionDone:
					a.endTurn(ctx, send, iteration, GoalDone)
					return goalDoneAnswer(response.Content, a.goalGraph), nil
				case goalgraph.DecisionBlocked:
					blocked := reportError(send, fmt.Errorf("%w: %s", ErrGoalBlocked, decision.Reason))
					a.endTurn(ctx, send, iteration, GoalBlocked)
					return response.Content, blocked
				case goalgraph.DecisionContinue, goalgraph.DecisionAccepted, goalgraph.DecisionRetry:
					// Accepted and retryable decisions close the current attempt. An
					// instruction to continue the same attempt remains bounded by its
					// progress lease and the whole-graph envelope.
					if decision.Kind == goalgraph.DecisionContinue {
						if node, attempt, exhausted := a.goalCompletionGapBudget(); exhausted {
							blockedErr := reportError(send, a.blockStalledGoalCompletion(ctx, node, attempt, send))
							a.endTurn(ctx, send, iteration, GoalBlocked)
							return response.Content, blockedErr
						}
						if node, attempt, exhausted := a.goalAttemptNoProgressBudget(); exhausted {
							reason := fmt.Sprintf("goal graph node %d attempt %d made no novel durable progress for %d provider iterations", node.ID, attempt.Number, a.maxIterations)
							a.exhaustGoalGraph(reason, send)
							budgetErr := reportError(send, fmt.Errorf("%w: no novel durable progress for %d iterations in node %d attempt %d; graph work remains", ErrIterationBudgetExceeded, a.maxIterations, node.ID, attempt.Number))
							a.endTurn(ctx, send, iteration, GoalBudgetExhausted)
							return response.Content, budgetErr
						}
					}
					if decision.Kind == goalgraph.DecisionAccepted || decision.Kind == goalgraph.DecisionRetry {
						if graphErr := a.ensureGoalAttempt(ctx, send); graphErr != nil {
							if errors.Is(graphErr, goalgraph.ErrGraphPaused) {
								a.endTurn(ctx, send, iteration, GoalPaused)
								return "Orchestrated Goal paused at a safe scheduling boundary. Use /orchestrate resume to continue.", nil
							}
							if errors.Is(graphErr, ErrGoalAwaitingReview) {
								a.endTurn(ctx, send, iteration, GoalAwaitingReview)
								return goalAwaitingReviewAnswer(graphErr, a.goalGraph), nil
							}
							graphErr = reportError(send, graphErr)
							return response.Content, graphErr
						}
						if decision.Kind == goalgraph.DecisionAccepted {
							if err := a.compactAcceptedGoalNode(ctx, decision.Notice, send); err != nil {
								return response.Content, reportError(send, err)
							}
							continue
						}
					}
					if strings.TrimSpace(decision.Notice) != "" {
						if decision.Kind != goalgraph.DecisionAccepted {
							warning := event.New(event.KindWarning)
							warning.Text = decision.Notice
							send(warning)
						}
						a.appendMessage(provider.Message{Role: "user", Content: decision.Notice})
						if err := a.checkPersistence(); err != nil {
							return response.Content, reportError(send, err)
						}
					}
					continue
				default:
					return response.Content, reportError(send, errors.New("goal graph returned an unknown completion decision"))
				}
			}
			decision := completion.assess()
			switch {
			case decision.done:
				if policy == completionpolicy.Nudge && ledger.shouldNudge() {
					notice := ledger.nudge()
					warning := event.New(event.KindWarning)
					warning.Text = notice
					send(warning)
					a.appendMessage(provider.Message{Role: "user", Content: notice})
					if err := a.checkPersistence(); err != nil {
						return response.Content, reportError(send, err)
					}
					continue
				}
				hookRan := false
				if !a.subagent {
					var feedback string
					feedback, hookRan = a.gateStop(ctx, iteration, stopContinuations)
					if feedback != "" {
						stopContinuations++
						warning := event.New(event.KindWarning)
						warning.Text = feedback
						send(warning)
						a.appendMessage(provider.Message{Role: "user", Content: feedback})
						if err := a.checkPersistence(); err != nil {
							return response.Content, reportError(send, err)
						}
						continue
					}
				}
				if err := completion.saveRecovery(true); err != nil {
					return "", reportError(send, err)
				}
				if holdText {
					publishText(response.Content)
				}
				summary := ""
				if ledger != nil {
					summary = ledger.summary(board.Current())
				}
				a.endTurnDone(ctx, send, iteration, summary, hookRan)
				return response.Content, nil
			case decision.blocked:
				blocked := reportError(send, fmt.Errorf("%w: %s", ErrGoalBlocked, decision.reason))
				a.endTurn(ctx, send, iteration, GoalBlocked)
				return response.Content, blocked
			case decision.needsVerification:
				verificationErr := reportError(send, fmt.Errorf("%w: %s", ErrGoalNeedsVerification, decision.reason))
				a.endTurn(ctx, send, iteration, GoalNeedsVerification)
				return response.Content, verificationErr
			default:
				if pendingFinal == "" && decision.reuseCandidate && strings.TrimSpace(response.Content) != "" {
					pendingFinal = response.Content
					pendingFinalReusable = true
				}
				warning := event.New(event.KindWarning)
				warning.Text = decision.notice
				send(warning)
				a.appendMessage(provider.Message{Role: "user", Content: decision.notice})
				if err := a.checkPersistence(); err != nil {
					return response.Content, reportError(send, err)
				}
				continue
			}
		}
		early := &readAhead{}
		callCtx := context.WithValue(ctx, readAheadKey{}, early)
		for index, call := range response.ToolCalls {
			if ctx.Err() != nil {
				a.answerUnrun(response.ToolCalls[index:])
				break
			}
			if pendingFinal != "" && !completionMetaTool(call.Name) {
				pendingFinalReusable = false
			}
			if err := a.checkPersistence(); err != nil {
				return response.Content, reportError(send, err)
			}
			early.startReads(ctx, a, response.ToolCalls[index:], plan)
			result, observation, fatalErr := a.executeTool(callCtx, call, plan, completion, send)
			if fatalErr != nil {
				a.answerUnrun(response.ToolCalls[index:])
				if errors.Is(fatalErr, context.Canceled) || ctx.Err() != nil {
					if budgetErr := a.aggregateBudgetError(send); budgetErr != nil {
						return response.Content, reportError(send, budgetErr)
					}
					cancelErr := fatalErr
					if ctx.Err() != nil {
						cancelErr = ctx.Err()
					}
					a.cancelGoalGraph(cancelErr.Error(), send)
					fatalErr = cancelErr
				}
				return response.Content, reportError(send, fatalErr)
			}
			if !a.graphEnabled() && !a.graphWorker {
				result.Content += repeats.note(call, result.Content)
			}
			a.appendMessage(provider.Message{Role: "tool", ToolCallID: call.ID, Content: result.Content, Parts: result.Parts, ToolFailed: observation.Failed})
			if a.graphEnabled() {
				if observation.Failed {
					if graphErr := a.recordGoalFailure(ctx, observation, send); graphErr != nil {
						return response.Content, reportError(send, graphErr)
					}
				}
			} else {
				completion.observe(observation)
				ledger.observe(observation)
				if err := completion.finishEffect(observation); err != nil {
					return response.Content, reportError(send, err)
				}
			}
		}
		if ctx.Err() != nil {
			// The top of the loop reports this, whatever else is pending.
			continue
		}
		if !a.graphEnabled() && pendingFinal != "" && pendingFinalReusable {
			decision := completion.assess()
			switch {
			case decision.done:
				if err := completion.saveRecovery(true); err != nil {
					return "", reportError(send, err)
				}
				if holdText {
					publishText(pendingFinal)
				}
				a.endTurn(ctx, send, iteration, GoalDone)
				return pendingFinal, nil
			case decision.blocked:
				blocked := reportError(send, fmt.Errorf("%w: %s", ErrGoalBlocked, decision.reason))
				a.endTurn(ctx, send, iteration, GoalBlocked)
				return pendingFinal, blocked
			case decision.needsVerification:
				verificationErr := reportError(send, fmt.Errorf("%w: %s", ErrGoalNeedsVerification, decision.reason))
				a.endTurn(ctx, send, iteration, GoalNeedsVerification)
				return pendingFinal, verificationErr
			default:
				warning := event.New(event.KindWarning)
				warning.Text = decision.notice
				send(warning)
				a.appendMessage(provider.Message{Role: "user", Content: decision.notice})
				if err := a.checkPersistence(); err != nil {
					return pendingFinal, reportError(send, err)
				}
			}
		}
		if !a.graphEnabled() && completion.progressVersion != standardProgressVersion {
			standardProgressVersion = completion.progressVersion
			standardLastProgressIteration = iteration
		}
	}
}

func (a *Agent) endTurn(ctx context.Context, send Emit, iteration int, outcome GoalOutcome) {
	send(event.New(event.KindTurnEnd))
	a.lifecycle.Fire(ctx, hooks.Payload{Event: "stop", Workspace: a.workspace, Subject: "stop", Detail: map[string]any{"iterations": iteration, "outcome": string(outcome)}})
}

// endTurnDone ends a finished Standard turn. summary is the runtime's own
// one-line account of what it observed, carried on turn.end for the user; it
// is never sent to the model. hookRan is true when gateStop already ran the
// stop hooks for this ending, so they are not run a second time.
func (a *Agent) endTurnDone(ctx context.Context, send Emit, iteration int, summary string, hookRan bool) {
	end := event.New(event.KindTurnEnd)
	end.Text = summary
	send(end)
	if !hookRan {
		a.lifecycle.Fire(ctx, hooks.Payload{Event: "stop", Workspace: a.workspace, Subject: "stop", Detail: map[string]any{"iterations": iteration, "outcome": string(GoalDone)}})
	}
}

// applySteering installs queued parent guidance as an explicit conversational
// update only between iterations. It cannot affect an in-flight provider call,
// executing tool, or pending permission decision.
func (a *Agent) applySteering() {
	a.mu.RLock()
	take := a.takeSteering
	// A delegated child is steered by its parent; the primary agent is
	// steered by the person at the keyboard. Naming the wrong one would tell
	// the model an instruction came from somewhere it did not, which is
	// exactly the distinction the rest of the prompt asks it to respect.
	source := "User"
	if a.subagent {
		source = "Parent"
	}
	a.mu.RUnlock()
	if take == nil {
		return
	}
	for _, guidance := range take() {
		guidance = strings.TrimSpace(guidance)
		if guidance == "" {
			continue
		}
		message := provider.Message{Role: "user", Content: source + " steering update (follow this for the remaining task; it does not grant permissions):\n" + guidance}
		a.appendMessage(message)
		if source == "User" {
			a.recordUserPrompt()
		}
		// Under a graph, the next accepted node replaces the whole active
		// context. Guidance the user was told applies to the remaining task has
		// to survive that boundary, so it is retained separately and bounded to
		// the same depth the steering queue itself allows.
		a.mu.Lock()
		if a.goalGraph != nil {
			a.goalSteering = append(a.goalSteering, message)
			if len(a.goalSteering) > maxPendingSteering {
				a.goalSteering = a.goalSteering[len(a.goalSteering)-maxPendingSteering:]
			}
		}
		a.mu.Unlock()
	}
}

// retainPromptParts moves in-memory user images into the durable session only
// after lifecycle hooks accept the prompt. This prevents blocked prompts from
// consuming attachment quota or leaving unreferenced files behind.
func (a *Agent) retainPromptParts(parts []provider.ContentPart) ([]provider.ContentPart, error) {
	retained := make([]provider.ContentPart, 0, len(parts))
	savedIDs := make([]string, 0, len(parts))
	cleanup := func() {
		if a.attachments == nil {
			return
		}
		for _, id := range savedIDs {
			_ = a.attachments.Remove(id)
		}
	}
	for _, part := range parts {
		if part.AttachmentID != "" && len(part.Data) == 0 {
			retained = append(retained, part)
			continue
		}
		if len(part.Data) == 0 {
			cleanup()
			return nil, fmt.Errorf("image %q has neither data nor a session attachment reference", part.Name)
		}
		if a.attachments == nil || !a.attachments.Available() {
			retained = append(retained, part)
			continue
		}
		saved, err := a.attachments.SaveBytes(part.Name, part.MediaType, part.Data)
		if err != nil {
			cleanup()
			return nil, err
		}
		retained = append(retained, saved)
		savedIDs = append(savedIDs, saved.AttachmentID)
	}
	return retained, nil
}

// withOverriddenContent replaces a write_file call's proposed content with
// a selectively-applied version (the user approved only some hunks). It is
// the only tool hunk review currently supports.
// editedCommand puts a command the user rewrote in the approval dialog
// through the same assessment and policy as any other, and returns what to
// run. The person typing it is the approval; a hard denial or a deny rule is
// not theirs to waive there, and comes back as an error.
func (a *Agent) editedCommand(item tools.Tool, permissionTool string, args json.RawMessage, proposed tools.Action, command string) (json.RawMessage, tools.Action, permission.Grant, error) {
	var decoded map[string]any
	if err := json.Unmarshal(args, &decoded); err != nil {
		return args, proposed, permission.Grant{}, err
	}
	decoded["command"] = command
	// A verification claim described the proposed command, not this one.
	delete(decoded, "verification")
	edited, err := json.Marshal(decoded)
	if err != nil {
		return args, proposed, permission.Grant{}, err
	}
	action, err := item.Assess(edited)
	if err != nil {
		return args, proposed, permission.Grant{}, fmt.Errorf("%w: the edited command could not be assessed: %v", permission.ErrDenied, err)
	}
	grant, err := a.permissions.AuthorizeEdited(permissionTool, proposed.Command, action)
	return edited, action, grant, err
}

func withOverriddenContent(toolName string, args json.RawMessage, content string) (json.RawMessage, error) {
	if toolName != "write_file" {
		return nil, fmt.Errorf("hunk selection is not supported for %q", toolName)
	}
	var decoded map[string]any
	if err := json.Unmarshal(args, &decoded); err != nil {
		return nil, err
	}
	decoded["content"] = content
	return json.Marshal(decoded)
}

func errorEvent(err error) event.Event {
	e := event.New(event.KindError)
	e.Error = err.Error()
	e.FailureID = failureid.ID(err)
	if providerErr, ok := provider.AsError(err); ok {
		e.Provider = &event.ProviderFailure{
			Name: providerErr.Provider, Operation: providerErr.Operation,
			Kind: string(providerErr.Kind), StatusCode: providerErr.StatusCode,
			Retryable: providerErr.Retryable, RetryAfterMS: providerErr.RetryAfter.Milliseconds(),
			RequestID: providerErr.RequestID,
		}
	}
	return e
}

func reportError(send Emit, err error) error {
	err = failureid.Ensure(err)
	if send != nil {
		send(errorEvent(err))
	}
	return err
}

func (a *Agent) executeTool(ctx context.Context, call provider.ToolCall, plan bool, completion *completionController, send Emit) (tools.Result, toolObservation, error) {
	item, hasItem := a.registry.Get(call.Name)
	observation := toolObservation{CallID: call.ID, Name: call.Name, RetryKey: toolRetryKey(call), ExecutionPrevented: true}
	if call.Name == "run_command" {
		observation.LegacyRetryKey = canonicalRetryKey(call, false)
		observation.PriorScopedRetryKey = priorScopedRetryKey(call)
	}
	if call.Name == "validate_artifact" {
		if validator, ok := item.(interface {
			ValidationRequirement(json.RawMessage) *tools.ArtifactValidationRequirement
		}); ok {
			observation.ValidationRequest = validator.ValidationRequirement(call.Arguments)
		}
	}
	if hasItem && !a.toolAvailable(item, plan) {
		observation.Failed = true
		observation.FailureKind = goalgraph.FailureTool
		graphOwnedUnavailable := a.graphEnabled() && graphOwnedTool(call.Name)
		if !graphOwnedUnavailable {
			observation.FailureDetail = "tool is not available to this agent"
			return tools.Result{Content: "Tool blocked: " + call.Name + " is not available to this agent."}, observation, nil
		}
		observation.FailureDetail = "tool is not available in the current mode"
		// Whole-plan mutation and model-directed delegation are deliberately
		// hidden after graph approval. A remembered/fabricated call must not
		// reach the implementation, but it is a controller-protocol mistake,
		// not evidence that the active work node failed.
		observation.IgnoreGraphFailure = true
		return tools.Result{Content: "Tool blocked: " + call.Name + " is not available in the current mode. Use the runtime-owned goal graph controls and ordinary tools exposed for this request."}, observation, nil
	}
	a.mu.RLock()
	allowedSkills := a.allowedSkills
	a.mu.RUnlock()
	if call.Name == "load_skill" && len(allowedSkills) > 0 {
		var input struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(call.Arguments, &input) == nil && !allowedSkills[input.Name] {
			observation.Failed = true
			observation.FailureKind = goalgraph.FailureTool
			observation.FailureDetail = "skill is not available to the active agent profile"
			return tools.Result{Content: "Tool blocked: skill " + input.Name + " is not available to the active agent profile."}, observation, nil
		}
	}
	// A lean turn keeps no evidence ledger, so it neither captures project
	// scopes automatically nor honors a verification scope the model sends.
	lean := a.lean()
	if _, native := item.(*tools.RunCommandTool); native && !a.graphEnabled() && !a.graphWorker {
		switch {
		case plan:
			// Reached only by a read-only delegate, which verifies nothing:
			// a verification claim names files to read and evidence to keep,
			// and neither belongs to an investigator.
			call.Arguments = stripVerification(call.Arguments)
		case lean:
			call.Arguments = stripVerification(call.Arguments)
		default:
			call.Arguments = automaticProjectVerification(call.Arguments, a.workspace)
		}
	}
	action, err := a.registry.Assess(call.Name, call.Arguments)
	if call.ArgumentError != "" {
		err = tools.InputError(errors.New(call.ArgumentError + ". The call was not run. Send it again with complete, valid JSON; if the content is long, send it in smaller parts"))
	}
	if !hasItem {
		// Naming the tools that exist is what lets the next call be right.
		names := make([]string, 0, 32)
		for _, definition := range a.toolDefinitions(plan) {
			names = append(names, definition.Name)
		}
		err = fmt.Errorf("there is no tool called %q; the tools are: %s", call.Name, strings.Join(names, ", "))
	}
	if err != nil {
		observation.Failed = true
		observation.FailureKind = goalgraph.FailureTool
		observation.FailureDetail = err.Error()
		observation.ArgumentRejected = true
		observation.InputCorrection = tools.IsInputError(err)
		observation.IgnoreGraphFailure = observation.InputCorrection
		observation.Retryable = true
		return tools.Result{Content: "Tool error: " + err.Error()}, observation, nil
	}
	observation.Action = action
	if call.Name == "delegate" && a.TaskMode() == taskmode.Work && action.Risk == tools.RiskWrite {
		observation.Failed = true
		observation.FailureKind = goalgraph.FailureTool
		observation.FailureDetail = "Work mode does not support write-capable delegates"
		observation.Retryable = true
		return tools.Result{Content: "Tool blocked: Work mode currently uses Standard execution and cannot delegate write-capable work because delegate isolation requires a Git repository. Continue in the primary workspace, delegate only read-only investigation, or switch to Developer mode."}, observation, nil
	}
	if content, detail := a.planningRefusal(item, action, plan); content != "" {
		observation.Failed = true
		observation.FailureKind = goalgraph.FailureTool
		observation.FailureDetail = detail
		return tools.Result{Content: content}, observation, nil
	}
	permissionTool := call.Name
	hookTool := call.Name
	if identity, ok := item.(tools.PermissionIdentity); hasItem && ok {
		permissionTool = identity.PermissionToolName()
	}
	if identity, ok := item.(tools.HookIdentity); hasItem && ok {
		hookTool = identity.HookToolName()
	}
	// A native command can be rewritten in the approval dialog. Nothing else
	// can: the edited text is re-assessed below, and only this tool has an
	// assessment that an edited command can be put back through.
	_, editable := item.(*tools.RunCommandTool)
	var grant permission.Grant
	if editable && hasItem {
		grant, err = a.permissions.AuthorizeEditable(ctx, permissionTool, action)
	} else {
		grant, err = a.permissions.Authorize(ctx, permissionTool, action)
	}
	args := call.Arguments
	editedFrom := ""
	if err == nil && grant.CommandOverride != nil {
		// Report the proposal as edited, then rule on what will actually run.
		proposed := event.New(event.KindPermissionDecision)
		proposed.Permission = &event.Permission{Tool: permissionTool, Summary: action.Summary, Risk: string(action.Risk), Source: "interactive", Rule: "edited by the user before approval", Allowed: false}
		send(proposed)
		editedFrom = action.Command
		args, action, grant, err = a.editedCommand(item, permissionTool, args, action, *grant.CommandOverride)
		observation.Action = action
		if err == nil {
			// The person approving may rewrite the command, but not into
			// one this agent could not have proposed.
			if content, detail := a.planningRefusal(item, action, plan); content != "" {
				err = fmt.Errorf("%w: %s", permission.ErrDenied, detail)
			}
		}
	}
	if err == nil && grant.Source == permission.SandboxGrant {
		// The approval rests on the sandbox, so the run must too.
		ctx = tools.RequireSandbox(ctx)
	}
	if hasItem {
		if observer, ok := item.(tools.AuthorizationObserver); ok {
			observer.ObserveAuthorization(call.Arguments, err)
		}
	}
	decided := event.New(event.KindPermissionDecision)
	decided.Permission = &event.Permission{Tool: permissionTool, Summary: action.Summary, Risk: string(action.Risk), Source: grant.Source, Rule: grant.Rule, Allowed: err == nil}
	send(decided)
	if persistenceErr := a.checkPersistence(); persistenceErr != nil {
		return tools.Result{}, observation, persistenceErr
	}
	allowed := err == nil
	a.lifecycle.Fire(ctx, hooks.Payload{Event: "permission_decision", Workspace: a.workspace, Subject: permissionTool, Tool: permissionTool, Summary: action.Summary, Allowed: &allowed, Detail: map[string]any{"risk": string(action.Risk), "source": grant.Source, "rule": grant.Rule}})
	if err != nil {
		observation.Failed = true
		observation.FailureKind = goalgraph.FailurePermission
		observation.FailureDetail = err.Error()
		var denial *permission.Denial
		if errors.As(err, &denial) && denial.Guidance != "" {
			// The person said what to do instead. That is an instruction from
			// the user, delivered where the model is looking.
			return tools.Result{Content: "Tool denied by the user, who said: " + denial.Guidance + "\nDo not repeat this call. Follow that instruction."}, observation, nil
		}
		return tools.Result{Content: "Tool denied: " + err.Error()}, observation, nil
	}
	if hookErr := a.lifecycle.Gate(ctx, hooks.Payload{Event: "tool_start", Workspace: a.workspace, Subject: hookTool, Tool: hookTool, Summary: action.Summary, Args: args, Paths: action.Paths}); hookErr != nil {
		if observer, ok := item.(tools.ExecutionObserver); hasItem && ok {
			observer.ObserveExecution(args, hookErr)
		}
		observation.Failed = true
		observation.FailureKind = goalgraph.FailureHook
		observation.FailureDetail = hookErr.Error()
		return tools.Result{Content: "Tool blocked by hook: " + hookErr.Error()}, observation, nil
	}
	if grant.ContentOverride != nil {
		var overridden error
		args, overridden = withOverriddenContent(call.Name, args, *grant.ContentOverride)
		if overridden != nil {
			observation.Failed = true
			observation.FailureKind = goalgraph.FailureTool
			observation.FailureDetail = overridden.Error()
			observation.Retryable = true
			return tools.Result{Content: "Tool error: " + overridden.Error()}, observation, nil
		}
	}
	var scoped *scopedVerification
	if _, native := item.(*tools.RunCommandTool); native && !a.graphEnabled() {
		scopeReadDenied := false
		var scopeErr error
		scoped, scopeErr = prepareScopedVerification(ctx, args, action, a.workspace, func(paths []string) error {
			if len(paths) == 0 {
				return nil
			}
			scopedAction := action
			scopedAction.Paths = paths
			scopedGrant, err := a.permissions.Authorize(ctx, "run_command", scopedAction)
			decision := event.New(event.KindPermissionDecision)
			decision.Permission = &event.Permission{Tool: "run_command", Summary: "read project verification inputs", Risk: string(scopedAction.Risk), Source: scopedGrant.Source, Rule: scopedGrant.Rule, Allowed: err == nil}
			send(decision)
			if err != nil {
				scopeReadDenied = true
				return err
			}
			if err := a.checkPersistence(); err != nil {
				return err
			}
			err = a.lifecycle.Gate(ctx, hooks.Payload{Event: "tool_start", Workspace: a.workspace, Subject: hookTool, Tool: hookTool, Summary: "read project verification inputs", Args: args, Paths: paths})
			scopeReadDenied = err != nil
			return err
		})
		if scopeErr != nil {
			if !scopeReadDenied {
				observation.RejectedVerification, _ = tools.ParseCommandVerification(args)
				var input *verificationInputError
				observation.InputCorrection = errors.As(scopeErr, &input)
				observation.IgnoreGraphFailure = observation.InputCorrection
			}
			observation.Failed = true
			observation.FailureKind = goalgraph.FailureTool
			observation.FailureDetail = scopeErr.Error()
			return tools.Result{Content: "Tool error: " + scopeErr.Error()}, observation, nil
		}
	}
	if scoped != nil {
		observation.VerificationPurpose = scoped.purpose
	}
	graphStarted, graphErr := a.beginGoalTool(ctx, call.Name, action, send)
	if graphErr != nil {
		observation.Failed = true
		observation.FailureKind = goalgraph.FailureStateUnavailable
		observation.FailureDetail = graphErr.Error()
		observation.GraphRecorded = graphStarted
		if errors.Is(graphErr, goalgraph.ErrWorkspaceState) {
			return tools.Result{Content: "Tool blocked by goal graph: " + graphErr.Error()}, observation, nil
		}
		return tools.Result{}, observation, graphErr
	}
	start := event.New(event.KindToolStart)
	start.Tool = &event.Tool{Name: call.Name, Summary: action.Summary}
	send(start)
	if persistenceErr := a.checkPersistence(); persistenceErr != nil {
		return tools.Result{}, observation, persistenceErr
	}
	onOutput := func(chunk string) {
		e := event.New(event.KindToolOutput)
		e.Tool = &event.Tool{Name: call.Name, Output: chunk}
		send(e)
	}
	if !a.graphEnabled() {
		if err := completion.beginEffect(call.Name, action, observation.RetryKey); err != nil {
			return tools.Result{}, observation, err
		}
	}
	observation.Started = time.Now().UTC()
	observation.ExecutionPrevented = false
	observation.Effects = executionEffects(call.Name, action)
	if lean && call.Name == "run_command" && !plan {
		// Under the lean prompt the model is told plainly what happened and
		// decides what to do, so a command that outlives its timeout can be
		// left running. The strict controller keeps the termination it has
		// always reasoned about.
		ctx = tools.KeepRunningOnTimeout(ctx)
	}
	result, err := a.execute(ctx, call, args, onOutput)
	stillRunning := false
	if running, ok := tools.StillRunning(err); ok {
		// Not a failure and not a result: the command has not ended.
		stillRunning = true
		err = nil
		result.Content += fmt.Sprintf("The command was still running after %d seconds, so it was left running as background process %d and is NOT finished. Nothing above shows how it will end.\n- process_output with id %d shows its output so far and whether it has exited.\n- stop_process with id %d stops it.\nDo not run the command again while it is running, and do not report it as done until process_output shows it exited.", running.Seconds, running.ID, running.ID, running.ID)
	}
	if editedFrom != "" {
		// The model asked for one command and is about to read the output of
		// another. Say so first, or it will reason from the wrong premise.
		result.Content = "The user edited this command before approving it. What ran was:\n" + action.Command + "\n\n" + result.Content
	}
	observation.CommandExited = call.Name == "run_command" && tools.CommandExitedNormally(err)
	observation.Finished = time.Now().UTC()
	a.permissions.RecordOutcome(permissionTool, action, err)
	if len(result.Content) > a.maxToolOutput {
		original := result.Content
		if a.artifacts != nil && call.Name != "read_tool_result" {
			ref, artifactErr := a.artifacts.SaveArtifact(call.Name, original)
			if artifactErr == nil {
				completeness := "complete bounded copy"
				if !ref.Complete {
					completeness = "retained prefix"
				}
				result.Content = clipMiddle(original, a.maxToolOutput, func(omitted int) string {
					return fmt.Sprintf("%d bytes of output omitted here from active context; %s saved as session artifact %s (%d of %d returned bytes). Use read_tool_result with this id and byte ranges to inspect it without rerunning %s.", omitted, completeness, ref.ID, ref.StoredBytes, ref.ReturnedBytes, call.Name)
				})
			} else {
				result.Content = clipMiddle(original, a.maxToolOutput, func(omitted int) string {
					return fmt.Sprintf("tool output truncated: %d bytes omitted here; retaining the omitted output failed", omitted)
				})
				warning := event.New(event.KindWarning)
				warning.Text = "could not retain oversized output from " + call.Name + ": " + artifactErr.Error()
				send(warning)
			}
		} else {
			result.Content = clipMiddle(original, a.maxToolOutput, func(omitted int) string {
				return fmt.Sprintf("tool output truncated: %d bytes omitted here", omitted)
			})
		}
	}
	returnedParts := len(result.Parts)
	result.Parts = a.retainToolParts(call.Name, result.Parts, send)
	if returnedParts > 0 && len(result.Parts) == 0 {
		result.Content += "\nNo image pixels were delivered to the model (provider support or attachment retention was unavailable). Do not claim visual inspection; preserve the image for human review."
	}
	if err != nil {
		observation.Failed = true
		observation.FailureKind = goalgraph.FailureTool
		observation.FailureDetail = err.Error()
		observation.Retryable = true
		if result.Content != "" {
			result.Content += "\n"
		}
		result.Content += "Tool error: " + err.Error()
		if lean {
			// One plain sentence, and only where it changes what to do next.
			if observation.Effects.Unknown && !commandFailureAllowsRepair(observation) {
				result.Content += "\nThe outcome is unknown: check the current state before repeating this."
			}
		} else if completionMetaTool(call.Name) {
			result.Content += "\nThis housekeeping error does not invalidate task work or require a recovery receipt. Correct it only if needed for the task; finish when the requested work and checks are complete."
		} else if commandFailureAllowsRepair(observation) {
			result.Content += "\nThe command finished unsuccessfully; diagnosis and repair may continue without recovery acknowledgement. No automatic retry was performed. Local or remote effects may have partially completed: inspect the result before deliberately retrying, especially an external mutation. A normal exit does not prove the work succeeded."
		} else if observation.Effects.Unknown {
			result.Content += "\nEffect status: this executed tool may have changed local or external state before failing. Inspect outputs or use a safe read-back before another write; do not blindly replay an external action with an uncertain outcome."
		}
	}
	if call.Name == "run_command" && scoped == nil {
		assessment := assessVerificationCommand(action.Command, a.workspace)
		observation.Verification = assessment.Recognized && !stillRunning
		observation.VerificationCheck = assessment
		if stillRunning {
			// A test suite that has not finished has not passed.
			observation.VerificationCheck.Recognized = false
			observation.StillRunning = true
		}
		if err == nil && assessment.Recognized && !stillRunning {
			result.Evidence = &tools.Evidence{Kind: "verification", Subject: action.Command, Detail: "recognized verification command exited successfully"}
		}
		standardAwaitingVerification := completion != nil && completion.awaitingVerificationGuidance()
		switch {
		case lean:
			// Whether a command counts as verification is for the footer to
			// report to the user. The model is not graded on it here.
		case err == nil && assessment.Recognized && standardAwaitingVerification:
			if result.Content != "" {
				result.Content += "\n\n"
			}
			result.Content += "Collomia verification evidence: recorded for the current tracked-write state. It remains current unless a later tool changes files."
		case err == nil && assessment.VerificationLike && !assessment.Recognized:
			notice := "Collomia verification evidence was not recorded: " + assessment.Reason
			if assessment.Suggestion != "" {
				notice += " Run the verification directly so its own exit status is preserved: " + assessment.Suggestion
			}
			a.recordRefusedVerification(assessment.Suggestion)
			if result.Content != "" {
				result.Content += "\n\n"
			}
			result.Content += notice
		// Only once the runtime has already named a verification gap. Before
		// that, every ordinary mkdir and ls is equally "not verification", and
		// saying so would be noise attached to work that is going fine.
		case err == nil && assessment.Refused && (a.goalAwaitingVerification() || standardAwaitingVerification):
			notice := refusedVerificationNotice(action.Command, assessment.Reason, a.workspace)
			if a.TaskMode() == taskmode.Work && !a.graphEnabled() {
				notice = workValidationNotice(action.Command, assessment.Reason)
			}
			a.recordUnrecognizedVerification(boundedVerificationCommand(action.Command))
			if result.Content != "" {
				result.Content += "\n\n"
			}
			result.Content += notice
		case err == nil && assessment.Unrecognized && (a.goalAwaitingVerification() || standardAwaitingVerification):
			notice := unrecognizedVerificationNotice(action.Command, a.workspace)
			if a.TaskMode() == taskmode.Work && !a.graphEnabled() {
				notice = workValidationNotice(action.Command, "the command is not a runtime-recognized build, lint, or test entry point")
			}
			a.recordUnrecognizedVerification(boundedVerificationCommand(action.Command))
			if result.Content != "" {
				result.Content += "\n\n"
			}
			result.Content += notice
		}
	}
	if scoped != nil && err == nil && !stillRunning {
		if scopeErr := scoped.finish(ctx); scopeErr != nil {
			observation.Failed = true
			observation.CommandExited = true // command completed; its evidence was rejected
			observation.FailureKind = goalgraph.FailureTool
			observation.FailureDetail = scopeErr.Error()
			observation.Verification = false
			result.Evidence = nil
			err = scopeErr
			result.Content += "\nTool error: " + scopeErr.Error()
		} else {
			observation.ScopedFiles = scoped.files
			result.Evidence = &tools.Evidence{Kind: "scoped_verification", Subject: action.Command, Detail: scoped.purpose, Files: scoped.digests(a.workspace), Checks: map[string]string{"execution": "passed", "file_freshness": "passed", "coverage": "not_assessed"}}
			result.Content += scoped.summary()
		}
	}
	if err == nil && call.Name == "validate_artifact" && result.Evidence != nil && result.Evidence.Kind == "artifact_validated" {
		observation.ArtifactValidation = true
		observation.ArtifactEvidence = result.Evidence
		var artifactArgs struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(args, &artifactArgs) == nil {
			observation.ArtifactPath = artifactArgs.Path
		}
		if completion != nil && completion.awaitingVerificationGuidance() {
			if result.Content != "" {
				result.Content += "\n\n"
			}
			result.Content += "Collomia validation evidence: recorded for this artifact and its current digest. Work completion rechecks the final bytes, including changes made by shell commands or outside the agent."
		}
	}
	observation.ResultSummary = result.Content
	done := event.New(event.KindToolResult)
	done.Tool = &event.Tool{Name: call.Name, Summary: action.Summary, Output: result.Content, IsError: err != nil, Evidence: eventEvidence(result.Evidence)}
	send(done)
	endPayload := hooks.Payload{Event: "tool_end", Workspace: a.workspace, Subject: hookTool, Tool: hookTool, Summary: action.Summary, Detail: map[string]any{"output_bytes": len(result.Content), "image_parts": len(result.Parts)}}
	if err != nil {
		endPayload.Error = err.Error()
	}
	a.lifecycle.Fire(ctx, endPayload)
	if graphStarted {
		observation.GraphRecorded = true
		if graphErr := a.finishGoalTool(ctx, observation, send); graphErr != nil {
			return result, observation, graphErr
		}
		if !observation.Failed && observation.Name == "run_command" && observation.Verification {
			if result.Content != "" {
				result.Content += "\n\n"
			}
			result.Content += "Collomia verification evidence: recorded against the post-command workspace state. It remains current unless a later tool changes that state.\n\nNode boundary: this proof belongs to the current runtime-selected node. If its acceptance criteria are satisfied, your next response must be tool-free so the runtime can accept it. Do not start another node until the runtime selects it. If they are not satisfied, continue only the current node."
		}
	} else if a.graphEnabled() && goalgraph.MetaTool(call.Name) {
		// The graph-control tool performs its own validated transition. Drain
		// those updates without treating the meta operation as node evidence.
		a.emitGoalUpdates(send)
		observation.GraphRecorded = err == nil
	}
	if err == nil && action.Risk == tools.RiskWrite && len(action.Paths) > 0 {
		if trackedFileMutationTool(call.Name) {
			for _, path := range action.Paths {
				operation := "edit"
				if call.Name == "write_file" {
					operation = "write"
				}
				if _, statErr := os.Stat(path); errors.Is(statErr, os.ErrNotExist) {
					operation = "delete"
				}
				changed := event.New(event.KindFileChange)
				changed.File = &event.FileChange{Path: path, Operation: operation}
				send(changed)
			}
		}
		a.lifecycle.Fire(ctx, hooks.Payload{Event: "file_change", Workspace: a.workspace, Subject: call.Name, Tool: call.Name, Paths: action.Paths})
	}
	return result, observation, nil
}

func eventEvidence(value *tools.Evidence) *event.Evidence {
	if value == nil {
		return nil
	}
	return &event.Evidence{Kind: value.Kind, Subject: value.Subject, Digest: value.Digest, Detail: value.Detail, Checks: value.Checks, Files: value.Files}
}

func trackedFileMutationTool(name string) bool {
	switch name {
	case "write_file", "edit_file", "apply_patch", "format_file":
		return true
	default:
		return false
	}
}

func (a *Agent) retainToolParts(toolName string, parts []provider.ContentPart, send Emit) []provider.ContentPart {
	if len(parts) > session.AttachmentTurnLimit {
		parts = parts[:session.AttachmentTurnLimit]
		warning := event.New(event.KindWarning)
		warning.Text = fmt.Sprintf("tool %s returned more than %d images; additional images were omitted", toolName, session.AttachmentTurnLimit)
		send(warning)
	}
	if len(parts) == 0 {
		return nil
	}
	if a.Capabilities().Images == provider.CapabilityUnsupported {
		warning := event.New(event.KindWarning)
		warning.Text = "the active provider does not support image input; binary tool images remain metadata-only"
		send(warning)
		return nil
	}
	retained := make([]provider.ContentPart, 0, len(parts))
	for _, part := range parts {
		if part.Type != provider.ContentImage || len(part.Data) == 0 {
			continue
		}
		if a.attachments == nil || !a.attachments.Available() {
			retained = append(retained, part)
			continue
		}
		stored, err := a.attachments.SaveBytes(part.Name, part.MediaType, part.Data)
		if err != nil {
			warning := event.New(event.KindWarning)
			warning.Text = "could not retain image returned by " + toolName + ": " + err.Error()
			send(warning)
			continue
		}
		retained = append(retained, stored)
	}
	return retained
}

func (a *Agent) toolDefinitions(plan bool) []provider.ToolDefinition {
	defs := a.registry.Definitions(func(tool tools.Tool) bool { return a.toolAvailable(tool, plan) && a.toolOffered(tool, plan) })
	if a.lean() {
		return leanToolDefinitions(defs)
	}
	return defs
}

// toolAvailable is shared by provider-definition construction and execution.
// Hiding a tool from the model is guidance; enforcing the same decision again
// before argument decoding is the actual authority boundary.
func (a *Agent) toolAvailable(tool tools.Tool, plan bool) bool {
	name := tool.Definition().Name
	a.mu.RLock()
	graphEnabled := a.goalGraph != nil
	disabled := a.disabled[name]
	if len(a.allowedTools) > 0 && !a.allowedTools[name] {
		disabled = true
	}
	if identity, ok := tool.(tools.PermissionIdentity); ok {
		disabled = disabled || a.disabled[identity.PermissionToolName()]
	}
	subagent, graphWorker := a.subagent, a.graphWorker
	readCommands := a.readCommands
	work := a.taskMode == taskmode.Work
	named := a.allowedTools[name]
	a.mu.RUnlock()
	if work && !graphEnabled && !named && developerTool(name) {
		// Work is not Developer with different rules. Twelve repository and
		// language-server tools in front of a model asked to read a log are
		// twelve wrong turns on offer; `git status` through run_command still
		// works in a folder that is a repository. An agent profile that names
		// one of them in its tool list keeps it.
		return false
	}
	if graphEnabled {
		// An approved graph is runtime-owned. Whole-plan replacement and
		// model-directed delegation stay unavailable; automatic claims enter
		// only through the controller's bounded scheduling path.
		if graphOwnedTool(name) {
			return false
		}
		// These tools mutate only the bounded runtime state machine and grant
		// no tool, path, network, publication, or budget authority. They must
		// survive an ordinary profile tool allowlist or the controller could
		// lose its only typed replan/block routes after activation.
		if goalgraph.MetaTool(name) {
			return !plan
		}
	}
	if disabled || (subagent && parentOnlyTool(name)) {
		return false
	}
	if graphWorker && graphWorkerDeniedTool(name) {
		return false
	}
	if !plan || planTool(name) {
		return true
	}
	// A read-only delegate may be offered run_command. Being offered it is
	// not being allowed to run anything: executeTool admits only a command
	// the analysis shows to be read-only.
	return readCommands && !graphEnabled && !graphWorker && name == "run_command"
}

// readOnlyCommandAction reports whether a command action is one a read-only
// investigator may run: the shell analysis read the whole command and found
// that it only prints, inside the workspace or, where the permission layer
// allows that, outside it.
//
// The analysis is the one place that decides this. It marks a command
// read-only only when it could read all of it and found no network use, no
// publication, nothing needing confirmation and nothing catastrophic, so
// none of that is decided a second time here.
func readOnlyCommandAction(action tools.Action) bool {
	return action.Risk == tools.RiskExecute && (action.ReadOnly || action.ReadOnlyOutside)
}

// planningRefusal says why an action may not run in planning mode, or
// returns "" when it may. It is the enforcement behind the tool list: a
// model can call a tool it was never shown, and a person can rewrite a
// command in the approval dialog.
func (a *Agent) planningRefusal(item tools.Tool, action tools.Action, plan bool) (content, detail string) {
	if !plan || action.Risk == tools.RiskRead {
		return "", ""
	}
	a.mu.RLock()
	readCommands := a.readCommands && a.goalGraph == nil && !a.graphWorker
	a.mu.RUnlock()
	if _, native := item.(*tools.RunCommandTool); !native || !readCommands {
		return "Tool blocked: planning mode is read-only. Switch planning mode off before making changes.", "planning mode is read-only"
	}
	if readOnlyCommandAction(action) {
		return "", ""
	}
	why := "it may write, install, start a program or use the network"
	if action.Uninspectable {
		why = "it could not be fully read (" + strings.Join(action.AnalysisReasons, "; ") + ")"
	}
	return "Tool blocked: this agent is a read-only investigator and may run only commands that just read, such as listing, printing, searching and counting files or reading Git history. This command was refused because " + why + ". Do not retry it in another form: use the file tools, or say in your report that the step is needed and leave it to the parent agent.",
		"read-only delegate: command is not read-only"
}

// graphWorkerDeniedTool names what an automatically dispatched Orchestrated
// Goal worker may not reach even inside its own isolated worktree. Committing
// or branching there is an automatic publication step the mode does not hold
// authority for, and it would move the ref the retained candidate's diff is
// measured against. This is the enforcement layer behind the registry removal:
// a model can always fabricate a call by name.
func graphWorkerDeniedTool(name string) bool {
	switch name {
	case "git_commit", "git_branch":
		return true
	default:
		return false
	}
}

func graphOwnedTool(name string) bool {
	switch name {
	case "update_plan", "delegate", "inspect_delegate_changes", "compare_delegate_changes", "verify_delegate_changes", "apply_delegate_changes":
		return true
	default:
		return false
	}
}
func planTool(name string) bool {
	switch name {
	case "read_file", "view_image", "list_files", "search_files", "search_symbols", "read_tool_result", "read_task_context", "update_task_context", "read_session", "search_session", "diagnostics", "load_skill", "delegate", "inspect_delegate_changes", "compare_delegate_changes",
		"find_definition", "find_references",
		// Research is most of what planning is. The web tools change nothing
		// on the machine, and a plan written without checking a library's
		// current API is the plan that has to be thrown away during execution.
		"web_search", "web_fetch",
		"git_status", "git_diff", "git_log", "git_blame", "update_plan", "ask_user", "detect_verification", "inspect_environment":
		return true
	}
	return false
}

// developerTool names the tools that only make sense for software in a
// repository: the Git wrappers, the language-server tools, and the two that
// look for a project's build and symbols. The Work profile leaves them out.
func developerTool(name string) bool {
	switch name {
	case "git_status", "git_diff", "git_log", "git_blame", "git_commit", "git_branch",
		"diagnostics", "find_definition", "find_references", "format_file",
		"detect_verification", "search_symbols":
		return true
	}
	return false
}

func parentOnlyTool(name string) bool {
	if goalgraph.MetaTool(name) {
		return true
	}
	switch name {
	case "delegate", "inspect_delegate_changes", "compare_delegate_changes", "verify_delegate_changes", "apply_delegate_changes":
		return true
	case tools.HandoffToolName:
		// Taking over the person's terminal is the primary agent's to ask
		// for. A delegate reports that it needs the step and stops.
		return true
	default:
		return false
	}
}

// systemPrompt assembles the model-visible system prompt. The prose lives in
// internal/prompts as embedded templates; what stays here is the conditional
// composition and the whitespace joining the fragments together.
func (a *Agent) systemPrompt(plan bool) string {
	mode := prompts.ModeExecution
	if plan {
		mode = prompts.ModePlanning
		if a.readCommands {
			// Set only for a delegate, which never owns a graph.
			mode = prompts.ModeInvestigation
		}
	}
	sub := ""
	if a.subagent {
		fragment := prompts.SubagentImplement
		if plan {
			fragment = prompts.SubagentResearch
		}
		sub = "\n" + prompts.Text(fragment)
	}
	task := prompts.TaskDeveloper
	if a.taskMode == taskmode.Work {
		task = prompts.TaskWork
	}
	// Not a.lean(): context estimates call this while holding a.mu.
	lean := a.completionPolicyLocked() != completionpolicy.Strict
	if lean {
		task = prompts.TaskDeveloperLean
		if a.taskMode == taskmode.Work {
			task = prompts.TaskWorkLean
		}
		if !plan {
			mode = prompts.ModeExecutionLean
		}
	}
	scratch := ""
	if a.scratchDir != "" && a.taskMode == taskmode.Work {
		scratch = a.scratchDir + " (it is outside the workspace, so nothing is left behind in the user's folder; it is cleared after 30 days, so nothing the user wants to keep belongs there)"
	}
	taskText := prompts.Text(task)
	if a.taskMode == taskmode.Work && a.permissions != nil && a.permissions.OutsideReads() {
		// Said only when it is true: a model told it can read /etc and then
		// refused learns to stop trying.
		taskText += "\n" + prompts.Text(prompts.TaskWorkReach)
	}
	return prompts.Agent(prompts.SystemView{
		Lean:                lean,
		Workspace:           a.workspace,
		OS:                  runtime.GOOS,
		Arch:                runtime.GOARCH,
		Mode:                prompts.Text(mode),
		Task:                taskText,
		Subagent:            sub,
		ProfileInstructions: profileInstructions(a.profileInstructions),
		ProjectInstructions: a.projectInstructions,
		SkillsSummary:       a.catalog.Summary(),
		Scratch:             scratch,
	})
}

// SetScratchDir names a directory outside the workspace for throwaway files,
// or "" to use the workspace's own .collomia-tmp/. The caller is responsible
// for the directory existing and being writable by the tools.
func (a *Agent) SetScratchDir(dir string) {
	a.mu.Lock()
	a.scratchDir = dir
	a.mu.Unlock()
}

// turnState renders the pinned session state as a trailing message, or
// returns false when there is none.
//
// This deliberately does not live in the system prompt. The pinned state is
// the live structured plan, which update_plan rewrites during exactly the
// multi-step work where prompt caching matters most; anything ahead of the
// conversation in the request has to stay byte-identical between iterations
// or every cached prefix is discarded. Placing it after the history keeps the
// prefix stable while leaving the state the last thing the model reads.
//
// The message is regenerated per request and never appended to a.messages, so
// the conversation cannot accumulate stale copies of a plan and compaction has
// nothing to preserve — the board is the single source of truth either way.
func (a *Agent) turnState() (provider.Message, bool) {
	var sections []string
	if a.pinnedContext != nil {
		if value := strings.TrimSpace(a.pinnedContext()); value != "" {
			sections = append(sections, value)
		}
	}
	if a.goalGraph != nil {
		sections = append(sections, a.goalGraph.Render())
	}
	value := strings.TrimSpace(strings.Join(sections, "\n\n"))
	if value == "" {
		return provider.Message{}, false
	}
	return provider.Message{Role: "user", Content: prompts.Render(prompts.PinnedState, value), Volatile: true}, true
}

// bindsReasoning reports whether the current provider replays signed
// reasoning that is bound to the exact conversation before it.
func (a *Agent) bindsReasoning() bool {
	state := a.Capabilities().ReasoningContinuity
	return state == provider.CapabilitySupported || state == provider.CapabilityPartial
}

// withPinnedState adds the pinned session state to a request.
//
// Ordinarily it is regenerated for every request and never retained (see
// turnState). That cannot work for a provider that binds signed reasoning to
// the conversation before it: the reasoning a response produced after one
// copy of the state would be replayed after a different one, and rejected as
// bound to another conversation. For those providers the state is recorded
// into the conversation instead, once per change, so every request repeats
// exactly what came before. Other providers keep the original behavior, and
// any copies recorded while a binding provider was selected are left out.
func (a *Agent) withPinnedState(messages []provider.Message) []provider.Message {
	binds := a.bindsReasoning()
	if !binds {
		kept := messages[:0:0]
		for _, message := range messages {
			if !message.Pinned {
				kept = append(kept, message)
			}
		}
		messages = kept
	}
	state, ok := a.turnState()
	if !ok {
		return messages
	}
	if !binds {
		return append(messages, state)
	}
	a.mu.Lock()
	changed := state.Content != a.lastPinned
	if changed {
		a.lastPinned = state.Content
	}
	a.mu.Unlock()
	if !changed {
		return messages
	}
	pinned := provider.Message{Role: "user", Content: state.Content, Pinned: true}
	a.appendMessage(pinned)
	return append(messages, pinned)
}

func profileInstructions(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	return prompts.Render(prompts.ProfileInstructions, value) + "\n\n"
}

// DelegateTask is one unit of work requested through the delegate tool.
type DelegateTask struct {
	// Name is a short label used in status displays and results; the tool
	// invents one from the task text when omitted.
	Name string `json:"name,omitempty"`
	Task string `json:"task"`
	// Write allows the sub-agent to edit files and run commands. It runs in
	// its own isolated git worktree so parallel writers never race on the
	// same files; nothing is merged, committed, or pushed automatically.
	// When false (the default) the sub-agent is read-only and shares the
	// parent workspace, which is cheaper for pure investigation.
	Write bool `json:"write,omitempty"`
	// WritePaths declares the repository-relative files or directories this
	// task is expected to change. Directory scopes end in "/". Overlapping
	// writers are serialized; omitted scopes are workspace-wide. The retained
	// result is checked against this contract after execution.
	WritePaths []string `json:"write_paths,omitempty"`
	// Agent selects a named profile from configuration (model, fixed role
	// instructions, tool allowlist, iteration budget). Empty uses the
	// parent's own model and full tool set.
	Agent string `json:"agent,omitempty"`
	// PlanStep associates the child result with an existing structured plan
	// step. It does not create or autonomously execute a plan.
	PlanStep int `json:"plan_step,omitempty"`
	// The remaining fields are runtime-only controls for graph-owned automatic
	// workers. They are never accepted from the delegate tool's JSON arguments.
	RuntimeID             string  `json:"-"`
	GraphNode             bool    `json:"-"`
	TokenBudgetOverride   int     `json:"-"`
	CostBudgetOverride    float64 `json:"-"`
	TimeoutOverride       int     `json:"-"`
	MaxIterationsOverride int     `json:"-"`
	BaseCommitOverride    string  `json:"-"`
	// OnWorktree reports a newly created isolated worktree before the child
	// runs in it, so a runtime owner can record the directory durably. A
	// non-nil error aborts the task rather than proceeding with a tree the
	// runtime could not commit to remembering.
	OnWorktree func(worktree, branch string) error `json:"-"`
}

// AddDelegationTool registers the delegate tool: a concurrency-limited
// scheduler that fans a batch of bounded tasks out to sub-agents, each
// read-only in the shared workspace or write-capable in its own isolated
// git worktree, and reports back one structured summary per task (the
// "parent inbox") rather than raw child transcripts.
func (a *Agent) AddDelegationTool(cfg appconfig.Config, approver permission.Approver, team *Team, boards ...*plan.Board) {
	var board *plan.Board
	if len(boards) > 0 {
		board = boards[0]
	}
	scheduler := NewScheduler(cfg.Options.DelegateMaxConcurrency, cfg.Options.DelegateProviderConcurrency)
	a.mu.Lock()
	a.delegateConfig, a.delegateApprover, a.delegateTeam, a.delegateBoard, a.delegateScheduler = cfg, approver, team, board, scheduler
	a.mu.Unlock()
	desc := fmt.Sprintf("Delegate up to %d bounded tasks to sub-agents. A session-wide scheduler runs up to %d at once, with optional tighter per-provider limits. Use it to parallelize independent investigations or independent file changes. Each task is read-only in the shared workspace unless write is true (a read-only task can read, search and run commands that only read), in which case it runs in its own isolated git worktree (no other agent's files are affected, and nothing is merged or committed automatically). Write tasks should declare write_paths as repository-relative files or directory prefixes ending in /; overlapping scopes are serialized, omitted scopes are workspace-wide, and out-of-scope results are reported as violations. Sub-agents cannot recursively delegate.", maxDelegateTasks, scheduler.max)
	if cfg.Options.AgentIntegration == "reviewed" {
		desc += " Reviewed integration is enabled: after a successful write task, inspect its exact evidence and hunks with inspect_delegate_changes, run proportionate detected child-worktree verification with verify_delegate_changes, compare candidates when useful, and only then decide whether to publish selected changes with apply_delegate_changes."
	}
	if len(cfg.Agents) > 0 {
		names := make([]string, 0, len(cfg.Agents))
		for name, profile := range cfg.Agents {
			if appconfig.AgentAvailableFor(profile, "delegate") {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		if len(names) > 0 {
			desc += " Named agent profiles available via \"agent\": " + strings.Join(names, ", ") + "."
		}
	}
	schema := json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"tasks":{"type":"array","minItems":1,"maxItems":%d,"items":{"type":"object","properties":{"name":{"type":"string","description":"short label, e.g. \"auth-refactor\""},"task":{"type":"string","description":"the bounded task or question"},"write":{"type":"boolean","description":"true to allow file edits and shell commands in an isolated git worktree; false (default) for a fast read-only investigation, which may run commands that only read"},"write_paths":{"type":"array","maxItems":64,"items":{"type":"string"},"description":"expected repository-relative files or directory prefixes ending in /; requires write=true; omitted means workspace-wide"},"agent":{"type":"string","description":"optional named agent profile from configuration"},"plan_step":{"type":"integer","minimum":1,"description":"optional existing structured plan step ID associated with this task"}},"required":["task"],"additionalProperties":false}}},"required":["tasks"],"additionalProperties":false}`, maxDelegateTasks))
	assess := func(raw json.RawMessage) (tools.Action, error) {
		var input struct {
			Tasks []DelegateTask `json:"tasks"`
		}
		risk := tools.RiskRead
		summary := "delegate one or more read-only investigations"
		if json.Unmarshal(raw, &input) == nil {
			for index, t := range input.Tasks {
				if _, err := NormalizeWriteScopes(t.WritePaths, t.Write); err != nil {
					return tools.Action{}, fmt.Errorf("tasks[%d]: %w", index, err)
				}
				if t.Write {
					risk = tools.RiskWrite
					summary = "delegate one or more sub-agent tasks, including write-capable agents in isolated worktrees"
					break
				}
			}
		}
		return tools.Action{Risk: risk, Summary: summary}, nil
	}
	a.registry.Add(tools.Function{Def: provider.ToolDefinition{Name: "delegate", Description: desc, InputSchema: schema}, Action: tools.Action{Risk: tools.RiskRead, Summary: "delegate one or more sub-agent tasks"}, AssessFn: assess, Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
		var input struct {
			Tasks []DelegateTask `json:"tasks"`
		}
		if err := json.Unmarshal(raw, &input); err != nil {
			return "", err
		}
		if len(input.Tasks) == 0 {
			return "", errors.New("tasks must include at least one item")
		}
		if len(input.Tasks) > maxDelegateTasks {
			// Nothing has run yet, so the model can simply ask again. Running
			// the first few would look like all of them had been done.
			return "", fmt.Errorf("%d tasks were given and the limit is %d per call; none were started. Send at most %d, and the rest in another call", len(input.Tasks), maxDelegateTasks, maxDelegateTasks)
		}
		results := make([]DelegateResult, len(input.Tasks))
		names := make([]string, len(input.Tasks))
		changed := make([][]string, len(input.Tasks))
		hunks := make([][]DelegateHunk, len(input.Tasks))
		var wg sync.WaitGroup
		for i, t := range input.Tasks {
			wg.Add(1)
			go func(i int, t DelegateTask) {
				defer wg.Done()
				results[i] = a.runScheduledDelegate(ctx, i, t, cfg, approver, team, scheduler, board)
				names[i] = results[i].Name
				changed[i] = results[i].ChangedFiles
				hunks[i] = results[i].ChangedHunks
			}(i, t)
		}
		wg.Wait()
		var warnings []string
		if warning := conflictWarning(names, changed); warning != "" {
			warnings = append(warnings, warning)
		}
		if warning := hunkConflictWarning(names, changed, hunks); warning != "" {
			warnings = append(warnings, warning)
		}
		a.mu.RLock()
		outputLimit := a.maxToolOutput
		a.mu.RUnlock()
		encoded, err := encodeDelegateInbox(results, warnings, outputLimit)
		if err != nil {
			return "", err
		}
		return string(encoded), nil
	}})
}

// DelegateResult is the bounded parent-inbox contract returned by delegate.
// It carries evidence and artifact locations without injecting raw child
// transcripts into the parent's model context.
type DelegateResult struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Profile         string         `json:"profile,omitempty"`
	PlanStep        int            `json:"plan_step,omitempty"`
	Status          string         `json:"status"`
	Summary         string         `json:"summary,omitempty"`
	Error           string         `json:"error,omitempty"`
	FailureID       string         `json:"failure_id,omitempty"`
	Evidence        []string       `json:"evidence,omitempty"`
	ChangedFiles    []string       `json:"changed_files,omitempty"`
	WriteScopes     []string       `json:"write_scopes,omitempty"`
	ScopeViolations []string       `json:"scope_violations,omitempty"`
	ChangedHunks    []DelegateHunk `json:"changed_hunks,omitempty"`
	Worktree        string         `json:"worktree,omitempty"`
	Branch          string         `json:"branch,omitempty"`
	BaseCommit      string         `json:"base_commit,omitempty"`
	Iterations      int            `json:"iterations,omitempty"`
	ToolSuccesses   int            `json:"tool_successes,omitempty"`
	InputTokens     int            `json:"input_tokens,omitempty"`
	CachedTokens    int            `json:"cached_tokens,omitempty"`
	OutputTokens    int            `json:"output_tokens,omitempty"`
	CostUSD         float64        `json:"cost_usd,omitempty"`
	CostAvailable   bool           `json:"cost_available,omitempty"`
	CostEstimated   bool           `json:"cost_estimated,omitempty"`
	TokenBudget     int            `json:"token_budget,omitempty"`
	CostBudgetUSD   float64        `json:"cost_budget_usd,omitempty"`
	TimeoutSeconds  int            `json:"timeout_seconds"`
	Truncated       bool           `json:"truncated,omitempty"`
}

func encodeDelegateInbox(results []DelegateResult, warnings []string, limit int) ([]byte, error) {
	type inbox struct {
		Tasks    []DelegateResult `json:"tasks"`
		Warnings []string         `json:"warnings,omitempty"`
	}
	encode := func() ([]byte, error) { return json.Marshal(inbox{Tasks: results, Warnings: warnings}) }
	encoded, err := encode()
	if err != nil || limit <= 0 || len(encoded) <= limit {
		return encoded, err
	}

	// Preserve a valid, self-describing JSON envelope instead of letting the
	// generic tool-output cap cut it mid-object. First shed detailed evidence
	// and hunk ranges while keeping every child's identity and terminal state.
	for i := range results {
		results[i].Truncated = true
		results[i].Summary = boundedDelegateText(results[i].Summary, 2048)
		results[i].Error = boundedDelegateText(results[i].Error, 1024)
		results[i].ChangedHunks = nil
		if len(results[i].Evidence) > 2 {
			results[i].Evidence = results[i].Evidence[:2]
		}
		for j := range results[i].Evidence {
			results[i].Evidence[j] = boundedDelegateText(results[i].Evidence[j], 512)
		}
		if len(results[i].ChangedFiles) > 32 {
			results[i].ChangedFiles = results[i].ChangedFiles[:32]
		}
		if len(results[i].ScopeViolations) > 32 {
			results[i].ScopeViolations = results[i].ScopeViolations[:32]
		}
		for j := range results[i].ChangedFiles {
			results[i].ChangedFiles[j] = boundedDelegateText(results[i].ChangedFiles[j], 256)
		}
	}
	if len(warnings) > 4 {
		warnings = warnings[:4]
	}
	for i := range warnings {
		warnings[i] = boundedDelegateText(warnings[i], 2048)
	}
	encoded, err = encode()
	if err != nil || len(encoded) <= limit {
		return encoded, err
	}

	// A very small configured tool-output limit still gets one compact record
	// per task. The truncated marker tells the parent to inspect /agents or the
	// retained worktree rather than assuming an omitted manifest was empty.
	for i := range results {
		results[i].Name = boundedDelegateText(results[i].Name, 128)
		results[i].Profile = boundedDelegateText(results[i].Profile, 128)
		results[i].Summary = boundedDelegateText(results[i].Summary, 512)
		results[i].Error = boundedDelegateText(results[i].Error, 512)
		results[i].Evidence = nil
		if len(results[i].ChangedFiles) > 8 {
			results[i].ChangedFiles = results[i].ChangedFiles[:8]
		}
	}
	warnings = []string{"delegate details were compacted to fit max_tool_output_bytes; inspect /agents for durable per-task outcomes"}
	encoded, err = encode()
	if err != nil || len(encoded) <= limit {
		return encoded, err
	}

	minimal := make([]DelegateResult, len(results))
	for i, result := range results {
		minimal[i] = DelegateResult{
			ID: boundedDelegateText(result.ID, 128), Name: boundedDelegateText(result.Name, 64),
			Profile: boundedDelegateText(result.Profile, 64), PlanStep: result.PlanStep, Status: result.Status,
			Error: boundedDelegateText(result.Error, 128), FailureID: result.FailureID, TokenBudget: result.TokenBudget,
			WriteScopes: boundedDelegateValues(result.WriteScopes, 8, 128), ScopeViolations: boundedDelegateValues(result.ScopeViolations, 8, 128),
			TimeoutSeconds: result.TimeoutSeconds, Truncated: true,
		}
	}
	results = minimal
	warnings = []string{"delegate details omitted by max_tool_output_bytes; inspect /agents"}
	return encode()
}

func boundedDelegateValues(values []string, count, bytes int) []string {
	if len(values) > count {
		values = values[:count]
	}
	out := append([]string(nil), values...)
	for i := range out {
		out[i] = boundedDelegateText(out[i], bytes)
	}
	return out
}

// conflictWarning reports files touched by more than one sibling task in
// the same delegate batch — the isolation model prevents them from racing
// while running, but the user still has to reconcile the worktrees by hand.
func conflictWarning(names []string, changed [][]string) string {
	owners := map[string][]string{}
	for i, files := range changed {
		for _, f := range files {
			owners[f] = append(owners[f], names[i])
		}
	}
	var lines []string
	for _, f := range sortedKeys(owners) {
		if who := owners[f]; len(who) > 1 {
			lines = append(lines, fmt.Sprintf("  %s: %s", f, strings.Join(who, ", ")))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "⚠ conflicting changes — these files were modified by more than one sub-agent in separate worktrees; review and reconcile before merging either:\n" + strings.Join(lines, "\n")
}

// hunkConflictWarning refines same-file warnings against the common HEAD base.
// It never auto-merges: even disjoint edits stay in separate worktrees, but
// users can distinguish a likely clean integration from overlapping ranges.
func hunkConflictWarning(names []string, changed [][]string, hunks [][]DelegateHunk) string {
	owners := map[string][]int{}
	for i, files := range changed {
		for _, path := range files {
			owners[path] = append(owners[path], i)
		}
	}
	var lines []string
	for _, path := range sortedIndexKeys(owners) {
		indices := owners[path]
		if len(indices) < 2 {
			continue
		}
		overlap := false
		complete := true
		for left := 0; left < len(indices); left++ {
			leftHunks := hunksForPath(hunks[indices[left]], path)
			if len(leftHunks) == 0 {
				complete = false
			}
			for right := left + 1; right < len(indices); right++ {
				rightHunks := hunksForPath(hunks[indices[right]], path)
				if len(rightHunks) == 0 {
					complete = false
				}
				for _, a := range leftHunks {
					for _, b := range rightHunks {
						if delegateHunksOverlap(a, b) {
							overlap = true
						}
					}
				}
			}
		}
		labels := make([]string, 0, len(indices))
		for _, index := range indices {
			labels = append(labels, names[index])
		}
		detail := "range unavailable; treat as a file-level conflict"
		if complete && overlap {
			detail = "overlapping hunks"
		} else if complete {
			detail = "disjoint hunks (still review before integrating either worktree)"
		}
		lines = append(lines, fmt.Sprintf("  %s: %s — %s", path, detail, strings.Join(labels, ", ")))
	}
	if len(lines) == 0 {
		return ""
	}
	return "Hunk overlap analysis (informational; nothing was merged):\n" + strings.Join(lines, "\n")
}

func sortedIndexKeys(values map[string][]int) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func hunksForPath(hunks []DelegateHunk, path string) []DelegateHunk {
	var matching []DelegateHunk
	for _, hunk := range hunks {
		if hunk.Path == path {
			matching = append(matching, hunk)
		}
	}
	return matching
}

func delegateHunksOverlap(a, b DelegateHunk) bool {
	// Two insertions at the same base position conflict. Otherwise a zero-line
	// insertion occupies one comparison point for conservative overlap.
	if a.OldLines == 0 && b.OldLines == 0 {
		return a.OldStart == b.OldStart
	}
	aEnd := a.OldStart + max(a.OldLines, 1) - 1
	bEnd := b.OldStart + max(b.OldLines, 1) - 1
	return a.OldStart <= bEnd && b.OldStart <= aEnd
}

func sortedKeys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// runScheduledDelegate admits one task through the session-wide scheduler,
// records every lifecycle transition in Team, and returns the bounded parent
// inbox result. Queueing is included in the task timeout.
func (a *Agent) runScheduledDelegate(parent context.Context, index int, task DelegateTask, cfg appconfig.Config, approver permission.Approver, team *Team, scheduler *Scheduler, board *plan.Board) DelegateResult {
	name := strings.TrimSpace(task.Name)
	if name == "" {
		name = fmt.Sprintf("task-%d", index+1)
	}
	task.Name = name
	id := strings.TrimSpace(task.RuntimeID)
	if id == "" {
		id = fmt.Sprintf("d%d-%d", time.Now().UnixNano(), delegateIDCounter.Add(1))
	}

	var profile appconfig.AgentDefinition
	var profileErr error
	if task.Agent != "" {
		var ok bool
		profile, ok = cfg.Agents[task.Agent]
		if !ok {
			profileErr = fmt.Errorf("unknown agent profile %q", task.Agent)
		} else if !appconfig.AgentAvailableFor(profile, "delegate") {
			profileErr = fmt.Errorf("agent profile %q is not available for delegated tasks", task.Agent)
		}
	}
	providerName, model := a.Selection()
	if profile.Model != "" {
		model = profile.Model
	}
	tokenBudget, costBudget, timeoutSeconds, _ := delegateLimits(task, profile)
	taskCtx, cancel := context.WithTimeout(parent, time.Duration(timeoutSeconds)*time.Second)
	defer cancel()
	writeScopes, scopeErr := NormalizeWriteScopes(task.WritePaths, task.Write)
	if team != nil {
		team.Enqueue(DelegateStart{
			ID: id, Name: name, Task: task.Task, Profile: task.Agent,
			Provider: providerName, Model: model, Write: task.Write, GraphNode: task.GraphNode, PlanStep: task.PlanStep,
			WriteScopes: writeScopes,
			TokenBudget: tokenBudget, CostBudgetUSD: costBudget, TimeoutSeconds: timeoutSeconds, Cancel: cancel,
		})
	}
	finishError := func(err error) DelegateResult {
		err = failureid.Ensure(err)
		if team != nil {
			team.FinishDetailed(id, "", nil, nil, "", "", "", provider.Usage{}, err)
			if status, ok := team.Get(id); ok {
				return delegateResult(status)
			}
		}
		return DelegateResult{ID: id, Name: name, Profile: task.Agent, PlanStep: task.PlanStep, Status: DelegateError, Error: err.Error(), FailureID: failureid.ID(err), WriteScopes: writeScopes, TokenBudget: tokenBudget, CostBudgetUSD: costBudget, TimeoutSeconds: timeoutSeconds}
	}
	if strings.TrimSpace(task.Task) == "" {
		return finishError(errors.New("empty task"))
	}
	if profileErr != nil {
		return finishError(profileErr)
	}
	if scopeErr != nil {
		return finishError(scopeErr)
	}
	if !task.GraphNode {
		if err := validatePlanAssignment(board, task.PlanStep); err != nil {
			return finishError(err)
		}
	}
	release, err := scheduler.AcquireScoped(taskCtx, providerName, writeScopes)
	if err != nil {
		return finishError(err)
	}
	defer release()
	if team != nil {
		team.MarkRunning(id)
	}

	a.lifecycle.Fire(taskCtx, hooks.Payload{Event: "subagent_start", Workspace: a.workspace, Subject: name, Detail: map[string]any{"id": id, "task": task.Task, "write": task.Write, "write_scopes": writeScopes, "agent": task.Agent, "token_budget": profile.TokenBudget, "cost_budget_usd": profile.CostBudgetUSD, "timeout_seconds": timeoutSeconds}})
	output, evidence, changed, hunks, worktreePath, branch, baseCommit, iterations, toolSuccesses, usage, runErr := a.runDelegateTask(taskCtx, id, task, profile, cfg, approver, team)
	violations := writeScopeViolations(writeScopes, changed)
	if len(violations) > 0 {
		scopeViolationErr := fmt.Errorf("delegated agent changed files outside its declared write_paths: %s", strings.Join(violations, ", "))
		if runErr != nil {
			scopeViolationErr = fmt.Errorf("%v; prior task error: %v", scopeViolationErr, runErr)
		}
		runErr = scopeViolationErr
		if team != nil {
			team.MarkScopeViolations(id, violations)
		}
	}
	a.lifecycle.Fire(taskCtx, hooks.Payload{Event: "subagent_end", Workspace: a.workspace, Subject: name, Paths: changed, Error: errorString(runErr), Detail: map[string]any{"id": id, "status": delegateTerminalStatus(runErr), "write_scopes": writeScopes, "scope_violations": violations, "input_tokens": usage.InputTokens, "output_tokens": usage.OutputTokens}})
	if team != nil {
		team.FinishDetailed(id, boundedDelegateText(output, 16<<10), evidence, changed, worktreePath, branch, baseCommit, usage, runErr)
		if status, ok := team.Get(id); ok {
			result := delegateResult(status)
			result.ChangedHunks = boundedDelegateHunks(hunks)
			result.Iterations = iterations
			result.ToolSuccesses = toolSuccesses
			result.CostEstimated = usage.CostEstimated
			return result
		}
	}
	status := DelegateDone
	if runErr != nil {
		status = delegateTerminalStatus(runErr)
	}
	return DelegateResult{ID: id, Name: name, Profile: task.Agent, PlanStep: task.PlanStep, Status: status, Summary: boundedDelegateText(output, 16<<10), Error: boundedDelegateText(errorString(runErr), 4<<10), FailureID: failureid.ID(runErr), Evidence: evidence, ChangedFiles: changed, ChangedHunks: boundedDelegateHunks(hunks), WriteScopes: writeScopes, ScopeViolations: violations, Worktree: worktreePath, Branch: branch, BaseCommit: baseCommit, Iterations: iterations, ToolSuccesses: toolSuccesses, InputTokens: usage.InputTokens, CachedTokens: usage.CachedTokens, OutputTokens: usage.OutputTokens, CostUSD: usage.CostUSD, CostAvailable: usage.CostAvailable, CostEstimated: usage.CostEstimated, TokenBudget: tokenBudget, CostBudgetUSD: costBudget, TimeoutSeconds: timeoutSeconds}
}

func delegateLimits(task DelegateTask, profile appconfig.AgentDefinition) (tokenBudget int, costBudget float64, timeoutSeconds, maxIterations int) {
	tokenBudget, costBudget = profile.TokenBudget, profile.CostBudgetUSD
	timeoutSeconds, maxIterations = profile.TimeoutSeconds, profile.MaxIterations
	if task.TokenBudgetOverride > 0 && (tokenBudget <= 0 || task.TokenBudgetOverride < tokenBudget) {
		tokenBudget = task.TokenBudgetOverride
	}
	if task.CostBudgetOverride > 0 && (costBudget <= 0 || task.CostBudgetOverride < costBudget) {
		costBudget = task.CostBudgetOverride
	}
	if task.TimeoutOverride > 0 && (timeoutSeconds <= 0 || task.TimeoutOverride < timeoutSeconds) {
		timeoutSeconds = task.TimeoutOverride
	}
	if task.MaxIterationsOverride > 0 && (maxIterations <= 0 || task.MaxIterationsOverride < maxIterations) {
		maxIterations = task.MaxIterationsOverride
	}
	if timeoutSeconds <= 0 {
		timeoutSeconds = 10 * 60
	}
	return tokenBudget, costBudget, timeoutSeconds, maxIterations
}

func validatePlanAssignment(board *plan.Board, stepID int) error {
	if stepID == 0 {
		return nil
	}
	if board == nil || board.Current() == nil {
		return fmt.Errorf("plan step %d was requested but there is no active structured plan", stepID)
	}
	current := board.Current()
	states := make(map[int]string, len(current.Steps))
	var selected *plan.Step
	for i := range current.Steps {
		states[current.Steps[i].ID] = current.Steps[i].Status
		if current.Steps[i].ID == stepID {
			selected = &current.Steps[i]
		}
	}
	if selected == nil {
		return fmt.Errorf("unknown plan step %d", stepID)
	}
	for _, dependency := range selected.DependsOn {
		if states[dependency] != "done" && states[dependency] != "skipped" {
			return fmt.Errorf("plan step %d depends on unfinished step %d", stepID, dependency)
		}
	}
	return nil
}

func boundedDelegateHunks(hunks []DelegateHunk) []DelegateHunk {
	const limit = 256
	if len(hunks) > limit {
		hunks = hunks[:limit]
	}
	bounded := append([]DelegateHunk(nil), hunks...)
	for i := range bounded {
		bounded[i].Path = boundedDelegateText(bounded[i].Path, 1024)
	}
	return bounded
}

func (a *Agent) runDelegateTask(ctx context.Context, id string, task DelegateTask, profile appconfig.AgentDefinition, cfg appconfig.Config, approver permission.Approver, team *Team) (output string, evidence, changed []string, hunks []DelegateHunk, worktreePath, branch, baseCommit string, iterations, toolSuccesses int, usage provider.Usage, runErr error) {
	a.mu.RLock()
	client, providerName, model, providerConfig := a.client, a.providerName, a.model, a.providerConfig
	workspace, parentRegistry := a.workspace, a.registry
	catalog, instructions, maxOut, maxIter, activeTaskMode := a.catalog, a.projectInstructions, a.maxToolOutput, a.maxIterations, a.taskMode
	auditRedact, auditFailure, sessionID := a.auditRedact, a.auditFailure, a.sessionID
	disabled := keys(a.disabled)
	persistenceError := a.persistenceError
	a.mu.RUnlock()

	if profile.Model != "" {
		model = profile.Model
	}
	if profile.Reasoning != nil {
		reasoning := *profile.Reasoning
		providerConfig.Reasoning = &reasoning
	}
	if profile.Instructions != "" {
		instructions = prompts.Render(prompts.DelegateRole, profile.Instructions) + "\n\n" + instructions
	}
	if task.Write {
		scopes, _ := NormalizeWriteScopes(task.WritePaths, true)
		instructions = prompts.Render(prompts.DelegateWriteContract, strings.Join(scopes, ", ")) + "\n\n" + instructions
	}
	tokenBudget, costBudget, _, delegateMaxIterations := delegateLimits(task, profile)
	if delegateMaxIterations > 0 {
		maxIter = delegateMaxIterations
	}
	childCatalog := catalog.Restrict(profile.Skills)
	childConfig := cfg
	parentPermissions := cfg.Permissions
	// /autonomy can change the live parent mode after configuration load. A
	// child must inherit that current mode, not a stale and potentially wider
	// value from cfg.
	if a.permissions != nil {
		parentPermissions.Mode = a.permissions.Mode()
	}
	childConfig.Permissions = restrictAgentPermissions(parentPermissions, profile.Permissions)

	childApprover := approver
	if approver != nil && team != nil {
		childApprover = func(approvalCtx context.Context, request permission.Request) (permission.Decision, error) {
			team.SetWaitingApproval(id, request.Tool+": "+request.Action.Summary)
			display := request
			display.Action.Summary = fmt.Sprintf("delegated agent %s (%s): %s", task.Name, id, request.Action.Summary)
			decision, err := approver(approvalCtx, display)
			team.SetAction(id, "working")
			return decision, err
		}
	}
	childActor := audit.AgentActor(task.Name)
	childManager := permission.New(childConfig.Permissions, childApprover)
	childManager.SetRestrictions(profile.Permissions.Rules)
	a.attachLedger(childManager, workspace, childActor, id)
	childWorkspace := workspace
	childRegistry := parentRegistry.Clone()
	childRegistry.Remove("delegate")
	childRegistry.Remove("inspect_delegate_changes")
	childRegistry.Remove("compare_delegate_changes")
	childRegistry.Remove("verify_delegate_changes")
	childRegistry.Remove("apply_delegate_changes")
	// Hidden definitions are not an authorization boundary: a model can still
	// fabricate a call by name. Remove the parent graph handles from the clone,
	// and keep parentOnlyTool as the second enforcement layer.
	childRegistry.Remove(goalgraph.ReviseToolName)
	childRegistry.Remove(goalgraph.BlockToolName)
	// A child may report suggestions in its result but must not mutate the
	// parent's shared structured plan artifact.
	childRegistry.Remove("update_plan")
	childRegistry.Remove("load_skill")
	childRegistry.Add(skills.Tool(childCatalog))
	childPlan := true
	// A read-only delegate the model asked for may run commands that only
	// read. A worker the graph dispatched may not: its evidence contract is
	// successful read-tool results, and no command authority is added to it.
	childReadCommands := !task.Write && !task.GraphNode
	if childReadCommands && a.permissions != nil {
		// Where the parent reads outside its workspace without asking, an
		// investigator working for it does too. Nothing is widened: the
		// child's own rules still apply on top, as a profile's always do.
		childManager.SetOutsideReads(a.permissions.OutsideReads())
	}
	var wt *worktree
	if task.Write {
		childPlan = false
		if !isGitRepo(ctx, workspace) {
			return "", nil, nil, nil, "", "", "", 0, 0, provider.Usage{}, errors.New("workspace is not a git repository; cannot isolate a write-capable agent")
		}
		var err error
		// Serialized with every other worktree add and remove of this parent
		// agent; child execution remains fully concurrent afterward.
		wt, err = a.addWorktree(ctx, workspace, task.Name, task.BaseCommitOverride)
		if err != nil {
			return "", nil, nil, nil, "", "", "", 0, 0, provider.Usage{}, err
		}
		// The tree exists on disk from here on. Record it before the child can
		// touch it: a session that stops mid-task otherwise leaves a directory
		// no attempt can be traced to.
		if task.OnWorktree != nil {
			if recordErr := task.OnWorktree(wt.path, wt.branch); recordErr != nil {
				a.removeWorktree(context.WithoutCancel(ctx), wt)
				return "", nil, nil, nil, "", "", "", 0, 0, provider.Usage{}, recordErr
			}
		}
		childWorkspace = wt.path
		reg, _, childProcs, buildErr := tools.Builtins(wt.path, childConfig)
		if buildErr != nil {
			a.removeWorktree(context.WithoutCancel(ctx), wt)
			return "", nil, nil, nil, "", "", "", 0, 0, provider.Usage{}, buildErr
		}
		defer childProcs.StopAll()
		if discovered, discoverErr := skills.Discover(childWorkspace, cfg.ProjectTrusted); discoverErr == nil {
			childCatalog = discovered.Restrict(profile.Skills)
		}
		reg.Add(skills.Tool(childCatalog))
		childRegistry = reg
		if task.GraphNode {
			// A rebuilt registry restores every builtin, including the mutating
			// VCS tools. Automatic commit and branch creation are explicit
			// Orchestrated Goal non-goals, and a commit would also move the ref
			// the retained candidate's diff is computed against. Prompt text is
			// not an authority boundary, so they are removed structurally here
			// as they are for read workers.
			childRegistry.Remove("git_commit")
			childRegistry.Remove("git_branch")
		}
		childManager = permission.New(childConfig.Permissions, childApprover)
		childManager.SetRestrictions(profile.Permissions.Rules)
		a.attachLedger(childManager, childWorkspace, childActor, id)
	}

	if len(profile.Tools) > 0 {
		allowed := make(map[string]bool, len(profile.Tools))
		for _, toolName := range profile.Tools {
			allowed[toolName] = true
		}
		for _, toolName := range childRegistry.Names() {
			if !allowed[toolName] {
				disabled = append(disabled, toolName)
			}
		}
	}
	var evidenceMu sync.Mutex
	childNoProgress, childTotal := min(maxIter, 16), 0
	if task.GraphNode && task.MaxIterationsOverride > 0 {
		// A graph claim is a durable resource lease. The manual-delegate cap
		// must neither shorten an explicitly extended lease nor let the generic
		// 2x turn default exceed the iterations reserved for this worker.
		childNoProgress, childTotal = maxIter, maxIter
	}
	// A delegate reads the same kind of prompt as its parent: the short one
	// when the model decides completion, the full contract otherwise. Graph
	// workers stay strict through GraphWorker regardless.
	childCompletion := completionpolicy.Policy("")
	if parentPolicy := a.CompletionPolicy(); parentPolicy != completionpolicy.Strict {
		childCompletion = parentPolicy
	}
	child := New(Options{
		Completion: childCompletion,
		Client:     client, ProviderName: providerName, Model: model, Workspace: childWorkspace,
		ProviderConfig: providerConfig, Registry: childRegistry, Permissions: childManager,
		Catalog: childCatalog, ProjectInstructions: instructions,
		MaxIterations: childNoProgress, MaxTurnIterations: childTotal, MaxToolOutput: maxOut, TokenBudget: tokenBudget, CostBudgetUSD: costBudget,
		DisabledTools: disabled, PlanMode: childPlan, Subagent: true, GraphWorker: task.GraphNode,
		ReadOnlyCommands: childReadCommands,
		TaskMode:         activeTaskMode,
		PersistenceError: persistenceError,
		// A child that delegates further must keep the same reporting route
		// and the same session identity, or the grandchild is the unaudited
		// one instead.
		AuditRedact: auditRedact, AuditFailure: auditFailure, SessionID: sessionID,
		OnUsage: func(current provider.Usage) {
			if team != nil {
				team.SetUsage(id, current)
			}
		},
		OnAction: func(action string) {
			if team != nil {
				team.SetAction(id, action)
			}
		},
		TakeSteering: func() []string {
			if team == nil {
				return nil
			}
			return team.TakeSteering(id)
		},
	})
	emit := func(runtimeEvent event.Event) {
		if team != nil {
			chunk := ""
			switch runtimeEvent.Kind {
			case event.KindTextDelta, event.KindReasoningDelta:
				chunk = runtimeEvent.Text
			case event.KindToolOutput:
				if runtimeEvent.Tool != nil {
					chunk = runtimeEvent.Tool.Output
				}
			}
			if chunk != "" {
				if auditRedact != nil {
					chunk = auditRedact(chunk)
				}
				team.AppendOutput(id, chunk)
			}
		}
		if team != nil && runtimeEvent.Kind == event.KindToolStart && runtimeEvent.Tool != nil {
			team.SetAction(id, runtimeEvent.Tool.Name+": "+runtimeEvent.Tool.Summary)
		}
		if runtimeEvent.Kind == event.KindToolResult && runtimeEvent.Tool != nil {
			line := runtimeEvent.Tool.Name + ": "
			if runtimeEvent.Tool.IsError {
				line += "failed — "
			} else {
				line += "completed — "
			}
			line += runtimeEvent.Tool.Output
			evidenceMu.Lock()
			// Counted here rather than recovered from the rendered line later:
			// whether a read node produced grounded evidence is a machine fact,
			// and the bounded evidence list drops results past its limit.
			if !runtimeEvent.Tool.IsError {
				toolSuccesses++
			}
			if len(evidence) < 8 {
				evidence = append(evidence, boundedDelegateText(line, 1024))
			}
			evidenceMu.Unlock()
		}
	}
	if team != nil {
		team.SetAction(id, "calling "+providerName+"/"+model)
	}
	output, runErr = child.Run(ctx, task.Task, emit)
	iterations = child.ProviderIterations()
	usage = child.Usage()
	if wt != nil {
		changed = wt.changedFiles(context.WithoutCancel(ctx))
		hunks = wt.changedHunks(context.WithoutCancel(ctx), changed)
		if len(changed) == 0 {
			a.removeWorktree(context.WithoutCancel(ctx), wt)
		} else {
			branch, worktreePath, baseCommit = wt.branch, wt.path, wt.baseCommit
		}
	}
	return output, evidence, changed, hunks, worktreePath, branch, baseCommit, iterations, toolSuccesses, usage, runErr
}

func restrictAgentPermissions(parent appconfig.Permissions, child appconfig.AgentPermissions) appconfig.Permissions {
	effective := parent
	if child.Mode != "" && autonomyRank(child.Mode) < autonomyRank(effective.Mode) {
		effective.Mode = child.Mode
	}
	effective.DeniedTools = additiveValues(parent.DeniedTools, child.DeniedTools)
	effective.DeniedCommands = additiveValues(parent.DeniedCommands, child.DeniedCommands)
	// Child rules are evaluated by permission.Manager as an independent
	// restriction layer. Keeping parent ordering intact here avoids a child
	// prompt masking an inherited deny (or a parent allow masking a child deny).
	effective.Rules = append([]appconfig.Rule(nil), parent.Rules...)
	return effective
}

func autonomyRank(mode string) int {
	switch mode {
	case "autopilot":
		return 2
	case "workspace":
		return 1
	default:
		return 0
	}
}

func additiveValues(inherited, additions []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(inherited)+len(additions))
	for _, values := range [][]string{inherited, additions} {
		for _, value := range values {
			if !seen[value] {
				seen[value] = true
				result = append(result, value)
			}
		}
	}
	return result
}

func delegateResult(status DelegateStatus) DelegateResult {
	return DelegateResult{
		ID: status.ID, Name: status.Name, Profile: status.Profile, PlanStep: status.PlanStep, Status: status.Status,
		Summary: status.Summary, Error: status.Error, FailureID: status.FailureID, Evidence: status.Evidence,
		ChangedFiles: status.Changed, WriteScopes: status.WriteScopes, ScopeViolations: status.ScopeViolations,
		Worktree: status.Worktree, Branch: status.Branch, BaseCommit: status.BaseCommit,
		InputTokens: status.Usage.InputTokens, OutputTokens: status.Usage.OutputTokens,
		CostUSD: status.Usage.CostUSD, CostAvailable: status.Usage.CostAvailable, TokenBudget: status.TokenBudget, CostBudgetUSD: status.CostBudgetUSD, TimeoutSeconds: status.TimeoutSeconds,
	}
}

func delegateTerminalStatus(err error) string {
	switch {
	case err == nil:
		return DelegateDone
	case errors.Is(err, ErrTokenBudgetExceeded):
		return DelegateBudgetExhausted
	case errors.Is(err, ErrCostBudgetExceeded):
		return DelegateBudgetExhausted
	case errors.Is(err, ErrIterationBudgetExceeded), errors.Is(err, provider.ErrResponseTruncated):
		return DelegateBudgetExhausted
	case errors.Is(err, context.Canceled):
		return DelegateCancelled
	case errors.Is(err, context.DeadlineExceeded):
		return DelegateTimedOut
	default:
		return DelegateError
	}
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func boundedDelegateText(value string, limit int) string {
	value = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r >= 0x20 {
			return r
		}
		return -1
	}, value)
	return clipUTF8(value, limit)
}

// Clear removes model-visible conversation context without resetting durable
// token or cost accounting for the active session.
func (a *Agent) Clear() {
	a.mu.Lock()
	a.messages = nil
	a.lastInputTokens = 0
	a.usageWatermark = 0
	a.goalBoundaryCompact = false
	a.mu.Unlock()
}

// Reset starts fresh conversation and accounting state for a newly-created
// session. It must not be used for /clear within an existing session.
func (a *Agent) Reset() {
	a.mu.Lock()
	a.messages = nil
	a.usage = provider.Usage{}
	a.lastInputTokens = 0
	a.usageWatermark = 0
	a.goalBoundaryCompact = false
	a.mu.Unlock()
}

// SetUsage restores cumulative accounting reconstructed from durable events.
func (a *Agent) SetUsage(usage provider.Usage) {
	a.mu.Lock()
	a.usage = usage
	a.mu.Unlock()
}

// ProfileSettings is the effective runtime surface of a named primary
// profile. Runtime owns restoration of the ordinary defaults.
type ProfileSettings struct {
	Name              string
	Instructions      string
	Catalog           skills.Catalog
	Tools             []string
	DisabledTools     []string
	Skills            []string
	MaxIterations     int
	MaxTurnIterations int
	TokenBudget       int
	CostBudgetUSD     float64
}

// ApplyProfile changes only local agent behavior; the Runtime separately
// changes provider/model and permission restrictions.
func (a *Agent) ApplyProfile(settings ProfileSettings) {
	if settings.MaxIterations <= 0 {
		settings.MaxIterations = 24
	}
	disabled := map[string]bool{}
	for _, name := range settings.DisabledTools {
		disabled[name] = true
	}
	allowedTools := map[string]bool(nil)
	if len(settings.Tools) > 0 {
		allowedTools = make(map[string]bool, len(settings.Tools))
		for _, name := range settings.Tools {
			allowedTools[name] = true
		}
	}
	allowedSkills := map[string]bool(nil)
	if len(settings.Skills) > 0 {
		allowedSkills = make(map[string]bool, len(settings.Skills))
		for _, name := range settings.Skills {
			allowedSkills[name] = true
		}
	}
	a.mu.Lock()
	a.profileName = settings.Name
	a.profileInstructions = settings.Instructions
	a.catalog = settings.Catalog
	a.maxIterations = settings.MaxIterations
	a.maxTurnIterations = settings.MaxTurnIterations
	if a.maxTurnIterations <= 0 {
		a.maxTurnIterations = standardHardIterationLimit(settings.MaxIterations)
	}
	a.tokenBudget = settings.TokenBudget
	a.costBudgetUSD = settings.CostBudgetUSD
	a.disabled = disabled
	a.allowedTools = allowedTools
	a.allowedSkills = allowedSkills
	a.mu.Unlock()
}

func (a *Agent) Profile() (name, reasoning string, tokenBudget int, costBudgetUSD float64) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.providerConfig.Reasoning != nil {
		reasoning = a.providerConfig.Reasoning.Effort
	}
	return a.profileName, reasoning, a.tokenBudget, a.costBudgetUSD
}

func (a *Agent) SetPlan(enabled bool) { a.mu.Lock(); a.planMode = enabled; a.mu.Unlock() }
func (a *Agent) Plan() bool           { a.mu.RLock(); defer a.mu.RUnlock(); return a.planMode }
func (a *Agent) SetTaskMode(mode taskmode.Mode) {
	a.mu.Lock()
	a.taskMode = mode
	a.mu.Unlock()
}
func (a *Agent) TaskMode() taskmode.Mode {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.taskMode
}
func (a *Agent) SetProvider(name, model string, p appconfig.Provider, client provider.Client) {
	a.mu.Lock()
	a.providerName = name
	a.model = model
	a.providerConfig = p
	a.client = client
	a.mu.Unlock()
}

type learnedCeiling struct {
	provider, model string
	value           int
}

// LearnedOutputCeiling reports the most recent output ceiling a provider stated
// when it rejected max_tokens, for the model it was stated about.
func (a *Agent) LearnedOutputCeiling() (providerName, model string, ceiling int) {
	a.ceilingMu.Lock()
	defer a.ceilingMu.Unlock()
	return a.ceiling.provider, a.ceiling.model, a.ceiling.value
}

func (a *Agent) Selection() (string, string) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.providerName, a.model
}

// ProviderSettings returns the provider configuration the agent is running
// with, as resolved for the selected model: its limits, reasoning, and pricing.
func (a *Agent) ProviderSettings() appconfig.Provider {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.providerConfig
}

// Capabilities returns the active client's declared feature support. Custom
// clients that do not implement CapabilityReporter remain usable and report
// unknown model-dependent features rather than inheriting a false claim.
func (a *Agent) Capabilities() provider.Capabilities {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if reporter, ok := a.client.(provider.CapabilityReporter); ok {
		return reporter.Capabilities()
	}
	return provider.Capabilities{Model: a.model, ContextWindow: a.providerConfig.Context}
}

// ProviderHealth reports process-local health for the active provider. Test
// doubles and custom clients that do not implement health reporting remain
// usable and start in the explicit unknown state.
func (a *Agent) ProviderHealth() provider.Health {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if reporter, ok := a.client.(provider.HealthReporter); ok {
		return reporter.Health()
	}
	return provider.Health{State: provider.HealthUnknown}
}

func (a *Agent) Usage() provider.Usage { a.mu.RLock(); defer a.mu.RUnlock(); return a.usage }

// ProviderIterations reports every provider request made by this Agent,
// including compaction. Delegated agents are one-shot, so this is also their
// exact bounded iteration contribution to graph accounting.
func (a *Agent) ProviderIterations() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.providerIterations
}

func (a *Agent) beginProviderIteration() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	// Compaction consumes the same recorded graph-worker lease as generation.
	// Check at admission so a compaction cannot push a worker over its grant.
	if a.graphWorker && a.maxTurnIterations > 0 && a.providerIterations >= a.maxTurnIterations {
		return fmt.Errorf("%w: graph worker used its %d-provider-request allowance; /orchestrate extend grants more execution budget", ErrIterationBudgetExceeded, a.maxTurnIterations)
	}
	a.providerIterations++
	return nil
}

// CacheGaps reports how this session's request cadence sits against the
// prompt-cache lifetime. See cachegap.go for why this is the measurement the
// one-hour-TTL decision needs.
func (a *Agent) CacheGaps() CacheGaps { return a.cacheGapStatsOrInit().snapshot() }

// cacheGapStatsOrInit lazily creates the accumulator, so every Agent
// construction site gets it without each one having to remember. There are
// several, and a delegated child that silently measured nothing would make the
// aggregate quietly wrong rather than visibly absent.
func (a *Agent) cacheGapStatsOrInit() *cacheGapStats {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cacheGaps == nil {
		a.cacheGaps = newCacheGapStats()
	}
	return a.cacheGaps
}

// nextRequestMaxTokens reserves enough of a delegated task's total token
// budget for the estimated next input and caps the provider's output request
// to what remains. Provider-reported usage is checked again after the call
// because tokenizers and image accounting vary by model.
func (a *Agent) nextRequestMaxTokens() (int, error) {
	a.mu.RLock()
	budget := a.tokenBudget
	used := a.usage.InputTokens + a.usage.OutputTokens
	costBudget := a.costBudgetUSD
	spent := a.usage.CostUSD
	pricing := a.providerConfig.Pricing
	configured := a.providerConfig.MaxTokens
	graph := a.goalGraph
	a.mu.RUnlock()
	if budget <= 0 && costBudget <= 0 && graph == nil {
		return configured, nil
	}
	estimatedInput, _ := a.ContextEstimate()
	remainingTokens := 0
	tokenErr := ErrTokenBudgetExceeded
	if budget > 0 {
		remainingTokens = budget - used
		if remainingTokens <= 0 {
			return 0, fmt.Errorf("%w: used %d of %d tokens", ErrTokenBudgetExceeded, used, budget)
		}
	}
	var aggregate goalgraph.BudgetStatus
	if graph != nil {
		aggregate = graph.BudgetStatus(time.Now())
		if aggregate.RemainingTokens <= 0 {
			return 0, fmt.Errorf("%w: aggregate token allowance is exhausted", ErrAggregateBudgetExceeded)
		}
		if remainingTokens == 0 || aggregate.RemainingTokens < remainingTokens {
			remainingTokens = aggregate.RemainingTokens
			tokenErr = ErrAggregateBudgetExceeded
		}
	}
	if remainingTokens > 0 {
		if estimatedInput >= remainingTokens {
			return 0, fmt.Errorf("%w: approximately %d input tokens need the remaining %d-token allowance", tokenErr, estimatedInput, remainingTokens)
		}
		allowance := remainingTokens - estimatedInput
		if configured <= 0 || configured > allowance {
			configured = allowance
		}
	}
	remainingCost := 0.0
	costErr := ErrCostBudgetExceeded
	if costBudget > 0 {
		if pricing == nil || pricing.InputPerMillion <= 0 || pricing.OutputPerMillion <= 0 {
			return 0, fmt.Errorf("%w: cost_budget_usd requires positive pricing.input_per_million and pricing.output_per_million on the selected provider", ErrCostBudgetExceeded)
		}
		remainingCost = costBudget - spent
		if remainingCost <= 0 {
			return 0, fmt.Errorf("%w: estimated spend $%.6f exhausted $%.6f", ErrCostBudgetExceeded, spent, costBudget)
		}
	}
	if graph != nil && aggregate.CostEnforceable && pricing != nil && pricing.InputPerMillion > 0 && pricing.OutputPerMillion > 0 {
		if aggregate.RemainingCostUSD <= 0 {
			return 0, fmt.Errorf("%w: aggregate estimated-cost allowance is exhausted", ErrAggregateBudgetExceeded)
		}
		if remainingCost == 0 || aggregate.RemainingCostUSD < remainingCost {
			remainingCost = aggregate.RemainingCostUSD
			costErr = ErrAggregateBudgetExceeded
		}
	}
	if remainingCost > 0 {
		remainingUSD := remainingCost - float64(estimatedInput)*pricing.InputPerMillion/1_000_000
		if remainingUSD <= 0 {
			return 0, fmt.Errorf("%w: estimated input would exceed the remaining $%.6f", costErr, remainingCost)
		}
		costAllowance := int(math.Floor(remainingUSD * 1_000_000 / pricing.OutputPerMillion))
		if configured <= 0 || configured > costAllowance {
			configured = costAllowance
		}
	}
	if configured <= 0 {
		if remainingCost > 0 {
			return 0, fmt.Errorf("%w: no output allowance remains", costErr)
		}
		return 0, fmt.Errorf("%w: no output allowance remains", tokenErr)
	}
	return configured, nil
}

func estimateCost(usage provider.Usage, pricing *appconfig.Pricing) provider.Usage {
	if pricing == nil || pricing.InputPerMillion <= 0 || pricing.OutputPerMillion <= 0 ||
		usage.InputTokens+usage.OutputTokens <= 0 {
		return usage
	}
	// Cache reads and writes are both subsets of InputTokens, so the three
	// rates apply to disjoint parts of one total. Clamping keeps a provider
	// reporting inconsistent counters from producing a negative remainder.
	input := max(usage.InputTokens, 0)
	cached := min(max(usage.CachedTokens, 0), input)
	written := min(max(usage.CacheWriteTokens, 0), input-cached)
	ordinaryInput := max(input-cached-written, 0)
	cachedRate := pricing.InputPerMillion
	if pricing.CachedInputPerMillion != nil {
		cachedRate = *pricing.CachedInputPerMillion
	}
	writeRate := pricing.InputPerMillion
	if pricing.CacheWritePerMillion != nil {
		writeRate = *pricing.CacheWritePerMillion
	}
	usage.CostUSD = (float64(ordinaryInput)*pricing.InputPerMillion +
		float64(cached)*cachedRate +
		float64(written)*writeRate +
		float64(max(usage.OutputTokens, 0))*pricing.OutputPerMillion) / 1_000_000
	usage.CostAvailable = true
	usage.CostEstimated = true
	return usage
}

func eventUsage(usage provider.Usage) *event.Usage {
	return &event.Usage{
		InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
		CachedTokens: usage.CachedTokens, CacheWriteTokens: usage.CacheWriteTokens,
		ReasoningTokens: usage.ReasoningTokens,
		CostUSD:         usage.CostUSD, CostAvailable: usage.CostAvailable, CostEstimated: usage.CostEstimated,
	}
}

// ContextEstimate combines the provider-reported input size of the last
// request with a character-based estimate of everything added since.
func (a *Agent) ContextEstimate() (estimated int, window int) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	start := a.usageWatermark
	base := a.lastInputTokens
	chars := 0
	if base == 0 {
		start = 0
		chars += len(a.systemPrompt(a.planMode)) + a.definitionChars
		// Counted only here. Once a request has reported usage, the trailing
		// state is already inside base: it is resent every iteration, so
		// adding it again would double-count it on every estimate.
		if state, ok := a.turnState(); ok {
			chars += len(state.Content)
		}
	}
	if start > len(a.messages) {
		start = len(a.messages)
	}
	for _, m := range a.messages[start:] {
		chars += len(m.Content) + len(m.ToolCallID)
		for _, part := range m.Parts {
			if part.Type == provider.ContentImage {
				// Image tokenization is provider/model-specific. Reserve a
				// visible planning estimate until reported usage replaces it.
				chars += 4 * 1024
			} else {
				chars += len(part.Text)
			}
		}
		for _, c := range m.ToolCalls {
			chars += len(c.Name) + len(c.Arguments)
		}
	}
	return base + chars/4, a.providerConfig.Context
}

// ContextBreakdown explains what occupies the model-visible context, for
// the /context inspector.
type ContextBreakdown struct {
	SystemPromptChars  int
	InstructionsChars  int
	SkillsSummaryChars int
	PinnedStateChars   int
	MessagesByRole     map[string]int
	ToolResultChars    int
	Summaries          int
	ArtifactCount      int
	ArtifactBytes      int
	ImageCount         int
	Estimated, Window  int
}

func (a *Agent) ContextBreakdown() ContextBreakdown {
	estimated, window := a.ContextEstimate()
	a.mu.RLock()
	defer a.mu.RUnlock()
	pinned := ""
	if a.pinnedContext != nil {
		pinned = strings.TrimSpace(a.pinnedContext())
	}
	// The pinned state is no longer part of the system prompt, so it is not
	// subtracted here; it is reported on its own below and counted by
	// ContextEstimate as trailing state.
	totalSystem := len(a.systemPrompt(a.planMode))
	baseSystem := totalSystem - len(a.projectInstructions) - len(a.profileInstructions) - len(a.catalog.Summary())
	if baseSystem < 0 {
		baseSystem = totalSystem
	}
	b := ContextBreakdown{
		SystemPromptChars:  baseSystem,
		InstructionsChars:  len(a.projectInstructions) + len(a.profileInstructions),
		SkillsSummaryChars: len(a.catalog.Summary()),
		PinnedStateChars:   len(pinned),
		MessagesByRole:     map[string]int{},
		Estimated:          estimated,
		Window:             window,
	}
	for _, m := range a.messages {
		b.MessagesByRole[m.Role]++
		if m.Role == "tool" {
			b.ToolResultChars += len(m.Content)
		}
		if m.Role == "user" && strings.HasPrefix(m.Content, "[Context summary") {
			b.Summaries++
		}
		for _, part := range m.Parts {
			if part.Type == provider.ContentImage {
				b.ImageCount++
			}
		}
	}
	if a.artifacts != nil {
		stats := a.artifacts.Stats()
		b.ArtifactCount = stats.Count
		b.ArtifactBytes = stats.DiskBytes
	}
	return b
}

// compactKeepRecent is how many trailing messages stay verbatim through a
// compaction, so recent failures and results remain exact.
const compactKeepRecent = 6

func (a *Agent) shouldCompact() bool {
	estimated, window := a.ContextEstimate()
	a.mu.RLock()
	graph := a.goalGraph
	boundary := a.goalBoundaryCompact
	messageCount := len(a.messages)
	a.mu.RUnlock()
	if messageCount <= compactKeepRecent+2 {
		return false
	}
	if boundary {
		return true
	}
	// Compaction costs a provider request, so it must be able to reclaim more
	// than it spends. Once the context has been reduced to a summary plus the
	// recent turns, compacting again removes almost nothing while still paying
	// full price — and under budget pressure the threshold below keeps falling
	// as the allowance shrinks, which turns that into a spiral that consumes
	// the remaining allowance in summaries. Require real growth since the last
	// compaction before paying for another.
	a.mu.RLock()
	floor, retryAt, maxTokens := a.lastCompactionEstimate, a.compactionRetryAt, a.providerConfig.MaxTokens
	a.mu.RUnlock()
	if estimated < retryAt {
		return false
	}
	if floor > 0 && estimated < floor+floor/2 {
		return false
	}
	if window > 0 && estimated > compactionThreshold(window, maxTokens) {
		return true
	}
	if graph == nil || estimated <= 0 {
		return false
	}
	remaining := graph.BudgetStatus(time.Now()).RemainingTokens
	// Compact while there is still ample room to pay for the summary request,
	// rather than waiting until the next ordinary request no longer fits. One
	// eighth is deliberately conservative: repeated provider calls resend the
	// active prompt even when very little wall-clock time has elapsed.
	return remaining > 0 && estimated >= (remaining+7)/8
}

// RequestGoalBoundaryCompaction schedules one provider-accounted compaction
// at the beginning of the newly approved graph's execution turn. The proposal
// and full transcript remain durable; only the active model context changes.
func (a *Agent) RequestGoalBoundaryCompaction() {
	a.mu.Lock()
	// The execution prompt is appended after approval returns, so account for
	// that one pending message when deciding whether a compactable prefix will
	// exist at the beginning of the execution turn.
	a.goalBoundaryCompact = len(a.messages)+1 > compactKeepRecent+2
	a.mu.Unlock()
}

func (a *Agent) clearGoalBoundaryCompaction() {
	a.mu.Lock()
	a.goalBoundaryCompact = false
	a.mu.Unlock()
}

// compactAcceptedGoalNode replaces the active provider context with a
// runtime-authored handoff after one graph node is accepted. This costs no
// provider request, leaves the full durable transcript intact, and prevents
// the next node from paying to resend or reinterpret the previous node's tool
// loop. The pinned runtime graph supplies the authoritative next-node state.
func (a *Agent) compactAcceptedGoalNode(ctx context.Context, notice string, send Emit) error {
	notice = strings.TrimSpace(notice)
	summary := provider.Message{Role: "user", Content: "[Runtime-owned Orchestrated Goal node handoff]\n" + notice + "\nThe full prior transcript remains in the durable session log. The pinned runtime graph is authoritative for current state and selects the next dependency-ready node. Work only on that running node, reread workspace files as needed, and return a tool-free response immediately after its acceptance criteria have fresh evidence. Do not begin work assigned to later nodes."}
	a.mu.Lock()
	replaced := len(a.messages)
	if replaced == 0 {
		a.mu.Unlock()
		return nil
	}
	a.messages = append([]provider.Message{summary}, a.goalSteering...)
	a.lastPinned = ""
	a.lastInputTokens = 0
	a.usageWatermark = 0
	a.goalBoundaryCompact = false
	notify := a.onCompaction
	a.mu.Unlock()
	if notify != nil {
		notify(summary, replaced)
	}
	// The handoff replaces the whole context, so it resets the floor the
	// ordinary compaction trigger measures growth against.
	handoff, _ := a.ContextEstimate()
	a.mu.Lock()
	a.lastCompactionEstimate = handoff
	a.mu.Unlock()
	if err := a.checkPersistence(); err != nil {
		return err
	}
	if send != nil {
		e := event.New(event.KindCompaction)
		e.Text = fmt.Sprintf("created a runtime node handoff and compacted %d messages", replaced)
		send(e)
	}
	a.lifecycle.Fire(ctx, hooks.Payload{Event: "compaction", Workspace: a.workspace, Subject: "goal_node_handoff", Detail: map[string]any{"replaced_messages": replaced}})
	return nil
}

// Compact summarizes older conversation into one message, keeping the most
// recent messages verbatim. The durable transcript is not rewritten; only
// the active model context shrinks. Returns how many messages were replaced.
func (a *Agent) Compact(ctx context.Context, focus string) (int, error) {
	return a.compact(ctx, focus, nil)
}

// CompactWithEmit exposes compact's usage and lifecycle events to an
// interactive caller so durable accounting remains complete.
func (a *Agent) CompactWithEmit(ctx context.Context, focus string, send Emit) (int, error) {
	return a.compact(ctx, focus, send)
}

func (a *Agent) compact(ctx context.Context, focus string, send Emit) (int, error) {
	a.mu.RLock()
	messages := append([]provider.Message(nil), a.messages...)
	client := a.client
	model := a.model
	a.mu.RUnlock()
	if client == nil {
		return 0, errors.New("no provider client configured")
	}
	cut := compactionCut(messages)
	if cut == 0 {
		return 0, errors.New("nothing to compact yet")
	}
	_, window := a.ContextEstimate()
	serialized := transcriptForSummary(messages[:cut], window)
	instructions := prompts.Text(prompts.CompactInstructions)
	if focus != "" {
		instructions += " " + prompts.Render(prompts.CompactFocus, focus)
	}
	requestMaxTokens, err := a.nextRequestMaxTokens()
	if err != nil {
		return 0, err
	}
	reasoningEffort := ""
	if a.providerConfig.Reasoning != nil {
		reasoningEffort = a.providerConfig.Reasoning.Effort
	}
	req := provider.Request{Model: model, System: prompts.Text(prompts.CompactSystem), Messages: []provider.Message{{Role: "user", Content: instructions + "\n\n---\n" + serialized}}, MaxTokens: requestMaxTokens, ReasoningEffort: reasoningEffort}
	if err := a.beginProviderIteration(); err != nil {
		return 0, err
	}
	response, err := client.Chat(ctx, req, nil)
	response.Usage = estimateCost(response.Usage, a.providerConfig.Pricing)
	if graphErr := a.recordGoalProviderUsage(context.WithoutCancel(ctx), response.Usage, 1); graphErr != nil {
		a.emitGoalUpdates(send)
		return 0, graphErr
	}
	if err != nil {
		return 0, err
	}
	a.mu.Lock()
	a.usage.InputTokens += response.Usage.InputTokens
	a.usage.OutputTokens += response.Usage.OutputTokens
	a.usage.CachedTokens += response.Usage.CachedTokens
	a.usage.CacheWriteTokens += response.Usage.CacheWriteTokens
	a.usage.ReasoningTokens += response.Usage.ReasoningTokens
	a.usage.CostUSD += response.Usage.CostUSD
	a.usage.CostAvailable = a.usage.CostAvailable || response.Usage.CostAvailable
	a.usage.CostEstimated = a.usage.CostEstimated || response.Usage.CostEstimated
	usage := a.usage
	onUsage := a.onUsage
	tokenBudget := a.tokenBudget
	costBudget := a.costBudgetUSD
	a.mu.Unlock()
	if onUsage != nil {
		onUsage(usage)
	}
	if response.Usage.InputTokens+response.Usage.OutputTokens > 0 && send != nil {
		e := event.New(event.KindUsage)
		e.Usage = eventUsage(response.Usage)
		send(e)
	}
	if tokenBudget > 0 && usage.InputTokens+usage.OutputTokens > tokenBudget {
		return 0, fmt.Errorf("%w: provider reported %d tokens after a limit of %d", ErrTokenBudgetExceeded, usage.InputTokens+usage.OutputTokens, tokenBudget)
	}
	if costBudget > 0 && (!response.Usage.CostAvailable || usage.CostUSD > costBudget) {
		return 0, fmt.Errorf("%w: estimated spend $%.6f exceeded or could not be verified against $%.6f", ErrCostBudgetExceeded, usage.CostUSD, costBudget)
	}
	failures := recentFailureEvidence(messages[:cut])
	if err := response.CompletionError(client.Name()); err != nil {
		return 0, err
	}
	if response.Termination() != provider.TerminationCompleted {
		return 0, errors.New("compaction returned tool calls instead of a summary; original context retained")
	}
	summaryContent := "[Context summary — earlier conversation compressed to save space]\n" + response.Content
	if failures != "" {
		summaryContent += "\n\n[Recent failure evidence retained verbatim]\n" + failures
	}
	summaryContent += "\n\n[The conversation goes on from here. Carry on with the current request from the state described above; do not start over.]"
	summary := provider.Message{Role: "user", Content: summaryContent}
	a.mu.Lock()
	// The conversation only grows during a run, so the prefix we summarized
	// is stable; re-derive the tail in case messages were appended.
	tail := append([]provider.Message(nil), a.messages[cut:]...)
	// Signed reasoning is bound to the conversation before it, and that
	// conversation was just replaced by a summary. Dropping every block is
	// always permitted; keeping any would be rejected.
	for i := range tail {
		tail[i].ReasoningState = nil
	}
	a.lastPinned = ""
	a.messages = append([]provider.Message{summary}, tail...)
	a.lastInputTokens = 0
	a.usageWatermark = 0
	notify := a.onCompaction
	a.mu.Unlock()
	// Remember where compaction left the context. The next one has to justify
	// its own provider request against this floor rather than firing again on
	// a context it has already reduced as far as it can.
	compacted, _ := a.ContextEstimate()
	a.mu.Lock()
	a.lastCompactionEstimate = compacted
	a.compactionRetryAt = 0
	a.mu.Unlock()
	if notify != nil {
		notify(summary, cut)
	}
	if send != nil {
		e := event.New(event.KindCompaction)
		e.Text = fmt.Sprintf("compacted %d messages into a summary", cut)
		send(e)
	}
	a.lifecycle.Fire(ctx, hooks.Payload{Event: "compaction", Workspace: a.workspace, Subject: "compaction", Detail: map[string]any{"replaced_messages": cut}})
	return cut, nil
}
func (a *Agent) MessageCount() int { a.mu.RLock(); defer a.mu.RUnlock(); return len(a.messages) }

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

const retainedFailureBytes = 16 << 10

const retainedFailureTruncation = "\n… failure evidence truncated at the 16 KiB retention limit …"

// recentFailureEvidence keeps exact, bounded failure text outside the
// provider-generated summary. This prevents compaction quality from silently
// turning a still-relevant error into an inaccurate paraphrase.
func recentFailureEvidence(messages []provider.Message) string {
	var failures []string
	total := 0
	for i := len(messages) - 1; i >= 0 && len(failures) < 3; i-- {
		message := messages[i]
		if message.Role != "tool" || !isFailureResult(message.Content) {
			continue
		}
		value := failureEvidence(message.Content)
		if total+len(value) > retainedFailureBytes {
			remaining := retainedFailureBytes - total
			if remaining <= len(retainedFailureTruncation) {
				break
			}
			value = clipUTF8(value, remaining-len(retainedFailureTruncation)) + retainedFailureTruncation
		}
		failures = append(failures, fmt.Sprintf("tool_call_id=%s\n%s", message.ToolCallID, value))
		total += len(value)
	}
	for left, right := 0, len(failures)-1; left < right; left, right = left+1, right-1 {
		failures[left], failures[right] = failures[right], failures[left]
	}
	return strings.Join(failures, "\n\n")
}

func isFailureResult(value string) bool {
	lower := strings.ToLower(value)
	return strings.Contains(lower, "tool error:") ||
		strings.HasPrefix(lower, "tool denied:") ||
		strings.HasPrefix(lower, "tool blocked") ||
		strings.Contains(lower, "tool call interrupted:")
}

func failureEvidence(value string) string {
	lower := strings.ToLower(value)
	for _, marker := range []string{"tool error:", "tool call interrupted:", "tool denied:", "tool blocked"} {
		if index := strings.LastIndex(lower, marker); index >= 0 {
			return value[index:]
		}
	}
	return value
}

func clipUTF8(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	end := limit
	for end > 0 && (value[end]&0xc0) == 0x80 {
		end--
	}
	return value[:end]
}

// maxRetainedReasoning bounds the thinking kept with one assistant message,
// matching the live view's cap.
const maxRetainedReasoning = 64 * 1024

// boundedText accumulates text up to maxRetainedReasoning bytes without
// splitting a UTF-8 sequence, and records that it stopped.
type boundedText struct {
	text      strings.Builder
	truncated bool
}

func (b *boundedText) add(chunk string) {
	if b.truncated {
		return
	}
	if remaining := maxRetainedReasoning - b.text.Len(); len(chunk) > remaining {
		end := remaining
		for end > 0 && !utf8.RuneStart(chunk[end]) {
			end--
		}
		chunk, b.truncated = chunk[:end], true
	}
	b.text.WriteString(chunk)
}

func (b *boundedText) String() string {
	if b.truncated {
		return b.text.String() + "\n[Thinking summary truncated at 64 KiB.]"
	}
	return b.text.String()
}
