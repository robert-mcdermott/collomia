package permission

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/robert-mcdermott/collomia/internal/audit"
	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/policy"
	"github.com/robert-mcdermott/collomia/internal/secrets"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

var ErrDenied = errors.New("permission denied")

type Request struct {
	Tool   string
	Action tools.Action
	// Reason explains why the prompt is being shown (matched prompt rule,
	// uninspectable command analysis, a posture gate, or the autonomy mode).
	Reason string
	// Capabilities describe the action's reach one dimension at a time so the
	// prompt can show it and grant it a dimension at a time.
	Capabilities []Capability
	// PostureGated marks a prompt produced by the scoped-network or
	// command-allowlist posture. A tool-wide "always" would not satisfy that
	// posture, so the prompt offers the scoped grants instead.
	PostureGated bool
	// AllowsAlways reports whether a tool-wide "always allow" is available for
	// this request. It is the single authority on that question.
	//
	// Editable reports whether the approver may answer with an edited command
	// (Decision.Command). It is true only when the caller has said it will
	// run the edited command through AuthorizeEdited and execute that, so an
	// edit can never be accepted by a caller that would run the original.
	Editable bool
	// It exists as a field rather than as a rule each caller re-derives
	// because the rule was previously copied into the approval dialog and the
	// key handler, and both copies went stale when credential stores were
	// added: the dialog offered "Always" for a private key, the permission
	// layer then declined to record it, and the next identical action prompted
	// again. An offer that does nothing is worse than no offer.
	AllowsAlways bool
}

// Capability kinds. They name what an action reaches, not which tool asked.
const (
	CapabilityFilesystem = "filesystem"
	CapabilityExecutable = "executable"
	CapabilityNetwork    = "network"
	CapabilityServer     = "server"
	// CapabilityFolder is a folder outside the workspace that a write
	// reaches. A grant lets the session write beneath it, as it writes the
	// workspace, and is offered only where reads may already leave the
	// workspace.
	CapabilityFolder = "folder"
	// CapabilityCredential is the credential store an action reaches. It is
	// grantable only under protect_credentials=prompt, and a grant covers the
	// exact target shown and nothing else — never the tool, never the
	// directory, and never past this process.
	CapabilityCredential = "credential"
	// CapabilityPublication is the operation an action uses to put something
	// outside this machine. Like a credential store it is grantable only under
	// permissions.publication=prompt, and a grant covers the exact operation
	// shown — never the executable, and never past this process.
	CapabilityPublication = "publication"
)

// Capability is one dimension of an action's reach. Values are the normalized
// resources in that dimension; Unknown marks a dimension the analyzer could
// not fully determine, which is why a session grant is never offered for it.
type Capability struct {
	Kind    string
	Values  []string
	Unknown bool
	Reasons []string
	// Grantable is true when approving this action can also record a session
	// grant for this dimension's values.
	Grantable bool
	// Granted is true when a session grant already covers every value.
	Granted bool
}

type Decision struct {
	Allow  bool
	Always bool
	// Grants lists capability kinds to remember for the rest of the session,
	// scoped to this action's values rather than to the whole tool.
	Grants []string
	// Content, when set, replaces the write's proposed content before
	// execution — used when the user approved only some hunks of a
	// write_file diff rather than the whole file.
	Content *string
	// Guidance, on a denial, is what the person said to do instead. It goes
	// back to the model as the tool result, so a refusal redirects the turn
	// rather than leaving the model to guess why it was refused.
	Guidance string
	// Command, on an approval of an editable request, is the command the
	// person wants run in place of the one proposed.
	Command *string
}

// Denial is a refusal by the person at the dialog. It unwraps to ErrDenied.
type Denial struct {
	Summary  string
	Guidance string
}

func (d *Denial) Error() string {
	if d.Guidance == "" {
		return ErrDenied.Error() + ": " + d.Summary
	}
	return ErrDenied.Error() + ": " + d.Summary + " (the user said: " + d.Guidance + ")"
}

func (d *Denial) Unwrap() error { return ErrDenied }

// Grant reports how an authorization was decided, for events and audit.
type Grant struct {
	Source string // rule, mode, session, session-scope, posture, interactive, implicit-read, denied-tool, analysis
	Rule   string
	// ContentOverride carries a selectively-approved write, when the user
	// picked hunks instead of accepting the whole proposed change.
	ContentOverride *string
	// CommandOverride carries a command the user edited in the dialog. The
	// caller must pass the edited action to AuthorizeEdited and run that.
	CommandOverride *string
}

type Approver func(context.Context, Request) (Decision, error)

type Manager struct {
	mu          sync.RWMutex
	mode        string
	baseMode    string
	profileMode string
	allowed     map[string]bool
	denied      map[string]bool
	// network and commands are the posture settings. They never widen a
	// decision: each can only turn an automatic approval into a prompt.
	network  string
	commands string
	// protectCredentials decides what an action reaching a well-known
	// credential store gets: off, prompt, or deny. Unlike the postures above
	// it can deny, because refusing to hand a private key to a model is a
	// defensible default in a way that refusing an ordinary command is not.
	protectCredentials string
	// publication decides what an action that puts something outside this
	// machine gets: off, prompt, or deny. It sits beside protectCredentials
	// rather than among the postures for the same reason — refusing to publish
	// on the agent's own initiative is a defensible default.
	publication string
	// unanalyzed decides what autopilot does with a command whose effect
	// could not be read from its text: let an enforcing sandbox stand in for
	// a person, or always ask.
	unanalyzed string
	// readOnly decides whether a shell command that only prints runs without
	// asking, the way a read_file does, or is left to the autonomy mode.
	readOnly string
	// allowedCommands and allowedHosts are session grants scoped to one
	// executable or one endpoint, the narrow counterpart of "always allow
	// this tool".
	allowedCommands map[string]bool
	allowedHosts    map[string]bool
	// allowedCredentials holds credential targets approved for this session,
	// stored as the exact "label: path" string the user was shown.
	allowedCredentials map[string]bool
	// allowedPublications holds publication targets approved for this session,
	// stored as the exact "label: operation" string the user was shown.
	allowedPublications map[string]bool
	// allowedServers holds MCP servers approved for this session. A grant
	// covers every tool the server offers, which is what "always" per tool
	// could not say: one server asked seventeen times across nine tools.
	allowedServers map[string]bool
	// allowedFolders holds folders outside the workspace approved for
	// writing this session, by resolved path. A grant covers the folder and
	// everything beneath it.
	allowedFolders map[string]bool
	// onFolderGrant is told about each newly allowed folder, so the file
	// tools and the command sandbox can admit it too.
	onFolderGrant func(string)

	profileDenied         map[string]bool
	profileDeniedCommands []*regexp.Regexp
	allowOutside          bool
	// outsideReads lets a read outside the workspace go without a prompt:
	// a read-only file tool, or a shell command that only prints. It is on
	// for Work under permissions.work_reach "anywhere". A credential store is
	// ruled on before either is reached, so it still asks.
	outsideReads bool
	rules        []appconfig.Rule
	// restrictions are an independent, deny-or-prompt-only policy layer used
	// by delegated agents. Evaluating it after the base policy and taking the
	// stricter outcome prevents either layer's ordered rules from masking a
	// denial in the other.
	restrictions []appconfig.Rule
	reviewer     string
	approver     Approver
	ledger       *audit.Ledger
}

