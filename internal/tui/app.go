package tui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/aurghya-0/finmgmt/internal/backup"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncer"
)

type screen int

const (
	screenDashboard screen = iota
	screenTransactions
	screenAccounts
	screenBills
	screenReports
	screenBudgets
	screenGoals
	screenFriends
	screenSettings
	screenCount
)

var screenNames = []string{
	"Dashboard", "Transactions", "Accounts", "Recurring",
	"Reports", "Budgets", "Goals", "Friends", "Settings",
}

const (
	sidebarWidth = 18
	// narrowWidth is the terminal width below which the sidebar is replaced by
	// a compact tab strip.
	narrowWidth    = 70
	statusLifetime = 3 * time.Second
	undoLimit      = 20
)

type updateResult struct {
	status string
	isErr  bool
	form   *formModel
	undo   func() (string, error)
	cmd    tea.Cmd
}

// statusExpiredMsg clears a transient status message. The sequence number
// guards against a stale timer clearing a newer message.
type statusExpiredMsg struct{ seq int }

// App is the root Bubble Tea model.
type App struct {
	store     *store.Store
	width     int
	height    int
	screen    screen
	status    string
	isErr     bool
	statusSeq int
	undoStack []func() (string, error)

	dashboard    dashboardModel
	transactions transactionsModel
	accounts     accountsModel
	bills        billsModel
	reports      reportsModel
	budgets      budgetsModel
	goals        goalsModel
	friends      friendsModel
	settings     settingsModel

	calc calcModel
	form *formModel

	syncMgr        *syncer.Manager
	syncStatus     syncer.Status
	syncInFlight   bool
	syncConflict   bool
	syncOffline    bool
	syncRetryable  bool
	syncProbing    bool
	syncErr        string
	syncRetryAfter time.Time
	syncBackoff    time.Duration
	pendingCmd     tea.Cmd
}

// Option customizes the TUI model.
type Option func(*App)

// WithSync attaches a sync manager so the bottom bar shows sync status and
// local changes are pushed automatically in the background.
func WithSync(m *syncer.Manager) Option {
	return func(a *App) {
		if m == nil {
			return
		}
		a.syncMgr = m
		a.syncStatus = m.Status()
		if a.syncStatus.State == "error" {
			a.syncErr = a.syncStatus.Detail
		}
	}
}

// New builds the TUI model.
func New(s *store.Store, opts ...Option) App {
	applyTheme(s.GetSetting("theme", themeDefault))
	a := App{store: s}
	a.dashboard = newDashboard(s)
	a.transactions = newTransactions(s)
	a.accounts = newAccounts(s)
	a.bills = newBills(s)
	a.reports = newReports(s)
	a.budgets = newBudgets(s)
	a.goals = newGoals(s)
	a.friends = newFriends(s)
	a.settings = newSettings(s)
	a.calc = newCalc()
	a.syncStatus = syncer.Status{State: "local"}
	for _, opt := range opts {
		if opt != nil {
			opt(&a)
		}
	}
	return a
}

