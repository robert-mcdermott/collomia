package tui

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/credstore"
	"github.com/robert-mcdermott/collomia/internal/provider"
	"github.com/robert-mcdermott/collomia/internal/setup"
)

// Provider setup is a separate Bubble Tea program from the session model,
// not a mode inside it. The session model assumes a runtime, a provider, and a
// session store. Setup may be creating those prerequisites or changing an
// existing provider; either way it shares this package for the theme, the
// wordmark, and the panel vocabulary, so it looks like Collomia rather than
// like a generic form.

// osGetenv is indirected so tests can present a controlled environment.
var osGetenv = os.Getenv

// SetupOptions configures one provider-setup run.
type SetupOptions struct {
	// ConfigPath is the file that will be written.
	ConfigPath string
	// ThemeName selects the palette; empty uses the default, and NO_COLOR
	// still forces the plain theme through the same path the session uses.
	ThemeName string
	// Existing is what ConfigPath already contains. It is read from that one
	// file rather than from the merged configuration — see setup.Existing.
	Existing setup.Existing
	// Reconfigure names a provider already in that file to re-enter the wizard
	// with, skipping the provider scan. Everything after the choice is the
	// ordinary path: discover, verify, resolve limits, confirm, write — which
	// is the point, since re-verifying is the same operation as verifying and a
	// second implementation of it would be a second thing to keep correct.
	Reconfigure string
	// ContinueToSession changes the completion copy for the automatic startup
	// path. The same setup flow is used by `collo setup`, but that command closes
	// after writing while startup proceeds directly into the session TUI.
	ContinueToSession bool
	// Embedded runs the flow inside a running session (`/providers`) rather
	// than as its own program: leaving returns to the session instead of
	// ending the process, and a write is applied to the session live.
	Embedded bool
	// ActiveProvider is the provider the hosting session is using, which may
	// not be removed from under it.
	ActiveProvider string
}

// setupExitMsg reports that an embedded setup run has finished, whether by
// writing, backing out, or being cancelled. The session reads the outcome off
// the model it was hosting.
type setupExitMsg struct{}

// exit leaves the flow: the whole program when setup runs on its own, only the
// view when it is embedded in a session.
func (m setupModel) exit() tea.Cmd {
	if m.opts.Embedded {
		return func() tea.Msg { return setupExitMsg{} }
	}
	return tea.Quit
}

// SetupOutcome reports what a completed setup run did, so the caller can print a
// closing line outside the alternate screen.
type SetupOutcome struct {
	Wrote      bool
	Result     setup.Result
	ConfigPath string
	// Summary describes a direct edit (default, settings, rename, remove) in
	// one sentence; empty for a verified write, which Result describes.
	Summary     string
	RenamedFrom string
	Removed     bool
}

type setupStage int

const (
	stageScanning setupStage = iota
	stageChooseProvider
	stageForm
	stageChooseModel
	stageManualModel
	stageCredential
	stageStorage
	stageVerifying
	stageFailed
	stageLimits
	stageEffort
	stageEffortVerifying
	stageConfirm
	stageDone
	stageProviderActions
	stageConnectionForm
	stageSettingsForm
	stageRename
	stageRemoveConfirm
	stageApplying
)

// setupIntent is what the run is for once a configured provider has been
// chosen, which decides how the ordinary discover-verify-confirm path ends.
type setupIntent int

const (
	// intentReverify is the original path: choose a model, verify, write it
	// as the provider's own model.
	intentReverify setupIntent = iota
	// intentSwitchModel changes the provider's own model without requests.
	intentSwitchModel
	// intentAddModel verifies another model and writes only its entry.
	intentAddModel
	// intentConnection edits endpoint and identity fields, then re-verifies,
	// keeping the entry's other settings.
	intentConnection
	// intentKey replaces the credential, proves it with the provider's own
	// model, and changes nothing else.
	intentKey
)

// setupChoice is one selectable line on the provider screen.
type setupChoice struct {
	label      string
	detail     string
	disabled   bool
	configured string
	local      *setup.Probe
	hosted     *setup.Hosted
	manual     *setup.Manual
}

type setupModel struct {
	opts   SetupOptions
	theme  Theme
	styles styles
	width  int
	height int

	stage   setupStage
	spin    spinner.Model
	input   textinput.Model
	choices []setupChoice
	cursor  int
	form    setupForm

	probes  []setup.Probe
	catalog []provider.ModelInfo
	// shown is what the model screen lists, as positions in catalog. typedID
	// stands for the text of the filter used as a model id.
	shown []int

	// run numbers the requests being waited for. Leaving a step raises it, so
	// an answer that arrives afterwards cannot move the screen.
	run int
	// fromMenu means the provider was opened from its own menu, which is
	// where going back leads.
	fromMenu bool
	// failedCatalog means the failure on screen came from asking for the
	// models rather than from trying one.
	failedCatalog bool
	// notice explains why a model has to be typed.
	notice string

	name     string
	provider appconfig.Provider
	model    string
	secret   string
	envVar   string
	credPlan setup.CredentialPlan

	// makeDefault is a decision, not a constant. An earlier version always
	// wrote default_provider and default_model, so adding a second provider
	// silently repointed the default at it without ever asking.
	makeDefault bool
	awsIdentity *setup.AWSIdentity

	verification setup.Verification
	result       setup.Result

	// limitsForm edits the two token limits between verification and the
	// confirmation, against the proposals it opened with — the proposals are
	// what a typed number is compared to when deciding whether it is the
	// user's own. limitsFromConfirm makes esc return to the confirmation when
	// the screen was reopened from there, rather than abandoning the run.
	limitsForm        setupForm
	limitProposals    [2]setup.LimitProposal
	limitsFromConfirm bool

	// effortSupport is what the chosen model accepts; effortChoices are the
	// rows on the effort screen. effortProblem holds an endpoint's refusal
	// of the level just tried, shown on the screen it was chosen from.
	effortSupport     provider.ReasoningSupport
	effortChoices     []setup.EffortChoice
	effortFromConfirm bool
	effortProblem     string
	effortTrying      string

	// intent says how a run on a configured provider ends; actions are the
	// rows of that provider's menu.
	intent  setupIntent
	actions []providerAction

	outcome  SetupOutcome
	err      error
	quitting bool
}

