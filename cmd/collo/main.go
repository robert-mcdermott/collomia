package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/robert-mcdermott/collomia/internal/agent"
	"github.com/robert-mcdermott/collomia/internal/app"
	"github.com/robert-mcdermott/collomia/internal/completionpolicy"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/event"
	"github.com/robert-mcdermott/collomia/internal/failureid"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/redact"
	"github.com/robert-mcdermott/collomia/internal/setup"
	"github.com/robert-mcdermott/collomia/internal/shutdown"
	"github.com/robert-mcdermott/collomia/internal/taskmode"
	"github.com/robert-mcdermott/collomia/internal/tui"
	"github.com/robert-mcdermott/collomia/internal/version"
	"github.com/robert-mcdermott/collomia/internal/webterminal"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		var exitErr *webterminal.ExitError
		if errors.As(err, &exitErr) && exitErr.Code > 0 {
			os.Exit(exitErr.Code)
		}
		// stderr can share the same stopped PTY as stdout. The diagnostic is
		// already durable; writing it here would hang again after clean teardown.
		if errors.Is(err, tui.ErrTerminalOutputStalled) {
			os.Exit(exitFailure)
		}
		fmt.Fprintln(os.Stderr, "collo:", failureid.Display(err))
		os.Exit(exitCode(err))
	}
}

const (
	exitFailure   = 1
	exitUsage     = 2
	exitCancelled = 130
)

// commandError carries the stable process exit code and final-result failure
// classification without changing the underlying human-readable error.
type commandError struct {
	code int
	kind event.FailureKind
	err  error
}

func (e *commandError) Error() string { return e.err.Error() }
func (e *commandError) Unwrap() error { return e.err }

func withCommandError(err error, code int, kind event.FailureKind) error {
	if err == nil {
		return nil
	}
	var existing *commandError
	if errors.As(err, &existing) {
		return err
	}
	return &commandError{code: code, kind: kind, err: err}
}

func classifyCommandError(err error) error {
	if err == nil {
		return nil
	}
	var existing *commandError
	if errors.As(err, &existing) {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return withCommandError(err, exitCancelled, event.FailureCancelled)
	}
	var validation appconfig.ValidationError
	if errors.As(err, &validation) {
		return withCommandError(err, exitUsage, event.FailureConfiguration)
	}
	return err
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var commandErr *commandError
	if errors.As(err, &commandErr) && commandErr.code > 0 {
		return commandErr.code
	}
	if errors.Is(err, context.Canceled) {
		return exitCancelled
	}
	return exitFailure
}

type options struct {
	// workWord records that the line began with `work`.
	workWord                                                 bool
	command, cwd, provider, model, agent, autonomy, taskMode string
	completionPolicy                                         string
	output                                                   string
	resume                                                   string
	mcpURL                                                   string
	auditSession, auditActor, auditTool                      string
	auditSince                                               string
	auditLimit                                               int
	maxIterations, maxTurns                                  int
	webPort, mcpTimeout                                      int
	plan, global, help, version, jsonl, ephemeral            bool
	strict, revoke, status, debug, markdown, yes             bool
	check, denied                                            bool
	includeLogs                                              bool
	cont, withReference, web, webPortSet, noOpen             bool
	mcpTimeoutSet                                            bool
	altScreen                                                *bool
	mcpEnv, mcpHeaders                                       []string
	args                                                     []string
}

