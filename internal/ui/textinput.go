package ui

import (
	"strings"
)

// TextInput is a pure, testable single-line text input model.
type TextInput struct {
	Value       string
	Cursor      int // byte offset of cursor
	Placeholder string
	Masked      bool // password-style masking
	MaskChar    rune
	Focused     bool
	Error       string // validation error shown below the field
	Label       string
	Width       int
	maxLen      int
}

// NewTextInput creates a text input with the given label.
func NewTextInput(label, placeholder string, width int) TextInput {
	return TextInput{
		Label:       label,
		Placeholder: placeholder,
		Width:       width,
		MaskChar:    '•',
		maxLen:      256,
	}
}

// SetValue replaces the input value and moves the cursor to the end.
func (ti *TextInput) SetValue(v string) {
	ti.Value = v
	ti.Cursor = len(v)
}

// Insert inserts text at the cursor position.
func (ti *TextInput) Insert(s string) {
	if ti.maxLen > 0 && len(ti.Value)+len(s) > ti.maxLen {
		return
	}
	ti.Value = ti.Value[:ti.Cursor] + s + ti.Value[ti.Cursor:]
	ti.Cursor += len(s)
}

// Backspace deletes the character before the cursor.
func (ti *TextInput) Backspace() {
	if ti.Cursor == 0 {
		return
	}
	// Find the start of the previous rune.
	prev := ti.Cursor - 1
	for prev > 0 && (ti.Value[prev]&0xC0) == 0x80 {
		prev--
	}
	ti.Value = ti.Value[:prev] + ti.Value[ti.Cursor:]
	ti.Cursor = prev
}

// Delete deletes the character at the cursor.
func (ti *TextInput) Delete() {
	if ti.Cursor >= len(ti.Value) {
		return
	}
	// Find the end of the current rune.
	next := ti.Cursor + 1
	for next < len(ti.Value) && (ti.Value[next]&0xC0) == 0x80 {
		next++
	}
	ti.Value = ti.Value[:ti.Cursor] + ti.Value[next:]
}

// MoveLeft moves the cursor one rune left.
func (ti *TextInput) MoveLeft() {
	if ti.Cursor == 0 {
		return
	}
	ti.Cursor--
	for ti.Cursor > 0 && (ti.Value[ti.Cursor]&0xC0) == 0x80 {
		ti.Cursor--
	}
}

// MoveRight moves the cursor one rune right.
func (ti *TextInput) MoveRight() {
	if ti.Cursor >= len(ti.Value) {
		return
	}
	ti.Cursor++
	for ti.Cursor < len(ti.Value) && (ti.Value[ti.Cursor]&0xC0) == 0x80 {
		ti.Cursor++
	}
}

// MoveHome moves the cursor to the start.
func (ti *TextInput) MoveHome() { ti.Cursor = 0 }

// MoveEnd moves the cursor to the end.
func (ti *TextInput) MoveEnd() { ti.Cursor = len(ti.Value) }

// DisplayValue returns the value as displayed (masked if Masked is true).
func (ti *TextInput) DisplayValue() string {
	if !ti.Masked || ti.Value == "" {
		return ti.Value
	}
	return strings.Repeat(string(ti.MaskChar), len([]rune(ti.Value)))
}