// Run starts the TUI until the user quits.
func Run(s *store.Store, opts ...Option) error {
	p := tea.NewProgram(New(s, opts...), tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err := p.Run()
	return err
}

func (a App) Init() tea.Cmd { return a.startSyncLoop() }

func (a App) bodyHeight() int {
	chrome := 3
	if a.width < narrowWidth {
		chrome += len(compactTabLayout(a.width))
	}
	h := a.height - chrome
	if h < 5 {
		h = 5
	}
	return h
}

func (a App) contentWidth() int {
	if a.width < narrowWidth {
		return a.width
	}
	w := a.width - sidebarWidth - 1
	if w < 20 {
		w = 20
	}
	return w
}

func keyMsg(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// setStatus updates the status line and schedules an automatic clear for
// success messages. Errors stay until the next action replaces them.
func (a *App) setStatus(text string, isErr bool) tea.Cmd {
	a.status, a.isErr = text, isErr
	a.statusSeq++
	if text == "" || isErr {
		return nil
	}
	seq := a.statusSeq
	return tea.Tick(statusLifetime, func(time.Time) tea.Msg { return statusExpiredMsg{seq} })
}

// pushUndo records a reversible action, keeping at most undoLimit entries.
func (a *App) pushUndo(fn func() (string, error)) {
	if fn == nil {
		return
	}
	a.undoStack = append(a.undoStack, fn)
	if len(a.undoStack) > undoLimit {
		a.undoStack = a.undoStack[len(a.undoStack)-undoLimit:]
	}
}

// popUndo removes and returns the most recent reversible action.
func (a *App) popUndo() func() (string, error) {
	n := len(a.undoStack)
	if n == 0 {
		return nil
	}
	fn := a.undoStack[n-1]
	a.undoStack = a.undoStack[:n-1]
	return fn
}

func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case statusExpiredMsg:
		if msg.seq == a.statusSeq {
			a.status, a.isErr = "", false
		}
		return a, nil
	case syncTickMsg:
		return a.handleSyncTick()
	case syncDoneMsg:
		return a.handleSyncDone(msg)
	case syncProbeMsg:
		return a.handleSyncProbe(msg)
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		return a, nil
	case tea.MouseMsg:
		return a.updateMouse(msg)
	case tea.KeyMsg:
		if a.calc.open {
			if msg.String() == "ctrl+c" {
				return a, tea.Quit
			}
			return a, a.calc.update(msg)
		}
		if a.form != nil {
			return a.updateForm(msg)
		}
		switch msg.String() {
		case "ctrl+c", "q":
			return a, tea.Quit
		case "=":
			a.calc.open = true
			a.calc.input = ""
			a.calc.histIdx = -1
			a.calc.clearPreview()
			return a, nil
		case "ctrl+k":
			a.form = a.paletteForm()
			return a, nil
		case "ctrl+s":
			if err := a.triggerSync(true); err != nil {
				return a, a.setStatus(err.Error(), true)
			}
			cmd := a.pendingCmd
			a.pendingCmd = nil
			return a, cmd
		case "u":
			fn := a.popUndo()
			if fn == nil {
				return a, a.setStatus("Nothing to undo", false)
			}
			status, err := fn()
			if err != nil {
				return a, a.setStatus(err.Error(), true)
			}
			a.refreshAll()
			return a, tea.Batch(a.setStatus(status, false), a.autoSyncCmd())
		case "1", "2", "3", "4", "5", "6", "7", "8", "9":
			a.switchScreen(screen(msg.String()[0] - '1'))
			return a, a.setStatus("", false)
		case "tab":
			a.switchScreen((a.screen + 1) % screenCount)
			return a, a.setStatus("", false)
		case "shift+tab":
			a.switchScreen((a.screen - 1 + screenCount) % screenCount)
			return a, a.setStatus("", false)
		}
		res := a.updateScreen(msg)
		if res.form != nil {
			a.form = res.form
		}
		a.pushUndo(res.undo)
		var cmd tea.Cmd
		if res.status != "" {
			cmd = a.setStatus(res.status, res.isErr)
		}
		return a, tea.Batch(cmd, res.cmd, a.autoSyncCmd())
	}
	return a, nil
}

func (a App) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if a.form != nil {
		return a, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		k := tea.KeyMsg{Type: tea.KeyUp}
		if msg.Button == tea.MouseButtonWheelDown {
			k = tea.KeyMsg{Type: tea.KeyDown}
		}
		res := a.updateScreen(k)
		var cmd tea.Cmd
		if res.status != "" {
			cmd = a.setStatus(res.status, res.isErr)
		}
		return a, cmd
	}
	// Sidebar clicks: items start two lines below the panel's top border.
	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft &&
		a.width >= narrowWidth && msg.X < sidebarWidth {
		if idx := msg.Y - 4; idx >= 0 && idx < len(screenNames) {
			a.switchScreen(screen(idx))
			return a, a.setStatus("", false)
		}
	}
	return a, nil
}

func (a App) updateForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return a, tea.Quit
	case "esc":
		a.form = nil
		return a, nil
	case "enter":
		f := a.form
		if err := f.validateAll(); err != nil {
			return a, nil
		}
		if f.onApp != nil {
			status, err := f.onApp(&a)
			if err != nil {
				f.err, f.errAt = err.Error(), -1
				return a, nil
			}
			if a.form == f {
				a.form = nil
			}
			cmd := a.pendingCmd
			a.pendingCmd = nil
			return a, tea.Batch(a.setStatus(status, false), cmd, a.autoSyncCmd())
		}
		status, err := f.submit()
		if err != nil {
			f.err, f.errAt = err.Error(), -1
			return a, nil
		}
		a.pushUndo(f.undo)
		a.form = nil
		a.refreshAll()
		return a, tea.Batch(a.setStatus(status, false), a.autoSyncCmd())
	default:
		cmd := a.form.update(msg)
		return a, cmd
	}
}