// run implements the CLI. The hidden sandbox re-exec entry points never reach
// it: the sandbox package claims them from init, so every binary that links it
// — collo and each package's test binary alike — launches the shim instead of
// parsing them as ordinary arguments.
func run(args []string) error {
	opts, err := parse(args)
	if err != nil {
		return withCommandError(err, exitUsage, event.FailureUsage)
	}
	runStarted := time.Now()
	switch opts.command {
	case "eval":
		evalArgs := opts.args
		if len(evalArgs) > 0 && evalArgs[0] == "run" {
			forwarded := []string{"run"}
			for _, pair := range [][2]string{{"--cwd", opts.cwd}, {"--provider", opts.provider}, {"--model", opts.model}} {
				if pair[1] != "" {
					forwarded = append(forwarded, pair[0], pair[1])
				}
			}
			evalArgs = append(forwarded, evalArgs[1:]...)
		}
		return runEvalCommand(evalArgs)
	}
	if opts.help {
		fmt.Print(helpText)
		return nil
	}
	if opts.version || opts.command == "version" {
		fmt.Println(version.String())
		return nil
	}
	if opts.command == "replay" {
		return runReplayCommand(opts)
	}
	if opts.cwd == "" {
		opts.cwd, err = os.Getwd()
		if err != nil {
			return headlessStartupFailure(opts, classifyCommandError(err), runStarted)
		}
	}
	opts.cwd, err = filepath.Abs(opts.cwd)
	if err != nil {
		return headlessStartupFailure(opts, classifyCommandError(err), runStarted)
	}
	if opts.command == "init" {
		path := filepath.Join(opts.cwd, appconfig.ProjectFile)
		if opts.global {
			path, err = appconfig.GlobalPath()
			if err != nil {
				return err
			}
		}
		paths := []string{path}
		if opts.withReference {
			paths = append(paths, appconfig.ReferencePath(path))
		}
		for _, candidate := range paths {
			if _, statErr := os.Stat(candidate); statErr == nil {
				return fmt.Errorf("file already exists: %s", candidate)
			} else if !errors.Is(statErr, os.ErrNotExist) {
				return statErr
			}
		}
		if err = appconfig.WriteStarter(path, opts.global); err != nil {
			return err
		}
		fmt.Println("Created", path)
		// Named explicitly because it is a second file appearing next to the
		// one that was asked for — in a project's case, inside the user's
		// repository. Silently creating a file is how a generated artifact
		// ends up committed by accident.
		fmt.Println("Created", filepath.Join(filepath.Dir(path), appconfig.SchemaFileName),
			"(editor schema; regenerate with `collo schema config`)")
		if opts.withReference {
			referencePath := appconfig.ReferencePath(path)
			if err = appconfig.WriteReference(referencePath); err != nil {
				return err
			}
			fmt.Println("Created", referencePath, "(reference only; not loaded)")
		}
		fmt.Println("Review every setting with `collo config reference`.")
		fmt.Println("Validate changes with `collo config validate --strict`.")
		if opts.global {
			fmt.Println("No provider is assumed or written by init; run `collo setup` to discover and verify one, or add an explicit provider for scripted use.")
			fmt.Println("Agent commands default to sandbox=auto with command networking and broad reads enabled; run `collo doctor` and add only the cache/dependency roots your tools need.")
		} else {
			fmt.Println("After reviewing project settings, run `collo trust` to enable them.")
			fmt.Println("This project inherits the user/built-in sandbox policy; run `collo doctor` to inspect the effective boundary.")
		}
		return nil
	}
	switch opts.command {
	case "setup":
		return runSetupCommand(opts)
	case "config":
		return runConfigCommand(opts)
	case "trust":
		return runTrustCommand(opts)
	case "doctor":
		return runDoctorCommand(opts)
	case "capabilities":
		return runCapabilitiesCommand(opts)
	case "support":
		return runSupportCommand(opts)
	case "policy":
		return runPolicyCommand(opts)
	case "auth":
		return runAuthCommand(opts)
	case "audit":
		return runAuditCommand(opts)
	case "sessions":
		return runSessionsCommand(opts)
	case "skills":
		return runSkillsCommand(opts)
	case "mcp":
		return runMCPCommand(opts)
	case "completion":
		return runCompletionCommand(opts)
	case "schema":
		if err := runSchemaCommand(opts); err != nil {
			return withCommandError(err, exitUsage, event.FailureUsage)
		}
		return nil
	}
	if opts.web {
		executable, err := os.Executable()
		if err != nil {
			return fmt.Errorf("find collo executable: %w", err)
		}
		return webterminal.Run(context.Background(), webterminal.Options{
			Executable:  executable,
			Args:        tuiChildArgs(opts),
			Dir:         opts.cwd,
			Env:         os.Environ(),
			Port:        opts.webPort,
			OpenBrowser: !opts.noOpen,
			Stderr:      os.Stderr,
		})
	}
	ctx, stop := shutdown.NotifyContext(context.Background())
	defer stop()
	if opts.command == "review" {
		ref, instructions := "", ""
		if len(opts.args) > 0 {
			ref = opts.args[0]
			instructions = strings.Join(opts.args[1:], " ")
		}
		opts.args = []string{app.ReviewPrompt(ref, instructions)}
		return runNonInteractive(ctx, opts)
	}
	if opts.command == "verify" {
		focus := strings.Join(opts.args, " ")
		opts.args = []string{app.VerifyPrompt(strings.TrimSpace(focus))}
		return runNonInteractive(ctx, opts)
	}
	if opts.command == "run" {
		return runNonInteractive(ctx, opts)
	}
	needsSetup, err := interactiveProviderSetupNeeded(opts)
	if err != nil {
		return classifyCommandError(err)
	}
	var setupCredential string
	if needsSetup {
		outcome, setupErr := runProviderSetup(ctx, opts, true)
		if setupErr != nil {
			return classifyCommandError(setupErr)
		}
		if !outcome.Wrote {
			fmt.Println("Setup cancelled; nothing was written.")
			return nil
		}
		if outcome.Result.Credential == setup.CredentialManual {
			// Linux deliberately has no encrypted-file fallback. Carry the key
			// only into the session being opened now; the configuration still
			// records the environment variable the user must export next time.
			setupCredential = outcome.Result.Secret
		}
	}
	broker := tui.NewApprovalBroker()
	runtime, err := app.New(ctx, app.Options{Workspace: opts.cwd, Provider: opts.provider, Model: opts.model, ProviderCredential: setupCredential, Agent: opts.agent, Autonomy: opts.autonomy, TaskMode: opts.taskMode, Completion: opts.completionPolicy, MaxIterations: opts.maxIterations, MaxTurnIterations: opts.maxTurns, Plan: opts.plan, Debug: opts.debug, Resume: opts.resume, Continue: opts.cont, Approver: broker.Approve, Handoff: broker.Handoff, Asker: func(ctx context.Context, question string, options []string) (string, error) {
		return broker.Ask(ctx, tui.Question{Text: question, Options: options})
	}})
	if err != nil {
		return err
	}
	defer runtime.Close()
	ctx, cancelUI := context.WithCancel(ctx)
	defer cancelUI()
	output := tui.NewGuardedOutput(os.Stdout, 30*time.Second, func(err error) {
		notice := event.New(event.KindWarning)
		notice.Text = "Terminal output unavailable; cancelling the active turn and retaining the session for resume in a working terminal: " + err.Error()
		runtime.LogEvent(notice)
		cancelUI()
	})
	initial := strings.Join(opts.args, " ")
	altScreen := runtime.Config.Options.AlternateScreen
	if opts.altScreen != nil {
		altScreen = *opts.altScreen
	}
	programOptions := []tea.ProgramOption{}
	if altScreen {
		programOptions = append(programOptions, tea.WithAltScreen())
	}
	// Cell motion, not all motion: Collomia needs wheel events and clicks, and
	// requesting drag tracking as well would take over the terminal's own
	// selection for no benefit.
	if runtime.Config.Options.Mouse {
		programOptions = append(programOptions, tea.WithMouseCellMotion())
	}
	// The program must watch the shutdown context, not only its own signals.
	//
	// Bubble Tea installs a handler for SIGINT and SIGTERM and quits on them,
	// which is why those two always worked. It does not handle SIGHUP. Before
	// Collomia registered SIGHUP the runtime's default disposition killed the
	// process — badly, with no teardown, but it did exit. Registering the
	// signal without wiring the context would have been strictly worse: the
	// signal would be swallowed and the interface would keep running against a
	// terminal that no longer exists. WithContext is what turns a cancelled
	// shutdown context into a returned Run, and a returned Run is what reaches
	// the deferred Close above.
	programOptions = append(programOptions, tea.WithContext(ctx), tea.WithOutput(output))
	model := tui.NewWithOutput(ctx, runtime, broker, initial, output)
	program := tea.NewProgram(model, programOptions...)
	tui.KeepWindowTitle(output)
	_, err = program.Run()
	wasShutdown := shutdownRequested(err, ctx)
	cancelUI()
	model.WaitForRuns(5 * time.Second)
	tui.ResetTerminalBackground(output)
	tui.RestoreWindowTitle(output)
	if outputErr := output.Err(); outputErr != nil {
		return fmt.Errorf("%w: %v", tui.ErrTerminalOutputStalled, outputErr)
	}
	if wasShutdown {
		return nil
	}
	if sess := runtime.Session; err == nil && sess != nil && sess.Meta.Turns > 0 {
		// The conversation has just left the screen. Say that it is not lost.
		fmt.Fprintf(output, "Session saved. Carry on with: collo --continue\n")
	}
	return err
}

