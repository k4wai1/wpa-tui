package screens

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
	wpa "github.com/k4wai1/wpa-tui/internal/config/wpa"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

// SavedState represents the loading state of the Saved screen.
type SavedState int

const (
	SavedLoading SavedState = iota
	SavedReady
	SavedEmpty
	SavedError
)

// SavedAction identifies an action on a saved profile.
type SavedAction int

const (
	SavedActionNone SavedAction = iota
	SavedActionConnect
	SavedActionEdit
	SavedActionForget
	SavedActionToggleAuto
	SavedActionMoveUp
	SavedActionMoveDown
)

// SavedModel is the pure, testable model for the Saved screen (spec 004).
type SavedModel struct {
	BaseScreen

	State    SavedState
	Profiles []backend.Profile
	Cursor   int
	Offset   int
	Error    *backend.Error
	ReadOnly bool

	// Editor state
	Editing bool
	Editor  *ProfileEditorModel

	// Action menu
	ShowActions bool
	ActionIndex int
}

// NewSavedModel creates a new Saved screen model.
func NewSavedModel() *SavedModel {
	return &SavedModel{State: SavedLoading}
}

// Title returns the screen title.
func (m *SavedModel) Title() string { return "Saved" }

// HelpEntries returns contextual help for the Saved screen.
func (m *SavedModel) HelpEntries() []ui.HelpEntry {
	if m.Editing && m.Editor != nil {
		return m.Editor.HelpEntries()
	}
	if m.ShowActions {
		return []ui.HelpEntry{
			{Key: "↑/↓", Desc: "Select action"},
			{Key: "Enter", Desc: "Confirm"},
			{Key: "Esc", Desc: "Cancel"},
		}
	}
	return []ui.HelpEntry{
		{Key: "Enter", Desc: "Connect"},
		{Key: "e", Desc: "Edit"},
		{Key: "d", Desc: "Forget"},
		{Key: "a", Desc: "Toggle autoconnect"},
		{Key: "K/J", Desc: "Priority up/down"},
		{Key: "r", Desc: "Refresh"},
	}
}

// SetProfiles updates the model with profile data.
func (m *SavedModel) SetProfiles(profiles []backend.Profile) {
	m.Profiles = profiles
	m.Error = nil
	if len(profiles) == 0 {
		m.State = SavedEmpty
	} else {
		m.State = SavedReady
	}
	if m.Cursor >= len(profiles) && len(profiles) > 0 {
		m.Cursor = len(profiles) - 1
	}
}

// SetError sets the screen to an error state.
func (m *SavedModel) SetError(err *backend.Error) {
	m.Error = err
	if len(m.Profiles) == 0 {
		m.State = SavedError
	}
}

// Update handles keyboard input for the Saved screen.
func (m *SavedModel) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)

	case tea.KeyMsg:
		// Editor mode
		if m.Editing && m.Editor != nil {
			updated, cmd := m.Editor.Update(msg)
			m.Editor = updated
			return m, cmd
		}

		// Action menu
		if m.ShowActions {
			switch msg.String() {
			case "up", "k":
				if m.ActionIndex > 0 {
					m.ActionIndex--
				}
			case "down", "j":
				if m.ActionIndex < 5 {
					m.ActionIndex++
				}
			case "esc", "q":
				m.ShowActions = false
			case "enter":
				return m, m.executeAction()
			}
			return m, nil
		}

		switch msg.String() {
		case "up", "k":
			if m.Cursor > 0 {
				m.Cursor--
			}
		case "down", "j":
			if m.Cursor < len(m.Profiles)-1 {
				m.Cursor++
			}
		case "enter":
			if p, ok := m.selectedProfile(); ok {
				return m, func() tea.Msg {
					return ConnectMsg{SSID: p.SSID, Security: string(p.Security), ProfileID: p.ID}
				}
			}
		case "e":
			if p, ok := m.selectedProfile(); ok {
				return m, func() tea.Msg { return EditProfileMsg{ProfileID: p.ID} }
			}
		case "d":
			if p, ok := m.selectedProfile(); ok {
				return m, func() tea.Msg { return ForgetMsg{ProfileID: p.ID} }
			}
		case "a":
			if p, ok := m.selectedProfile(); ok {
				p.Autoconnect = !p.Autoconnect
				m.Profiles[m.Cursor] = p
				return m, func() tea.Msg {
					return SetAutoconnectMsg{ProfileID: p.ID, Autoconnect: p.Autoconnect}
				}
			}
		case "K":
			if m.Cursor > 0 {
				m.Profiles[m.Cursor], m.Profiles[m.Cursor-1] = m.Profiles[m.Cursor-1], m.Profiles[m.Cursor]
				m.Cursor--
				return m, m.emitReorder()
			}
		case "J":
			if m.Cursor < len(m.Profiles)-1 {
				m.Profiles[m.Cursor], m.Profiles[m.Cursor+1] = m.Profiles[m.Cursor+1], m.Profiles[m.Cursor]
				m.Cursor++
				return m, m.emitReorder()
			}
		case "r":
			return m, func() tea.Msg { return RescanMsg{} }
		}
	}
	return m, nil
}

