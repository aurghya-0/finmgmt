package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// Sentinel option values that mean "no value".
const (
	optionNone = "(none)"
	optionAuto = "(auto)"
	optionAny  = "(any)"
)

type fieldSpec struct {
	Label       string
	Value       string
	Placeholder string
	Suggestions []string
	Options     []string           // when non-empty the field is a selector or multi-select
	Multi       bool               // when true, Options is a toggleable multi-select list
	Validate    func(string) error // optional inline validator for text fields
}

type field struct {
	label       string
	input       textinput.Model
	options     []string
	selected    int
	multi       bool
	multiCursor int
	multiChosen []bool
	validate    func(string) error
}

func (f *field) isSelect() bool { return !f.multi && len(f.options) > 0 }
func (f *field) isMulti() bool  { return f.multi }

func splitFieldList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func (f *field) selectedNames() []string {
	if !f.isMulti() {
		return nil
	}
	var out []string
	for i, on := range f.multiChosen {
		if on && i < len(f.options) {
			out = append(out, f.options[i])
		}
	}
	return out
}

func (f *field) value() string {
	if f.isMulti() {
		return strings.Join(f.selectedNames(), ", ")
	}
	if f.isSelect() {
		if f.selected < 0 || f.selected >= len(f.options) {
			return ""
		}
		switch v := f.options[f.selected]; v {
		case optionNone, optionAuto, optionAny:
			return ""
		default:
			return v
		}
	}
	return f.input.Value()
}

// formModel is a small modal form: text inputs and selectors plus enter/esc
// handling. A form with no fields acts as a yes/no confirmation.
type formModel struct {
	title     string
	fields    []field
	focus     int
	err       string
	errAt     int // field index the error belongs to; -1 when form-level
	onSubmit  func([]string) (string, error)
	onConfirm func() (string, error)
	// undo, when set, restores whatever the action removed.
	undo func() (string, error)
	// onApp runs at submit time against the live App, for actions that change
	// UI state (filters, navigation) rather than only the database.
	onApp func(*App) (string, error)
}

func newForm(title string, specs []fieldSpec, onSubmit func([]string) (string, error)) *formModel {
	f := &formModel{title: title, onSubmit: onSubmit, errAt: -1}
	for _, sp := range specs {
		fl := field{label: sp.Label, validate: sp.Validate}
		switch {
		case sp.Multi:
			fl.multi = true
			fl.options = sp.Options
			fl.multiChosen = make([]bool, len(sp.Options))
			for _, want := range splitFieldList(sp.Value) {
				for i, o := range sp.Options {
					if strings.EqualFold(o, want) {
						fl.multiChosen[i] = true
						break
					}
				}
			}
		case len(sp.Options) > 0:
			fl.options = sp.Options
			for i, o := range sp.Options {
				if strings.EqualFold(o, sp.Value) {
					fl.selected = i
					break
				}
			}
		default:
			ti := textinput.New()
			ti.Placeholder = sp.Placeholder
			ti.CharLimit = 200
			ti.Prompt = ""
			ti.SetValue(sp.Value)
			if len(sp.Suggestions) > 0 {
				ti.ShowSuggestions = true
				ti.SetSuggestions(sp.Suggestions)
			}
			fl.input = ti
		}
		f.fields = append(f.fields, fl)
	}
	f.focusFirstText()
	return f
}

func newConfirm(title string, onConfirm func() (string, error)) *formModel {
	return &formModel{title: title, onConfirm: onConfirm, errAt: -1}
}

func (f *formModel) focusFirstText() {
	for i := range f.fields {
		if !f.fields[i].isSelect() && !f.fields[i].isMulti() {
			f.fields[i].input.Focus()
			f.focus = i
			return
		}
	}
}

func (f *formModel) moveFocus(delta int) {
	if len(f.fields) == 0 {
		return
	}
	f.focusField((f.focus + delta + len(f.fields)) % len(f.fields))
}

// focusField moves focus to field i, updating text-input focus state.
func (f *formModel) focusField(i int) {
	if i < 0 || i >= len(f.fields) || i == f.focus {
		return
	}
	if !f.fields[f.focus].isSelect() && !f.fields[f.focus].isMulti() {
		f.fields[f.focus].input.Blur()
	}
	f.focus = i
	if !f.fields[i].isSelect() && !f.fields[i].isMulti() {
		f.fields[i].input.Focus()
		f.fields[i].input.CursorEnd()
	}
	f.clearErr()
}

func (f *formModel) cycleOption(delta int) {
	fl := &f.fields[f.focus]
	if !fl.isSelect() {
		return
	}
	fl.selected = (fl.selected + delta + len(fl.options)) % len(fl.options)
}

// validateField runs the inline validator for field i, if any. On failure the
// error is attached to that field for display.
func (f *formModel) validateField(i int) error {
	if i < 0 || i >= len(f.fields) {
		return nil
	}
	fl := &f.fields[i]
	if fl.validate == nil || fl.isSelect() || fl.isMulti() {
		return nil
	}
	if err := fl.validate(fl.value()); err != nil {
		f.err = err.Error()
		f.errAt = i
		return err
	}
	return nil
}

