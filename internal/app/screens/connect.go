package screens

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/backend"
	"github.com/k4wai1/wpa-tui/internal/config/dhcpcd"
	"github.com/k4wai1/wpa-tui/internal/ui"
)

// ConnectStep identifies the current step in the connect wizard.
type ConnectStep int

const (
	ConnectStepCredentials ConnectStep = iota
	ConnectStepProgress
	ConnectStepResult
	ConnectStepError
	ConnectStepAdvanced
)

// ConnectModel is the connect wizard (spec 003): credentials, progress, result.
type ConnectModel struct {
	BaseScreen

	Step     ConnectStep
	Network  backend.Network
	Profile  *backend.Profile
	Hidden   bool
	ReadOnly bool

	// Credentials step
	CredForm     ui.FormModel
	ShowPassword bool
	CredError    string
	SaveProfile  bool
	Attempt      int
	MaxAttempts  int

	// Advanced settings are kept in a separate form so credentials remain
	// masked and are never copied into diffs, errors, or log messages.
	AdvancedForm    ui.FormModel
	AdvancedProfile *backend.Profile
	AdvancedSet     bool
	AdvancedError   string

	// Progress step
	Stages          []backend.StageState
	CurrentStage    int
	Elapsed         time.Duration
	StartTime       time.Time
	Cancellable     bool
	CancelRequested bool

	// Result step
	Result      *backend.ConnectResult
	ResultError *backend.Error

	Spinner ui.Spinner
}

// NewConnectModel creates a new Connect wizard model.
func NewConnectModel(network backend.Network, profile *backend.Profile, hidden bool) *ConnectModel {
	if network.Security == "" {
		network.Security = string(backend.SecurityWPA2)
		if !hidden {
			network.Security = string(backend.SecurityOpen)
		}
	}
	if network.RawSSID == "" {
		network.RawSSID = network.SSID
	}
	if network.SSID == "" {
		network.SSID = network.RawSSID
	}

	m := &ConnectModel{
		Step:        ConnectStepCredentials,
		Network:     network,
		Profile:     profile,
		Hidden:      hidden,
		SaveProfile: profile == nil,
		MaxAttempts: 3,
		Spinner:     ui.NewSpinner(),
	}
	m.CredForm = m.newCredentialsForm()
	if profile != nil {
		m.populateCredentials(*profile)
	}

	m.AdvancedForm = ui.NewForm("Advanced Settings", 60)
	addAdvancedFields(&m.AdvancedForm)
	advanced := backend.Profile{}
	if profile != nil {
		advanced = *profile
	}
	setAdvancedFormValues(&m.AdvancedForm, advanced)
	return m
}

func (m *ConnectModel) newCredentialsForm() ui.FormModel {
	title := "Connect to " + m.Network.SSID
	if m.Hidden {
		title = "Connect to hidden network"
	}
	form := ui.NewForm(title, 60)
	if m.Hidden {
		form.AddField("ssid", "SSID", "Hidden network name (1-32 bytes)", false)
		form.AddField("security", "Security", "Open, WEP, WPA2, WPA3, WPA2/WPA3 or Enterprise", false)
		form.SetValue("ssid", m.Network.RawSSID)
		form.SetValue("security", m.Network.Security)
	}
	addConnectCredentialFields(&form, m.currentSecurity())
	if m.Profile == nil {
		form.AddField("save_profile", "Save Profile", "yes/no", false)
		form.SetValue("save_profile", "yes")
	}
	return form
}

