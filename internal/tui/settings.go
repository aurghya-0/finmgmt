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
	store        *store.Store
	sym          string
	items        []settingItem
	cursor       int
	offset       int
	rulesMode    bool
	rules        rulesModel
	tagsMode     bool
	tags         tagsModel
	filtersMode  bool
	savedFilters savedFiltersModel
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
	ruleCount := 0
	if rules, err := m.store.Rules(); err == nil {
		ruleCount = len(rules)
	}
	tagCount := 0
	if tags, err := m.store.Tags(); err == nil {
		tagCount = len(tags)
	}
	filterCount := 0
	if fs, err := m.store.SavedFilters(); err == nil {
		filterCount = len(fs)
	}
	m.items = []settingItem{
		{key: "currency", label: "Currency", value: fmt.Sprintf("%s (%s)", m.store.Currency(), m.sym), editable: true, action: "edit"},
		{key: "default_account", label: "Default account", value: def, editable: true, action: "edit"},
		{key: "theme", label: "Theme", value: themeNameOrDefault(m.store.GetSetting("theme", "")), editable: true, action: "edit"},
		{key: "rules", label: "Import rules", value: fmt.Sprintf("%d rule(s)", ruleCount), editable: true, action: "open"},
		{key: "tags", label: "Tags", value: fmt.Sprintf("%d tag(s)", tagCount), editable: true, action: "open"},
		{key: "saved_filters", label: "Saved filters", value: fmt.Sprintf("%d filter(s)", filterCount), editable: true, action: "open"},
		{key: "backup", label: "Backup now", value: "last: " + latest, editable: true, action: "run"},
		{key: "data_dir", label: "Data folder", value: dataDir},
		{key: "db_path", label: "Database", value: dbPath},
	}
	switch {
	case m.rulesMode:
		m.rules.refresh()
		return
	case m.tagsMode:
		m.tags.refresh()
		return
	case m.filtersMode:
		m.savedFilters.refresh()
		return
	}
	ensureVisible(&m.cursor, &m.offset, len(m.items), 1)
}

func (m *settingsModel) update(msg tea.KeyMsg, h int) updateResult {
	if m.rulesMode {
		if msg.String() == "esc" {
			cursor, offset := m.cursor, m.offset
			m.rulesMode = false
			m.refresh()
			m.cursor, m.offset = cursor, offset
			return updateResult{status: "Settings"}
		}
		return m.rules.update(msg, h)
	}
	if m.tagsMode {
		if msg.String() == "esc" {
			cursor, offset := m.cursor, m.offset
			m.tagsMode = false
			m.refresh()
			m.cursor, m.offset = cursor, offset
			return updateResult{status: "Settings"}
		}
		return m.tags.update(msg, h)
	}
	if m.filtersMode {
		if msg.String() == "esc" {
			cursor, offset := m.cursor, m.offset
			m.filtersMode = false
			m.refresh()
			m.cursor, m.offset = cursor, offset
			return updateResult{status: "Settings"}
		}
		return m.savedFilters.update(msg, h)
	}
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
			case "theme":
				return updateResult{form: m.themeForm()}
			case "rules":
				m.rules = newRules(m.store)
				m.rulesMode = true
				return updateResult{}
			case "tags":
				m.tags = newTags(m.store)
				m.tagsMode = true
				return updateResult{}
			case "saved_filters":
				m.savedFilters = newSavedFilters(m.store)
				m.filtersMode = true
				return updateResult{}
			case "backup":
				return updateResult{form: m.backupForm()}
			}
		}
	}
	ensureVisible(&m.cursor, &m.offset, len(m.items), rows)
	return updateResult{}
}

func (m *settingsModel) view(w, h int) string {
	if m.rulesMode {
		return m.rules.view(w, h)
	}
	if m.tagsMode {
		return m.tags.view(w, h)
	}
	if m.filtersMode {
		return m.savedFilters.view(w, h)
	}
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

// themeNameOrDefault maps an unset or unknown theme setting to the default.
func themeNameOrDefault(name string) string {
	for _, n := range themeNames {
		if n == name {
			return n
		}
	}
	return themeDefault
}

func (m *settingsModel) themeForm() *formModel {
	specs := []fieldSpec{
		{Label: "Theme", Options: themeNames, Value: themeNameOrDefault(m.store.GetSetting("theme", ""))},
	}
	return newForm("Theme", specs, func(v []string) (string, error) {
		name := strings.ToLower(strings.TrimSpace(v[0]))
		valid := false
		for _, n := range themeNames {
			if n == name {
				valid = true
				break
			}
		}
		if !valid {
			return "", fmt.Errorf("unknown theme %q", v[0])
		}
		if err := m.store.SetSetting("theme", name); err != nil {
			return "", err
		}
		applyTheme(name)
		return "Theme set to " + name, nil
	})
}