func (a *App) updateScreen(msg tea.KeyMsg) updateResult {
	h := a.bodyHeight() - 2
	switch a.screen {
	case screenTransactions:
		return a.transactions.update(msg, h)
	case screenAccounts:
		return a.accounts.update(msg, h)
	case screenBills:
		return a.bills.update(msg, h)
	case screenReports:
		return a.reports.update(msg, h)
	case screenBudgets:
		return a.budgets.update(msg, h)
	case screenGoals:
		return a.goals.update(msg, h)
	case screenFriends:
		return a.friends.update(msg, h)
	case screenSettings:
		return a.settings.update(msg, h)
	}
	return updateResult{}
}

func (a *App) refreshAll() {
	a.dashboard.refresh()
	a.transactions.refresh()
	a.accounts.refresh()
	a.bills.refresh()
	a.reports.refresh()
	a.budgets.refresh()
	a.goals.refresh()
	a.friends.refresh()
	a.settings.refresh()
}

// switchScreen changes the active screen and refreshes it. Leaving Settings
// also exits its import-rules sub-view.
func (a *App) switchScreen(sc screen) {
	if a.screen == screenSettings && sc != screenSettings {
		a.settings.rulesMode = false
		a.settings.tagsMode = false
		a.settings.filtersMode = false
	}
	if a.screen == screenFriends && sc != screenFriends {
		a.friends.detail = false
		a.friends.activity = nil
		a.friends.actCursor, a.friends.actOffset = 0, 0
	}
	a.screen = sc
	a.refreshCurrent()
}

func (a *App) refreshCurrent() {
	switch a.screen {
	case screenDashboard:
		a.dashboard.refresh()
	case screenTransactions:
		a.transactions.refresh()
	case screenAccounts:
		a.accounts.refresh()
	case screenBills:
		a.bills.refresh()
	case screenReports:
		a.reports.refresh()
	case screenBudgets:
		a.budgets.refresh()
	case screenGoals:
		a.goals.refresh()
	case screenFriends:
		a.friends.refresh()
	case screenSettings:
		a.settings.refresh()
	}
}

func (a App) help() string {
	if a.calc.open {
		return "type expression · enter save · ↑/↓ history · ctrl+u clear · esc close"
	}
	if a.form != nil {
		return "tab next · ←/→ change option · enter save · esc cancel"
	}
	switch a.screen {
	case screenTransactions:
		return "n new · e edit · S split · t transfer · + quick · / search · f filter · F save filter · x clear · s sort · q quit"
	case screenAccounts:
		return "j/k move · n new account · e edit · d delete · q quit"
	case screenBills:
		return "j/k move · n new · e edit · p pay or record · P post due · a show all · q quit"
	case screenReports:
		return "[ ] change month · p export PDF · q quit"
	case screenBudgets:
		return "j/k move · n new budget · e edit · d delete · [ ] month · q quit"
	case screenGoals:
		return "j/k move · n new goal · e edit · c contribute · d delete · q quit"
	case screenFriends:
		if a.friends.detail {
			return "j/k move · l lend · b borrow · p settle · s split · x delete entry · esc back · q quit"
		}
		return "j/k move · enter history · n friend · s split · l lend · b borrow · p settle · d delete · q quit"
	case screenDashboard:
		return "1-9 or tab switch screens · ctrl+k commands · = calculator · ctrl+s sync · u undo · q quit"
	case screenSettings:
		if a.settings.rulesMode {
			return "n new rule · d delete · esc back · q quit"
		}
		if a.settings.tagsMode {
			return "n new tag · d delete · esc back · q quit"
		}
		if a.settings.filtersMode {
			return "d delete · esc back · q quit"
		}
		return "j/k move · enter edit or run · q quit"
	default:
		return "1-9 or tab switch screens · ctrl+k commands · = calculator · u undo · q quit"
	}
}