type probesDoneMsg struct {
	probes []setup.Probe
	run    int
}
type catalogMsg struct {
	run    int
	models []provider.ModelInfo
	err    error
}
type verifiedMsg struct {
	run          int
	verification setup.Verification
	// limits are resolved alongside verification rather than after it, because
	// resolving them may cost a request to the endpoint and the wizard is
	// already waiting on one there. Reasoning support is resolved the same way.
	limits    provider.Limits
	reasoning provider.ReasoningSupport
}
type effortVerifiedMsg struct {
	level    string
	accepted bool
	detail   string
}
type wroteMsg struct{ err error }
type awsIdentityMsg struct {
	identity setup.AWSIdentity
	run      int
}

// RunSetup runs interactive provider setup and reports what it wrote.
func RunSetup(ctx context.Context, opts SetupOptions) (SetupOutcome, error) {
	m := newSetupModel(opts)
	program := tea.NewProgram(m, tea.WithContext(ctx), tea.WithAltScreen())
	final, err := program.Run()
	if err != nil {
		return SetupOutcome{}, err
	}
	done, ok := final.(setupModel)
	if !ok {
		return SetupOutcome{}, nil
	}
	return done.outcome, done.err
}

// newSetupModel builds the flow for either host: its own program or a session.
func newSetupModel(opts SetupOptions) setupModel {
	theme := resolveTheme(opts.ThemeName)
	m := setupModel{
		opts:   opts,
		theme:  theme,
		styles: newStyles(theme),
		stage:  stageScanning,
		spin:   newSetupSpinner(theme),
		input:  newSetupInput(theme),
		width:  80,
		height: 24,
	}
	// Seeding happens here rather than in Init, because Init is called on a
	// copy and returns only a command: anything it assigns to the model is
	// discarded.
	if p, name, ok := m.reconfigureTarget(); ok {
		m.name, m.provider = name, p
		m.credPlan, m.envVar = setup.CredentialKeep, p.APIKeyEnv
		m.stage = stageScanning
		if opts.Embedded {
			// In a session a named provider opens on what can be done with
			// it; `collo setup --provider` keeps its direct re-verification.
			m = m.enterActions()
		}
	}
	return m
}

func newSetupSpinner(t Theme) spinner.Model {
	s := spinner.New()
	s.Spinner = spinner.Dot
	if !t.plain() {
		s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Accent))
	}
	return s
}

func newSetupInput(t Theme) textinput.Model {
	in := textinput.New()
	in.Prompt = "› "
	// No character limit. bubbles truncates silently on both SetValue and
	// paste, and provider credentials have no bounded length: a Bedrock
	// short-term API key is base64-encoded session credentials including a
	// session token and routinely runs past a thousand characters. A limit of
	// 512 cost exactly one symptom — AWS answering "Missing required
	// parameters in the API Key" for a key the user pasted correctly, because
	// the truncated base64 decoded to a structure with fields missing.
	in.CharLimit = 0
	if !t.plain() {
		in.PromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Primary))
		in.Cursor.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Accent))
	}
	return in
}

func (m setupModel) Init() tea.Cmd {
	// A model seeded by RunSetup already knows its provider, so the scan has
	// nothing to offer it: go straight to that provider's catalog, exactly as
	// selecting it from the list would.
	if m.stage == stageProviderActions {
		return nil
	}
	if m.name != "" {
		return tea.Batch(m.spin.Tick, m.discoverCmd(m.name, m.provider))
	}
	return tea.Batch(m.spin.Tick, m.scanCmd())
}

// reconfigureTarget resolves the named provider from the file being written.
//
// The credential is resolved through the same precedence a session uses, so
// the wizard verifies with the key the provider actually authenticates with
// rather than with one the wizard would have asked for. The two token limits
// are deliberately cleared: re-resolving them is the reason to run this, and
// carrying the old numbers forward would make the manual-form branch treat a
// stale window as a value the user just entered.
func (m setupModel) reconfigureTarget() (appconfig.Provider, string, bool) {
	name := strings.TrimSpace(m.opts.Reconfigure)
	if name == "" {
		return appconfig.Provider{}, "", false
	}
	definition, ok := m.opts.Existing.Definitions[name]
	if !ok {
		return appconfig.Provider{}, "", false
	}
	resolved := appconfig.ResolveProvider(name, definition)
	resolved.Context, resolved.MaxTokens = 0, 0
	return resolved, name, true
}

func (m setupModel) scanCmd() tea.Cmd {
	run := m.run
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return probesDoneMsg{run: run, probes: setup.ProbeLocal(ctx, setup.LocalCandidates())}
	}
}

