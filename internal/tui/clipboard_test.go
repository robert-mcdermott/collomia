package tui

import (
	"errors"
	"testing"
)

// fakeClipboard stands in for the machine's clipboard in every test here, so
// that running them does not replace what the person had copied.
type fakeClipboard struct {
	text string
	err  error
}

var testClipboard = &fakeClipboard{}

func init() {
	systemClipboard.write = func(text string) error {
		if testClipboard.err == nil {
			testClipboard.text = text
		}
		return testClipboard.err
	}
	systemClipboard.present = func() bool { return true }
	systemClipboard.read = func() (string, error) { return testClipboard.text, testClipboard.err }
}

func useClipboard(t *testing.T, text string) *fakeClipboard {
	t.Helper()
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("SSH_TTY", "")
	*testClipboard = fakeClipboard{text: text}
	return testClipboard
}

func TestClipboardOverSSHAsksTheTerminal(t *testing.T) {
	board := useClipboard(t, "theirs")
	t.Setenv("SSH_CONNECTION", "10.0.0.1 1 10.0.0.2 22")
	// Test output is not a terminal, so there is no terminal to ask.
	if err := copyText("mine"); err == nil || board.text != "theirs" {
		t.Fatalf("err=%v clipboard=%q: a remote session must not use this machine's clipboard", err, board.text)
	}
	if msg := pasteFromClipboard().(pasteMsg); msg.err == nil || msg.text != "" {
		t.Fatalf("paste = %+v", msg)
	}
	useClipboard(t, "").err = errors.New("no helper")
	if err := copyText("mine"); err == nil {
		t.Fatal("a failed copy must be reported")
	}
}