func addConnectCredentialFields(form *ui.FormModel, security backend.Security) {
	switch security {
	case backend.SecurityOpen:
		// No credentials needed.
	case backend.SecurityWEP:
		form.AddField("password", "WEP Key", "5/13 ASCII or 10/26 hex", true)
	case backend.SecurityWPA, backend.SecurityWPA2, backend.SecurityWPA3, backend.SecurityMixed:
		form.AddField("password", "Password", "8-63 characters or 64 hex", true)
	case backend.SecurityEnterprise:
		form.AddField("identity", "Identity", "802.1X identity", false)
		form.AddField("anonymous_id", "Anonymous Identity", "optional", false)
		form.AddField("eap_method", "EAP Method", "PEAP, TTLS or TLS", false)
		form.SetValue("eap_method", "PEAP")
		form.AddField("password", "Password", "PEAP/TTLS password", true)
		form.AddField("ca_cert", "CA Certificate", "path to CA certificate (optional)", false)
		form.AddField("client_cert", "Client Certificate", "path for EAP-TLS", false)
		form.AddField("private_key", "Private Key", "path for EAP-TLS", false)
		form.AddField("private_key_password", "Private Key Password", "optional; masked", true)
	}
}

func (m *ConnectModel) populateCredentials(profile backend.Profile) {
	m.CredForm.SetValue("password", profile.Secret.Reveal())
	m.CredForm.SetValue("identity", profile.Identity)
	m.CredForm.SetValue("anonymous_id", profile.AnonymousID)
	if profile.EAPMethod != "" {
		m.CredForm.SetValue("eap_method", profile.EAPMethod)
	}
	m.CredForm.SetValue("ca_cert", profile.CACert)
	m.CredForm.SetValue("client_cert", profile.ClientCert)
	m.CredForm.SetValue("private_key", profile.PrivateKey)
	m.CredForm.SetValue("private_key_password", profile.PrivateKeySecret.Reveal())
}

func (m *ConnectModel) currentSecurity() backend.Security {
	if m.Hidden {
		if value := m.CredForm.Value("security"); value != "" {
			return normalizeSecurity(value)
		}
	}
	if m.Profile != nil && m.Profile.Security != "" {
		return m.Profile.Security
	}
	return normalizeSecurity(m.Network.Security)
}

// rebuildCredentialsForm applies a hidden network's edited security while
// preserving values shared by the old and new forms.
func (m *ConnectModel) rebuildCredentialsForm() {
	focused := ""
	if field := m.CredForm.FocusedField(); field != nil {
		focused = field.Key
	}
	values := make(map[string]string, len(m.CredForm.Fields))
	for _, field := range m.CredForm.Fields {
		// Form.Value returns the first matching field. Preserve that same
		// semantics if an older root adapter temporarily prepended a duplicate
		// hidden-network SSID/security field.
		if _, exists := values[field.Key]; !exists {
			values[field.Key] = field.Input.Value
		}
	}
	security := normalizeSecurity(m.CredForm.Value("security"))
	m.Network.Security = string(security)
	form := m.newCredentialsForm()
	for key, value := range values {
		form.SetValue(key, value)
	}
	if security == backend.SecurityEnterprise && values["eap_method"] == "" {
		form.SetValue("eap_method", "PEAP")
	}
	for i := range form.Fields {
		if form.Fields[i].Key == focused {
			form.Focus = i
			break
		}
	}
	if m.ShowPassword {
		for i := range form.Fields {
			if isSecretField(form.Fields[i].Key) {
				form.Fields[i].Input.Masked = false
			}
		}
	}
	m.CredForm = form
}

// Title returns the screen title.
func (m *ConnectModel) Title() string { return "Connect" }

// HelpEntries returns contextual help for the Connect wizard.
func (m *ConnectModel) HelpEntries() []ui.HelpEntry {
	switch m.Step {
	case ConnectStepCredentials:
		return []ui.HelpEntry{
			{Key: "Tab", Desc: "Next field"},
			{Key: "Enter", Desc: "Connect"},
			{Key: "Ctrl+A", Desc: "Advanced settings"},
			{Key: "Ctrl+R", Desc: "Show/hide passwords"},
			{Key: "Esc", Desc: "Cancel"},
		}
	case ConnectStepAdvanced:
		return []ui.HelpEntry{
			{Key: "Tab", Desc: "Next field"},
			{Key: "Enter", Desc: "Apply and return"},
			{Key: "Esc", Desc: "Back to credentials"},
		}
	case ConnectStepProgress:
		return []ui.HelpEntry{
			{Key: "Esc", Desc: "Cancel operation"},
			{Key: "Ctrl+C", Desc: "Cancel operation"},
		}
	case ConnectStepResult:
		return []ui.HelpEntry{
			{Key: "Enter", Desc: "Close"},
			{Key: "d", Desc: "Open Diagnostics"},
			{Key: "l", Desc: "View Logs"},
		}
	case ConnectStepError:
		return []ui.HelpEntry{
			{Key: "Enter", Desc: "Retry"},
			{Key: "d", Desc: "Open Diagnostics"},
			{Key: "Esc", Desc: "Close"},
		}
	}
	return nil
}