func New(cfg appconfig.Permissions, approver Approver) *Manager {
	allowed := map[string]bool{}
	for _, name := range cfg.AllowedTools {
		allowed[name] = true
	}
	denied := map[string]bool{}
	for _, name := range cfg.DeniedTools {
		denied[name] = true
	}
	network := strings.ToLower(strings.TrimSpace(cfg.Network))
	if network == "" {
		network = "open"
	}
	commands := strings.ToLower(strings.TrimSpace(cfg.Commands))
	if commands == "" {
		commands = "open"
	}
	protectCredentials := strings.ToLower(strings.TrimSpace(cfg.ProtectCredentials))
	if protectCredentials == "" {
		protectCredentials = appconfig.ProtectCredentialsPrompt
	}
	publication := strings.ToLower(strings.TrimSpace(cfg.Publication))
	if publication == "" {
		publication = appconfig.PublicationPrompt
	}
	unanalyzed := strings.ToLower(strings.TrimSpace(cfg.UnanalyzedCommands))
	if unanalyzed == "" {
		unanalyzed = appconfig.UnanalyzedSandbox
	}
	readOnly := strings.ToLower(strings.TrimSpace(cfg.ReadOnlyCommands))
	if readOnly == "" {
		readOnly = appconfig.ReadOnlyAllow
	}
	return &Manager{
		mode: cfg.Mode, baseMode: cfg.Mode, allowed: allowed, denied: denied,
		network: network, commands: commands, protectCredentials: protectCredentials,
		publication:     publication,
		unanalyzed:      unanalyzed,
		readOnly:        readOnly,
		allowedFolders:  map[string]bool{},
		allowedCommands: map[string]bool{}, allowedHosts: map[string]bool{}, allowedCredentials: map[string]bool{},
		allowedPublications: map[string]bool{}, allowedServers: map[string]bool{},
		profileDenied: map[string]bool{}, allowOutside: cfg.AllowOutsideWorkspace,
		rules: cfg.Rules, reviewer: cfg.ReviewerCommand, approver: approver,
	}
}

// SetLedger attaches the persistent audit ledger. Nil is safe.
func (m *Manager) SetLedger(ledger *audit.Ledger) {
	m.mu.Lock()
	m.ledger = ledger
	m.mu.Unlock()
}

// SetRestrictions installs a second policy layer that may only prompt or
// deny. Invalid allow rules are ignored defensively even though configuration
// validation rejects them. The effective result is the stricter of the base
// policy and this layer.
func (m *Manager) SetRestrictions(rules []appconfig.Rule) {
	restricted := make([]appconfig.Rule, 0, len(rules))
	for _, rule := range rules {
		if rule.Action == "prompt" || rule.Action == "deny" {
			restricted = append(restricted, rule)
		}
	}
	m.mu.Lock()
	m.restrictions = restricted
	m.mu.Unlock()
}

// SetOutsideReads turns prompt-free reading outside the workspace on or off.
// The application sets it from the task profile and permissions.work_reach.
func (m *Manager) SetOutsideReads(on bool) {
	m.mu.Lock()
	m.outsideReads = on
	m.mu.Unlock()
}

// OutsideReads reports whether reads outside the workspace go without a
// prompt.
func (m *Manager) OutsideReads() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.outsideReads
}

// GrantFolder lets this session write beneath a folder outside the
// workspace without asking, as it writes the workspace. The application uses
// it for the session's scratch directory; the approval dialog reaches the
// same state through the folder capability.
func (m *Manager) GrantFolder(dir string) {
	dir = filepath.Clean(strings.TrimSpace(dir))
	if dir == "" || dir == "." {
		return
	}
	m.mu.Lock()
	m.allowedFolders[dir] = true
	m.mu.Unlock()
}

// OnFolderGrant registers the function told about each folder the user
// allows in the approval dialog.
func (m *Manager) OnFolderGrant(hook func(dir string)) {
	m.mu.Lock()
	m.onFolderGrant = hook
	m.mu.Unlock()
}

// GrantedFolders lists the folders outside the workspace this session may
// write, sorted.
func (m *Manager) GrantedFolders() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	folders := make([]string, 0, len(m.allowedFolders))
	for folder := range m.allowedFolders {
		folders = append(folders, folder)
	}
	sort.Strings(folders)
	return folders
}

// writeFolders names the folders an outside write reaches: the directory of
// each path it declares.
func writeFolders(action tools.Action) []string {
	if !action.Outside || action.Risk != tools.RiskWrite {
		return nil
	}
	var folders []string
	seen := map[string]bool{}
	for _, path := range action.Paths {
		folder := filepath.Dir(filepath.Clean(path))
		if !seen[folder] {
			seen[folder] = true
			folders = append(folders, folder)
		}
	}
	return folders
}