func (m setupModel) discoverCmd(name string, p appconfig.Provider) tea.Cmd {
	run := m.run
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		models, err := setup.Discover(ctx, name, p)
		return catalogMsg{run: run, models: models, err: err}
	}
}

func (m setupModel) verifyCmd() tea.Cmd {
	run, name, p, model, catalog := m.run, m.name, m.provider, m.model, m.catalog
	skip := m.intent == intentSwitchModel
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		if skip {
			// Switching a working provider's model sends nothing; the limits
			// and effort still come from what the endpoint publishes.
			return verifiedMsg{run: run, verification: setup.Unverified(model), limits: setup.ModelLimits(ctx, p, model, catalog),
				reasoning: setup.ModelReasoning(ctx, p, model, catalog)}
		}
		verification := setup.Verify(ctx, name, p, model, catalog)
		if !verification.OK {
			return verifiedMsg{run: run, verification: verification}
		}
		return verifiedMsg{run: run, verification: verification, limits: setup.ModelLimits(ctx, p, model, catalog),
			reasoning: setup.ModelReasoning(ctx, p, model, catalog)}
	}
}

func (m setupModel) effortVerifyCmd(level string) tea.Cmd {
	name, p, model := m.name, m.provider, m.model
	return func() tea.Msg {
		accepted, detail := setup.VerifyEffort(context.Background(), name, p, model, level)
		return effortVerifiedMsg{level: level, accepted: accepted, detail: detail}
	}
}

func (m setupModel) awsIdentityCmd() tea.Cmd {
	run, p := m.run, m.provider
	return func() tea.Msg {
		return awsIdentityMsg{run: run, identity: setup.ResolveAWSIdentity(context.Background(), p)}
	}
}

func (m setupModel) writeCmd() tea.Cmd {
	path, result := m.opts.ConfigPath, m.result
	return func() tea.Msg { return wroteMsg{err: setup.Apply(path, result)} }
}

func (m setupModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.Width = min(m.contentWidth()-4, 72)
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case probesDoneMsg:
		if msg.run != m.run {
			return m, nil
		}
		m.probes = msg.probes
		m.choices = m.buildChoices()
		m.cursor = m.firstSelectable()
		m.stage = stageChooseProvider
		return m, nil
	case catalogMsg:
		if msg.run != m.run {
			return m, nil
		}
		return m.onCatalog(msg)
	case awsIdentityMsg:
		if msg.run != m.run {
			return m, nil
		}
		identity := msg.identity
		m.awsIdentity = &identity
		return m, nil
	case verifiedMsg:
		if msg.run != m.run {
			return m, nil
		}
		return m.onVerified(msg)
	case directEditMsg:
		return m.onDirectEdit(msg)
	case effortVerifiedMsg:
		if m.stage != stageEffortVerifying || msg.level != m.effortTrying {
			return m, nil
		}
		if !msg.accepted {
			m.effortProblem = "The endpoint did not accept " + msg.level + ": " + msg.detail +
				". Choose another level, or the default."
			m.stage = stageEffort
			return m, nil
		}
		m.effortProblem = ""
		m.result = m.result.WithEffort(msg.level)
		m.stage = stageConfirm
		return m, nil
	case wroteMsg:
		if msg.err != nil {
			m.err = msg.err
			m.quitting = true
			return m, m.exit()
		}
		m.outcome = SetupOutcome{Wrote: true, Result: m.result, ConfigPath: m.opts.ConfigPath}
		m.stage = stageDone
		return m, nil
	case tea.KeyMsg:
		return m.onKey(msg)
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress && m.listLength() > 0 {
			switch msg.Button {
			case tea.MouseButtonWheelUp:
				m.cursor = m.pageCursor(-1)
			case tea.MouseButtonWheelDown:
				m.cursor = m.pageCursor(1)
			}
		}
		return m, nil
	}
	// Anything else belongs to the field being edited: its cursor's blinking,
	// and the clipboard's answer to ctrl+v.
	if m.typing() {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m.afterInput(), cmd
	}
	return m, nil
}

// typing reports whether the current screen has a text field.
func (m setupModel) typing() bool {
	switch m.stage {
	case stageForm, stageConnectionForm, stageSettingsForm:
		return m.form.current().Kind != setup.FieldChoice
	case stageManualModel, stageChooseModel, stageCredential, stageLimits, stageRename:
		return true
	}
	return false
}

// afterInput carries what is now in the field to where its screen keeps it.
func (m setupModel) afterInput() setupModel {
	switch m.stage {
	case stageForm, stageConnectionForm, stageSettingsForm:
		m.form = m.form.capture(m.input)
	case stageLimits:
		m.limitsForm = m.limitsForm.capture(m.input)
	case stageChooseModel:
		m = m.filterModels()
	}
	return m
}

func (m setupModel) onCatalog(msg catalogMsg) (tea.Model, tea.Cmd) {
	switch notice, none := noCatalog(msg.err, m.provider); {
	case msg.err != nil && !none:
		// A rejected key or a dead address is not an endpoint without a
		// catalog. Asking for a model id here would only put the same failure
		// off until after it had been typed.
		m.verification = setup.Verification{Err: msg.err, Diagnosis: setup.Diagnose(m.provider, "", nil, msg.err)}
		m.failedCatalog, m.stage = true, stageFailed
		return m, nil
	case msg.err != nil:
		m.notice = notice
		return m.openManualModel("")
	case len(msg.models) == 0:
		m.notice = "The endpoint answered with an empty model list."
		return m.openManualModel("")
	}
	m.catalog = msg.models
	return m.openModelList()
}