// shutdownRequested reports whether Run ended because a shutdown signal
// arrived, rather than because something went wrong.
//
// A hangup is how an interactive session normally ends when the terminal goes
// away, so reporting it as a program failure would put an error on the way out
// of an ordinary exit and make the status say the session failed when it was
// simply over. Both halves are required: a kill with no shutdown request is a
// real fault and must still surface.
func shutdownRequested(err error, ctx context.Context) bool {
	return errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil
}

// usagePtr converts session usage to the event payload shape, omitting the
// field entirely when the provider reported nothing.
func usagePtr(u provider.Usage) *event.Usage {
	if u.InputTokens == 0 && u.OutputTokens == 0 {
		return nil
	}
	return &event.Usage{InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, CachedTokens: u.CachedTokens, ReasoningTokens: u.ReasoningTokens, CostUSD: u.CostUSD, CostAvailable: u.CostAvailable, CostEstimated: u.CostEstimated}
}

// runObservation collects the small amount of cross-event state needed by
// run.result. Emit callbacks may arrive concurrently (for example, process
// stdout/stderr), so observation must be safe even though JSONLWriter already
// serializes the lines themselves.
type runObservation struct {
	mu             sync.Mutex
	streamedAnswer strings.Builder
	refused        bool
	progressed     bool
}

func (o *runObservation) Observe(e event.Event) {
	o.mu.Lock()
	defer o.mu.Unlock()
	switch e.Kind {
	case event.KindTextDelta:
		o.streamedAnswer.WriteString(e.Text)
		o.progressed = true
	case event.KindWarning:
		if e.Provider != nil && e.Provider.Retryable {
			// The reply is about to start over, so what came is not the answer.
			o.streamedAnswer.Reset()
		}
	case event.KindReasoningDelta, event.KindToolCallDelta, event.KindToolStart, event.KindToolOutput, event.KindToolResult, event.KindGoalGraphUpdate:
		o.progressed = true
	case event.KindPermissionDecision:
		o.progressed = true
		if e.Permission != nil && !e.Permission.Allowed {
			o.refused = true
		}
	}
}

func (o *runObservation) Snapshot() (streamedAnswer string, refused, progressed bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.streamedAnswer.String(), o.refused, o.progressed
}