// grantableFolder reports whether a folder may be allowed for a session.
//
// A grant covers everything beneath the folder, so one that holds a
// credential store, the home directory itself, or a filesystem root is
// refused: "allow ~/Documents/reports" is a decision a person can make at a
// glance, and "allow ~" would hand over shell startup files and every key
// directory in one keypress. A write there can still be approved once.
func grantableFolder(folder string) bool {
	if folder == "" || folder == "." || filepath.Dir(folder) == folder {
		return false
	}
	if secrets.Encloses(folder) != "" {
		return false
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && filepath.Clean(home) == folder {
		return false
	}
	return true
}

func (m *Manager) Mode() string { m.mu.RLock(); defer m.mu.RUnlock(); return m.mode }
func (m *Manager) SetMode(mode string) error {
	if !slices.Contains([]string{"ask", "workspace", "autopilot"}, mode) {
		return fmt.Errorf("unknown autonomy mode %q", mode)
	}
	m.mu.Lock()
	m.baseMode = mode
	m.mode = restrictedMode(mode, m.profileMode)
	m.mu.Unlock()
	return nil
}

// SetProfile installs the additive permission restrictions for the active
// primary profile. It never changes the underlying user/project policy and
// cannot widen autonomy.
func (m *Manager) SetProfile(profile appconfig.AgentPermissions) error {
	denied := make(map[string]bool, len(profile.DeniedTools))
	for _, name := range profile.DeniedTools {
		denied[name] = true
	}
	patterns := make([]*regexp.Regexp, 0, len(profile.DeniedCommands))
	for _, pattern := range profile.DeniedCommands {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf("agent denied command %q: %w", pattern, err)
		}
		patterns = append(patterns, re)
	}
	restricted := make([]appconfig.Rule, 0, len(profile.Rules))
	for _, rule := range profile.Rules {
		if rule.Action == "prompt" || rule.Action == "deny" {
			restricted = append(restricted, rule)
		}
	}
	m.mu.Lock()
	m.profileMode = profile.Mode
	m.mode = restrictedMode(m.baseMode, profile.Mode)
	m.profileDenied = denied
	m.profileDeniedCommands = patterns
	m.restrictions = restricted
	m.mu.Unlock()
	return nil
}

func restrictedMode(base, profile string) string {
	if profile == "" {
		return base
	}
	rank := map[string]int{"ask": 0, "workspace": 1, "autopilot": 2}
	if rank[profile] < rank[base] {
		return profile
	}
	return base
}

// Evaluate runs the decision pipeline without prompting or recording; used
// by `collo policy check` to explain what would happen.
func (m *Manager) Evaluate(tool string, action tools.Action) (Grant, string) {
	grant, outcome, _ := m.decide(tool, action)
	return grant, outcome
}

// decide returns the stricter result of the ordinary parent policy and an
// optional delegated-agent restriction layer.
func (m *Manager) decide(tool string, action tools.Action) (Grant, string, string) {
	grant, outcome, reason := m.decideBase(tool, action)
	if outcome == "deny" {
		return grant, outcome, reason
	}
	m.mu.RLock()
	restrictions := append([]appconfig.Rule(nil), m.restrictions...)
	m.mu.RUnlock()
	if len(restrictions) == 0 {
		return grant, outcome, reason
	}
	request := policy.Request{Tool: tool, Paths: action.Paths, Executables: action.Executables, Operations: action.Operations, Hosts: action.Hosts, Network: action.Network, HostsUndetermined: action.HostsUndetermined, Server: action.Server, Inspectable: !action.Uninspectable}
	restriction := policy.Evaluate(restrictions, request)
	if !restriction.Matched() {
		return grant, outcome, reason
	}
	restrictedGrant := Grant{Source: "rule", Rule: "agent restriction: " + restriction.Describe()}
	switch restriction.Action {
	case "deny":
		return restrictedGrant, "deny", ""
	case "prompt":
		if outcome == "allow" {
			return restrictedGrant, "prompt", "agent profile requires approval: " + restriction.Describe()
		}
	}
	return grant, outcome, reason
}

