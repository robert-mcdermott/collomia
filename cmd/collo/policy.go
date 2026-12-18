package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	appconfig "github.com/robert-mcdermott/collomia/internal/config"
	"github.com/robert-mcdermott/collomia/internal/egress"
	"github.com/robert-mcdermott/collomia/internal/permission"
	"github.com/robert-mcdermott/collomia/internal/sandbox"
	"github.com/robert-mcdermott/collomia/internal/shell"
	"github.com/robert-mcdermott/collomia/internal/tools"
)

// sandboxWouldConfine reports whether a command run under cfg on this machine
// would be wrapped by a backend that confines writes.
func sandboxWouldConfine(cfg appconfig.Config) bool {
	mode := sandbox.Mode(strings.ToLower(strings.TrimSpace(cfg.Permissions.Sandbox)))
	if mode != sandbox.ModeAuto && mode != sandbox.ModeRequire {
		return false
	}
	backend := sandbox.ForPlatform()
	return backend.Available() == nil && backend.Capabilities().WriteIsolation
}

// runPolicyCommand implements `collo policy check <command…>`: it evaluates a
// shell command against the configured rules and autonomy mode without
// executing anything, and explains the decision.
func runPolicyCommand(opts options) error {
	if len(opts.args) == 0 || opts.args[0] != "check" {
		return errors.New("usage: collo policy check <command…>")
	}
	command := strings.TrimSpace(strings.Join(opts.args[1:], " "))
	if command == "" {
		return errors.New("policy check requires a command to evaluate")
	}
	cfg, err := appconfig.Load(opts.cwd)
	if err != nil {
		return err
	}
	analysis := shell.AnalyzeInWorkspace(command, opts.cwd)
	action := tools.ActionFromAnalysis("run: "+command, command, analysis)
	// The live decision depends on whether the command would be sandboxed,
	// so the forecast asks the same question of this machine.
	action.Sandboxed = sandboxWouldConfine(cfg)
	manager := permission.New(cfg.Permissions, nil)
	if opts.autonomy != "" {
		if err := manager.SetMode(opts.autonomy); err != nil {
			return err
		}
	}
	grant, outcome := manager.Evaluate("run_command", action)

	fmt.Printf("command:      %s\n", command)
	fmt.Printf("autonomy:     %s\n", manager.Mode())
	fmt.Printf("postures:     network=%s commands=%s protect_credentials=%s publication=%s sandbox_egress=%s\n", cfg.Permissions.Network, cfg.Permissions.Commands, cfg.Permissions.ProtectCredentials, orDefaultString(cfg.Permissions.Publication, appconfig.PublicationPrompt), orDefaultString(cfg.Permissions.SandboxEgress, appconfig.SandboxEgressOff))
	if len(analysis.Executables) > 0 {
		fmt.Printf("executables:  %s\n", strings.Join(analysis.Executables, ", "))
	}
	// The operation strings are printed because they are the vocabulary a rule
	// has to use. A user who wants to allow `npm install` and gate
	// `npm publish` should be able to read the exact pattern here rather than
	// guess it and get a rule that silently matches nothing.
	if len(analysis.Operations) > 0 {
		fmt.Printf("operations:   %s\n", strings.Join(analysis.Operations, ", "))
	}
	if analysis.NetworkCommand {
		endpoints := strings.Join(analysis.Hosts, ", ")
		if analysis.UndeterminedHosts {
			if endpoints != "" {
				endpoints += ", "
			}
			endpoints += "UNDETERMINED (" + strings.Join(analysis.HostReasons, "; ") + ")"
		}
		fmt.Printf("endpoints:    %s\n", endpoints)
		// The permission decision below and the broker's decision are separate
		// gates: an approved command still reaches only what the allowlist
		// covers, so both answers belong here.
		if strings.EqualFold(strings.TrimSpace(cfg.Permissions.SandboxEgress), appconfig.SandboxEgressScoped) {
			fmt.Printf("egress:       %s\n", egressForecast(cfg, analysis))
		}
	}
	if analysis.Inspectable {
		fmt.Println("analysis:     inspectable")
	} else {
		note := "interactive approval required"
		if grant.Source == permission.SandboxGrant {
			note = "allowed in autopilot because the OS sandbox will confine it"
		} else if outcome == "deny" {
			note = "refused for the reason shown below"
		} else if outcome == "prompt" && grant.Source != "analysis" {
			note = "and it needs approval for another reason, shown below"
		}
		fmt.Printf("analysis:     UNINSPECTABLE (%s) — %s\n", strings.Join(analysis.Reasons, "; "), note)
	}
	if len(analysis.CredentialTargets) > 0 {
		fmt.Printf("credentials:  %s\n", strings.Join(analysis.CredentialTargets, "; "))
	}
	if len(analysis.PublicationTargets) > 0 {
		fmt.Printf("publishes:    %s\n", strings.Join(analysis.PublicationTargets, "; "))
	}
	if len(analysis.HardDenyReasons) > 0 {
		fmt.Printf("safety:       catastrophic (%s)\n", strings.Join(analysis.HardDenyReasons, "; "))
	} else if len(analysis.ConfirmReasons) > 0 {
		fmt.Printf("safety:       one-time confirmation (%s)\n", strings.Join(analysis.ConfirmReasons, "; "))
	}
	for _, re := range cfg.Permissions.DeniedCommands {
		if matched, _ := regexpMatch(re, command); matched {
			fmt.Printf("decision:     deny (hard-denied by permissions.denied_commands pattern %s)\n", re)
			return nil
		}
	}
	fmt.Printf("decision:     %s (source: %s", outcome, grant.Source)
	if grant.Rule != "" {
		fmt.Printf("; %s", grant.Rule)
	}
	fmt.Println(")")
	return nil
}

func regexpMatch(pattern, value string) (bool, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false, err
	}
	return re.MatchString(value), nil
}

// egressForecast answers what the broker would do with this command's declared
// endpoints. It is deliberately separate from the permission decision: a
// command can be approved and still reach nothing, because the allowlist is a
// second gate applied at connection time rather than at approval time.
func egressForecast(cfg appconfig.Config, analysis shell.Analysis) string {
	if supported, why := egress.Supported(); !supported {
		return "not enforceable on this platform (" + why + ")"
	}
	allowlist := egress.FromRules(cfg.Permissions.Rules)
	var allowed, refused []string
	for _, host := range analysis.Hosts {
		if allowlist.Permits(host) {
			allowed = append(allowed, host)
		} else {
			refused = append(refused, host)
		}
	}
	var parts []string
	if len(allowed) > 0 {
		parts = append(parts, "brokered: "+strings.Join(allowed, ", "))
	}
	if len(refused) > 0 {
		parts = append(parts, "REFUSED: "+strings.Join(refused, ", ")+" (no host-scoped allow rule)")
	}
	if analysis.UndeterminedHosts {
		// An endpoint the analyzer could not read is still checked, just at
		// connection time rather than here, so this is not a gap in the
		// control — only a limit on what can be predicted.
		parts = append(parts, "undetermined endpoints are checked against the allowlist when dialed")
	}
	if len(parts) == 0 {
		return "no declared endpoints"
	}
	return strings.Join(parts, "; ")
}
