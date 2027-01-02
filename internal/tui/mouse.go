package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// mouseWheelStep is how many rows one wheel notch moves the selection.
const mouseWheelStep = 3

// doubleClickWindow is how quickly two clicks on the same list cell must
// follow each other to count as a double-click.
const doubleClickWindow = 500 * time.Millisecond

// mouseNow is the clock used for double-click detection. Tests override it
// to keep click timing deterministic without affecting displayed dates.
var mouseNow = time.Now

// bodyTop is the terminal row holding the main body panel's top border.
func (a App) bodyTop() int {
	if a.width < narrowWidth {
		return 1 + len(compactTabLayout(a.width))
	}
	return 1
}

// bodyLeft is the terminal column holding the main body panel's left border.
func (a App) bodyLeft() int {
	if a.width < narrowWidth {
		return 0
	}
	return sidebarWidth + 1
}

// rowAt maps a mouse event to an item index in a scrolling list. topChrome is
// the number of content lines above the first data row and rows is the number
// of visible data rows.
func (a App) rowAt(msg tea.MouseMsg, count, offset, rows, topChrome int) (int, bool) {
	if msg.X < a.bodyLeft()+1 || msg.X > a.width-2 {
		return 0, false
	}
	rel := msg.Y - (a.bodyTop() + 1 + topChrome)
	if rel < 0 || rel >= rows {
		return 0, false
	}
	idx := offset + rel
	if idx < 0 || idx >= count {
		return 0, false
	}
	return idx, true
}

// clickListRow moves a list cursor to the clicked row. double reports a
// double-click on the same cell within doubleClickWindow, which callers treat
// as the row's primary action. ok is false when the click missed every visible
// row.
func (a *App) clickListRow(msg tea.MouseMsg, count int, cursor, offset *int, rows, topChrome int) (double, ok bool) {
	idx, ok := a.rowAt(msg, count, *offset, rows, topChrome)
	if !ok {
		return false, false
	}
	now := mouseNow()
	elapsed := now.Sub(a.lastClickAt)
	double = a.screen == a.lastClickScreen &&
		msg.X == a.lastClickX && msg.Y == a.lastClickY &&
		!a.lastClickAt.IsZero() && elapsed >= 0 && elapsed <= doubleClickWindow
	if double {
		a.lastClickAt = time.Time{} // a third click starts a fresh pair
	} else {
		a.lastClickAt, a.lastClickX, a.lastClickY, a.lastClickScreen = now, msg.X, msg.Y, a.screen
	}
	*cursor = idx
	ensureVisible(cursor, offset, count, rows)
	return double, true
}

// compactTabAt returns the screen whose tab contains the clicked cell on the
// compact tab strip.
func (a App) compactTabAt(msg tea.MouseMsg) (screen, bool) {
	if msg.Y < 1 {
		return 0, false
	}
	layout := compactTabLayout(a.width)
	rowIdx := msg.Y - 1
	if rowIdx < 0 || rowIdx >= len(layout) {
		return 0, false
	}
	x := 1 // leading space in compactTabs
	for j, sc := range layout[rowIdx] {
		if j > 0 {
			x++ // gap between tabs
		}
		label := compactLabels[sc]
		w := lipgloss.Width(label)
		if screen(sc) == a.screen {
			x++ // the active tab is padded with a space on each side
			w += 2
		}
		if msg.X >= x && msg.X < x+w {
			return screen(sc), true
		}
		x += w
	}
	return 0, false
}

func (a App) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		if a.calc.open || a.form != nil {
			return a, nil
		}
		k := "up"
		if msg.Button == tea.MouseButtonWheelDown {
			k = "down"
		}
		for i := 0; i < mouseWheelStep; i++ {
			a.updateScreen(keyMsg(k))
		}
		return a, nil
	case tea.MouseButtonRight:
		if msg.Action == tea.MouseActionPress && a.canGoBack() {
			return a.Update(tea.KeyMsg{Type: tea.KeyEsc})
		}
		return a, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress || a.calc.open {
			return a, nil
		}
		if a.form != nil {
			return a.updateFormMouse(msg)
		}
		return a.mouseLeftClick(msg)
	}
	return a, nil
}