// noCatalog reports whether an error means only that the endpoint has no list
// of models, and what to tell the user about it.
func noCatalog(err error, p appconfig.Provider) (notice string, none bool) {
	if errors.Is(err, setup.ErrNoDiscovery) {
		return "", true
	}
	var failure *provider.Error
	if errors.As(err, &failure) && (failure.Kind == provider.ErrorNotFound || failure.StatusCode == 405 || failure.StatusCode == 501) {
		return "The endpoint has no model list. If you expected one, go back and check the address: " + orDash(p.BaseURL), true
	}
	return "", false
}

func (m setupModel) onVerified(msg verifiedMsg) (tea.Model, tea.Cmd) {
	m.verification = msg.verification
	if !msg.verification.OK {
		m.failedCatalog, m.stage = false, stageFailed
		return m, nil
	}
	if m.intent == intentKey {
		m.stage = stageApplying
		name, model, path, plan, envVar, secret := m.name, m.model, m.opts.ConfigPath, m.credPlan, m.envVar, m.secret
		return m, func() tea.Msg {
			return directEditMsg{name: name, model: model, err: setup.SaveCredential(path, name, plan, envVar, secret),
				summary: "Changed the key of " + name + ", and " + model + " answered with it. " + credentialPlace(plan, envVar)}
		}
	}
	m.result = setup.Build(m.name, m.provider, m.model, m.credPlan, m.envVar, m.secret, msg.limits)
	m.result.EntryOnly = m.intent == intentAddModel
	m.result.KeepSettings = m.intent == intentConnection
	m.makeDefault = m.defaultProposal()
	if m.result.EntryOnly {
		// Adding a model leaves the provider's own model, and so the
		// default selection, exactly as they were.
		m.makeDefault = false
	}
	m.result.MakeDefault = m.makeDefault
	m.effortSupport = msg.reasoning
	return m.enterLimits()
}

// providerEffort is the provider-level reasoning effort in the file being
// written, which applies to this model unless its own entry overrides it.
func (m setupModel) providerEffort() string {
	if existing := m.opts.Existing.Definitions[m.name].Reasoning; existing != nil {
		return existing.Effort
	}
	return ""
}

// enterEffort opens the reasoning-effort screen, or goes straight to the
// confirmation for a model known to have no effort control.
func (m setupModel) enterEffort(fromConfirm bool) (tea.Model, tea.Cmd) {
	if !setup.Offered(m.effortSupport) {
		m.stage = stageConfirm
		return m, nil
	}
	m.effortChoices = setup.EffortChoices(m.effortSupport, m.providerEffort())
	current := setup.ConfiguredEffort(m.opts.Existing.Definitions[m.name], m.model)
	if m.result.EffortChosen {
		current = m.result.Effort
	}
	m.cursor = 0
	for i, choice := range m.effortChoices {
		if choice.Level != "" && choice.Level == current {
			m.cursor = i
		}
	}
	m.effortFromConfirm, m.effortProblem = fromConfirm, ""
	m.stage = stageEffort
	return m, nil
}

// enterLimits opens the token-limits screen on what this run established.
//
// Every run passes through it, not only the ones that could not establish a
// limit: a published number can still be wrong for a particular deployment,
// and the point of the screen is that neither number is ever written without
// the user having seen it and had the chance to change it. A limit nothing
// established opens empty and focused, so the screen asks rather than states.
func (m setupModel) enterLimits() (tea.Model, tea.Cmd) {
	contextWindow, maxOutput := setup.ProposeLimits(m.result, m.opts.Existing.Definitions[m.name])
	m.limitProposals = [2]setup.LimitProposal{contextWindow, maxOutput}
	m.limitsForm = newLimitsForm(contextWindow, maxOutput)
	m.limitsFromConfirm = false
	m.stage = stageLimits
	m.input = m.limitsForm.syncInto(m.input)
	m.input.Focus()
	return m, textinput.Blink
}

// reopenLimits returns to the limits screen from the confirmation, showing the
// numbers the confirmation is about to write rather than whatever was last
// typed. An accepted assumption is shown blank again rather than as its
// number: filled in, pressing enter would relabel a value the user never typed
// as their own.
func (m setupModel) reopenLimits() (tea.Model, tea.Cmd) { return m.reopenLimitsFrom(true) }

// reopenLimitsFrom returns to the limits screen, either from the confirmation
// or backwards from the effort screen that follows it.
func (m setupModel) reopenLimitsFrom(fromConfirm bool) (tea.Model, tea.Cmd) {
	shown := func(value int, source provider.LimitSource) string {
		if source == provider.LimitsAssumed {
			return ""
		}
		return strconv.Itoa(value)
	}
	m.limitsForm.values["context_window"] = shown(m.result.Provider.Context, m.result.Limits.ContextSource)
	m.limitsForm.values["max_tokens"] = shown(m.result.Provider.MaxTokens, m.result.Limits.OutputSource)
	m.limitsForm.err = ""
	m.limitsFromConfirm = fromConfirm
	m.stage = stageLimits
	m.input = m.limitsForm.syncInto(m.input)
	m.input.Focus()
	return m, textinput.Blink
}