// Render draws the input field.
func (ti TextInput) Render(s Styles, width int) string {
	if width <= 0 {
		width = ti.Width
	}
	if width <= 0 {
		width = 40
	}

	var b strings.Builder
	prefix := "  "
	labelStyle := s.FieldLabel
	if ti.Focused {
		if s.Theme.ASCII {
			prefix = s.Cursor.Render("> ")
		} else {
			prefix = s.Cursor.Render("▌ ")
		}
		labelStyle = s.Cursor
	}

	if ti.Label != "" {
		b.WriteString(prefix + labelStyle.Render(ti.Label) + "\n")
	}

	display := ti.DisplayValue()
	if display == "" && ti.Placeholder != "" {
		display = s.Muted.Render(ti.Placeholder)
	}

	// Build the input line with a visible cursor.
	cursorChar := "█"
	if s.Theme.ASCII {
		cursorChar = "_"
	}

	var inputLine string
	if ti.Focused {
		// Insert cursor marker at the cursor position.
		runes := []rune(display)
		cursorPos := len([]rune(ti.Value[:ti.Cursor]))
		if ti.Masked {
			cursorPos = len([]rune(ti.Value[:ti.Cursor]))
		}
		if cursorPos > len(runes) {
			cursorPos = len(runes)
		}
		var sb strings.Builder
		sb.WriteString(string(runes[:cursorPos]))
		sb.WriteString(cursorChar)
		if cursorPos < len(runes) {
			sb.WriteString(string(runes[cursorPos:]))
		}
		inputLine = sb.String()
		inputLine = s.InputFocused.Render(inputLine)
	} else {
		inputLine = s.Input.Render(display)
	}

	// Frame the input.
	innerWidth := width - 4
	if innerWidth < 10 {
		innerWidth = 10
	}
	inputLine = TruncateANSI(inputLine, innerWidth, s.Theme.ASCII)
	b.WriteString(prefix + inputLine + "\n")

	if ti.Error != "" {
		b.WriteString(prefix + s.FieldError.Render(Truncate(ti.Error, width-2, s.Theme.ASCII)) + "\n")
	}

	return b.String()
}

// FieldError is a validation error attached to a form field.
type FieldError struct {
	Field   string
	Message string
}

// FormField describes one field in a form.
type FormField struct {
	Key      string
	Label    string
	Input    TextInput
	Error    string
	ReadOnly bool
	Hidden   bool // password field
}

// FormModel is a pure, testable multi-field form.
type FormModel struct {
	Fields []FormField
	Focus  int
	Title  string
	Width  int
}

// NewForm creates a form model.
func NewForm(title string, width int) FormModel {
	return FormModel{Title: title, Width: width}
}

// AddField appends a field to the form.
func (f *FormModel) AddField(key, label, placeholder string, masked bool) {
	input := NewTextInput(label, placeholder, f.Width)
	input.Masked = masked
	f.Fields = append(f.Fields, FormField{
		Key:   key,
		Label: label,
		Input: input,
	})
}

// FocusedField returns the currently focused field.
func (f *FormModel) FocusedField() *FormField {
	if f.Focus < 0 || f.Focus >= len(f.Fields) {
		return nil
	}
	return &f.Fields[f.Focus]
}

// NextField moves focus to the next field.
func (f *FormModel) NextField() {
	if len(f.Fields) == 0 {
		return
	}
	f.Focus = (f.Focus + 1) % len(f.Fields)
}

// PrevField moves focus to the previous field.
func (f *FormModel) PrevField() {
	if len(f.Fields) == 0 {
		return
	}
	f.Focus = (f.Focus - 1 + len(f.Fields)) % len(f.Fields)
}

// SetError sets the validation error on a field by key.
func (f *FormModel) SetError(key, message string) {
	for i := range f.Fields {
		if f.Fields[i].Key == key {
			f.Fields[i].Error = message
			f.Fields[i].Input.Error = message
			return
		}
	}
}

// ClearErrors removes all validation errors.
func (f *FormModel) ClearErrors() {
	for i := range f.Fields {
		f.Fields[i].Error = ""
		f.Fields[i].Input.Error = ""
	}
}

// HasErrors reports whether any field has a validation error.
func (f *FormModel) HasErrors() bool {
	for _, field := range f.Fields {
		if field.Error != "" {
			return true
		}
	}
	return false
}

// Value returns the value of a field by key.
func (f *FormModel) Value(key string) string {
	for _, field := range f.Fields {
		if field.Key == key {
			return field.Input.Value
		}
	}
	return ""
}

// SetValue sets the value of a field by key.
func (f *FormModel) SetValue(key, value string) {
	for i := range f.Fields {
		if f.Fields[i].Key == key {
			f.Fields[i].Input.SetValue(value)
			return
		}
	}
}

// Render draws the entire form.
func (f FormModel) Render(s Styles, width int) string {
	if width <= 0 {
		width = f.Width
	}
	var b strings.Builder
	if f.Title != "" {
		b.WriteString(s.Title.Render(f.Title) + "\n\n")
	}
	for i, field := range f.Fields {
		input := field.Input
		input.Focused = (i == f.Focus)
		input.Error = field.Error
		b.WriteString(input.Render(s, width))
		b.WriteString("\n")
	}
	return b.String()
}
