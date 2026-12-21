package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/robert-mcdermott/collomia/internal/provider"
)

// timeNow is the clock the context block reads. A variable so tests can fix
// it.
var timeNow = time.Now

// messageContext describes the moment a user message is sent, for the model.
//
// A model does not know today's date, and guesses the year it was trained
// in. It does not know whether it may act without asking, or whether its
// commands are confined, and both change what a sensible next step is. The
// system prompt cannot say: it has to stay the same for the life of a turn or
// every cached prefix is thrown away, and the date and the autonomy level
// both change within a session. So these facts travel with the message they
// were true for.
//
// It is added under the lean prompt only, for the top-level agent. The strict
// prompt and runtime-authored delegate prompts keep the shape they have.
func (a *Agent) messageContext() string {
	if a.subagent || a.graphWorker || !a.lean() {
		return ""
	}
	now := timeNow()
	lines := []string{
		"date: " + now.Format("Monday 2006-01-02 15:04 MST"),
		"folder: " + a.workspace,
		"platform: " + runtime.GOOS + "/" + runtime.GOARCH + shellName(),
	}
	if note := remoteNote(); note != "" {
		lines = append(lines, "host: "+note)
	}
	if a.permissions != nil {
		lines = append(lines, "autonomy: "+autonomyNote(a.permissions.Mode()))
	}
	if note := a.sandboxNote(); note != "" {
		lines = append(lines, "sandbox: "+note)
	}
	return strings.Join(lines, "\n")
}

func shellName() string {
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		return ""
	}
	return ", shell " + filepath.Base(shell)
}

// remoteNote says so when this session is itself running on a machine the
// person reached over SSH. "The machine" then means that one: its files, its
// services, its logs. Empty for an ordinary local session, where the host
// name tells the model nothing it needs and is the person's to keep.
func remoteNote() string {
	if strings.TrimSpace(os.Getenv("SSH_CONNECTION")) == "" && strings.TrimSpace(os.Getenv("SSH_TTY")) == "" {
		return ""
	}
	name, err := os.Hostname()
	if err != nil || strings.TrimSpace(name) == "" {
		name = "a remote machine"
	}
	return name + " (this session runs on a remote machine the user reached over SSH; files, services and logs are that machine's, not the user's own computer's)"
}

func autonomyNote(mode string) string {
	switch mode {
	case "ask":
		return "ask (the user is asked before a write or a command that does more than read)"
	case "workspace":
		return "workspace (writes in the workspace go ahead; other commands ask)"
	case "autopilot":
		return "autopilot (most actions go ahead; destructive, credential and publishing actions still ask)"
	}
	return mode
}

// sandboxNote reports whether commands run confined, by asking the command
// tool what it would do. Empty when there is no command tool to ask.
func (a *Agent) sandboxNote() string {
	if a.registry == nil {
		return ""
	}
	if _, ok := a.registry.Get("run_command"); !ok {
		return ""
	}
	args, _ := json.Marshal(map[string]string{"command": "true"})
	action, err := a.registry.Assess("run_command", args)
	if err != nil {
		return ""
	}
	if action.Sandboxed {
		return "on (a command can write only the workspace, temporary and scratch directories, and folders the user allowed)"
	}
	return "off (commands are not confined)"
}

// withMessageContext places each message's context block ahead of its text
// for the request, leaving the conversation itself untouched.
func withMessageContext(messages []provider.Message) []provider.Message {
	var out []provider.Message
	for i, message := range messages {
		if message.Context == "" {
			continue
		}
		if out == nil {
			out = append([]provider.Message(nil), messages...)
		}
		out[i].Content = "<context>\n" + message.Context + "\n</context>\n\n" + message.Content
		out[i].Context = ""
	}
	if out == nil {
		return messages
	}
	return out
}