// newLimitsForm lays out the two limit fields. A known value is filled in; an
// assumed one is left empty with the assumption as its placeholder, and the
// cursor starts on the first such field.
func newLimitsForm(contextWindow, maxOutput setup.LimitProposal) setupForm {
	field := func(key, label string, proposal setup.LimitProposal) setup.Field {
		f := setup.Field{Key: key, Label: label, Optional: true}
		if proposal.Assumed() {
			f.Placeholder = "blank — assumes " + strconv.Itoa(proposal.Value)
			return f
		}
		f.Default = strconv.Itoa(proposal.Value)
		return f
	}
	form := newSetupForm(setup.Manual{Name: "Token limits", Fields: []setup.Field{
		field("context_window", "Context window", contextWindow),
		field("max_tokens", "Max output", maxOutput),
	}})
	if !contextWindow.Assumed() && maxOutput.Assumed() {
		form.focus = 1
	}
	return form
}

func (m setupModel) onLimitsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.input.Blur()
		if m.limitsFromConfirm {
			m.stage = stageConfirm
			return m, nil
		}
		return m.back()
	case "up", "shift+tab":
		m.limitsForm = m.limitsForm.capture(m.input).move(-1)
		m.input = m.limitsForm.syncInto(m.input)
		return m, nil
	case "down", "tab":
		m.limitsForm = m.limitsForm.capture(m.input).move(1)
		m.input = m.limitsForm.syncInto(m.input)
		return m, nil
	case "enter":
		m.limitsForm = m.limitsForm.capture(m.input)
		limits, problem := setup.ParseLimits(m.limitsForm.values["context_window"], m.limitsForm.values["max_tokens"],
			m.limitProposals[0], m.limitProposals[1])
		if problem != "" {
			m.limitsForm.err = problem
			return m, nil
		}
		m.limitsForm.err = ""
		m.result = m.result.WithLimits(limits)
		m.input.Blur()
		if m.limitsFromConfirm {
			m.stage = stageConfirm
			return m, nil
		}
		return m.enterEffort(false)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.limitsForm = m.limitsForm.capture(m.input)
	return m, cmd
}

// defaultProposal decides what the confirmation screen proposes for
// default_provider, which the user can then toggle.
//
// Making it the default is right when nothing is configured yet, and when this
// run is reconfiguring the provider that is already the default — that is a
// model change, and leaving default_model pointing at a model this provider may
// no longer serve would be worse than repointing it. It is wrong when another
// provider currently holds the default: adding Anthropic beside a working
// Ollama should not silently switch which one runs.
func (m setupModel) defaultProposal() bool {
	if !m.opts.Existing.HasDefault() {
		return true
	}
	return m.opts.Existing.DefaultProvider == m.name
}

func (m setupModel) onKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		m.quitting = true
		return m, m.exit()
	}

	switch m.stage {
	case stageChooseProvider:
		if msg.String() == "r" {
			m.run++
			m.stage, m.probes = stageScanning, nil
			return m, tea.Batch(m.spin.Tick, m.scanCmd())
		}
		return m.onListKey(msg)
	case stageStorage:
		return m.onListKey(msg)
	case stageChooseModel:
		return m.onModelKey(msg)
	case stageForm:
		return m.onFormKey(msg)
	case stageLimits:
		return m.onLimitsKey(msg)
	case stageProviderActions:
		if msg.String() == "esc" {
			return m.back()
		}
		return m.onListKey(msg)
	case stageConnectionForm, stageSettingsForm:
		return m.onEditFormKey(msg)
	case stageRename:
		return m.onRenameKey(msg)
	case stageRemoveConfirm:
		return m.onRemoveKey(msg)
	case stageEffort:
		if msg.String() == "esc" {
			if m.effortFromConfirm {
				m.stage = stageConfirm
				return m, nil
			}
			return m.reopenLimitsFrom(false)
		}
		return m.onListKey(msg)
	case stageEffortVerifying:
		if msg.String() == "esc" {
			m.effortTrying = ""
			m.stage = stageEffort
			return m, nil
		}
		return m, nil
	case stageManualModel, stageCredential:
		return m.onInputKey(msg)
	case stageFailed:
		switch msg.String() {
		case "r":
			if m.failedCatalog {
				return m.discover()
			}
			return m.verify()
		case "k":
			if m.verification.Diagnosis.Credential {
				m.secret = ""
				return m.openCredential()
			}
		case "m":
			if m.failedCatalog && m.intent != intentKey {
				m.notice = ""
				return m.openManualModel("")
			}
		case "b", "esc":
			return m.back()
		case "q":
			m.quitting = true
			return m, m.exit()
		}
	case stageConfirm:
		switch msg.String() {
		case "enter", "y":
			m.result.MakeDefault = m.makeDefault
			return m, m.writeCmd()
		case "d":
			if !m.result.EntryOnly {
				m.makeDefault = !m.makeDefault
			}
			return m, nil
		case "l":
			return m.reopenLimits()
		case "e":
			if setup.Offered(m.effortSupport) {
				return m.enterEffort(true)
			}
			return m, nil
		case "esc", "b":
			return m.back()
		case "q":
			m.quitting = true
			return m, m.exit()
		}
	case stageDone:
		return m, m.exit()
	case stageScanning, stageVerifying:
		if msg.String() == "esc" {
			return m.back()
		}
	}
	return m, nil
}

func (m setupModel) onListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		m.cursor = m.moveCursor(-1)
		return m, nil
	case "down", "j":
		m.cursor = m.moveCursor(1)
		return m, nil
	case "esc":
		if m.stage == stageChooseProvider {
			m.quitting = true
			return m, m.exit()
		}
		return m.back()
	case "enter":
		return m.onSelect()
	}
	return m, nil
}