// Update handles keyboard input for the Connect wizard.
func (m *ConnectModel) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)

	case tea.KeyMsg:
		switch m.Step {
		case ConnectStepCredentials:
			return m.updateCredentials(msg)
		case ConnectStepAdvanced:
			return m.updateAdvanced(msg)
		case ConnectStepProgress:
			return m.updateProgress(msg)
		case ConnectStepResult:
			return m.updateResult(msg)
		case ConnectStepError:
			return m.updateError(msg)
		}
	}
	return m, nil
}

func (m *ConnectModel) updateCredentials(msg tea.KeyMsg) (Screen, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return m, func() tea.Msg { return NavigateMsg{Section: 0} }
	case "ctrl+a":
		m.Step = ConnectStepAdvanced
		m.AdvancedError = ""
	case "tab", "down":
		if field := m.CredForm.FocusedField(); field != nil && field.Key == "security" {
			m.rebuildCredentialsForm()
		}
		m.CredForm.NextField()
	case "shift+tab", "up":
		if field := m.CredForm.FocusedField(); field != nil && field.Key == "security" {
			m.rebuildCredentialsForm()
		}
		m.CredForm.PrevField()
	case "ctrl+r":
		m.ShowPassword = !m.ShowPassword
		for i := range m.CredForm.Fields {
			if isSecretField(m.CredForm.Fields[i].Key) {
				m.CredForm.Fields[i].Input.Masked = !m.ShowPassword
			}
		}
	case "enter":
		return m, m.startConnect()
	case "backspace":
		if f := m.CredForm.FocusedField(); f != nil {
			f.Input.Backspace()
		}
	default:
		if len(msg.Runes) > 0 {
			if f := m.CredForm.FocusedField(); f != nil {
				f.Input.Insert(string(msg.Runes))
			}
		}
	}
	return m, nil
}

func isSecretField(key string) bool {
	return key == "password" || key == "private_key_password"
}

func (m *ConnectModel) updateAdvanced(msg tea.KeyMsg) (Screen, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+a":
		m.Step = ConnectStepCredentials
	case "tab", "down":
		m.AdvancedForm.NextField()
	case "shift+tab", "up":
		m.AdvancedForm.PrevField()
	case "enter":
		if m.validateAdvanced() {
			m.Step = ConnectStepCredentials
		}
	case "backspace":
		if field := m.AdvancedForm.FocusedField(); field != nil {
			field.Input.Backspace()
		}
	default:
		if len(msg.Runes) > 0 {
			if field := m.AdvancedForm.FocusedField(); field != nil {
				field.Input.Insert(string(msg.Runes))
			}
		}
	}
	return m, nil
}

func (m *ConnectModel) validateCredentials() bool {
	if m.Hidden {
		m.rebuildCredentialsForm()
	}
	m.CredForm.ClearErrors()
	m.CredError = ""

	if m.Hidden {
		if err := dhcpcd.ValidateSSID(m.CredForm.Value("ssid")); err != nil {
			m.CredForm.SetError("ssid", err.Error())
			m.CredError = err.Error()
			return false
		}
	}

	credentials := m.credentialsFromForm()
	if err := backend.ValidateCredentials(credentials); err != nil {
		appErr := backend.Normalize(err)
		m.CredError = appErr.Title + ": " + appErr.Cause
		m.setCredentialError(credentials, appErr.Cause)
		return false
	}

	if saveField := m.CredForm.Value("save_profile"); saveField != "" {
		value, ok := parseYesNo(saveField)
		if !ok {
			m.CredForm.SetError("save_profile", "Enter yes or no")
			m.CredError = "Save Profile must be yes or no"
			return false
		}
		m.SaveProfile = value
	}
	return true
}