// canGoBack reports whether esc currently has something to dismiss.
func (a App) canGoBack() bool {
	if a.calc.open || a.form != nil || a.friends.detail {
		return true
	}
	return a.screen == screenSettings &&
		(a.settings.rulesMode || a.settings.tagsMode || a.settings.filtersMode)
}

func (a *App) mouseLeftClick(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if a.width >= narrowWidth {
		// Sidebar items start two content lines below the panel's top border.
		if msg.X < sidebarWidth {
			if idx := msg.Y - (a.bodyTop() + 3); idx >= 0 && idx < len(screenNames) {
				a.switchScreen(screen(idx))
				return *a, a.setStatus("", false)
			}
		}
	} else if sc, ok := a.compactTabAt(msg); ok {
		a.switchScreen(sc)
		return *a, a.setStatus("", false)
	}
	return a.mouseRowClick(msg)
}

// mouseRowClick selects the list row under the cursor. A double-click on a
// row runs its primary action: edit on the ledger screens, open on Settings
// and Friends, and nothing on read-only sublists.
func (a *App) mouseRowClick(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	innerH := a.bodyHeight() - 2
	rowsFor := func(extra int) int {
		rows := innerH - listChrome - extra
		if rows < 1 {
			rows = 1
		}
		return rows
	}
	activate := func(key string) (tea.Model, tea.Cmd) {
		res := a.updateScreen(keyMsg(key))
		return a.applyUpdateResult(res)
	}

	switch a.screen {
	case screenTransactions:
		m := &a.transactions
		extra := 0
		if m.chips() != "" {
			extra = 1
		}
		rows := rowsFor(extra)
		if double, ok := a.clickListRow(msg, len(m.txs), &m.cursor, &m.offset, rows, 4+extra); ok && double {
			return activate("e")
		}
	case screenAccounts:
		m := &a.accounts
		rows := rowsFor(0)
		if double, ok := a.clickListRow(msg, len(m.accounts), &m.cursor, &m.offset, rows, 4); ok && double {
			return activate("e")
		}
	case screenBills:
		m := &a.bills
		rows := rowsFor(0)
		if double, ok := a.clickListRow(msg, len(m.bills), &m.cursor, &m.offset, rows, 4); ok && double {
			return activate("e")
		}
	case screenBudgets:
		m := &a.budgets
		rows := rowsFor(0)
		if double, ok := a.clickListRow(msg, len(m.budgets), &m.cursor, &m.offset, rows, 4); ok && double {
			return activate("e")
		}
	case screenGoals:
		m := &a.goals
		rows := rowsFor(0)
		if double, ok := a.clickListRow(msg, len(m.goals), &m.cursor, &m.offset, rows, 4); ok && double {
			return activate("e")
		}
	case screenFriends:
		m := &a.friends
		rows := rowsFor(0)
		if m.detail {
			a.clickListRow(msg, len(m.activity), &m.actCursor, &m.actOffset, rows, 4)
			return *a, nil
		}
		if double, ok := a.clickListRow(msg, len(m.summary.People), &m.cursor, &m.offset, rows, 4); ok && double {
			return activate("enter")
		}
	case screenSettings:
		s := &a.settings
		rows := rowsFor(0)
		switch {
		case s.rulesMode:
			a.clickListRow(msg, len(s.rules.rules), &s.rules.cursor, &s.rules.offset, rows, 5)
		case s.tagsMode:
			a.clickListRow(msg, len(s.tags.tags), &s.tags.cursor, &s.tags.offset, rows, 5)
		case s.filtersMode:
			a.clickListRow(msg, len(s.savedFilters.filters), &s.savedFilters.cursor, &s.savedFilters.offset, rows, 5)
		default:
			if double, ok := a.clickListRow(msg, len(s.items), &s.cursor, &s.offset, rows, 4); ok && double {
				return activate("enter")
			}
		}
	}
	return *a, nil
}

