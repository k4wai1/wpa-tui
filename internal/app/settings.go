package app

import (
	"fmt"
	"strconv"

	"github.com/charmbracelet/bubbletea"
	"github.com/k4wai1/wpa-tui/internal/config"
)

func configFromValues(base config.Config, values map[string]string) (config.Config, error) {
	cfg := base
	cfg.Theme = values["theme"]
	cfg.Color = values["color"]
	cfg.ASCII = values["ascii"]
	cfg.AutoRepair = values["auto_repair"]
	cfg.VerifyDNSHost = values["verify_dns_host"]
	cfg.VerifyHTTPURL = values["verify_http_url"]
	cfg.LogLevel = values["log_level"]
	cfg.LogFile = values["log_file"]
	var err error
	if cfg.ScanIntervalSeconds, err = strconv.Atoi(values["scan_interval"]); err != nil {
		return cfg, fmt.Errorf("scan interval must be a number: %w", err)
	}
	if cfg.ConfirmDestructive, err = strconv.ParseBool(values["confirm_destructive"]); err != nil {
		return cfg, fmt.Errorf("confirm_destructive must be a boolean: %w", err)
	}
	if cfg.ShowConfigPreview, err = strconv.ParseBool(values["show_preview"]); err != nil {
		return cfg, fmt.Errorf("show_preview must be a boolean: %w", err)
	}
	if cfg.VerifyInternet, err = strconv.ParseBool(values["verify_internet"]); err != nil {
		return cfg, fmt.Errorf("verify_internet must be a boolean: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// saveSettings persists through config.Save, which provides validation,
// same-directory temporary files, fsync and atomic rename. The generation
// counter prevents an older asynchronous save from overwriting newer state.
func (m *Model) saveSettings(values map[string]string) tea.Cmd {
	m.settingsVersion++
	version := m.settingsVersion
	cfg, err := configFromValues(m.Config, values)
	if err == nil && m.ConfigPath == "" {
		err = fmt.Errorf("configuration path is not configured")
	}
	path := m.ConfigPath
	return func() tea.Msg {
		if err == nil {
			err = config.Save(path, cfg)
		}
		return SettingsSavedMsg{Version: version, Config: cfg, Err: err}
	}
}

func (m Model) updateSettingsSaved(msg SettingsSavedMsg) (tea.Model, tea.Cmd) {
	if msg.Version != m.settingsVersion {
		return m, nil
	}
	if msg.Err != nil {
		return m, m.Notify(ToastError, "Could not save settings: "+msg.Err.Error())
	}
	m.Config = msg.Config
	m.Debug = msg.Config.Debug
	m.applyConfig()
	if m.Logger != nil {
		m.Logger.SetLevel(logLevel(msg.Config.LogLevel))
		if err := m.Logger.SetFile(msg.Config.LogFile); err != nil {
			return m, m.Notify(ToastWarning, "Settings saved, but the log file could not be opened: "+err.Error())
		}
	}
	return m, m.Notify(ToastSuccess, "Settings saved")
}
