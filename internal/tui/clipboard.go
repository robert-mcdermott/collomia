package tui

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"
)

// maxClipboardBytes is a conservative limit for the terminal's own clipboard
// sequence; several terminals drop a longer one without a word.
const maxClipboardBytes = 100 * 1024

// systemClipboard is this machine's clipboard. Tests replace it, so that
// running them never touches the real one.
var systemClipboard = struct {
	write   func(string) error
	read    func() (string, error)
	present func() bool
}{clipboard.WriteAll, clipboard.ReadAll, func() bool { return !clipboard.Unsupported }}

// clipboardIsLocal reports whether this machine's clipboard is the one in
// front of the person. Over SSH it is not: only the terminal can reach theirs.
func clipboardIsLocal() bool {
	return os.Getenv("SSH_CONNECTION") == "" && os.Getenv("SSH_TTY") == "" && systemClipboard.present()
}

// copyText puts text on the clipboard of whoever is at the terminal. The
// machine's own clipboard is used where it is theirs, because it reports
// whether it worked and takes any amount of text. Otherwise the terminal is
// asked, with OSC 52, which some terminals ignore and none confirm.
func copyText(value string, output ...io.Writer) error {
	if clipboardIsLocal() {
		if err := systemClipboard.write(value); err == nil {
			return nil
		}
	}
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("stdout is not a terminal")
	}
	if len(value) > maxClipboardBytes {
		return fmt.Errorf("selection is %d KiB; terminal clipboard limit is %d KiB", (len(value)+1023)/1024, maxClipboardBytes/1024)
	}
	emitOSC("\x1b]52;c;"+base64.StdEncoding.EncodeToString([]byte(value))+"\x07", output...)
	return nil
}

type copiedMsg struct {
	what string
	err  error
}

// copyInBackground copies without holding the interface: a clipboard helper is
// another program.
func (m Model) copyInBackground(value, what string) tea.Cmd {
	output := m.terminalOutput
	return func() tea.Msg { return copiedMsg{what: what, err: copyText(value, output)} }
}

func (m *Model) reportCopy(msg copiedMsg) tea.Cmd {
	notice := clipboardNotice(msg.err, "copied "+msg.what)
	switch {
	case m.transcript != nil:
		m.transcript.notice = notice
	case m.diffView != nil:
		m.diffView.notice = notice
	case m.activityView != nil:
		m.activityView.notice = notice
	default:
		return m.flash(notice)
	}
	return nil
}

func clipboardNotice(err error, success string) string {
	if err != nil {
		return "copy unavailable: " + err.Error()
	}
	return success
}

type pasteMsg struct {
	text string
	err  error
}

// pasteFromClipboard is a right or middle click. While Collomia has the mouse
// the terminal does not act on those itself.
func pasteFromClipboard() tea.Msg {
	if !clipboardIsLocal() {
		return pasteMsg{err: errors.New("the clipboard is on your own machine; use your terminal's paste key")}
	}
	text, err := systemClipboard.read()
	return pasteMsg{text: text, err: err}
}

// pasteKey turns clipboard text into what the terminal sends when its own
// paste key is used, so both take the same path to the same place.
func pasteKey(text string) tea.KeyMsg {
	text = displayProse(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"))
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text), Paste: true}
}

// copyLastAnswer is /copy.
func (m *Model) copyLastAnswer() tea.Cmd {
	for i := len(m.blocks) - 1; i >= 0; i-- {
		if m.blocks[i].role == "assistant" && strings.TrimSpace(m.blocks[i].content) != "" {
			return m.copyInBackground(strings.TrimSpace(m.blocks[i].content), "the last answer")
		}
	}
	m.addError(errors.New("there is no answer to copy yet"))
	return nil
}