func (m *Manager) decideBase(tool string, action tools.Action) (Grant, string, string) {
	m.mu.RLock()
	mode := m.mode
	sessionAllowed := m.allowed[tool]
	denied := m.denied[tool]
	profileDenied := m.profileDenied[tool]
	profilePatterns := append([]*regexp.Regexp(nil), m.profileDeniedCommands...)
	rules := m.rules
	allowOutside := m.allowOutside
	outsideReads := m.outsideReads
	networkPosture := m.network
	commandPosture := m.commands
	protectCredentials := m.protectCredentials
	publicationSetting := m.publication
	unanalyzed := m.unanalyzed
	readOnly := m.readOnly
	guardedPaths := guardsAPath(rules) || guardsAPath(m.restrictions)
	scopes := m.scopeSnapshotLocked()
	m.mu.RUnlock()
	credentials := credentialTargets(action, protectCredentials)
	publications := publicationTargets(action, publicationSetting)
	// A folder allowed for the session is an extension of the workspace:
	// from here on the action is decided as one inside it, so the autonomy
	// mode, rules and credential protection all apply as they would there.
	grantedFolder := false
	if action.Outside && (action.Risk == tools.RiskWrite || action.Risk == tools.RiskRead) && scopes.coversFolders(action.Paths) {
		action.Outside = false
		grantedFolder = true
	}

	if denied || profileDenied {
		return Grant{Source: "denied-tool"}, "deny", ""
	}
	for _, pattern := range profilePatterns {
		if action.Command != "" && pattern.MatchString(action.Command) {
			return Grant{Source: "agent-profile", Rule: "command matches additive agent-profile denial " + pattern.String()}, "deny", ""
		}
	}
	// Catastrophic outcomes are not permissions. They are refused before
	// configurable rules, autonomy modes, and session grants can widen access.
	if len(action.HardDenyReasons) > 0 {
		reason := strings.Join(action.HardDenyReasons, "; ")
		return Grant{Source: "safety", Rule: reason}, "deny", ""
	}
	request := policy.Request{Tool: tool, Paths: action.Paths, Executables: action.Executables, Operations: action.Operations, Hosts: action.Hosts, Network: action.Network, HostsUndetermined: action.HostsUndetermined, Server: action.Server, Inspectable: !action.Uninspectable}
	decision := policy.Evaluate(rules, request)
	if decision.Matched() {
		grant := Grant{Source: "rule", Rule: decision.Describe()}
		switch decision.Action {
		case "deny":
			return grant, "deny", ""
		case "allow":
			// One-time confirmations and opaque commands may not be widened
			// into automatic approval by an allow rule.
			//
			// A credential store is different: a rule that names its path is a
			// deliberate written-down exception and is honored, while a
			// blanket rule covering a tool or a whole directory is not allowed
			// to sweep a private key in as a side effect.
			// Publication is the same shape one dimension over: a rule that
			// names the operation ("npm publish") is a deliberate exception,
			// while one that names only the executable ("npm") allowed a
			// package manager and is not a decision to publish with it.
			if len(action.ConfirmReasons) == 0 && !action.Uninspectable &&
				(len(credentials) == 0 || namesSpecificPath(decision.Rule.Path)) &&
				(len(publications) == 0 || policy.NamesOperation(decision.Rule.Command)) {
				return grant, "allow", ""
			}
		case "prompt":
			return grant, "prompt", "policy rule requires approval: " + decision.Describe()
		}
	}
	// Credential stores are gated before the implicit-read fast path: a .env
	// or a key checked into the workspace is an in-workspace read, and would
	// otherwise be approved without anyone seeing it.
	//
	// A deny is evaluated against every target, not just the ungranted ones:
	// raising the setting to deny mid-session must not be satisfiable by a
	// grant handed out while it was still prompt.
	if len(credentials) > 0 {
		if protectCredentials == appconfig.ProtectCredentialsDeny {
			return Grant{Source: "credentials", Rule: "action reaches " + strings.Join(credentials, "; ")}, "deny", ""
		}
		if outstanding := scopes.outstandingCredentials(credentials); len(outstanding) > 0 {
			// The detail goes in the rule, which the audit ledger and
			// "collo policy check" print. The prompt text says what approving
			// costs, because the dialog already lists the paths right below it
			// and repeating them there crowded out the part a reader needs.
			detail := "action reaches " + strings.Join(outstanding, "; ")
			return Grant{Source: "credentials", Rule: detail}, "prompt",
				"approving lets this action read the file's contents into the conversation"
		}
		return Grant{Source: "session-scope", Rule: "credential granted this session: " + strings.Join(credentials, "; ")}, "allow", ""
	}
	// Publishing is gated on the same terms and for the same reason. A deny is
	// evaluated against every target so raising the setting mid-session cannot
	// be satisfied by a grant handed out while it was still prompt.
	if len(publications) > 0 {
		if publicationSetting == appconfig.PublicationDeny {
			return Grant{Source: "publication", Rule: "action publishes: " + strings.Join(publications, "; ")}, "deny", ""
		}
		if outstanding := scopes.outstandingPublications(publications); len(outstanding) > 0 {
			detail := "action publishes: " + strings.Join(outstanding, "; ")
			return Grant{Source: "publication", Rule: detail}, "prompt",
				"approving lets this action put something outside this machine, which it may not be able to take back"
		}
		return Grant{Source: "session-scope", Rule: "publication granted this session: " + strings.Join(publications, "; ")}, "allow", ""
	}
	if action.Risk == tools.RiskRead && !action.Outside {
		return Grant{Source: "implicit-read"}, "allow", ""
	}
	if action.Risk == tools.RiskRead && outsideReads {
		// Credential stores and rules that name a path were ruled on above.
		return Grant{Source: OutsideReadGrant, Rule: "read outside the workspace; Work may read anywhere but a credential store"}, "allow", ""
	}
	// A command whose full effect cannot be determined statically needs a
	// human, with one exception: in autopilot, a command the OS sandbox will
	// confine is in the same position as a script the agent wrote to a file
	// and ran, which autopilot has always allowed. Asking about one and not
	// the other only taught people to approve without reading.
	//
	// Everything the analysis did read out of the command has already been
	// ruled on above (hard denials, credential stores, publication) or is
	// ruled on just below (destructive operations), so the sandbox stands in
	// only for the part nobody could read.
	if action.Uninspectable && action.Risk == tools.RiskExecute {
		standIn := mode == "autopilot" && unanalyzed == appconfig.UnanalyzedSandbox &&
			sandboxStandsIn(action, networkPosture, commandPosture, allowOutside)
		if !standIn {
			return Grant{Source: "analysis"}, "prompt", "command could not be fully analyzed: " + strings.Join(action.AnalysisReasons, "; ")
		}
		if len(action.ConfirmReasons) == 0 {
			return Grant{Source: "sandbox", Rule: "not fully analyzed (" + strings.Join(action.AnalysisReasons, "; ") + "); confined by the OS sandbox"}, "allow", ""
		}
	}
	if len(action.ConfirmReasons) > 0 && action.Risk == tools.RiskExecute {
		reason := strings.Join(action.ConfirmReasons, "; ")
		return Grant{Source: "safety", Rule: reason}, "prompt", "one-time confirmation required: " + reason
	}
	// A grant scoped to this action's executables and endpoints is the narrow
	// counterpart of "always allow this tool", and satisfies the postures
	// below on its own.
	if scopes.cover(action) {
		return Grant{Source: "session-scope", Rule: scopes.describe(action)}, "allow", ""
	}
	// Postures can only turn an automatic approval into a prompt. They are
	// evaluated before the tool-wide session grant and the autonomy mode so
	// neither can hand out the access the posture exists to withhold.
	if reason := posturePrompt(action, networkPosture, commandPosture); reason != "" {
		return Grant{Source: "posture"}, "prompt", reason
	}
	if sessionAllowed {
		return Grant{Source: "session"}, "allow", ""
	}
	if action.Server != "" && scopes.servers[action.Server] {
		return Grant{Source: "session-scope", Rule: "session grant for MCP server " + action.Server}, "allow", ""
	}
	// A command that only prints is in the position of a read_file: asking
	// about it every time is how an approval prompt stops being read. It is
	// reached only after everything above has had its say, so a credential
	// store, a rule, and the allowlist posture each still come first.
	//
	// It is withheld when any rule asks or denies by path. Such a rule sees
	// the paths a file tool declares and cannot see the arguments of a shell
	// command, so `cat infra/prod/x` would otherwise read without asking a
	// file that read_file has to ask about.
	if action.ReadOnly && readOnly == appconfig.ReadOnlyAllow && !guardedPaths && action.Risk == tools.RiskExecute && !action.Outside {
		return Grant{Source: ReadOnlyGrant, Rule: "command only reads the workspace"}, "allow", ""
	}
	if action.ReadOnlyOutside && outsideReads && readOnly == appconfig.ReadOnlyAllow && !guardedPaths && action.Risk == tools.RiskExecute && !action.Outside {
		return Grant{Source: OutsideReadGrant, Rule: "command only reads, outside the workspace; Work may read anywhere but a credential store"}, "allow", ""
	}
	// External actions do not ride along with autopilot, except a read of
	// the public internet through the built-in guarded client. MCP calls and
	// anything else external still reach a person.
	if mode == "autopilot" && (action.Risk != tools.RiskExternal || action.PublicRead) {
		if !action.Outside || allowOutside {
			return Grant{Source: "mode"}, "allow", ""
		}
	}
	if mode == "workspace" && !action.Outside && action.Risk == tools.RiskWrite {
		if grantedFolder {
			return Grant{Source: "session-scope", Rule: "folder allowed for writing this session"}, "allow", ""
		}
		return Grant{Source: "mode"}, "allow", ""
	}
	return Grant{Source: "interactive"}, "prompt", ""
}