// validateAll validates every text field and reports the first problem.
func (f *formModel) validateAll() error {
	for i := range f.fields {
		if err := f.validateField(i); err != nil {
			return err
		}
	}
	return nil
}

func (f *formModel) clearErr() {
	f.err = ""
	f.errAt = -1
}

func (f *formModel) update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyMsg); ok && len(f.fields) > 0 {
		switch k.String() {
		case "tab", "down":
			if f.validateField(f.focus) != nil {
				return nil
			}
			f.clearErr()
			f.moveFocus(1)
			return nil
		case "shift+tab", "up":
			f.clearErr()
			f.moveFocus(-1)
			return nil
		}
		if f.fields[f.focus].isMulti() {
			fl := &f.fields[f.focus]
			switch k.String() {
			case "left", "h":
				if len(fl.options) > 0 {
					fl.multiCursor = (fl.multiCursor - 1 + len(fl.options)) % len(fl.options)
				}
			case "right", "l":
				if len(fl.options) > 0 {
					fl.multiCursor = (fl.multiCursor + 1) % len(fl.options)
				}
			case " ", "space":
				if len(fl.options) > 0 && fl.multiCursor >= 0 && fl.multiCursor < len(fl.multiChosen) {
					fl.multiChosen[fl.multiCursor] = !fl.multiChosen[fl.multiCursor]
				}
			}
			return nil
		}
		if f.fields[f.focus].isSelect() {
			switch k.String() {
			case "left", "h":
				f.cycleOption(-1)
			case "right", "l":
				f.cycleOption(1)
			}
			// Printable keys do not edit a selector.
			return nil
		}
	}
	if len(f.fields) == 0 {
		return nil
	}
	fl := &f.fields[f.focus]
	before := fl.value()
	var cmd tea.Cmd
	fl.input, cmd = fl.input.Update(msg)
	if fl.value() != before && f.err != "" && f.errAt == f.focus {
		f.clearErr()
	}
	return cmd
}

func (f *formModel) values() []string {
	values := make([]string, len(f.fields))
	for i := range f.fields {
		values[i] = f.fields[i].value()
	}
	return values
}

func (f *formModel) submit() (string, error) {
	if f.onConfirm != nil {
		return f.onConfirm()
	}
	return f.onSubmit(f.values())
}

func (f *formModel) view(w int) string {
	boxW := w
	if boxW > 72 {
		boxW = 72
	}
	if boxW < 32 {
		boxW = 32
	}
	innerW := boxW - 2
	inputW := innerW - 4
	if inputW < 8 {
		inputW = 8
	}

	lines := []string{styleTitle.Render(f.title), ""}
	if len(f.fields) == 0 {
		lines = append(lines, "Press enter to confirm, esc to cancel.")
	}
	for i := range f.fields {
		if !f.fields[i].isSelect() && !f.fields[i].isMulti() {
			f.fields[i].input.Width = inputW
		}
	}
	hasMulti := false
	for i, fl := range f.fields {
		if fl.isMulti() {
			hasMulti = true
		}
		marker := "  "
		labelStyle := styleLabel
		if i == f.focus {
			marker = "▸ "
			labelStyle = styleAccentLabel
		}
		lines = append(lines, marker+labelStyle.Render(fl.label))
		switch {
		case fl.isMulti():
			arrow := styleMuted
			if i == f.focus {
				arrow = styleAccentLabel
			}
			if len(fl.options) == 0 {
				lines = append(lines, "  "+styleMuted.Render("(no saved friends yet)"))
			} else {
				mark := "[ ]"
				if fl.multiCursor < len(fl.multiChosen) && fl.multiChosen[fl.multiCursor] {
					mark = "[x]"
				}
				val := truncate(mark+" "+fl.options[fl.multiCursor], inputW)
				lines = append(lines, "  "+arrow.Render("‹")+" "+val+" "+arrow.Render("›"))
				if sel := strings.Join(fl.selectedNames(), ", "); sel != "" {
					lines = append(lines, "    "+styleMuted.Render("selected: "+truncate(sel, inputW)))
				}
			}
		case fl.isSelect():
			val := truncate(fl.options[fl.selected], inputW)
			arrow := styleMuted
			if i == f.focus {
				arrow = styleAccentLabel
			}
			lines = append(lines, "  "+arrow.Render("‹")+" "+val+" "+arrow.Render("›"))
		default:
			lines = append(lines, "  "+fl.input.View())
		}
		if f.err != "" && f.errAt == i {
			lines = append(lines, "    "+styleErr.Render(f.err))
		}
		if i != len(f.fields)-1 {
			lines = append(lines, "")
		}
	}
	if f.err != "" && f.errAt < 0 {
		lines = append(lines, "", styleErr.Render(f.err))
	}
	help := "tab next · ←/→ change option · enter save · esc cancel"
	if hasMulti {
		help = "tab next · ←/→ option · space toggle · enter save · esc cancel"
	}
	lines = append(lines, "", styleHelp.Render(help))
	boxed := drawBox(strings.Join(lines, "\n"), boxW, len(lines)+2)
	if left := (w - boxW) / 2; left > 0 {
		parts := strings.Split(boxed, "\n")
		for i := range parts {
			parts[i] = strings.Repeat(" ", left) + parts[i]
		}
		boxed = strings.Join(parts, "\n")
	}
	return boxed
}