func (m *SavedModel) executeAction() tea.Cmd {
	p, ok := m.selectedProfile()
	if !ok {
		m.ShowActions = false
		return nil
	}
	m.ShowActions = false

	switch m.ActionIndex {
	case 0: // Connect
		return func() tea.Msg {
			return ConnectMsg{SSID: p.SSID, Security: string(p.Security), ProfileID: p.ID}
		}
	case 1: // Edit
		return func() tea.Msg { return EditProfileMsg{ProfileID: p.ID} }
	case 2: // Forget
		return func() tea.Msg { return ForgetMsg{ProfileID: p.ID} }
	case 3: // Toggle autoconnect
		p.Autoconnect = !p.Autoconnect
		m.Profiles[m.Cursor] = p
		return func() tea.Msg {
			return SetAutoconnectMsg{ProfileID: p.ID, Autoconnect: p.Autoconnect}
		}
	case 4: // Move up
		if m.Cursor > 0 {
			m.Profiles[m.Cursor], m.Profiles[m.Cursor-1] = m.Profiles[m.Cursor-1], m.Profiles[m.Cursor]
			m.Cursor--
			return m.emitReorder()
		}
	case 5: // Move down
		if m.Cursor < len(m.Profiles)-1 {
			m.Profiles[m.Cursor], m.Profiles[m.Cursor+1] = m.Profiles[m.Cursor+1], m.Profiles[m.Cursor]
			m.Cursor++
			return m.emitReorder()
		}
	}
	return nil
}

func (m *SavedModel) emitReorder() tea.Cmd {
	ids := make([]string, len(m.Profiles))
	for i := range m.Profiles {
		ids[i] = m.Profiles[i].ID
		m.Profiles[i].Priority = len(m.Profiles) - i
		if m.Profiles[i].Priority > 100 {
			m.Profiles[i].Priority = 100
		}
	}
	return func() tea.Msg {
		return ReorderProfilesMsg{ProfileIDs: ids}
	}
}

func (m *SavedModel) selectedProfile() (backend.Profile, bool) {
	if m.Cursor < 0 || m.Cursor >= len(m.Profiles) {
		return backend.Profile{}, false
	}
	return m.Profiles[m.Cursor], true
}

