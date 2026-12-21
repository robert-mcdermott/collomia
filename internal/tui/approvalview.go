package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/robert-mcdermott/collomia/internal/permission"
)

// approvalView is an approval dialog laid out for the window it is in. What
// is being approved is the middle part, which scrolls: a decision is only as
// good as what the person could read, and a command cut after three lines
// hides exactly the part that was too long to notice.
type approvalView struct {
	head, tail string
	// action is what will be done, wrapped, and preview the change that comes
	// with it. Preview lines are drawn only when they are on screen.
	action, preview []string
	// rows is how many of them fit.
	rows  int
	inner int
}

// smallestApprovalBody is how little of the action may be shown before the
// advice under the buttons is given up to make room for it.
const smallestApprovalBody = 6

func (m Model) approvalLayout() approvalView {
	req := m.pending.request
	inner := m.modalInnerWidth(approvalModalMaxWidth)
	view := approvalView{inner: inner}
	header, accent := approvalHeader(req, m.theme)
	head := m.modalHeader("⚠", header, accent, inner) + "\n\n" +
		m.styles.muted.Render("Tool    ") + m.styles.accent.Render(ansi.Truncate(req.Tool, max(1, inner-8), "…"))
	if req.Reason != "" {
		head += "\n" + m.styles.warning.Render(wrapAndLimit(req.Reason, inner, 3))
	}
	view.head = head

	view.action = strings.Split(ansi.Wrap(expandTabs(strings.TrimSpace(req.Action.Summary)), inner, ""), "\n")
	if preview := strings.TrimRight(req.Action.Preview, "\n"); preview != "" {
		view.preview = strings.Split(preview, "\n")
	}

	reach := m.renderCapabilities(req.Capabilities, inner)
	if m.approvalEntry != "" {
		view.tail = reach + m.renderApprovalEntry(inner, accent)
	} else {
		view.tail = reach + "\n\n" + wrapBadges(m.approvalButtons(req), inner)
	}
	view.rows = m.approvalRoom(view)
	if hint := m.renderDurableHint(req, inner); hint != "" && m.approvalEntry == "" {
		with := view
		with.tail += hint
		if with.rows = m.approvalRoom(with); with.rows >= min(smallestApprovalBody, view.length()) {
			return with
		}
	}
	return view
}

// approvalRoom is how many lines of the action fit between head and tail.
func (m Model) approvalRoom(view approvalView) int {
	// Border and padding; the blank line above and the position below; and the
	// status line, with one row to keep the dialog off it.
	const frame, gaps, around = 4, 2, 3
	return max(2, m.height-frame-gaps-around-strings.Count(view.head, "\n")-1-strings.Count(view.tail, "\n"))
}

// length is how many lines there are to read. A blank one separates the
// action from its preview.
func (v approvalView) length() int {
	if len(v.preview) == 0 {
		return len(v.action)
	}
	return len(v.action) + 1 + len(v.preview)
}

func (v approvalView) bottom() int { return max(0, v.length()-v.rows) }

func (m Model) renderApproval() string {
	req := m.pending.request
	view := m.approvalLayout()
	_, accent := approvalHeader(req, m.theme)
	offset := min(m.approvalOffset, view.bottom())
	end := min(offset+view.rows, view.length())

	var lines []string
	for i := offset; i < min(end, len(view.action)); i++ {
		lines = append(lines, view.action[i])
	}
	if len(view.preview) > 0 && end > len(view.action) {
		if offset <= len(view.action) {
			lines = append(lines, "")
		}
		from := max(0, offset-len(view.action)-1)
		shown := view.preview[from:max(from, end-len(view.action)-1)]
		if looksLikeDiff(view.preview) {
			lines = append(lines, m.renderDiffPreview(shown, approvalPreviewPath(req), view.inner)...)
		} else {
			for _, line := range shown {
				lines = append(lines, m.styles.muted.Render(ansi.Truncate(expandTabs(line), view.inner, "…")))
			}
		}
	}
	body := view.head + "\n\n" + strings.Join(lines, "\n")
	if view.bottom() > 0 {
		position := fmt.Sprintf("lines %d–%d of %d · ↑↓ or the wheel for the rest", offset+1, end, view.length())
		body += "\n" + m.styles.warning.Render(ansi.Truncate(position, view.inner, "…"))
	}
	return m.modalFrame(body+view.tail, accent, approvalModalMaxWidth)
}

// scrollApproval moves through what is being approved.
func (m Model) scrollApproval(lines int) Model {
	m.approvalOffset = min(max(m.approvalOffset+lines, 0), m.approvalLayout().bottom())
	return m
}

// approvalScrollKey handles the keys that move through a long action.
func (m Model) approvalScrollKey(key tea.KeyMsg) (Model, bool) {
	page := max(1, m.approvalLayout().rows-1)
	switch key.Type {
	case tea.KeyUp:
		return m.scrollApproval(-1), true
	case tea.KeyDown:
		return m.scrollApproval(1), true
	case tea.KeyPgUp:
		return m.scrollApproval(-page), true
	case tea.KeyPgDown:
		return m.scrollApproval(page), true
	case tea.KeyHome:
		return m.scrollApproval(-m.approvalOffset), true
	case tea.KeyEnd:
		return m.scrollApproval(1 << 30), true
	}
	return m, false
}

// approvalHeader names the kind of decision. A credential approval is a
// different kind from "may this command run", so it does not wear the same
// chrome: reading a key is not reversible by declining the next prompt.
// Publishing gets its own for the same reason: "this leaves the machine" is a
// different question, and a reader who sees the ordinary chrome answers the
// ordinary one. Credential access keeps precedence when an action is both.
func approvalHeader(req permission.Request, theme Theme) (title, accent string) {
	switch {
	case credentialCapability(req.Capabilities) != nil:
		return "Credential access", theme.Error
	case publicationCapability(req.Capabilities) != nil:
		return "Publishing outside this machine", theme.Error
	}
	return "Permission required", theme.Warning
}
