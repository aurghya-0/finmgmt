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
	screenSettings
	screenCount
)

var screenNames = []string{
	"Dashboard", "Transactions", "Accounts", "Bills",
	"Reports", "Budgets", "Goals", "Settings",
}

const sidebarWidth = 18

type updateResult struct {
	status string
	isErr  bool
	form   *formModel
	undo   func() (string, error)
	cmd    tea.Cmd
}

// App is the root Bubble Tea model.
type App struct {
	store  *store.Store
	width  int
	height int
	screen screen
	status string
	isErr  bool
	undo   func() (string, error)

	dashboard    dashboardModel
	transactions transactionsModel
	accounts     accountsModel
	bills        billsModel
	reports      reportsModel
	budgets      budgetsModel
	goals        goalsModel
	settings     settingsModel

	form *formModel
}

// New builds the TUI model.
func New(s *store.Store) App {
	a := App{store: s}
	a.dashboard = newDashboard(s)
	a.transactions = newTransactions(s)
	a.accounts = newAccounts(s)
	a.bills = newBills(s)
	a.reports = newReports(s)
	a.budgets = newBudgets(s)
	a.goals = newGoals(s)
	a.settings = newSettings(s)
	return a
}

// Run starts the TUI until the user quits.
func Run(s *store.Store) error {
	p := tea.NewProgram(New(s), tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err := p.Run()
	return err
}

func (a App) Init() tea.Cmd { return nil }

func (a App) bodyHeight() int {
	h := a.height - 3
	if h < 5 {
		h = 5
	}
	return h
}

func (a App) contentWidth() int {
	if a.width < 70 {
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

func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		return a, nil
	case tea.MouseMsg:
		return a.updateMouse(msg)
	case tea.KeyMsg:
		if a.form != nil {
			return a.updateForm(msg)
		}
		switch msg.String() {
		case "ctrl+c", "q":
			return a, tea.Quit
		case "ctrl+k":
			a.form = a.paletteForm()
			return a, nil
		case "u":
			if a.undo == nil {
				a.status = "Nothing to undo"
				return a, nil
			}
			status, err := a.undo()
			a.undo = nil
			a.isErr = err != nil
			if err != nil {
				a.status = err.Error()
			} else {
				a.status = status
			}
			a.refreshAll()
			return a, nil
		case "1", "2", "3", "4", "5", "6", "7", "8":
			a.screen = screen(msg.String()[0] - '1')
			a.status = ""
			a.refreshCurrent()
			return a, nil
		case "tab":
			a.screen = (a.screen + 1) % screenCount
			a.status = ""
			a.refreshCurrent()
			return a, nil
		case "shift+tab":
			a.screen = (a.screen - 1 + screenCount) % screenCount
			a.status = ""
			a.refreshCurrent()
			return a, nil
		}
		res := a.updateScreen(msg)
		if res.status != "" {
			a.status, a.isErr = res.status, res.isErr
		}
		if res.form != nil {
			a.form = res.form
		}
		if res.undo != nil {
			a.undo = res.undo
		}
		return a, res.cmd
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
		if res.status != "" {
			a.status = res.status
		}
		return a, nil
	}
	// Sidebar clicks: items start two lines below the panel's top border.
	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft &&
		a.width >= 70 && msg.X < sidebarWidth {
		if idx := msg.Y - 4; idx >= 0 && idx < len(screenNames) {
			a.screen = screen(idx)
			a.status = ""
			a.refreshCurrent()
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
		if f.onApp != nil {
			status, err := f.onApp(&a)
			if err != nil {
				f.err = err.Error()
				return a, nil
			}
			if a.form == f {
				a.form = nil
			}
			a.status, a.isErr = status, false
			return a, nil
		}
		status, err := f.submit()
		if err != nil {
			f.err = err.Error()
			return a, nil
		}
		if f.undo != nil {
			a.undo = f.undo
		}
		a.form = nil
		a.status, a.isErr = status, false
		a.refreshAll()
		return a, nil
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
	a.settings.refresh()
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
	case screenSettings:
		a.settings.refresh()
	}
}

func (a App) help() string {
	if a.form != nil {
		return "tab next · ←/→ change option · enter save · esc cancel"
	}
	switch a.screen {
	case screenTransactions:
		return "n new · e edit · t transfer · + quick · / search · f filter · x clear · s sort · [ ] month · q quit"
	case screenAccounts:
		return "j/k move · n new account · e edit · d delete · q quit"
	case screenBills:
		return "j/k move · n new bill · e edit · p pay · P post due · a show all · q quit"
	case screenReports:
		return "[ ] change month · p export PDF · q quit"
	case screenBudgets:
		return "j/k move · n new budget · e edit · d delete · [ ] month · q quit"
	case screenGoals:
		return "j/k move · n new goal · e edit · c contribute · d delete · q quit"
	case screenSettings:
		return "j/k move · enter edit or run · q quit"
	default:
		return "1-8 or tab switch screens · ctrl+k commands · u undo · q quit"
	}
}

func (a App) headerLine() string {
	left := styleTitle.Render("finmgmt") + styleMuted.Render("  personal finance")
	right := styleMuted.Render(time.Now().Format("Mon Jan 2, 2006"))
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

func (a App) helpBar() string {
	text := " " + a.help()
	if a.width > 0 {
		text = pad(truncate(text, a.width), a.width)
	}
	return styleHelpBar.Render(text)
}

func (a App) statusLine() string {
	if a.status == "" {
		return ""
	}
	var line string
	if a.isErr {
		line = styleErr.Render("✗ " + a.status)
	} else {
		line = styleGood.Render("✓ " + a.status)
	}
	return fitWidth(line, a.width)
}

// ---------- command palette ----------

var paletteCommands = []string{
	"Dashboard", "Transactions", "Accounts", "Bills", "Reports", "Budgets", "Goals", "Settings",
	"New transaction", "New bill", "Transfer", "Search transactions", "Backup now",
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
	c := strings.ToLower(strings.TrimSpace(cmd))
	if c == "" {
		return "", errors.New("type a command")
	}
	match := strings.HasPrefix
	var res updateResult
	switch {
	case match(c, "dash"):
		a.screen = screenDashboard
	case match(c, "trans"):
		a.screen = screenTransactions
	case match(c, "acc"):
		a.screen = screenAccounts
	case match(c, "bill"):
		a.screen = screenBills
	case match(c, "rep"):
		a.screen = screenReports
	case match(c, "bud"):
		a.screen = screenBudgets
	case match(c, "goal"):
		a.screen = screenGoals
	case match(c, "set"):
		a.screen = screenSettings
	case match(c, "new t") || c == "add":
		a.screen = screenTransactions
		a.transactions.refresh()
		res = a.updateScreen(keyMsg("n"))
	case match(c, "new b"):
		a.screen = screenBills
		a.bills.refresh()
		res = a.updateScreen(keyMsg("n"))
	case match(c, "transfer"):
		a.screen = screenTransactions
		res = a.updateScreen(keyMsg("t"))
	case match(c, "search"):
		a.screen = screenTransactions
		res = a.updateScreen(keyMsg("/"))
	case match(c, "backup"):
		path, err := backup.Create(a.store.DB)
		if err != nil {
			return "", err
		}
		return "Backup written to " + path, nil
	default:
		return "", fmt.Errorf("unknown command %q", cmd)
	}
	a.form = res.form
	a.refreshCurrent()
	return "Switched to " + screenNames[a.screen], nil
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
	if a.form != nil {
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
		case screenSettings:
			content = a.settings.view(innerW, innerH)
		}
	}

	body := drawBox(content, contentW, bodyH)
	if a.width >= 70 {
		body = lipgloss.JoinHorizontal(lipgloss.Top, a.sidebar(bodyH), " ", body)
	}
	return strings.Join([]string{a.headerLine(), body, a.statusLine(), a.helpBar()}, "\n")
}