func (m *ConnectModel) setCredentialError(credentials backend.Credentials, message string) {
	lower := strings.ToLower(message)
	switch {
	case strings.Contains(lower, "identity") && !strings.Contains(lower, "anonymous"):
		m.CredForm.SetError("identity", message)
	case strings.Contains(lower, "eap") || strings.Contains(lower, "method"):
		m.CredForm.SetError("eap_method", message)
	case strings.Contains(lower, "certificate") || strings.Contains(lower, "private key"):
		if strings.EqualFold(credentials.EAPMethod, "TLS") {
			if credentials.ClientCert == "" {
				m.CredForm.SetError("client_cert", "Client certificate is required for EAP-TLS")
			}
			if credentials.PrivateKey == "" {
				m.CredForm.SetError("private_key", "Private key is required for EAP-TLS")
			}
		}
	default:
		m.CredForm.SetError("password", message)
	}
}

func (m *ConnectModel) credentialsFromForm() backend.Credentials {
	credentials := backend.Credentials{}
	if m.Profile != nil {
		credentials = credentialsForProfile(*m.Profile)
	}
	credentials.Security = m.currentSecurity()
	if m.hasCredentialField("password") && m.CredForm.Value("password") != "" {
		credentials.Secret = backend.NewSecret(m.CredForm.Value("password"))
	}
	if m.hasCredentialField("identity") {
		credentials.Identity = m.CredForm.Value("identity")
	}
	if m.hasCredentialField("anonymous_id") {
		credentials.AnonymousID = m.CredForm.Value("anonymous_id")
	}
	if m.hasCredentialField("eap_method") {
		credentials.EAPMethod = strings.ToUpper(strings.TrimSpace(m.CredForm.Value("eap_method")))
	}
	if m.hasCredentialField("ca_cert") {
		credentials.CACert = strings.TrimSpace(m.CredForm.Value("ca_cert"))
	}
	if m.hasCredentialField("client_cert") {
		credentials.ClientCert = strings.TrimSpace(m.CredForm.Value("client_cert"))
	}
	if m.hasCredentialField("private_key") {
		credentials.PrivateKey = strings.TrimSpace(m.CredForm.Value("private_key"))
	}
	if m.hasCredentialField("private_key_password") && m.CredForm.Value("private_key_password") != "" {
		credentials.PrivateKeySecret = backend.NewSecret(m.CredForm.Value("private_key_password"))
	}
	return credentials
}

func (m *ConnectModel) hasCredentialField(key string) bool {
	for _, field := range m.CredForm.Fields {
		if field.Key == key {
			return true
		}
	}
	return false
}

func (m *ConnectModel) validateAdvanced() bool {
	m.AdvancedForm.ClearErrors()
	m.AdvancedError = ""
	base := backend.Profile{}
	if m.Profile != nil {
		base = *m.Profile
	} else if m.AdvancedProfile != nil {
		base = *m.AdvancedProfile
	}
	profile, errs := advancedProfileFromForm(&m.AdvancedForm, base)
	if len(errs) > 0 {
		setProfileFieldErrors(&m.AdvancedForm, errs)
		m.AdvancedError = "Check the highlighted advanced settings"
		return false
	}
	m.AdvancedProfile = &profile
	m.AdvancedSet = true
	return true
}