func runNonInteractive(ctx context.Context, opts options) (runErr error) {
	started := time.Now()
	var runtime *app.Runtime
	var answer string
	var observation runObservation
	var writer *event.JSONLWriter
	if opts.jsonl {
		writer = event.NewJSONLWriter(os.Stdout)
		writer.Redact = redact.New().Redact
	}
	defer func() {
		if runErr != nil {
			runErr = failureid.Ensure(runErr)
		}
		if writer != nil {
			streamedAnswer, refused, progressed := observation.Snapshot()
			if runErr != nil && answer == "" {
				answer = streamedAnswer
			}
			emitRunResult(writer, runtime, opts, answer, refused, progressed, runErr, started)
		}
		if runtime != nil {
			runtime.Close()
		}
	}()

	prompt := strings.TrimSpace(strings.Join(opts.args, " "))
	if prompt == "" {
		data, readErr := io.ReadAll(io.LimitReader(os.Stdin, 4*1024*1024))
		if readErr != nil {
			return classifyCommandError(readErr)
		}
		prompt = strings.TrimSpace(string(data))
	}
	if prompt == "" {
		return withCommandError(errors.New("run requires a prompt argument or stdin"), exitUsage, event.FailureUsage)
	}

	var err error
	runtime, err = app.New(ctx, app.Options{Workspace: opts.cwd, Provider: opts.provider, Model: opts.model, Agent: opts.agent, Autonomy: opts.autonomy, TaskMode: opts.taskMode, Completion: opts.completionPolicy, MaxIterations: opts.maxIterations, MaxTurnIterations: opts.maxTurns, Plan: opts.plan, Debug: opts.debug, Ephemeral: opts.ephemeral, Resume: opts.resume, Continue: opts.cont})
	if err != nil {
		return classifyCommandError(err)
	}
	if opts.jsonl {
		writer.Redact = runtime.Redactor.Redact
		answer, err = runtime.Agent.Run(ctx, prompt, func(e event.Event) {
			runtime.LogEvent(e)
			observation.Observe(e)
			writer.Handle(e)
		})
		if persistenceErr := runtime.PersistenceError(); persistenceErr != nil {
			persistenceErr = fmt.Errorf("session persistence failed: %w", persistenceErr)
			if err == nil {
				err = persistenceErr
			} else {
				err = errors.Join(err, persistenceErr)
			}
		}
		return classifyCommandError(err)
	}
	answer, err = runtime.Agent.Run(ctx, prompt, func(e event.Event) {
		runtime.LogEvent(e)
		switch e.Kind {
		case event.KindTextDelta:
			fmt.Print(e.Text)
		case event.KindWarning:
			if e.Provider != nil && e.Provider.Retryable {
				fmt.Fprintf(os.Stderr, "\n· %s\n", e.Text)
			}
		case event.KindToolStart:
			if e.Tool != nil {
				fmt.Fprintf(os.Stderr, "\n◆ %s  %s\n", e.Tool.Name, e.Tool.Summary)
			}
		case event.KindToolOutput:
			if e.Tool != nil {
				fmt.Fprint(os.Stderr, e.Tool.Output)
			}
		case event.KindToolResult:
			if e.Tool != nil && e.Tool.IsError {
				fmt.Fprintf(os.Stderr, "  ✗ %s failed\n", e.Tool.Name)
			}
		case event.KindTurnEnd:
			// The runtime's own account of the turn, kept off stdout so a
			// script that captures the answer gets only the answer.
			if e.Text != "" {
				fmt.Fprintf(os.Stderr, "\n· %s\n", e.Text)
			}
		}
	})
	if persistenceErr := runtime.PersistenceError(); persistenceErr != nil {
		persistenceErr = fmt.Errorf("session persistence failed: %w", persistenceErr)
		if err == nil {
			err = persistenceErr
		} else {
			err = errors.Join(err, persistenceErr)
		}
	}
	if err == nil {
		fmt.Println()
	}
	return classifyCommandError(err)
}

func emitRunResult(writer *event.JSONLWriter, runtime *app.Runtime, opts options, answer string, refused, progressed bool, runErr error, started time.Time) {
	refused = refused || errors.Is(runErr, provider.ErrResponseRefused)
	mode := string(taskmode.Developer)
	if parsed, err := taskmode.Parse(opts.taskMode); err == nil {
		mode = parsed.String()
	}
	result := event.RunResult{Status: "ok", Mode: mode, Outcome: string(agent.GoalOutcomeFor(runErr)), Answer: answer, Ephemeral: opts.ephemeral, Refused: refused, DurationMS: time.Since(started).Milliseconds(), Version: version.Version, Commit: version.Commit}
	var usage *event.Usage
	if runtime != nil {
		result.Mode = runtime.TaskMode.String()
		result.ChangedFiles = runtime.Changes.Changed()
		usage = usagePtr(runtime.Agent.Usage())
		if runtime.Session != nil {
			result.SessionID = runtime.Session.Meta.ID
		}
	}
	if runErr != nil {
		runErr = failureid.Ensure(runErr)
		result.Status = "error"
		result.Error = runErr.Error()
		failure := failureFor(runErr)
		result.Failure = &failure
		if failure.Kind == event.FailureCancelled {
			result.Status = "cancelled"
		}
		result.Partial = progressed || strings.TrimSpace(answer) != "" || len(result.ChangedFiles) > 0
	}
	final := event.New(event.KindRunResult)
	final.FailureID = failureid.ID(runErr)
	final.Result = &result
	final.Usage = usage
	if runtime != nil {
		runtime.LogEvent(final)
	}
	writer.Handle(final)
}