// View renders the Saved screen.
func (m *SavedModel) View(s ui.Styles, width, height int) string {
	m.SetSize(width, height)
	t := s.Theme

	if width < ui.MinWidth || height < ui.MinHeight {
		return s.Warning.Render(ui.MinSizeWarning(ui.Size{Width: width, Height: height}))
	}

	// Editor takes over the full screen
	if m.Editing && m.Editor != nil {
		return m.Editor.View(s, width, height)
	}

	var b strings.Builder

	if m.ReadOnly {
		b.WriteString(ui.ReadOnlyBanner(s, width) + "\n")
	}

	switch m.State {
	case SavedLoading:
		b.WriteString(s.Muted.Render("Loading saved networks…") + "\n")

	case SavedError:
		b.WriteString(s.Error.Render("[x] Could not read configuration") + "\n\n")
		if m.Error != nil {
			b.WriteString(s.Body.Render(m.Error.Presentation(false)) + "\n")
		}
		b.WriteString("\n" + s.Muted.Render("Press r to retry · Open Diagnostics for details") + "\n")

	case SavedEmpty:
		b.WriteString(s.Title.Render("No saved networks") + "\n\n")
		b.WriteString(s.Muted.Render("Connect to a network to save it") + "\n")

	case SavedReady:
		// Action menu overlay
		if m.ShowActions {
			b.WriteString(m.renderActionMenu(s, width))
			return b.String()
		}

		// Column headers
		header := fmt.Sprintf("%-24s %-12s %-12s %-8s %s",
			"Network", "Security", "Autoconnect", "Priority", "State")
		b.WriteString(s.ListHeader.Render(ui.Truncate(header, width, t.ASCII)) + "\n")

		visibleHeight := height - 4
		if visibleHeight < 3 {
			visibleHeight = 3
		}
		end := m.Offset + visibleHeight
		if end > len(m.Profiles) {
			end = len(m.Profiles)
		}
		if m.Cursor < m.Offset {
			m.Offset = m.Cursor
		}
		if m.Cursor >= m.Offset+visibleHeight {
			m.Offset = m.Cursor - visibleHeight + 1
		}
		end = m.Offset + visibleHeight
		if end > len(m.Profiles) {
			end = len(m.Profiles)
		}

		for i := m.Offset; i < end; i++ {
			p := m.Profiles[i]
			b.WriteString(m.renderProfileRow(s, p, i == m.Cursor, width) + "\n")
		}
	}

	return b.String()
}

func (m *SavedModel) renderProfileRow(s ui.Styles, p backend.Profile, selected bool, width int) string {
	t := s.Theme

	ssid := ui.Truncate(p.SSID, 24, t.ASCII)
	security := ui.Truncate(string(p.Security), 12, t.ASCII)

	autoconnect := "no"
	if p.Autoconnect {
		autoconnect = "yes"
	}

	priority := fmt.Sprintf("%d", p.Priority)

	var stateParts []string
	if p.Disabled {
		stateParts = append(stateParts, "disabled")
	}
	if !p.Managed {
		stateParts = append(stateParts, "external")
	}
	if !p.LastConnected.IsZero() {
		stateParts = append(stateParts, "last: "+p.LastConnected.Format("2006-01-02"))
	}
	state := strings.Join(stateParts, " · ")

	line := fmt.Sprintf("%-24s %-12s %-12s %-8s %s",
		ssid, security, autoconnect, priority, state)

	if selected {
		return s.Selected.Render("> " + ui.Truncate(line, width-2, t.ASCII))
	}
	return s.ListItem.Render("  " + ui.Truncate(line, width-2, t.ASCII))
}

func (m *SavedModel) renderActionMenu(s ui.Styles, width int) string {
	p, ok := m.selectedProfile()
	if !ok {
		return ""
	}
	var b strings.Builder
	b.WriteString(s.Title.Render(fmt.Sprintf("Actions for %q", p.SSID)) + "\n\n")

	actions := []string{
		"Connect",
		"Edit profile",
		"Forget network",
		"Toggle autoconnect",
		"Move up in priority",
		"Move down in priority",
	}
	for i, action := range actions {
		if i == m.ActionIndex {
			b.WriteString(s.Selected.Render("> "+action) + "\n")
		} else {
			b.WriteString(s.ListItem.Render("  "+action) + "\n")
		}
	}
	b.WriteString("\n" + s.Muted.Render("Enter select · Esc cancel") + "\n")
	return b.String()
}

func boolStr(b bool) string {
	if b {
		return "enabled"
	}
	return "disabled"
}