func (m *ConnectModel) connectRequest() (backend.ConnectRequest, bool) {
	if !m.validateCredentials() {
		return backend.ConnectRequest{}, false
	}

	network := m.Network
	if m.Hidden {
		network.SSID = m.CredForm.Value("ssid")
		network.RawSSID = network.SSID
		network.Security = string(normalizeSecurity(m.CredForm.Value("security")))
		network.InRange = false
	} else {
		if network.RawSSID == "" {
			network.RawSSID = network.SSID
		}
		if network.SSID == "" {
			network.SSID = network.RawSSID
		}
	}
	credentials := m.credentialsFromForm()
	request := backend.ConnectRequest{
		Network:     network,
		Credentials: credentials,
		SaveProfile: m.SaveProfile,
		Hidden:      m.Hidden,
	}

	m.Network = network
	includeProfile := m.Profile != nil || m.SaveProfile || m.AdvancedSet
	if includeProfile {
		profile := backend.Profile{Managed: true, Autoconnect: true}
		newProfile := m.Profile == nil
		if m.Profile != nil {
			profile = *m.Profile
		}
		if m.AdvancedSet && m.AdvancedProfile != nil {
			profile = *m.AdvancedProfile
			if newProfile {
				profile.Managed = true
				profile.Autoconnect = true
			}
		} else {
			advanced, errs := advancedProfileFromForm(&m.AdvancedForm, profile)
			if len(errs) > 0 {
				setProfileFieldErrors(&m.AdvancedForm, errs)
				m.AdvancedError = "Check the highlighted advanced settings"
				m.Step = ConnectStepAdvanced
				return backend.ConnectRequest{}, false
			}
			profile = advanced
		}
		profile.SSID = network.RawSSID
		profile.Hidden = m.Hidden
		applyCredentialsToProfile(&profile, credentials)
		m.Profile = &profile
		request.Profile = &profile
	}
	return request, true
}

func (m *ConnectModel) startConnect() tea.Cmd {
	request, ok := m.connectRequest()
	if !ok {
		if m.Step != ConnectStepAdvanced {
			m.Step = ConnectStepCredentials
		}
		return nil
	}
	m.Step = ConnectStepProgress
	m.StartTime = time.Now()
	m.Cancellable = true
	m.CancelRequested = false
	m.Attempt++
	return func() tea.Msg {
		return ConnectRequestMsg{Request: request}
	}
}

func (m *ConnectModel) updateProgress(msg tea.KeyMsg) (Screen, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		if m.Cancellable && !m.CancelRequested {
			m.CancelRequested = true
			return m, func() tea.Msg {
				return ConfirmMsg{
					Title:   "Cancel connection?",
					Body:    "The connection will be aborted and previous state restored.",
					Confirm: "Cancel connection",
					Value:   "cancel-connect",
					Danger:  false,
				}
			}
		}
	}
	return m, nil
}

func (m *ConnectModel) updateResult(msg tea.KeyMsg) (Screen, tea.Cmd) {
	switch msg.String() {
	case "enter", "esc":
		return m, func() tea.Msg { return NavigateMsg{Section: 0} }
	case "d":
		return m, func() tea.Msg { return NavigateMsg{Section: 3} }
	case "l":
		return m, func() tea.Msg { return NavigateMsg{Section: 4} }
	}
	return m, nil
}

func (m *ConnectModel) updateError(msg tea.KeyMsg) (Screen, tea.Cmd) {
	switch msg.String() {
	case "enter":
		// Retry - go back to credentials
		if m.Attempt < m.MaxAttempts {
			m.Step = ConnectStepCredentials
			m.CredError = ""
			return m, nil
		}
		return m, func() tea.Msg { return NavigateMsg{Section: 0} }
	case "d":
		return m, func() tea.Msg { return NavigateMsg{Section: 3} }
	case "esc":
		return m, func() tea.Msg { return NavigateMsg{Section: 0} }
	}
	return m, nil
}

// SetProgress updates the progress display with stage information.
func (m *ConnectModel) SetProgress(stages []backend.StageState, current int, elapsed time.Duration) {
	m.Stages = stages
	m.CurrentStage = current
	m.Elapsed = elapsed
}

// SetResult sets the final connection result.
func (m *ConnectModel) SetResult(result *backend.ConnectResult) {
	m.Result = result
	if result.Success {
		m.Step = ConnectStepResult
	} else {
		m.Step = ConnectStepError
		if result.Err != nil {
			m.ResultError = backend.Normalize(result.Err)
		}
	}
	m.Cancellable = false
}