// back returns to the step before this one with what was entered there still
// in place. An answer still on its way to the step being left is dropped.
func (m setupModel) back() (tea.Model, tea.Cmd) {
	m.run++
	m.input.Blur()
	switch m.stage {
	case stageConfirm:
		if setup.Offered(m.effortSupport) {
			return m.enterEffort(false)
		}
		return m.reopenLimitsFrom(false)
	case stageLimits, stageVerifying:
		return m.chooseModelAgain()
	case stageFailed:
		if m.failedCatalog {
			return m.beforeModel()
		}
		return m.chooseModelAgain()
	case stageStorage:
		return m.openCredential()
	case stageCredential:
		if !m.fromMenu && len(m.form.spec.Fields) > 0 {
			return m.openForm()
		}
		if m.fromMenu {
			return m.enterActions(), nil
		}
	case stageScanning, stageChooseModel, stageManualModel:
		if m.name != "" {
			return m.beforeModel()
		}
	}
	return m.toProviders()
}

// chooseModelAgain is the model step as it was left.
func (m setupModel) chooseModelAgain() (tea.Model, tea.Cmd) {
	switch {
	case m.intent == intentKey:
		return m.openCredential()
	case len(m.catalog) > 0:
		return m.openModelList()
	}
	return m.openManualModel(m.model)
}

// beforeModel is the step that led to the model: the key if one was typed,
// else the form, else the provider's menu, else the list of providers.
func (m setupModel) beforeModel() (tea.Model, tea.Cmd) {
	switch {
	case m.secret != "" && (m.credPlan == setup.CredentialStore || m.credPlan == setup.CredentialManual):
		return m.openCredential()
	case m.fromMenu && m.intent == intentConnection:
		m.stage = stageConnectionForm
		m.input = m.form.syncInto(m.input)
		m.input.Focus()
		return m, textinput.Blink
	case m.fromMenu:
		return m.enterActions(), nil
	case len(m.form.spec.Fields) > 0:
		return m.openForm()
	}
	return m.toProviders()
}

// toProviders returns to the provider list, or leaves when there is no list
// to return to.
//
// A run started with `--provider` never scanned, so its provider list is empty:
// going "back" to it would draw a screen with no choices on it and no way off,
// and the next enter would index an empty slice. The provider was named on the
// command line, so backing out of the first screen after it is leaving.
func (m setupModel) toProviders() (tea.Model, tea.Cmd) {
	if len(m.choices) == 0 {
		m.quitting = true
		return m, m.exit()
	}
	m.stage, m.cursor = stageChooseProvider, m.firstSelectable()
	return m, nil
}

func (m setupModel) discover() (tea.Model, tea.Cmd) {
	m.stage, m.catalog = stageScanning, nil
	return m, tea.Batch(m.spin.Tick, m.discoverCmd(m.name, m.provider))
}

func (m setupModel) verify() (tea.Model, tea.Cmd) {
	m.input.Blur()
	m.stage = stageVerifying
	return m, tea.Batch(m.spin.Tick, m.verifyCmd())
}

func (m setupModel) openField(stage setupStage, value, placeholder string, echo textinput.EchoMode) (tea.Model, tea.Cmd) {
	m.stage = stage
	m.input.EchoMode = echo
	m.input.Placeholder = placeholder
	m.input.SetValue(value)
	m.input.CursorEnd()
	m.input.Focus()
	return m, textinput.Blink
}

func (m setupModel) openManualModel(value string) (tea.Model, tea.Cmd) {
	return m.openField(stageManualModel, value, manualModelPlaceholder(m.provider.Type), textinput.EchoNormal)
}

// openModelList shows the catalog, open on the model this provider already
// uses where that is still in it. A re-verification usually means keeping the
// model and correcting what surrounds it, and making the user find their own
// model in a fifty-entry list invites picking the wrong one by accident.
func (m setupModel) openModelList() (tea.Model, tea.Cmd) {
	current := m.model
	if current == "" {
		current = strings.TrimSpace(m.opts.Existing.Models[m.name])
	}
	next, cmd := m.openField(stageChooseModel, "", "type to filter, or a model id that is not listed", textinput.EchoNormal)
	m = next.(setupModel).filterModels()
	for i, at := range m.shown {
		if at != typedID && m.catalog[at].ID == current {
			m.cursor = i
			break
		}
	}
	return m, cmd
}

func (m setupModel) openCredential() (tea.Model, tea.Cmd) {
	placeholder := "API key"
	for _, hosted := range setup.HostedCandidates() {
		if hosted.Key == m.name {
			placeholder = hosted.KeyHint
		}
	}
	return m.openField(stageCredential, m.secret, placeholder, textinput.EchoPassword)
}

func (m setupModel) openForm() (tea.Model, tea.Cmd) {
	m.stage = stageForm
	m.input = m.form.syncInto(m.input)
	m.input.Focus()
	return m, textinput.Blink
}

// keyOptional reports whether this provider may work without a key: most
// self-hosted endpoints do, and Bedrock can sign with AWS credentials.
func (m setupModel) keyOptional() bool {
	if m.intent == intentKey {
		return false
	}
	return m.provider.Type == "openai-compatible" || m.provider.Type == "bedrock" && m.provider.Auth == ""
}