// ProfileEditorModel is the profile editing form (spec 004 FR-003/FR-004).
type ProfileEditorModel struct {
	BaseScreen
	Profile  backend.Profile
	Original backend.Profile
	Form     ui.FormModel
	Focus    int
	ShowDiff bool
	Diff     string
	Errors   map[string]string
	ReadOnly bool
}

// NewProfileEditorModel creates a profile editor for the given profile.
func NewProfileEditorModel(p backend.Profile) *ProfileEditorModel {
	form := ui.NewForm("Edit Profile: "+p.SSID, 60)
	form.AddField("ssid", "SSID", "Network name", false)
	form.AddField("security", "Security", "Open, WEP, WPA2, WPA3, WPA2/WPA3 or Enterprise", false)
	form.AddField("password", "Password", "Leave blank to keep current", true)
	form.AddField("identity", "Identity", "802.1X identity", false)
	form.AddField("anonymous_id", "Anonymous Identity", "optional", false)
	form.AddField("eap_method", "EAP Method", "PEAP, TTLS or TLS", false)
	form.AddField("ca_cert", "CA Certificate", "path to CA certificate (optional)", false)
	form.AddField("client_cert", "Client Certificate", "path for EAP-TLS", false)
	form.AddField("private_key", "Private Key", "path for EAP-TLS", false)
	form.AddField("private_key_password", "Private Key Password", "Leave blank to keep current", true)
	form.AddField("autoconnect", "Autoconnect", "yes/no", false)
	form.AddField("priority", "Priority", "0-100", false)
	addAdvancedFields(&form)

	form.SetValue("ssid", p.SSID)
	form.SetValue("security", string(p.Security))
	form.SetValue("identity", p.Identity)
	form.SetValue("anonymous_id", p.AnonymousID)
	form.SetValue("eap_method", p.EAPMethod)
	form.SetValue("ca_cert", p.CACert)
	form.SetValue("client_cert", p.ClientCert)
	form.SetValue("private_key", p.PrivateKey)
	form.SetValue("autoconnect", boolStr(p.Autoconnect))
	form.SetValue("priority", strconv.Itoa(p.Priority))
	setAdvancedFormValues(&form, p)

	return &ProfileEditorModel{
		Profile:  p,
		Original: p,
		Form:     form,
		Errors:   make(map[string]string),
	}
}

// Title returns the editor title.
func (m *ProfileEditorModel) Title() string { return "Edit Profile" }

// HelpEntries returns contextual help for the editor.
func (m *ProfileEditorModel) HelpEntries() []ui.HelpEntry {
	if m.ShowDiff {
		return []ui.HelpEntry{
			{Key: "Enter", Desc: "Apply changes"},
			{Key: "Esc", Desc: "Back to editor"},
		}
	}
	return []ui.HelpEntry{
		{Key: "Tab", Desc: "Next field"},
		{Key: "Enter", Desc: "Preview changes"},
		{Key: "Esc", Desc: "Cancel"},
		{Key: "Ctrl+S", Desc: "Save"},
	}
}

// Update handles keyboard input for the profile editor.
func (m *ProfileEditorModel) Update(msg tea.Msg) (*ProfileEditorModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)

	case tea.KeyMsg:
		if m.ShowDiff {
			switch msg.String() {
			case "esc":
				m.ShowDiff = false
				return m, nil
			case "enter", "ctrl+s":
				profile := m.Profile
				diff := m.Diff
				return m, func() tea.Msg {
					return SaveProfileMsg{Profile: profile, Diff: diff}
				}
			}
			return m, nil
		}

		switch msg.String() {
		case "esc":
			return m, func() tea.Msg {
				return NavigateMsg{Section: 1} // Back to Saved
			}
		case "tab", "down":
			m.Form.NextField()
			m.Focus = m.Form.Focus
		case "shift+tab", "up":
			m.Form.PrevField()
			m.Focus = m.Form.Focus
		case "enter", "ctrl+s":
			m.preparePreview()
		case "backspace":
			if f := m.Form.FocusedField(); f != nil {
				f.Input.Backspace()
			}
		default:
			if len(msg.Runes) > 0 {
				if f := m.Form.FocusedField(); f != nil && !f.ReadOnly {
					f.Input.Insert(string(msg.Runes))
				}
			}
		}
	}
	return m, nil
}