func failureFor(err error) event.Failure {
	err = failureid.Ensure(err)
	id := failureid.ID(err)
	if providerErr, ok := provider.AsError(err); ok {
		kind := event.FailureProvider
		if providerErr.Kind == provider.ErrorCancelled {
			kind = event.FailureCancelled
		} else if providerErr.Kind == provider.ErrorTimeout {
			kind = event.FailureTimeout
		}
		return event.Failure{ID: id, Kind: kind, Retryable: providerErr.Retryable, Provider: &event.ProviderFailure{
			Name: providerErr.Provider, Operation: providerErr.Operation, Kind: string(providerErr.Kind), StatusCode: providerErr.StatusCode,
			Retryable: providerErr.Retryable, RetryAfterMS: providerErr.RetryAfter.Milliseconds(), RequestID: providerErr.RequestID,
		}}
	}
	var commandErr *commandError
	if errors.As(err, &commandErr) && commandErr.kind != "" {
		return event.Failure{ID: id, Kind: commandErr.kind}
	}
	if errors.Is(err, context.Canceled) {
		return event.Failure{ID: id, Kind: event.FailureCancelled}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return event.Failure{ID: id, Kind: event.FailureTimeout, Retryable: true}
	}
	if errors.Is(err, permission.ErrDenied) {
		return event.Failure{ID: id, Kind: event.FailurePermission}
	}
	if errors.Is(err, agent.ErrTokenBudgetExceeded) || errors.Is(err, agent.ErrCostBudgetExceeded) || errors.Is(err, agent.ErrIterationBudgetExceeded) {
		return event.Failure{ID: id, Kind: event.FailureUsage}
	}
	var validation appconfig.ValidationError
	if errors.As(err, &validation) {
		return event.Failure{ID: id, Kind: event.FailureConfiguration}
	}
	return event.Failure{ID: id, Kind: event.FailureRuntime}
}

func headlessStartupFailure(opts options, err error, started time.Time) error {
	err = failureid.Ensure(err)
	if opts.jsonl && (opts.command == "run" || opts.command == "review" || opts.command == "verify") {
		writer := event.NewJSONLWriter(os.Stdout)
		writer.Redact = redact.New().Redact
		emitRunResult(writer, nil, opts, "", false, false, err, started)
	}
	return err
}