func (a App) headerLine() string {
	left := styleTitle.Render("finmgmt") + styleMuted.Render("  personal finance")
	right := styleMuted.Render(clock().Format("Mon Jan 2, 2006"))
	gap := a.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return fitWidth(left+strings.Repeat(" ", gap)+right, a.width)
}

func (a App) sidebar(bodyH int) string {
	innerW := sidebarWidth - 2
	lines := []string{styleMuted.Render("MENU"), ""}
	for i, name := range screenNames {
		label := pad(truncate(fmt.Sprintf("%d %s", i+1, name), innerW), innerW)
		if screen(i) == a.screen {
			lines = append(lines, styleMenuActive.Render(label))
		} else {
			lines = append(lines, styleMenu.Render(label))
		}
	}
	lines = append(lines, "", styleMuted.Render("q quit"))
	return drawBox(strings.Join(lines, "\n"), sidebarWidth, bodyH)
}

var compactLabels = []string{
	"1 Dash", "2 Txns", "3 Accts", "4 Recur", "5 Reports",
	"6 Budgets", "7 Goals", "8 Friends", "9 Settings",
}

// compactTabLayout groups the compact tab labels into rows that fit width.
func compactTabLayout(width int) [][]int {
	if width <= 0 {
		width = narrowWidth
	}
	var rows [][]int
	var cur []int
	curW := 0
	for i, label := range compactLabels {
		lw := lipgloss.Width(label)
		extra := lw
		if len(cur) > 0 {
			extra++
		}
		if len(cur) > 0 && 1+curW+extra > width {
			rows = append(rows, cur)
			cur = nil
			curW = 0
			extra = lw
		}
		cur = append(cur, i)
		curW += extra
	}
	if len(cur) > 0 {
		rows = append(rows, cur)
	}
	return rows
}

// compactTabs renders the narrow-terminal navigation strip.
func (a App) compactTabs() string {
	layout := compactTabLayout(a.width)
	lines := make([]string, 0, len(layout))
	for _, row := range layout {
		parts := make([]string, len(row))
		for j, idx := range row {
			label := compactLabels[idx]
			if screen(idx) == a.screen {
				parts[j] = styleMenuActive.Render(" " + label + " ")
			} else {
				parts[j] = styleMenu.Render(label)
			}
		}
		lines = append(lines, fitWidth(" "+strings.Join(parts, " "), a.width))
	}
	return strings.Join(lines, "\n")
}

func (a App) helpBar() string {
	text := " " + a.help()
	if a.width > 0 {
		text = pad(truncate(text, a.width), a.width)
	}
	return styleHelpBar.Render(text)
}

func (a App) statusLine() string {
	badge := a.syncBadge()
	if a.width <= 0 {
		return ""
	}
	var left string
	if a.status != "" {
		if a.isErr {
			left = styleErr.Render("✗ " + a.status)
		} else {
			left = styleGood.Render("✓ " + a.status)
		}
	}
	badgeW := lipgloss.Width(badge)
	if left == "" {
		return fitWidth(padLeft(badge, a.width), a.width)
	}
	maxLeft := a.width - badgeW - 1
	if maxLeft < 4 {
		return fitWidth(left, a.width)
	}
	if lipgloss.Width(left) > maxLeft {
		left = truncate(left, maxLeft)
	}
	gap := a.width - lipgloss.Width(left) - badgeW
	if gap < 0 {
		gap = 0
	}
	return fitWidth(left+strings.Repeat(" ", gap)+badge, a.width)
}

// ---------- command palette ----------

var paletteCommands = []string{
	"Dashboard", "Transactions", "Accounts", "Recurring (bills)", "Reports", "Budgets", "Goals", "Friends", "Settings",
	"New transaction", "New bill", "New budget", "New goal", "New friend", "Split transaction", "Split expense",
	"Lend money", "Settle up", "Transfer", "Search transactions", "Calculator",
	"Pay due bills", "Contribute to goal", "Export PDF report", "Backup now", "Sync now",
}

func (a App) paletteForm() *formModel {
	f := newForm("Command palette", []fieldSpec{
		{Label: "Command", Placeholder: "jump or act…", Suggestions: paletteCommands},
	}, nil)
	f.onApp = func(a *App) (string, error) {
		return a.runPalette(f.fields[0].value())
	}
	return f
}