// credentialTargets reports the well-known credential stores this action
// reaches, or nil when the protection is off.
//
// Targets carried on the action come from shell analysis, which sees paths no
// structured field holds. Targets are additionally derived here from the
// action's declared paths, so a tool added later is covered by virtue of
// declaring what it touches rather than by remembering to classify it.
func credentialTargets(action tools.Action, setting string) []string {
	if setting == appconfig.ProtectCredentialsOff {
		return nil
	}
	targets := append([]string(nil), action.CredentialTargets...)
	seen := make(map[string]bool, len(targets))
	for _, target := range targets {
		seen[target] = true
	}
	for _, path := range action.Paths {
		label := secrets.Classify(path)
		if label == "" {
			continue
		}
		if target := label + ": " + path; !seen[target] {
			seen[target] = true
			targets = append(targets, target)
		}
	}
	return targets
}

func (m *Manager) credentialSetting() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.protectCredentials
}

// publicationTargets reports the operations this action uses to put something
// outside this machine, or nil when the protection is off.
//
// Unlike credentialTargets there is nothing to derive from the action's
// declared fields: publishing is something a command does, not a path a tool
// touches, so the shell analysis is the only source.
func publicationTargets(action tools.Action, setting string) []string {
	if setting == appconfig.PublicationOff {
		return nil
	}
	return action.PublicationTargets
}

// PublicationSetting reports the effective publication posture for diagnostics.
func (m *Manager) PublicationSetting() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.publication
}

// oneTimeOnly reports whether an action must be approved on its own, with no
// tool-wide "always allow". Every caller asks this function rather than
// restating the rule; see Request.AllowsAlways for why.
//
// A publication is included for the same reason a credential store is: a
// tool-wide "always allow run_command" must not be the thing that authorized a
// release. The narrower per-operation grant below stays available.
func oneTimeOnly(action tools.Action, credentials, publications []string) bool {
	return action.Uninspectable || len(action.ConfirmReasons) > 0 || len(credentials) > 0 || len(publications) > 0
}