func parse(args []string) (options, error) {
	opts := options{command: "tui"}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if opts.command == "tui" && len(opts.args) == 0 && arg == "eval" {
			opts.command = "eval"
			opts.args = append(opts.args, args[i+1:]...)
			return opts, nil
		}
		if opts.command == "tui" && len(opts.args) == 0 && !opts.workWord && arg == "work" {
			// `collo work` is `collo --mode work`: the interactive session,
			// in the Work task profile, in whatever folder this is. It stays
			// the "tui" command so every flag means what it already means,
			// and an explicit --mode later on the line still wins.
			opts.workWord = true
			opts.taskMode = "work"
			continue
		}
		if opts.command == "tui" && len(opts.args) == 0 && (arg == "tui" || arg == "run" || arg == "init" || arg == "setup" || arg == "version" || arg == "config" || arg == "trust" || arg == "doctor" || arg == "capabilities" || arg == "support" || arg == "policy" || arg == "auth" || arg == "audit" || arg == "sessions" || arg == "skills" || arg == "mcp" || arg == "review" || arg == "verify" || arg == "completion" || arg == "schema" || arg == "replay") {
			opts.command = arg
			continue
		}
		switch {
		case arg == "--":
			opts.args = append(opts.args, args[i+1:]...)
			i = len(args)
		case arg == "-" && opts.command == "replay":
			opts.args = append(opts.args, arg)
		case arg == "-h" || arg == "--help":
			opts.help = true
		case arg == "-v" || arg == "--version":
			opts.version = true
		case arg == "--max-turns" || arg == "--max-no-progress" || strings.HasPrefix(arg, "--max-turns=") || strings.HasPrefix(arg, "--max-no-progress="):
			name, value, hasValue := strings.Cut(arg, "=")
			if !hasValue {
				if i+1 >= len(args) {
					return opts, fmt.Errorf("%s requires an integer from 1 to 10000", name)
				}
				i++
				value = args[i]
			}
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > 10000 {
				return opts, fmt.Errorf("%s requires an integer from 1 to 10000", name)
			}
			if name == "--max-turns" {
				opts.maxTurns = n
			} else {
				opts.maxIterations = n
			}
		case arg == "--plan":
			opts.plan = true
		case arg == "--jsonl":
			opts.jsonl = true
		case arg == "--ephemeral":
			opts.ephemeral = true
		case arg == "--strict":
			opts.strict = true
		case arg == "--revoke":
			opts.revoke = true
		case arg == "--status":
			opts.status = true
		case arg == "--debug":
			opts.debug = true
		case arg == "--markdown":
			opts.markdown = true
		case arg == "--yes":
			opts.yes = true
		case arg == "--check":
			opts.check = true
		case arg == "--denied":
			opts.denied = true
		case strings.HasPrefix(arg, "--session="):
			opts.auditSession = strings.TrimPrefix(arg, "--session=")
		case arg == "--session":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--session requires a session id")
			}
			i++
			opts.auditSession = args[i]
		case strings.HasPrefix(arg, "--actor="):
			opts.auditActor = strings.TrimPrefix(arg, "--actor=")
		case arg == "--actor":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--actor requires primary or agent:<name>")
			}
			i++
			opts.auditActor = args[i]
		case strings.HasPrefix(arg, "--tool="):
			opts.auditTool = strings.TrimPrefix(arg, "--tool=")
		case arg == "--tool":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--tool requires a tool name")
			}
			i++
			opts.auditTool = args[i]
		case strings.HasPrefix(arg, "--since="):
			opts.auditSince = strings.TrimPrefix(arg, "--since=")
		case arg == "--since":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--since requires a duration such as 24h")
			}
			i++
			opts.auditSince = args[i]
		case strings.HasPrefix(arg, "--limit="):
			value := strings.TrimPrefix(arg, "--limit=")
			limit, parseErr := strconv.Atoi(value)
			if parseErr != nil || limit <= 0 {
				return opts, fmt.Errorf("--limit requires a positive number of entries")
			}
			opts.auditLimit = limit
		case arg == "--limit":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--limit requires a positive number of entries")
			}
			i++
			limit, parseErr := strconv.Atoi(args[i])
			if parseErr != nil || limit <= 0 {
				return opts, fmt.Errorf("--limit requires a positive number of entries")
			}
			opts.auditLimit = limit
		case arg == "--include-logs":
			opts.includeLogs = true
		case strings.HasPrefix(arg, "--output="):
			opts.output = strings.TrimPrefix(arg, "--output=")
			if opts.output == "" {
				return opts, fmt.Errorf("--output requires a path")
			}
		case arg == "--output":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--output requires a path")
			}
			i++
			opts.output = args[i]
		case arg == "--continue":
			opts.cont = true
		case arg == "--web":
			opts.web = true
		case arg == "--no-open":
			opts.noOpen = true
		case arg == "--no-alt-screen":
			value := false
			opts.altScreen = &value
		case arg == "--alt-screen":
			value := true
			opts.altScreen = &value
		case strings.HasPrefix(arg, "--web-port="):
			value := strings.TrimPrefix(arg, "--web-port=")
			port, parseErr := strconv.Atoi(value)
			if parseErr != nil || port < 0 || port > 65535 {
				return opts, fmt.Errorf("--web-port requires a number between 0 and 65535")
			}
			opts.webPort, opts.webPortSet = port, true
		case arg == "--web-port":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--web-port requires a number between 0 and 65535")
			}
			i++
			port, parseErr := strconv.Atoi(args[i])
			if parseErr != nil || port < 0 || port > 65535 {
				return opts, fmt.Errorf("--web-port requires a number between 0 and 65535")
			}
			opts.webPort, opts.webPortSet = port, true
		case strings.HasPrefix(arg, "--resume="):
			opts.resume = strings.TrimPrefix(arg, "--resume=")
		case arg == "--resume":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--resume requires a session id")
			}
			i++
			opts.resume = args[i]
		case arg == "--autopilot":
			opts.autonomy = "autopilot"
		case arg == "--workspace":
			opts.autonomy = "workspace"
		case arg == "--global":
			opts.global = true
		case arg == "--with-reference":
			opts.withReference = true
		case strings.HasPrefix(arg, "--url="):
			opts.mcpURL = strings.TrimPrefix(arg, "--url=")
		case arg == "--url":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--url requires an MCP endpoint")
			}
			i++
			opts.mcpURL = args[i]
		case strings.HasPrefix(arg, "--timeout="):
			value := strings.TrimPrefix(arg, "--timeout=")
			timeout, parseErr := strconv.Atoi(value)
			if parseErr != nil || timeout <= 0 {
				return opts, fmt.Errorf("--timeout requires a positive number of seconds")
			}
			opts.mcpTimeout, opts.mcpTimeoutSet = timeout, true
		case arg == "--timeout":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--timeout requires a positive number of seconds")
			}
			i++
			timeout, parseErr := strconv.Atoi(args[i])
			if parseErr != nil || timeout <= 0 {
				return opts, fmt.Errorf("--timeout requires a positive number of seconds")
			}
			opts.mcpTimeout, opts.mcpTimeoutSet = timeout, true
		case strings.HasPrefix(arg, "--env="):
			opts.mcpEnv = append(opts.mcpEnv, strings.TrimPrefix(arg, "--env="))
		case arg == "--env":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--env requires KEY=VALUE")
			}
			i++
			opts.mcpEnv = append(opts.mcpEnv, args[i])
		case strings.HasPrefix(arg, "--header="):
			opts.mcpHeaders = append(opts.mcpHeaders, strings.TrimPrefix(arg, "--header="))
		case arg == "--header":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--header requires KEY=VALUE")
			}
			i++
			opts.mcpHeaders = append(opts.mcpHeaders, args[i])
		case strings.HasPrefix(arg, "--cwd="):
			opts.cwd = strings.TrimPrefix(arg, "--cwd=")
		case strings.HasPrefix(arg, "--provider="):
			opts.provider = strings.TrimPrefix(arg, "--provider=")
		case strings.HasPrefix(arg, "--model="):
			opts.model = strings.TrimPrefix(arg, "--model=")
		case strings.HasPrefix(arg, "--agent="):
			opts.agent = strings.TrimPrefix(arg, "--agent=")
		case strings.HasPrefix(arg, "--mode="):
			opts.taskMode = strings.TrimPrefix(arg, "--mode=")
		case strings.HasPrefix(arg, "--autonomy="):
			opts.autonomy = strings.TrimPrefix(arg, "--autonomy=")
		case strings.HasPrefix(arg, "--completion-policy="):
			opts.completionPolicy = strings.TrimPrefix(arg, "--completion-policy=")
		case arg == "--cwd" || arg == "--provider" || arg == "--model" || arg == "--agent" || arg == "--autonomy" || arg == "--mode" || arg == "--completion-policy":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("%s requires a value", arg)
			}
			i++
			value := args[i]
			switch arg {
			case "--cwd":
				opts.cwd = value
			case "--provider":
				opts.provider = value
			case "--model":
				opts.model = value
			case "--agent":
				opts.agent = value
			case "--mode":
				opts.taskMode = value
			case "--completion-policy":
				opts.completionPolicy = value
			case "--autonomy":
				opts.autonomy = value
			}
		case strings.HasPrefix(arg, "-"):
			return opts, fmt.Errorf("unknown option %s", arg)
		default:
			opts.args = append(opts.args, arg)
		}
	}
	if opts.web && opts.command != "tui" {
		return opts, fmt.Errorf("--web is only available for the interactive TUI")
	}
	if _, err := taskmode.Parse(opts.taskMode); err != nil {
		return opts, err
	}
	if _, err := completionpolicy.Parse(opts.completionPolicy); err != nil {
		return opts, err
	}
	if !opts.web && (opts.webPortSet || opts.noOpen) {
		return opts, fmt.Errorf("--web-port and --no-open require --web")
	}
	if opts.command != "mcp" && (opts.mcpURL != "" || opts.mcpTimeoutSet || len(opts.mcpEnv) > 0 || len(opts.mcpHeaders) > 0) {
		return opts, fmt.Errorf("--url, --env, --header, and --timeout are only available for `collo mcp add`")
	}
	if opts.ephemeral && opts.command != "run" {
		return opts, fmt.Errorf("--ephemeral is only available for `collo run`")
	}
	if opts.ephemeral && (opts.resume != "" || opts.cont) {
		return opts, fmt.Errorf("--ephemeral cannot be combined with --resume or --continue")
	}
	if opts.check && opts.command != "replay" {
		return opts, fmt.Errorf("--check is only available for `collo replay`")
	}
	if opts.command != "support" && (opts.includeLogs || opts.output != "") {
		return opts, fmt.Errorf("--include-logs and --output are only available for `collo support bundle`")
	}
	if opts.command != "audit" && (opts.auditSession != "" || opts.auditActor != "" || opts.auditTool != "" || opts.auditSince != "" || opts.auditLimit > 0 || opts.denied) {
		return opts, fmt.Errorf("--session, --actor, --tool, --since, --limit, and --denied are only available for `collo audit`")
	}
	return opts, nil
}