// credentialPlace says where a key was put.
func credentialPlace(plan setup.CredentialPlan, envVar string) string {
	if plan == setup.CredentialStore {
		return "It is stored in " + credstore.Backend() + "."
	}
	return "Export it as $" + envVar + " before the next session."
}

// typedID marks the row that uses what was typed as the model id.
const typedID = -1

// filterModels lists the models that match what was typed, and always leaves
// a way to use a model the endpoint did not list.
func (m setupModel) filterModels() setupModel {
	query := strings.TrimSpace(m.input.Value())
	ids := setup.ModelIDs(m.catalog)
	m.shown = matchNames(query, ids)
	if query != "" && !slices.Contains(ids, query) {
		m.shown = append(m.shown, typedID)
	}
	m.cursor = 0
	return m
}

func (m setupModel) onModelKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "ctrl+p":
		m.cursor = m.moveCursor(-1)
	case "down", "ctrl+n":
		m.cursor = m.moveCursor(1)
	case "pgup":
		m.cursor = m.pageCursor(-m.listWindow())
	case "pgdown":
		m.cursor = m.pageCursor(m.listWindow())
	case "enter":
		if len(m.shown) == 0 {
			return m, nil
		}
		if at := m.shown[m.cursor]; at == typedID {
			m.model = strings.TrimSpace(m.input.Value())
		} else {
			m.model = m.catalog[at].ID
		}
		return m.verify()
	case "esc":
		if m.input.Value() != "" {
			m.input.SetValue("")
			return m.filterModels(), nil
		}
		return m.back()
	default:
		before := m.input.Value()
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != before {
			m = m.filterModels()
		}
		return m, cmd
	}
	return m, nil
}

func (m setupModel) onInputKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return m.back()
	case "enter":
		return m.onSubmit()
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m setupModel) onSelect() (tea.Model, tea.Cmd) {
	switch m.stage {
	case stageChooseProvider:
		choice := m.choices[m.cursor]
		if choice.disabled {
			return m, nil
		}
		// Nothing chosen for one provider may reach another. "Switch model"
		// used to stay in force here, and wrote the next provider without
		// sending it a single request.
		m.intent, m.fromMenu, m.failedCatalog = intentReverify, false, false
		m.awsIdentity, m.catalog, m.verification = nil, nil, setup.Verification{}
		m.model, m.secret, m.envVar, m.notice, m.opts.Reconfigure = "", "", "", "", ""
		switch {
		case choice.configured != "":
			// Selecting a configured provider from the ordinary list is the same
			// operation as `collo setup --provider NAME`; the flag remains useful
			// for jumping directly to it, but it is no longer required knowledge.
			m.opts.Reconfigure = choice.configured
			p, name, ok := m.reconfigureTarget()
			if !ok {
				return m, nil
			}
			m.name, m.provider = name, p
			m.credPlan, m.envVar = setup.CredentialKeep, p.APIKeyEnv
			m.form = setupForm{}
			return m.enterActions(), nil
		case choice.local != nil:
			m.name = choice.local.Candidate.Key
			m.provider = appconfig.Provider{Type: choice.local.Candidate.Type, BaseURL: choice.local.Candidate.BaseURL}
			m.credPlan = setup.CredentialNone
			m.catalog = choice.local.Models
			m.form = setupForm{}
			if len(m.catalog) == 0 {
				return m.openManualModel("")
			}
			return m.openModelList()
		case choice.hosted != nil:
			hosted := *choice.hosted
			m.name = hosted.Key
			m.provider = appconfig.Provider{Type: hosted.Type, BaseURL: hosted.BaseURL}
			m.form = setupForm{spec: setup.Manual{Discovers: true}}
			if key, variable, ok := hosted.EnvKey(); ok {
				// The environment already has it. This is the path where the
				// wizard never touches a secret at all: it records the
				// variable name and moves on. Sanitized like a typed key,
				// because a variable exported from a shell profile can carry
				// the same quotes and stray newlines a paste does.
				cleaned := setup.SanitizeSecret(key)
				m.secret, m.envVar, m.credPlan = cleaned, variable, setup.CredentialEnv
				m.provider.APIKey, m.provider.APIKeyEnv = cleaned, variable
				return m.discover()
			}
			m.envVar = hosted.EnvVar
			return m.openCredential()
		case choice.manual != nil:
			// Coming back to the same form finds it as it was left.
			if m.form.spec.Key != choice.manual.Key {
				m.form = newSetupForm(*choice.manual)
			}
			m.input.EchoMode = textinput.EchoNormal
			return m.openForm()
		}
	case stageProviderActions:
		return m.onAction()
	case stageEffort:
		choice := m.effortChoices[m.cursor]
		if choice.Level == "" {
			m.effortProblem = ""
			m.result = m.result.WithEffort("")
			m.stage = stageConfirm
			return m, nil
		}
		m.effortTrying = choice.Level
		m.stage = stageEffortVerifying
		return m, tea.Batch(m.spin.Tick, m.effortVerifyCmd(choice.Level))
	case stageStorage:
		if m.cursor == 0 && credstore.Available() {
			m.credPlan = setup.CredentialStore
		} else {
			m.credPlan = setup.CredentialManual
		}
		return m.afterCredential()
	}
	return m, nil
}