func (m *ProfileEditorModel) preparePreview() {
	if m.validate() {
		m.Diff = m.generateDiff()
		m.ShowDiff = true
	}
}

// validate checks all fields, builds the complete edited profile, and returns
// true only when both supplicant and address configuration are valid.
func (m *ProfileEditorModel) validate() bool {
	m.Form.ClearErrors()
	m.Errors = make(map[string]string)
	profile, errs := m.editedProfile()
	setProfileFieldErrors(&m.Form, errs)
	for _, err := range errs {
		m.Errors[err.Field] = err.Message
	}
	if len(errs) > 0 {
		return false
	}
	m.Profile = profile
	return true
}

func (m *ProfileEditorModel) editedProfile() (backend.Profile, []profileFieldError) {
	profile := m.Original
	profile.SSID = m.Form.Value("ssid")
	profile.Security = normalizeSecurity(m.Form.Value("security"))
	profile.Identity = strings.TrimSpace(m.Form.Value("identity"))
	profile.AnonymousID = strings.TrimSpace(m.Form.Value("anonymous_id"))
	profile.EAPMethod = strings.ToUpper(strings.TrimSpace(m.Form.Value("eap_method")))
	profile.CACert = strings.TrimSpace(m.Form.Value("ca_cert"))
	profile.ClientCert = strings.TrimSpace(m.Form.Value("client_cert"))
	profile.PrivateKey = strings.TrimSpace(m.Form.Value("private_key"))
	if password := m.Form.Value("password"); password != "" {
		profile.Secret = backend.NewSecret(password)
	}
	if keyPassword := m.Form.Value("private_key_password"); keyPassword != "" {
		profile.PrivateKeySecret = backend.NewSecret(keyPassword)
	}

	var errs []profileFieldError
	autoconnect, ok := parseYesNo(m.Form.Value("autoconnect"))
	if !ok {
		errs = append(errs, profileFieldError{Field: "autoconnect", Message: "Enter yes or no"})
	} else {
		profile.Autoconnect = autoconnect
	}
	priority, err := strconv.Atoi(strings.TrimSpace(m.Form.Value("priority")))
	if err != nil || priority < 0 || priority > 100 {
		errs = append(errs, profileFieldError{Field: "priority", Message: "Priority must be 0-100"})
	} else {
		profile.Priority = priority
	}

	profile, advancedErrs := advancedProfileFromForm(&m.Form, profile)
	errs = append(errs, advancedErrs...)
	for _, fieldErr := range wpa.ValidateProfile(profile) {
		field := fieldErr.Field
		if field == "secret" {
			field = "password"
		}
		errs = append(errs, profileFieldError{Field: field, Message: fieldErr.Message})
	}
	return profile, uniqueFieldErrors(errs)
}