func tuiChildArgs(opts options) []string {
	args := []string{"tui", "--cwd", opts.cwd}
	if opts.maxTurns > 0 {
		args = append(args, "--max-turns", strconv.Itoa(opts.maxTurns))
	}
	if opts.maxIterations > 0 {
		args = append(args, "--max-no-progress", strconv.Itoa(opts.maxIterations))
	}
	if opts.provider != "" {
		args = append(args, "--provider", opts.provider)
	}
	if opts.model != "" {
		args = append(args, "--model", opts.model)
	}
	if opts.agent != "" {
		args = append(args, "--agent", opts.agent)
	}
	if opts.autonomy != "" {
		args = append(args, "--autonomy", opts.autonomy)
	}
	if opts.taskMode != "" {
		args = append(args, "--mode", opts.taskMode)
	}
	if opts.completionPolicy != "" {
		args = append(args, "--completion-policy", opts.completionPolicy)
	}
	if opts.plan {
		args = append(args, "--plan")
	}
	if opts.resume != "" {
		args = append(args, "--resume", opts.resume)
	}
	if opts.cont {
		args = append(args, "--continue")
	}
	if opts.debug {
		args = append(args, "--debug")
	}
	if opts.altScreen != nil {
		if *opts.altScreen {
			args = append(args, "--alt-screen")
		} else {
			args = append(args, "--no-alt-screen")
		}
	}
	if len(opts.args) > 0 {
		args = append(args, "--")
		args = append(args, opts.args...)
	}
	return args
}