func (a *App) runPalette(cmd string) (string, error) {
	c := strings.TrimSpace(cmd)
	if c == "" {
		return "", errors.New("type a command")
	}
	ranked := rankMatches(c, paletteCommands)
	if len(ranked) == 0 {
		return "", fmt.Errorf("unknown command %q", cmd)
	}
	picked := ranked[0]

	screens := map[string]screen{
		"Dashboard": screenDashboard, "Transactions": screenTransactions, "Accounts": screenAccounts,
		"Recurring (bills)": screenBills, "Reports": screenReports, "Budgets": screenBudgets,
		"Goals": screenGoals, "Friends": screenFriends, "Settings": screenSettings,
	}
	if sc, ok := screens[picked]; ok {
		a.switchScreen(sc)
		return "Switched to " + screenNames[sc], nil
	}

	dispatch := func(sc screen, key string) updateResult {
		a.switchScreen(sc)
		return a.updateScreen(keyMsg(key))
	}
	var res updateResult
	switch picked {
	case "New transaction":
		res = dispatch(screenTransactions, "n")
	case "New bill":
		res = dispatch(screenBills, "n")
	case "New budget":
		res = dispatch(screenBudgets, "n")
	case "New goal":
		res = dispatch(screenGoals, "n")
	case "New friend":
		res = dispatch(screenFriends, "n")
	case "Split transaction":
		res = dispatch(screenTransactions, "S")
	case "Split expense":
		res = dispatch(screenFriends, "s")
	case "Calculator":
		a.calc.open = true
		a.calc.input = ""
		a.calc.histIdx = -1
		a.calc.clearPreview()
		return "Calculator", nil
	case "Lend money":
		res = dispatch(screenFriends, "l")
	case "Settle up":
		res = dispatch(screenFriends, "p")
	case "Transfer":
		res = dispatch(screenTransactions, "t")
	case "Search transactions":
		res = dispatch(screenTransactions, "/")
	case "Pay due bills":
		res = dispatch(screenBills, "P")
	case "Contribute to goal":
		if len(a.goals.goals) == 0 {
			return "", errors.New("no goals yet")
		}
		res = dispatch(screenGoals, "c")
	case "Export PDF report":
		res = dispatch(screenReports, "p")
	case "Backup now":
		path, err := backup.Create(a.store.DB)
		if err != nil {
			return "", err
		}
		return "Backup written to " + path, nil
	case "Sync now":
		if err := a.triggerSync(true); err != nil {
			return "", err
		}
		return "Syncing…", nil
	default:
		return "", fmt.Errorf("unknown command %q", cmd)
	}
	if res.isErr {
		return "", errors.New(res.status)
	}
	if res.form != nil {
		a.form = res.form
	}
	a.pushUndo(res.undo)
	a.refreshCurrent()
	if res.status != "" {
		return res.status, nil
	}
	return picked, nil
}

func (a App) View() string {
	if a.width == 0 || a.height == 0 {
		return "loading…"
	}
	bodyH := a.bodyHeight()
	contentW := a.contentWidth()
	innerW := contentW - 2
	innerH := bodyH - 2

	var content string
	if a.calc.open {
		content = a.calc.view(innerW, innerH, a.store.CurrencySymbol())
	} else if a.form != nil {
		content = a.form.view(innerW)
	} else {
		switch a.screen {
		case screenDashboard:
			content = a.dashboard.view(innerW, innerH)
		case screenTransactions:
			content = a.transactions.view(innerW, innerH)
		case screenAccounts:
			content = a.accounts.view(innerW, innerH)
		case screenBills:
			content = a.bills.view(innerW, innerH)
		case screenReports:
			content = a.reports.view(innerW, innerH)
		case screenBudgets:
			content = a.budgets.view(innerW, innerH)
		case screenGoals:
			content = a.goals.view(innerW, innerH)
		case screenFriends:
			content = a.friends.view(innerW, innerH)
		case screenSettings:
			content = a.settings.view(innerW, innerH)
		}
	}

	body := drawBox(content, contentW, bodyH)
	if a.width >= narrowWidth {
		body = lipgloss.JoinHorizontal(lipgloss.Top, a.sidebar(bodyH), " ", body)
	}
	lines := []string{a.headerLine()}
	if a.width < narrowWidth {
		lines = append(lines, a.compactTabs())
	}
	lines = append(lines, body, a.statusLine(), a.helpBar())
	return strings.Join(lines, "\n")
}
