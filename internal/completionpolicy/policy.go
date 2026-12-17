// Package completionpolicy names who decides that a Standard turn is finished.
//
// Under Strict the runtime decides: a tool-free answer is held and checked
// against plan steps, file receipts and failed tool calls, and the model is
// sent back until the ledger is clear. Under Trust the model decides: a
// tool-free answer ends the turn, and the runtime only reports what it
// observed. Nudge is Trust with one reminder per turn when files changed and
// nothing was run afterwards.
//
// The package is deliberately tiny and dependency-light so configuration, the
// agent and the application layer can all name the same values.
package completionpolicy

import (
	"fmt"
	"strings"

	"github.com/robert-mcdermott/collomia/internal/taskmode"
)

type Policy string

const (
	// Auto selects the default for the session's task profile each turn, so a
	// profile switch changes the policy without another setting.
	Auto   Policy = "auto"
	Trust  Policy = "trust"
	Nudge  Policy = "nudge"
	Strict Policy = "strict"
)

// Names lists the values a user can choose, loosest first.
func Names() []string { return []string{string(Trust), string(Nudge), string(Strict)} }

// Parse accepts a configured or typed value. Empty input means Auto.
func Parse(value string) (Policy, error) {
	switch policy := Policy(strings.ToLower(strings.TrimSpace(value))); policy {
	case "", Auto:
		return Auto, nil
	case Trust, Nudge, Strict:
		return policy, nil
	default:
		return "", fmt.Errorf("unknown completion policy %q (expected trust, nudge, or strict)", value)
	}
}

// Default is the policy a task profile uses when none is configured.
// Developer work usually has a build or test worth one reminder; Work often
// has no machine check at all, so it is left to the model.
func Default(mode taskmode.Mode) Policy {
	if mode == taskmode.Work {
		return Trust
	}
	return Nudge
}

// Resolve turns a setting into the concrete policy for one turn.
func Resolve(setting Policy, mode taskmode.Mode) Policy {
	switch setting {
	case Trust, Nudge, Strict:
		return setting
	default:
		return Default(mode)
	}
}
