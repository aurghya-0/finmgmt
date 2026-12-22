package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/backup"
	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

type settingItem struct {
	key      string
	label    string
	value    string
	editable bool
	action   string
}

type settingsModel struct {
	store  *store.Store
	sym    string
	items  []settingItem
	cursor int
	offset int
}

func newSettings(s *store.Store) settingsModel {
	m := settingsModel{store: s}
	m.refresh()
	return m
}

func (m *settingsModel) refresh() {
	m.sym = m.store.CurrencySymbol()
	def := m.store.GetSetting("default_account", "")
	if def == "" {
		if auto := m.store.DefaultAccountName(); auto != "" {
			def = auto + " (auto)"
		} else {
			def = "(auto)"
		}
	}
	latest := "never"
	if path, err := backup.Latest(); err == nil && path != "" {
		latest = filepath.Base(path)
	}
	dataDir, _ := config.DataDir()
	dbPath, _ := config.DBPath()
	m.items = []settingItem{
		{key: "currency", label: "Currency", value: fmt.Sprintf("%s (%s)", m.store.Currency(), m.sym), editable: true, action: "edit"},
		{key: "default_account", label: "Default account", value: def, editable: true, action: "edit"},
		{key: "backup", label: "Backup now", value: "last: " + latest, editable: true, action: "run"},
		{key: "data_dir", label: "Data folder", value: dataDir},
		{key: "db_path", label: "Database", value: dbPath},
	}
	ensureVisible(&m.cursor, &m.offset, len(m.items), 1)
}

func (m *settingsModel) update(msg tea.KeyMsg, h int) updateResult {
	rows := h - listChrome
	switch msg.String() {
	case "j", "down":
		if m.cursor < len(m.items)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "enter", "e":
		if len(m.items) > 0 {
			item := m.items[m.cursor]
			if !item.editable {
				return updateResult{status: "This setting is read-only"}
			}
			switch item.key {
			case "currency":
				return updateResult{form: m.currencyForm()}
			case "default_account":
				return updateResult{form: m.accountForm()}
			case "backup":
				return updateResult{form: m.backupForm()}
			}
		}
	}
	ensureVisible(&m.cursor, &m.offset, len(m.items), rows)
	return updateResult{}
}

func (m *settingsModel) view(w, h int) string {
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render("Settings"))
	b.WriteString("  " + styleMuted.Render("enter a row to edit it"))
	b.WriteString("\n\n")

	const labelW, actionW = 18, 7
	valueW := w - labelW - actionW - 4
	if valueW < 10 {
		valueW = 10
	}
	cols := []tableCol{
		{Title: "SETTING", Width: labelW},
		{Title: "VALUE", Width: valueW},
		{Title: "ACTION", Width: actionW, Right: true},
	}
	b.WriteString(tableHeader(cols, w) + "\n")
	b.WriteString(tableSep(w) + "\n")
	for i := m.offset; i < len(m.items) && i < m.offset+rows; i++ {
		it := m.items[i]
		idx, st := 1, styleMuted
		if it.editable {
			idx, st = -1, styleMuted
		}
		b.WriteString(tableRow([]string{it.label, it.value, it.action}, cols, w, i == m.cursor, idx, st) + "\n")
	}
	return fitLines(b.String(), h)
}

func (m *settingsModel) currencyForm() *formModel {
	specs := []fieldSpec{
		{Label: "Currency", Options: money.Codes(), Value: m.store.Currency()},
	}
	return newForm("Currency", specs, func(v []string) (string, error) {
		code := strings.ToUpper(strings.TrimSpace(v[0]))
		if !money.Known(code) {
			return "", fmt.Errorf("unknown currency %q", code)
		}
		if err := m.store.SetSetting("currency", code); err != nil {
			return "", err
		}
		return "Currency set to " + code + " (" + money.Symbol(code) + ")", nil
	})
}

func (m *settingsModel) accountForm() *formModel {
	options := append([]string{optionAuto}, m.store.AccountNames()...)
	value := m.store.GetSetting("default_account", "")
	if value == "" {
		value = optionAuto
	}
	specs := []fieldSpec{
		{Label: "Default account", Options: options, Value: value},
	}
	return newForm("Default account", specs, func(v []string) (string, error) {
		name := strings.TrimSpace(v[0])
		if name == "" {
			if err := m.store.SetSetting("default_account", ""); err != nil {
				return "", err
			}
			return "Default account cleared (first account is used)", nil
		}
		acc, err := m.store.AccountByName(name)
		if err != nil {
			return "", fmt.Errorf("unknown account %q", name)
		}
		if err := m.store.SetSetting("default_account", acc.Name); err != nil {
			return "", err
		}
		return "Default account set to " + acc.Name, nil
	})
}

func (m *settingsModel) backupForm() *formModel {
	return newConfirm("Create a backup of the database now?", func() (string, error) {
		path, err := backup.Create(m.store.DB)
		if err != nil {
			return "", err
		}
		return "Backup written to " + filepath.Base(path), nil
	})
}