func (m setupModel) onSubmit() (tea.Model, tea.Cmd) {
	value := strings.TrimSpace(m.input.Value())
	switch {
	case m.stage == stageManualModel && value != "":
		m.model = value
		return m.verify()
	case m.stage == stageCredential && value != "":
		// Sanitized once, here, so every downstream consumer — verification,
		// the credential store, and the environment-variable path — sees the
		// same value.
		m.secret = setup.SanitizeSecret(value)
		m.provider.APIKey, m.provider.CredentialSource = m.secret, "the key you entered"
		if m.envVar == "" {
			m.envVar = setup.DefaultEnvVar(m.name)
		}
		m.input.Blur()
		m.stage, m.cursor = stageStorage, 0
	case m.stage == stageCredential && m.keyOptional():
		m.secret, m.provider.APIKey, m.provider.APIKeyEnv, m.provider.CredentialSource = "", "", "", ""
		m.credPlan, m.envVar = setup.CredentialNone, ""
		m.input.Blur()
		return m.afterCredential()
	}
	return m, nil
}

func (m setupModel) listLength() int {
	switch m.stage {
	case stageChooseProvider:
		return len(m.choices)
	case stageChooseModel:
		return len(m.shown)
	case stageEffort:
		return len(m.effortChoices)
	case stageProviderActions:
		return len(m.actions)
	case stageStorage:
		// One option where there is no credential store, so the cursor cannot
		// sit on a choice that does not exist.
		if credstore.Available() {
			return 2
		}
		return 1
	}
	return 0
}

// moveCursor steps by one, skipping rows that cannot be chosen and wrapping at
// both ends.
//
// A runtime that is not running is shown rather than hidden — "LM Studio: not
// running" is information, and a list that silently omits it looks like
// Collomia does not support it. But a row the cursor can land on where enter
// does nothing is worse than either, and under the plain theme a disabled row
// has no colour to distinguish it, so skipping is what makes showing it safe.
func (m setupModel) moveCursor(step int) int {
	length := m.listLength()
	if length == 0 {
		return 0
	}
	index := m.cursor
	for i := 0; i < length; i++ {
		index = (index + step + length) % length
		if !m.disabledAt(index) {
			return index
		}
	}
	return m.cursor
}

// pageCursor moves by several rows and stops at the ends.
func (m setupModel) pageCursor(step int) int {
	index := min(max(m.cursor+step, 0), m.listLength()-1)
	if m.disabledAt(index) {
		return m.cursor
	}
	return index
}

// firstSelectable is where the cursor rests on entering or returning to the
// provider list.
func (m setupModel) firstSelectable() int {
	for i := range m.choices {
		if !m.choices[i].disabled {
			return i
		}
	}
	return 0
}

// disabledAt reports whether a row is present for information only. Only the
// provider list has such rows; the model and storage lists are all selectable.
func (m setupModel) disabledAt(index int) bool {
	if m.stage == stageProviderActions && index >= 0 && index < len(m.actions) {
		return m.actions[index].disabled
	}
	if m.stage != stageChooseProvider || index < 0 || index >= len(m.choices) {
		return false
	}
	return m.choices[index].disabled
}

// buildChoices orders the provider list by what the machine actually answered:
// runtimes that are running come first, then hosted families whose credential
// is already present, then the rest. A list that puts a working local model
// below a hosted API the user has no key for is a list that makes the easy
// path look unavailable.
func (m setupModel) buildChoices() []setupChoice {
	choices := make([]setupChoice, 0, len(m.probes)+len(m.opts.Existing.Providers)+8)
	for _, name := range m.opts.Existing.Providers {
		choices = append(choices, setupChoice{
			label: name, detail: "configured: " + m.opts.Existing.Describes(name) + " · change model or re-verify settings", configured: name,
		})
	}
	for i := range m.probes {
		probe := m.probes[i]
		if m.opts.Existing.Has(probe.Candidate.Key) {
			continue
		}
		if probe.State == setup.ProbeReady && len(probe.Models) > 0 {
			choices = append(choices, setupChoice{
				label: probe.Candidate.Name, detail: m.withExisting(probe.Candidate.Key, probe.Detail()), local: &m.probes[i],
			})
		}
	}
	for _, hosted := range setup.HostedCandidates() {
		if m.opts.Existing.Has(hosted.Key) {
			continue
		}
		entry := hosted
		detail := "needs an API key"
		if _, variable, ok := hosted.EnvKey(); ok {
			detail = "$" + variable + " is already set"
		}
		choices = append(choices, setupChoice{label: hosted.Name, detail: m.withExisting(hosted.Key, detail), hosted: &entry})
	}
	for _, manual := range setup.ManualCandidates() {
		if manual.Key != "custom" && m.opts.Existing.Has(manual.Key) {
			continue
		}
		entry := manual
		choices = append(choices, setupChoice{label: manual.Name, detail: m.withExisting(manual.Key, manual.Summary), manual: &entry})
	}
	for i := range m.probes {
		probe := m.probes[i]
		if m.opts.Existing.Has(probe.Candidate.Key) {
			continue
		}
		if probe.State != setup.ProbeReady || len(probe.Models) == 0 {
			choices = append(choices, setupChoice{
				label: probe.Candidate.Name, detail: probe.Detail(), disabled: true,
			})
		}
	}
	return choices
}

// withExisting annotates a row that would replace something already in the
// file, so the collision is visible while choosing rather than only at the
// confirmation.
func (m setupModel) withExisting(key, detail string) string {
	if !m.opts.Existing.Has(key) {
		return detail
	}
	return detail + " · configured: " + m.opts.Existing.Describes(key)
}