// namesSpecificPath reports whether a rule's path pattern identifies a
// location deliberately, rather than matching everything. A rule that names
// where a credential lives is an exception its author wrote on purpose; a bare
// "**" is a blanket grant that should not quietly include one.
func namesSpecificPath(pattern string) bool {
	trimmed := strings.TrimSpace(pattern)
	if trimmed == "" {
		return false
	}
	return strings.Trim(trimmed, `*?/\`) != ""
}

// scopeGrants is a point-in-time copy of the session's per-capability grants.
type scopeGrants struct {
	commands     map[string]bool
	hosts        map[string]bool
	credentials  map[string]bool
	publications map[string]bool
	servers      map[string]bool
	folders      []string
}

// coversFolders reports whether every path lies in a folder granted for
// writing this session.
func (g scopeGrants) coversFolders(paths []string) bool {
	if len(paths) == 0 || len(g.folders) == 0 {
		return false
	}
	for _, path := range paths {
		covered := false
		for _, folder := range g.folders {
			rel, err := filepath.Rel(folder, filepath.Clean(path))
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
				covered = true
				break
			}
		}
		if !covered {
			return false
		}
	}
	return true
}

func (m *Manager) scopeSnapshotLocked() scopeGrants {
	snapshot := scopeGrants{
		commands:     make(map[string]bool, len(m.allowedCommands)),
		hosts:        make(map[string]bool, len(m.allowedHosts)),
		credentials:  make(map[string]bool, len(m.allowedCredentials)),
		publications: make(map[string]bool, len(m.allowedPublications)),
		servers:      make(map[string]bool, len(m.allowedServers)),
	}
	for server := range m.allowedServers {
		snapshot.servers[server] = true
	}
	for folder := range m.allowedFolders {
		snapshot.folders = append(snapshot.folders, folder)
	}
	for name := range m.allowedCommands {
		snapshot.commands[name] = true
	}
	for host := range m.allowedHosts {
		snapshot.hosts[host] = true
	}
	for target := range m.allowedCredentials {
		snapshot.credentials[target] = true
	}
	for target := range m.allowedPublications {
		snapshot.publications[target] = true
	}
	return snapshot
}

// coversCredentials reports whether every target is already granted. Every
// target must be covered: an action touching a granted .env and an ungranted
// private key is still an action touching an ungranted private key.
func (g scopeGrants) coversCredentials(targets []string) bool {
	if len(targets) == 0 {
		return false
	}
	for _, target := range targets {
		if !g.credentials[target] {
			return false
		}
	}
	return true
}

// outstandingCredentials returns the targets this session has not granted.
func (g scopeGrants) outstandingCredentials(targets []string) []string {
	var outstanding []string
	for _, target := range targets {
		if !g.credentials[target] {
			outstanding = append(outstanding, target)
		}
	}
	return outstanding
}

// coversPublications reports whether every publication target is granted.
func (g scopeGrants) coversPublications(targets []string) bool {
	if len(targets) == 0 {
		return false
	}
	for _, target := range targets {
		if !g.publications[target] {
			return false
		}
	}
	return true
}

// outstandingPublications returns the targets this session has not granted.
func (g scopeGrants) outstandingPublications(targets []string) []string {
	var outstanding []string
	for _, target := range targets {
		if !g.publications[target] {
			outstanding = append(outstanding, target)
		}
	}
	return outstanding
}

// cover reports whether the session's scoped grants account for every
// capability this action reaches. A dimension the analyzer could not read is
// never covered: a grant applies to the values the user saw, not to whatever
// the action turns out to touch.
func (g scopeGrants) cover(action tools.Action) bool {
	if action.Uninspectable || len(action.ConfirmReasons) > 0 {
		return false
	}
	if len(action.Executables) == 0 && !action.Network {
		return false
	}
	if !g.coversExecutables(action) || !g.coversNetwork(action) {
		return false
	}
	return true
}

func (g scopeGrants) coversExecutables(action tools.Action) bool {
	for _, executable := range action.Executables {
		if !g.commands[executable] {
			return false
		}
	}
	return true
}

func (g scopeGrants) coversNetwork(action tools.Action) bool {
	if !action.Network {
		return true
	}
	if action.HostsUndetermined || len(action.Hosts) == 0 {
		return false
	}
	for _, host := range action.Hosts {
		if !g.hosts[host] {
			return false
		}
	}
	return true
}

func (g scopeGrants) describe(action tools.Action) string {
	var parts []string
	if len(action.Executables) > 0 {
		parts = append(parts, "session grant for command "+strings.Join(action.Executables, ", "))
	}
	if action.Network && len(action.Hosts) > 0 {
		parts = append(parts, "session grant for host "+strings.Join(action.Hosts, ", "))
	}
	return strings.Join(parts, "; ")
}

// guardsAPath reports a rule that asks or denies by path.
func guardsAPath(rules []appconfig.Rule) bool {
	for _, rule := range rules {
		if rule.Path != "" && rule.Action != "allow" {
			return true
		}
	}
	return false
}

// ReadOnlyGrant is the Grant.Source of a shell command allowed because its
// whole effect is to print.
const ReadOnlyGrant = "read-only"

// OutsideReadGrant is the Grant.Source of a read outside the workspace that
// was allowed because the session may read anywhere: a read-only file tool,
// or a shell command that only prints.
const OutsideReadGrant = "outside-read"

// SandboxGrant is the Grant.Source of a command allowed because the OS sandbox
// stood in for a person. The caller must run such a command under
// tools.RequireSandbox so it cannot start unconfined.
const SandboxGrant = "sandbox"

// sandboxStandsIn reports whether an enforcing sandbox is a sufficient answer
// for a command the analyzer could not read.
//
// It is not when the tool will not sandbox the command; when a posture asks
// for every executable or endpoint to be granted by name, which an unread
// command cannot satisfy; when the command reaches outside the workspace
// without that being allowed; or when the unread code is AppleScript, which
// acts by driving other applications that the sandbox does not contain.
func sandboxStandsIn(action tools.Action, network, commands string, allowOutside bool) bool {
	if !action.Sandboxed || network != "open" || commands != "open" {
		return false
	}
	if action.Outside && !allowOutside {
		return false
	}
	for _, executable := range action.Executables {
		if executable == "osascript" {
			return false
		}
	}
	return true
}

// posturePrompt returns the reason an otherwise automatic approval must be
// escalated to a person under the configured postures, or "" when neither
// posture applies. It never allows or denies.
func posturePrompt(action tools.Action, network, commands string) string {
	if commands == "allowlist" && action.Risk == tools.RiskExecute && len(action.Executables) > 0 {
		return "command allowlist requires an explicit grant for: " + strings.Join(action.Executables, ", ")
	}
	if network == "scoped" && action.Network {
		if action.HostsUndetermined {
			reason := "scoped network posture requires an explicit grant, and this action's endpoints could not be read"
			if len(action.HostReasons) > 0 {
				reason += ": " + strings.Join(action.HostReasons, "; ")
			}
			return reason
		}
		if len(action.Hosts) == 0 {
			return "scoped network posture requires an explicit grant, and this action named no endpoint"
		}
		return "scoped network posture requires an explicit grant for: " + strings.Join(action.Hosts, ", ")
	}
	return ""
}

// Capabilities describes an action's reach one dimension at a time, marking
// which dimensions a session grant could cover. A dimension the analyzer
// could not fully read is reported as unknown and is never grantable.
func (m *Manager) Capabilities(action tools.Action) []Capability {
	m.mu.RLock()
	scopes := m.scopeSnapshotLocked()
	protectCredentials := m.protectCredentials
	publicationSetting := m.publication
	outsideReads := m.outsideReads
	m.mu.RUnlock()
	credentials := credentialTargets(action, protectCredentials)
	publications := publicationTargets(action, publicationSetting)
	oneTime := oneTimeOnly(action, credentials, publications)
	var out []Capability
	if len(action.Paths) > 0 {
		out = append(out, Capability{Kind: CapabilityFilesystem, Values: action.Paths})
	}
	if len(credentials) > 0 {
		// A credential store is the one dimension that stays grantable while
		// the tool-wide "always" does not. Repeatedly reading a project's own
		// .env is ordinary work, and a prompt with no durable answer trains
		// people to stop reading prompts. The grant covers exactly the target
		// shown, so it is a decision about one file rather than about a tool.
		//
		// Under "deny" nothing is grantable: that setting exists to make the
		// answer unavailable, not merely inconvenient. It never reaches a
		// prompt anyway, and saying so here keeps the rule local.
		capability := Capability{
			Kind:      CapabilityCredential,
			Values:    credentials,
			Grantable: protectCredentials == appconfig.ProtectCredentialsPrompt && !action.Uninspectable && len(action.ConfirmReasons) == 0,
		}
		capability.Granted = capability.Grantable && scopes.coversCredentials(credentials)
		out = append(out, capability)
	}
	if len(publications) > 0 {
		// The narrow grant is the whole point. Publishing twenty packages from
		// one monorepo release is ordinary work, and a prompt with no durable
		// answer is how people learn to press approve without reading. The
		// grant covers the exact operation shown, so it is a decision about
		// `npm publish` rather than about run_command.
		capability := Capability{
			Kind:      CapabilityPublication,
			Values:    publications,
			Grantable: publicationSetting == appconfig.PublicationPrompt && !action.Uninspectable && len(action.ConfirmReasons) == 0,
		}
		capability.Granted = capability.Grantable && scopes.coversPublications(publications)
		out = append(out, capability)
	}
	if len(action.Executables) > 0 || action.Uninspectable {
		capability := Capability{
			Kind:      CapabilityExecutable,
			Values:    action.Executables,
			Unknown:   action.Uninspectable,
			Reasons:   action.AnalysisReasons,
			Grantable: !oneTime && len(action.Executables) > 0,
		}
		capability.Granted = capability.Grantable && scopes.coversExecutables(action)
		out = append(out, capability)
	}
	if action.Network {
		capability := Capability{
			Kind:      CapabilityNetwork,
			Values:    action.Hosts,
			Unknown:   action.HostsUndetermined,
			Reasons:   action.HostReasons,
			Grantable: !oneTime && !action.HostsUndetermined && len(action.Hosts) > 0,
		}
		capability.Granted = capability.Grantable && scopes.coversNetwork(action)
		out = append(out, capability)
	}
	if folders := writeFolders(action); len(folders) > 0 && outsideReads {
		// Offered only where the session already reads outside its
		// workspace. Elsewhere an outside write keeps the one-time prompt it
		// has always had.
		grantable := !oneTime
		for _, folder := range folders {
			grantable = grantable && grantableFolder(folder)
		}
		out = append(out, Capability{
			Kind: CapabilityFolder, Values: folders,
			Grantable: grantable, Granted: scopes.coversFolders(action.Paths),
		})
	}
	if action.Server != "" {
		// Grantable for the session: the grant covers every tool this server
		// offers, and the dialog says so. A rule can still deny or prompt for
		// any one of them, because rules are read first.
		out = append(out, Capability{
			Kind: CapabilityServer, Values: []string{action.Server},
			Grantable: !oneTime, Granted: scopes.servers[action.Server],
		})
	}
	return out
}

// SessionGrants reports the per-capability grants accumulated this process,
// sorted, so the user can see what they have handed out without reading the
// audit ledger.
func (m *Manager) SessionGrants() (commands, hosts, credentials, publications, servers []string) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for name := range m.allowedCommands {
		commands = append(commands, name)
	}
	for host := range m.allowedHosts {
		hosts = append(hosts, host)
	}
	for target := range m.allowedCredentials {
		credentials = append(credentials, target)
	}
	for target := range m.allowedPublications {
		publications = append(publications, target)
	}
	sort.Strings(commands)
	sort.Strings(hosts)
	sort.Strings(credentials)
	for server := range m.allowedServers {
		servers = append(servers, server)
	}
	sort.Strings(publications)
	sort.Strings(servers)
	return commands, hosts, credentials, publications, servers
}

// GrantableKinds lists the dimensions an approver may hand a session grant
// for. Anything omitted here — an unreadable dimension, a one-time
// confirmation — cannot be remembered, so a caller cannot grant access the
// user was never shown.
func GrantableKinds(capabilities []Capability) []string {
	var kinds []string
	for _, capability := range capabilities {
		if capability.Grantable && !capability.Granted {
			kinds = append(kinds, capability.Kind)
		}
	}
	return kinds
}

// applyGrants records the session grants the user chose alongside an
// approval. Only fully-readable dimensions can be granted, so a grant can
// never cover an endpoint or executable the user was not shown.
func (m *Manager) applyGrants(action tools.Action, kinds []string) {
	if len(kinds) == 0 {
		return
	}
	var newFolders []string
	var folderHook func(string)
	defer func() {
		// Outside the lock: the hook reaches into the file tools.
		if folderHook != nil {
			for _, folder := range newFolders {
				folderHook(folder)
			}
		}
	}()
	m.mu.Lock()
	defer m.mu.Unlock()
	folderHook = m.onFolderGrant
	for _, kind := range kinds {
		switch kind {
		case CapabilityFolder:
			if !m.outsideReads || oneTimeOnly(action, credentialTargets(action, m.protectCredentials), publicationTargets(action, m.publication)) {
				continue
			}
			folders := writeFolders(action)
			grantable := len(folders) > 0
			for _, folder := range folders {
				grantable = grantable && grantableFolder(folder)
			}
			if !grantable {
				continue
			}
			for _, folder := range folders {
				if !m.allowedFolders[folder] {
					m.allowedFolders[folder] = true
					newFolders = append(newFolders, folder)
				}
			}
		case CapabilityExecutable:
			if action.Uninspectable || len(action.ConfirmReasons) > 0 {
				continue
			}
			for _, executable := range action.Executables {
				m.allowedCommands[executable] = true
			}
		case CapabilityNetwork:
			if action.HostsUndetermined || len(action.ConfirmReasons) > 0 {
				continue
			}
			for _, host := range action.Hosts {
				m.allowedHosts[host] = true
			}
		case CapabilityCredential:
			if action.Uninspectable || len(action.ConfirmReasons) > 0 || m.protectCredentials != appconfig.ProtectCredentialsPrompt {
				continue
			}
			// The exact strings the user saw, so a grant can never widen to a
			// sibling file that happens to classify the same way.
			for _, target := range credentialTargets(action, m.protectCredentials) {
				m.allowedCredentials[target] = true
			}
		case CapabilityPublication:
			if action.Uninspectable || len(action.ConfirmReasons) > 0 || m.publication != appconfig.PublicationPrompt {
				continue
			}
			for _, target := range publicationTargets(action, m.publication) {
				m.allowedPublications[target] = true
			}
		case CapabilityServer:
			if action.Server != "" && len(action.ConfirmReasons) == 0 {
				m.allowedServers[action.Server] = true
			}
		}
	}
}

func (m *Manager) Authorize(ctx context.Context, tool string, action tools.Action) (Grant, error) {
	return m.authorize(ctx, tool, action, false)
}

// AuthorizeEditable is Authorize for a caller that can run a different
// command from the one proposed. If the person edits the command, the grant
// carries it in CommandOverride and nothing has been recorded yet: the caller
// must assess the edited command and pass it to AuthorizeEdited.
func (m *Manager) AuthorizeEditable(ctx context.Context, tool string, action tools.Action) (Grant, error) {
	return m.authorize(ctx, tool, action, action.Command != "")
}

// EditedGrant is the Grant.Source of a command the person rewrote in the
// approval dialog and approved by doing so.
const EditedGrant = "interactive-edit"

// AuthorizeEdited rules on a command the person typed into the approval
// dialog. Typing it is the approval, so nothing here asks again: a prompt
// outcome, a one-time confirmation and a credential or publication gate are
// all answered by the person having written the command themselves.
//
// What is not theirs to waive at a dialog still applies: a catastrophic
// outcome, a deny rule, a disabled tool, and a setting of deny.
func (m *Manager) AuthorizeEdited(tool, original string, action tools.Action) (Grant, error) {
	grant, outcome, _ := m.decide(tool, action)
	request := policy.Request{Tool: tool, Paths: action.Paths, Executables: action.Executables, Operations: action.Operations, Hosts: action.Hosts, Network: action.Network, HostsUndetermined: action.HostsUndetermined, Server: action.Server, Inspectable: !action.Uninspectable}
	m.mu.RLock()
	ledger := m.ledger
	m.mu.RUnlock()
	if outcome == "deny" {
		ledger.Append(audit.Entry{Kind: "decision", Tool: tool, Summary: action.Summary, Risk: string(action.Risk), Resources: request.Resources(), Decision: "deny", Source: grant.Source, Rule: grant.Rule})
		if grant.Rule != "" {
			return grant, fmt.Errorf("%w: %s (%s)", ErrDenied, action.Summary, grant.Rule)
		}
		return grant, fmt.Errorf("%w: tool %s is disabled", ErrDenied, tool)
	}
	grant = Grant{Source: EditedGrant, Rule: "edited by the user from: " + original}
	ledger.Append(audit.Entry{Kind: "decision", Tool: tool, Summary: action.Summary, Risk: string(action.Risk), Resources: request.Resources(), Decision: "allow", Source: grant.Source, Rule: grant.Rule})
	return grant, nil
}

// AllowsUnasked reports whether an action would be allowed now without asking
// anyone. It records nothing and is not a decision: the caller still has to
// authorize the action before using what it did.
func (m *Manager) AllowsUnasked(tool string, action tools.Action) bool {
	if action.Risk != tools.RiskRead && strings.TrimSpace(m.reviewer) != "" {
		return false
	}
	_, outcome, _ := m.decide(tool, action)
	return outcome == "allow"
}

func (m *Manager) authorize(ctx context.Context, tool string, action tools.Action, editable bool) (Grant, error) {
	grant, outcome, reason := m.decide(tool, action)
	request := policy.Request{Tool: tool, Paths: action.Paths, Executables: action.Executables, Operations: action.Operations, Hosts: action.Hosts, Network: action.Network, HostsUndetermined: action.HostsUndetermined, Server: action.Server, Inspectable: !action.Uninspectable}
	record := func(allowed bool) {
		decision := "deny"
		if allowed {
			decision = "allow"
		}
		m.mu.RLock()
		ledger := m.ledger
		m.mu.RUnlock()
		ledger.Append(audit.Entry{Kind: "decision", Tool: tool, Summary: action.Summary, Risk: string(action.Risk), Resources: request.Resources(), Decision: decision, Source: grant.Source, Rule: grant.Rule})
	}
	switch outcome {
	case "deny":
		record(false)
		if grant.Rule != "" {
			return grant, fmt.Errorf("%w: %s (%s)", ErrDenied, action.Summary, grant.Rule)
		}
		return grant, fmt.Errorf("%w: tool %s is disabled", ErrDenied, tool)
	case "allow":
		// An optional external reviewer can veto auto-approvals of non-read
		// actions; a veto escalates to the human rather than silently
		// allowing. The reviewer can only tighten decisions, never widen.
		if action.Risk != tools.RiskRead {
			if vetoReason := m.reviewerVeto(ctx, tool, action, request); vetoReason != "" {
				outcome = "prompt"
				reason = "reviewer requires approval: " + vetoReason
				grant = Grant{Source: "reviewer", Rule: grant.Rule}
				break
			}
		}
		record(true)
		return grant, nil
	}

	m.mu.RLock()
	approver := m.approver
	m.mu.RUnlock()
	if approver == nil {
		record(false)
		return grant, fmt.Errorf("%w: %s requires interactive approval", ErrDenied, action.Summary)
	}
	postureGated := grant.Source == "posture"
	credentials := credentialTargets(action, m.credentialSetting())
	publications := publicationTargets(action, m.PublicationSetting())
	decision, err := approver(ctx, Request{
		Tool: tool, Action: action, Reason: reason,
		Capabilities: m.Capabilities(action), PostureGated: postureGated,
		AllowsAlways: !oneTimeOnly(action, credentials, publications) && !postureGated,
		Editable:     editable,
	})
	if err != nil {
		record(false)
		return grant, err
	}
	grant = Grant{Source: "interactive", Rule: grant.Rule, ContentOverride: decision.Content}
	if !decision.Allow {
		record(false)
		return grant, &Denial{Summary: action.Summary, Guidance: strings.TrimSpace(decision.Guidance)}
	}
	if editable && decision.Command != nil {
		if edited := strings.TrimSpace(*decision.Command); edited != "" && edited != strings.TrimSpace(action.Command) {
			// Nothing is recorded or remembered for the proposed command: it
			// is not what will run. AuthorizeEdited records the one that is.
			grant.CommandOverride = &edited
			return grant, nil
		}
	}
	// "Always" never sticks for commands the analyzer could not read, that
	// carry a mandatory confirmation, or that reach a credential store; each
	// must be approved on its own. The narrower per-capability grants below
	// remain available and are the intended answer for a recurring action.
	if decision.Always && !oneTimeOnly(action, credentials, publications) {
		m.mu.Lock()
		m.allowed[tool] = true
		m.mu.Unlock()
	}
	m.applyGrants(action, decision.Grants)
	record(true)
	return grant, nil
}

// reviewerVeto runs the configured reviewer command with the request as
// JSON on stdin. A non-empty return is the veto reason. Reviewer failures
// never widen access: an unrunnable reviewer is reported as a veto so the
// human stays in the loop.
func (m *Manager) reviewerVeto(ctx context.Context, tool string, action tools.Action, request policy.Request) string {
	m.mu.RLock()
	reviewer := m.reviewer
	m.mu.RUnlock()
	if reviewer == "" {
		return ""
	}
	payload, err := json.Marshal(map[string]any{
		"tool": tool, "summary": action.Summary, "risk": string(action.Risk),
		"resources": request.Resources(), "uninspectable": action.Uninspectable,
	})
	if err != nil {
		return "reviewer request could not be encoded"
	}
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, reviewerArgv(reviewer)[0], reviewerArgv(reviewer)[1:]...)
	cmd.Stdin = bytes.NewReader(payload)
	out, err := cmd.Output()
	if err != nil {
		return fmt.Sprintf("reviewer command failed (%v)", err)
	}
	var verdict struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if json.Unmarshal(bytes.TrimSpace(out), &verdict) != nil {
		return "reviewer returned an unreadable verdict"
	}
	if strings.EqualFold(verdict.Decision, "deny") {
		if verdict.Reason != "" {
			return verdict.Reason
		}
		return "denied by reviewer"
	}
	return ""
}

func reviewerArgv(command string) []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd.exe", "/d", "/s", "/c", command}
	}
	return []string{"/bin/sh", "-c", command}
}

// RecordOutcome persists what actually happened after an authorized tool
// executed, completing the audit trail.
func (m *Manager) RecordOutcome(tool string, action tools.Action, execErr error) {
	m.mu.RLock()
	ledger := m.ledger
	m.mu.RUnlock()
	outcome := "ok"
	if execErr != nil {
		outcome = "error: " + execErr.Error()
	}
	ledger.Append(audit.Entry{Kind: "outcome", Tool: tool, Summary: action.Summary, Risk: string(action.Risk), Outcome: outcome})
}