// SetError sets a connection error.
func (m *ConnectModel) SetError(err *backend.Error) {
	m.ResultError = err
	m.Step = ConnectStepError
	m.Cancellable = false
}

// View renders the Connect wizard.
func (m *ConnectModel) View(s ui.Styles, width, height int) string {
	m.SetSize(width, height)

	if width < ui.MinWidth || height < ui.MinHeight {
		return s.Warning.Render(ui.MinSizeWarning(ui.Size{Width: width, Height: height}))
	}

	var b strings.Builder

	if m.ReadOnly {
		b.WriteString(ui.ReadOnlyBanner(s, width) + "\n")
		return b.String() + s.Warning.Render("Connection requires root privileges. Run with sudo.")
	}

	switch m.Step {
	case ConnectStepCredentials:
		b.WriteString(m.renderCredentials(s, width, height))
	case ConnectStepAdvanced:
		b.WriteString(m.renderAdvanced(s, width))
	case ConnectStepProgress:
		b.WriteString(m.renderProgress(s, width, height))
	case ConnectStepResult:
		b.WriteString(m.renderResult(s, width, height))
	case ConnectStepError:
		b.WriteString(m.renderError(s, width, height))
	}

	return b.String()
}

func (m *ConnectModel) renderCredentials(s ui.Styles, width, height int) string {
	var b strings.Builder

	if m.Hidden {
		b.WriteString(s.Muted.Render("Enter the hidden SSID and select its security.") + "\n\n")
	} else {
		b.WriteString(s.Title.Render(fmt.Sprintf("Connect to %q", m.Network.SSID)) + "\n")
		b.WriteString(s.Muted.Render("Security: "+m.Network.Security) + "\n\n")
	}

	if m.Attempt > 1 {
		b.WriteString(s.Warning.Render(fmt.Sprintf("Attempt %d of %d", m.Attempt, m.MaxAttempts)) + "\n\n")
	}

	// The form owns the title for hidden networks, where SSID and security are
	// editable. Avoid rendering a duplicate title for visible networks.
	form := m.CredForm
	if !m.Hidden {
		form.Title = ""
	}
	b.WriteString(form.Render(s, width))

	if m.CredError != "" {
		b.WriteString("\n" + s.Error.Render(m.CredError) + "\n")
	}

	b.WriteString("\n" + s.Muted.Render("Tab next field · Enter connect · Ctrl+A advanced · Ctrl+R show passwords · Esc cancel") + "\n")
	return b.String()
}

func (m *ConnectModel) renderAdvanced(s ui.Styles, width int) string {
	var b strings.Builder
	b.WriteString(m.AdvancedForm.Render(s, width))
	if m.AdvancedError != "" {
		b.WriteString("\n" + s.Error.Render(m.AdvancedError) + "\n")
	}
	b.WriteString("\n" + s.Muted.Render("Routes: CIDR via gateway; separate multiple routes with semicolons") + "\n")
	b.WriteString(s.Muted.Render("Enter apply · Esc back") + "\n")
	return b.String()
}

func (m *ConnectModel) renderProgress(s ui.Styles, width, height int) string {
	stages := make([]ui.StageInfo, len(m.Stages))
	for i, stage := range m.Stages {
		stages[i] = ui.StageInfo{
			Name:    stage.Name,
			Status:  string(stage.Status),
			Message: stage.Message,
			Repairs: stage.Repairs,
		}
	}

	data := ui.ProgressData{
		Title:       fmt.Sprintf("Connecting to %q", m.Network.SSID),
		Stages:      stages,
		Current:     m.CurrentStage,
		Elapsed:     m.Elapsed,
		Cancellable: m.Cancellable,
	}
	if m.CancelRequested {
		data.Message = "Cancelling…"
	}

	return ui.Progress(s, data, width, height)
}