const helpText = `Collomia — a safe, multi-provider terminal coding agent

Usage:
  collo [flags] [initial prompt]      start the interactive TUI
  collo --web [flags] [initial prompt]  open the interactive TUI in a local browser
  collo work [flags] [initial prompt] start the TUI in the Work task profile, in any folder (same as --mode work)
  collo run [flags] <prompt>          run once (or read the prompt from stdin)
  collo eval list|run|report|compare|review  opt-in real-model quality scorecards; see collo eval --help
  collo setup [--provider <name>]     find, verify, and configure a provider interactively
  collo init [--with-reference]       write project .collomia.json
  collo init --global [--with-reference]  write the user-wide .collomia/config.json
  collo config validate [--strict]    validate configuration with field-level errors
  collo config show                   print the effective configuration and its layers
  collo config reference              print the exhaustive annotated configuration reference
  collo trust [--status|--revoke]     review and trust this workspace's project config
  collo doctor [--strict]             diagnose config, terminal, git, providers, MCP, sandbox
  collo capabilities [--markdown]     print the product capability matrix
  collo support bundle [--output path] [--include-logs]  create a privacy-conscious diagnostic archive
  collo policy check <command…>       evaluate a command against permission rules without running it
  collo auth [list|status|set|rm|import]  store provider API keys in the OS credential manager (macOS/Windows; optional)
  collo audit [show|path]             read this workspace's ledger of permission decisions and outcomes
  collo review [ref] [instructions…]  review pending changes ('-' = uncommitted) with optional focus, headlessly
  collo verify [focus]                detect and run this project's build/lint/test commands headlessly
  collo sessions [list|show|fork|rewind|rename|archive|unarchive|delete]  manage saved sessions
  collo skills [list|show|new|install|update|remove|enable|disable]  manage agent skills (project and --global scopes)
  collo mcp [list|show|add|remove|enable|disable|test]  manage persistent MCP servers (project and --global scopes)
  collo completion bash|zsh|fish|powershell  generate shell completion
  collo schema events                 print the embedded JSON Schema for JSONL events
  collo schema config                 print the JSON Schema for the configuration file, for
                                      editor completion and inline validation
  collo replay [--check] <trace|->    validate and safely render a completed JSONL run trace
  collo version                       print build information

Flags:
  --cwd <path>                         workspace (default: current directory)
  --provider <name>                    configured provider name; with setup, re-verify that provider
  --model <id>                         model or deployment ID
  --agent <name>                       named primary agent profile
  --mode developer|work                task profile (default: developer; persisted per session)
  --completion-policy trust|nudge|strict|auto  who decides a turn is finished (default: auto = nudge for developer, trust for work)
  --max-turns N                      Standard provider cycles per user turn (default 256)
  --max-no-progress N                 consecutive cycles without novel progress (default 24)
  --autonomy ask|workspace|autopilot   permission policy
  --autopilot                          shorthand for --autonomy autopilot
  --workspace                          shorthand for --autonomy workspace
  --plan                               start in read-only planning mode
  --resume <id>                        resume a saved session
  --continue                           resume the most recent session
  --web                                serve the TUI in an authenticated local browser terminal
  --web-port <port>                    local browser-terminal port (default: random available port)
  --no-open                            (web) print the URL without opening the default browser
  --alt-screen                         force the interactive TUI to use the alternate screen
  --no-alt-screen                      keep the final TUI frame in terminal scrollback
  --jsonl                              (run) emit schema-versioned JSONL events on stdout; the final line is a run.result summary (status ok|error|cancelled); (audit) emit matching ledger entries as JSONL
  --ephemeral                          (run) do not create or update a durable conversation session; audit and workspace changes still apply
  --check                              (replay) validate the trace and print only its summary
  --session <id>                       (audit) only entries written by one durable session
  --actor <name>                       (audit) only entries by primary or agent:<name>
  --tool <name>                        (audit) only entries for one tool
  --since <duration>                   (audit) only entries newer than a duration such as 24h
  --limit <n>                          (audit) keep only the most recent n matching entries
  --denied                             (audit) only refused decisions and failed executions
  --output <path>                      (support bundle) archive path (default: timestamped ZIP under ~/.collomia/support)
  --include-logs                       (support bundle) include up to five recent bounded, redacted debug logs
  --debug                              write a redacted debug log (see collo doctor for path)
  --global                             target the user-wide config for init, skills, or MCP management
  --url <endpoint>                     (mcp add) configure a Streamable HTTP server
  --env KEY=VALUE                      (mcp add) add a stdio environment value; repeatable
  --header KEY=VALUE                   (mcp add) add an HTTP header; repeatable
  --timeout <seconds>                  (mcp add) connection and catalog timeout (default: 30)
  --with-reference                     (init) also write the non-loaded annotated JSONC reference
  --strict                             (config validate, doctor) reject unknown fields and treat warnings as errors
  --yes                                (sessions delete, skills remove, mcp add) confirm a destructive or replacing action
  -h, --help                           show help
  -v, --version                        show version

Environment:
  COLLO_PROVIDER / COLLO_MODEL         override provider and model selection

Inside the TUI, use /help to see slash commands.
`