// generateDiff creates a readable diff without including either password or
// private-key secret. Changed secrets are represented only by redaction markers.
func (m *ProfileEditorModel) generateDiff() string {
	candidate, _ := m.editedProfile()
	lines := []string{"Configuration changes:", ""}
	check := func(field, label string) {
		old := getFieldValue(&m.Original, field)
		new := getFieldValue(&candidate, field)
		if old != new {
			lines = append(lines, fmt.Sprintf("  %s:", label))
			lines = append(lines, fmt.Sprintf("    - %s", old))
			lines = append(lines, fmt.Sprintf("    + %s", new))
		}
	}

	for _, field := range []struct {
		key   string
		label string
	}{
		{"ssid", "SSID"},
		{"security", "Security"},
		{"identity", "Identity"},
		{"anonymous_id", "Anonymous Identity"},
		{"eap_method", "EAP Method"},
		{"ca_cert", "CA Certificate"},
		{"client_cert", "Client Certificate"},
		{"private_key", "Private Key Path"},
		{"autoconnect", "Autoconnect"},
		{"priority", "Priority"},
		{"ipv4_mode", "IPv4 Mode"},
		{"ipv4_addr", "IPv4 Address"},
		{"ipv4_prefix", "IPv4 Prefix"},
		{"ipv4_gw", "IPv4 Gateway"},
		{"ipv4_dns", "IPv4 DNS"},
		{"ipv4_domains", "IPv4 Search Domains"},
		{"ipv4_routes", "IPv4 Routes"},
		{"ipv6_mode", "IPv6 Mode"},
		{"ipv6_addr", "IPv6 Address"},
		{"ipv6_prefix", "IPv6 Prefix"},
		{"ipv6_gw", "IPv6 Gateway"},
		{"ipv6_dns", "IPv6 DNS"},
		{"mtu", "MTU"},
		{"mac", "MAC Address"},
	} {
		check(field.key, field.label)
	}
	if m.Form.Value("password") != "" && m.Form.Value("password") != m.Original.Secret.Reveal() {
		lines = append(lines, "  Password:", "    - "+backend.Redacted, "    + "+backend.Redacted)
	}
	if m.Form.Value("private_key_password") != "" && m.Form.Value("private_key_password") != m.Original.PrivateKeySecret.Reveal() {
		lines = append(lines, "  Private Key Password:", "    - "+backend.Redacted, "    + "+backend.Redacted)
	}
	if len(lines) == 2 {
		lines = append(lines, "  (no changes)")
	}
	return strings.Join(lines, "\n")
}

func getFieldValue(p *backend.Profile, field string) string {
	switch field {
	case "ssid":
		return p.SSID
	case "security":
		return string(p.Security)
	case "identity":
		return p.Identity
	case "anonymous_id":
		return p.AnonymousID
	case "eap_method":
		return p.EAPMethod
	case "ca_cert":
		return p.CACert
	case "client_cert":
		return p.ClientCert
	case "private_key":
		return p.PrivateKey
	case "autoconnect":
		return boolStr(p.Autoconnect)
	case "priority":
		return strconv.Itoa(p.Priority)
	case "ipv4_mode":
		if p.IPv4.Mode == "" {
			return string(backend.IPv4DHCP)
		}
		return string(p.IPv4.Mode)
	case "ipv4_addr":
		return p.IPv4.Address
	case "ipv4_prefix":
		return strconv.Itoa(p.IPv4.Prefix)
	case "ipv4_gw":
		return p.IPv4.Gateway
	case "ipv4_dns":
		return strings.Join(p.IPv4.DNS, ",")
	case "ipv4_domains":
		return strings.Join(p.IPv4.Domains, ",")
	case "ipv4_routes":
		return formatRoutes(p.IPv4.Routes)
	case "ipv6_mode":
		if p.IPv6.Mode == "" {
			return string(backend.IPv6Auto)
		}
		return string(p.IPv6.Mode)
	case "ipv6_addr":
		return p.IPv6.Address
	case "ipv6_prefix":
		return strconv.Itoa(p.IPv6.Prefix)
	case "ipv6_gw":
		return p.IPv6.Gateway
	case "ipv6_dns":
		return strings.Join(p.IPv6.DNS, ",")
	case "mtu":
		return strconv.Itoa(p.MTU)
	case "mac":
		return p.MAC
	}
	return ""
}

// View renders the profile editor.
func (m *ProfileEditorModel) View(s ui.Styles, width, height int) string {
	m.SetSize(width, height)

	if width < ui.MinWidth || height < ui.MinHeight {
		return s.Warning.Render(ui.MinSizeWarning(ui.Size{Width: width, Height: height}))
	}

	if m.ShowDiff {
		var b strings.Builder
		b.WriteString(s.Title.Render("Preview Changes") + "\n\n")
		for _, line := range ui.Wrap(m.Diff, width-4) {
			b.WriteString(line + "\n")
		}
		b.WriteString("\n" + s.Muted.Render("Enter apply · Esc back") + "\n")
		return b.String()
	}

	return m.Form.Render(s, width)
}