func (m *ConnectModel) renderResult(s ui.Styles, width, height int) string {
	t := s.Theme
	var b strings.Builder

	if m.Result == nil {
		return s.Muted.Render("No result available")
	}

	status := m.Result.Status
	icon := t.StatusIcon(string(status))

	var title string
	var style = s.Success
	switch status {
	case backend.ConnectionConnected:
		title = "Connected"
	case backend.ConnectionNoInternet:
		title = "Connected — No internet access"
		style = s.Warning
	case backend.ConnectionNoDNS:
		title = "Connected — DNS problem"
		style = s.Warning
	case backend.ConnectionNoGateway:
		title = "Connected — No gateway"
		style = s.Warning
	case backend.ConnectionCaptivePortal:
		title = "Captive portal detected"
		style = s.Warning
	default:
		title = "Connection finished"
	}

	b.WriteString(style.Render(fmt.Sprintf("%s %s", icon, title)) + "\n\n")

	if m.Result.Err != nil {
		appErr := backend.Normalize(m.Result.Err)
		b.WriteString(s.Error.Render(appErr.Title) + "\n")
		if appErr.Cause != "" {
			b.WriteString(s.Body.Render(appErr.Cause) + "\n")
		}
		if appErr.Action != "" {
			b.WriteString(s.Muted.Render("Next: "+appErr.Action) + "\n")
		}
		b.WriteString("\n")
	}

	// Verification details
	v := m.Result.Verification
	if v.Message != "" {
		b.WriteString(s.Body.Render(v.Message) + "\n\n")
	}

	if status == backend.ConnectionConnected && m.Result.Verification.GatewayOK {
		b.WriteString(s.FieldLabel.Render("Gateway:") + " reachable\n")
	}

	if v.PortalURL != "" {
		b.WriteString(s.Warning.Render("Portal URL: "+v.PortalURL) + "\n")
		b.WriteString(s.Muted.Render("Open this URL in your browser to authenticate.") + "\n\n")
	}

	if v.ChecksSkipped {
		b.WriteString(s.Muted.Render("Internet verification was skipped (disabled in Settings).") + "\n\n")
	}

	// Stage summary
	b.WriteString(s.Subtitle.Render("Stages:") + "\n")
	for _, stage := range m.Result.Stages {
		stageIcon := t.StatusIcon(string(stage.Status))
		b.WriteString(fmt.Sprintf("  %s %-16s %s\n", stageIcon, stage.Name, stage.Message))
	}

	b.WriteString("\n" + s.Muted.Render("Enter close · d Diagnostics · l Logs") + "\n")
	return b.String()
}

func (m *ConnectModel) renderError(s ui.Styles, width, height int) string {
	var b strings.Builder

	b.WriteString(s.Error.Render("[x] Connection failed") + "\n\n")

	if m.ResultError != nil {
		b.WriteString(s.Body.Render(m.ResultError.Presentation(false)) + "\n\n")
	}

	if m.Result != nil && len(m.Result.Stages) > 0 {
		b.WriteString(s.Subtitle.Render("Stage results:") + "\n")
		for _, stage := range m.Result.Stages {
			icon := s.Theme.StatusIcon(string(stage.Status))
			b.WriteString(fmt.Sprintf("  %s %-16s %s\n", icon, stage.Name, stage.Message))
			for _, repair := range stage.Repairs {
				b.WriteString(s.Warning.Render("    [repaired] "+repair) + "\n")
			}
		}
		b.WriteString("\n")
	}

	if m.Attempt < m.MaxAttempts {
		b.WriteString(s.Muted.Render(fmt.Sprintf("Enter retry (%d/%d) · d Diagnostics · Esc close", m.Attempt+1, m.MaxAttempts)) + "\n")
	} else {
		b.WriteString(s.Muted.Render("Maximum attempts reached · d Diagnostics · Esc close") + "\n")
	}

	return b.String()
}

// ConnectRequestMsg is emitted when the user confirms credentials.
type ConnectRequestMsg struct {
	Request backend.ConnectRequest
}

func (ConnectRequestMsg) isScreenMsg() {}

var _ = time.Now