// formOrigin is the terminal position of the first cell inside the form box
// (its title line), along with the box width and the text input width.
func (a App) formOrigin() (x0, y0, boxW, inputW int) {
	innerW := a.contentWidth() - 2
	boxW = innerW
	if boxW > 72 {
		boxW = 72
	}
	if boxW < 32 {
		boxW = 32
	}
	left := (innerW - boxW) / 2
	if left < 0 {
		left = 0
	}
	x0 = a.bodyLeft() + 1 + left + 1
	y0 = a.bodyTop() + 2
	inputW = boxW - 6
	if inputW < 8 {
		inputW = 8
	}
	return x0, y0, boxW, inputW
}

// formFieldBox is where one field sits inside the form box interior. Lines are
// relative to the interior's first line (the title).
type formFieldBox struct {
	start, end int
	widget     int
	leftX      int // x offset of the left ‹ arrow; -1 when the field has none
	rightX     int // x offset of the right › arrow; -1 when the field has none
	valueX0    int // clickable value region [valueX0, valueX1) for multi-select
	valueX1    int
}

// fieldBoxes mirrors formModel.view's line layout so mouse clicks land on the
// field and arrow that were drawn.
func (f *formModel) fieldBoxes(inputW int) []formFieldBox {
	boxes := make([]formFieldBox, len(f.fields))
	line := 2 // title, blank
	for i := range f.fields {
		fl := &f.fields[i]
		b := formFieldBox{start: line, widget: line + 1, leftX: -1, rightX: -1}
		line += 2 // label, widget row
		switch {
		case fl.isMulti():
			if len(fl.options) > 0 {
				mark := "[ ]"
				if fl.multiCursor >= 0 && fl.multiCursor < len(fl.multiChosen) && fl.multiChosen[fl.multiCursor] {
					mark = "[x]"
				}
				val := truncate(mark+" "+fl.options[fl.multiCursor], inputW)
				b.leftX, b.rightX = 2, 4+lipgloss.Width(val)+1
				b.valueX0, b.valueX1 = 4, 4+lipgloss.Width(val)
				if sel := strings.Join(fl.selectedNames(), ", "); sel != "" {
					line++ // "selected: …" line
				}
			}
		case fl.isSelect():
			sel := fl.selected
			if sel < 0 || sel >= len(fl.options) {
				sel = 0
			}
			val := truncate(fl.options[sel], inputW)
			b.leftX, b.rightX = 2, 4+lipgloss.Width(val)+1
			line++
		}
		if f.err != "" && f.errAt == i {
			line++ // validation message under the field
		}
		b.end = line
		boxes[i] = b
		if i != len(f.fields)-1 {
			line++ // blank separator between fields
		}
	}
	return boxes
}

// updateFormMouse focuses the clicked form field and lets the ‹ / › arrows
// (and the value area of a multi-select) change the option.
func (a *App) updateFormMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	f := a.form
	if f == nil {
		return *a, nil
	}
	x0, y0, boxW, inputW := a.formOrigin()
	lx, ly := msg.X-x0, msg.Y-y0
	if lx < 0 || lx >= boxW-2 || ly < 0 {
		return *a, nil
	}
	for i, b := range f.fieldBoxes(inputW) {
		if ly < b.start || ly >= b.end {
			continue
		}
		f.focusField(i)
		if ly != b.widget {
			return *a, nil
		}
		fl := &f.fields[i]
		hit := func(x int) bool { return lx >= x-1 && lx <= x+1 }
		switch {
		case fl.isMulti() && len(fl.options) > 0:
			switch {
			case hit(b.leftX):
				fl.multiCursor = (fl.multiCursor - 1 + len(fl.options)) % len(fl.options)
			case hit(b.rightX):
				fl.multiCursor = (fl.multiCursor + 1) % len(fl.options)
			case lx >= b.valueX0 && lx < b.valueX1:
				if fl.multiCursor >= 0 && fl.multiCursor < len(fl.multiChosen) {
					fl.multiChosen[fl.multiCursor] = !fl.multiChosen[fl.multiCursor]
				}
			}
		case fl.isSelect():
			switch {
			case hit(b.leftX):
				f.cycleOption(-1)
			case hit(b.rightX):
				f.cycleOption(1)
			}
		}
		return *a, nil
	}
	return *a, nil
}
