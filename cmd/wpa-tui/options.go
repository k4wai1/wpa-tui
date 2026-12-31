package main

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

type options struct {
	Backend    string
	Interface  string
	ConfigPath string
	LogFile    string
	ExportPath string
	NoColor    bool
	ASCII      bool
	Debug      bool
	Help       bool
	Version    bool
	ExportJSON bool
	NoTUI      bool
	set        map[string]bool
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	var opts options
	flags := flag.NewFlagSet("wpa-tui", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&opts.Backend, "backend", "", "Backend: auto, native, networkmanager, iwd or connman")
	flags.StringVar(&opts.Interface, "interface", "", "Wireless interface to preselect")
	flags.StringVar(&opts.ConfigPath, "config", "", "User configuration file")
	flags.StringVar(&opts.LogFile, "log-file", "", "Optional redacted log file")
	flags.StringVar(&opts.ExportPath, "export-diagnostics", "", "Export a redacted diagnostics report and exit")
	flags.BoolVar(&opts.NoColor, "no-color", false, "Disable colored output")
	flags.BoolVar(&opts.ASCII, "ascii", false, "Use ASCII-only interface glyphs")
	flags.BoolVar(&opts.Debug, "debug", false, "Show sanitized technical details")
	flags.BoolVar(&opts.Help, "help", false, "Show this help")
	flags.BoolVar(&opts.Help, "h", false, "Show this help (shorthand)")
	flags.BoolVar(&opts.Version, "version", false, "Show version and build information")
	flags.BoolVar(&opts.Version, "v", false, "Show version (shorthand)")
	flags.BoolVar(&opts.ExportJSON, "export-diagnostics-json", false, "Use JSON with --export-diagnostics")
	flags.BoolVar(&opts.NoTUI, "no-tui", false, "Do not start the TUI or mutate state; report any pending operation and exit")
	flags.Usage = func() { fmt.Fprint(stderr, helpText()) }
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	if flags.NArg() != 0 {
		return opts, fmt.Errorf("unexpected argument: %s", strings.Join(flags.Args(), " "))
	}
	opts.set = make(map[string]bool)
	flags.Visit(func(f *flag.Flag) { opts.set[f.Name] = true })
	switch opts.Backend {
	case "", "auto", "native", "networkmanager", "iwd", "connman":
	default:
		return opts, fmt.Errorf("invalid --backend %q (expected auto, native, networkmanager, iwd or connman)", opts.Backend)
	}
	if opts.ExportJSON && opts.ExportPath == "" {
		return opts, fmt.Errorf("--export-diagnostics-json requires --export-diagnostics")
	}
	return opts, nil
}

func helpText() string {
	return `wpa-tui — keyboard-first Wi-Fi management for Linux

Usage: wpa-tui [flags]

Flags:
  --backend <name>             auto, native, networkmanager, iwd or connman
  --interface <name>           Preselect a wireless interface
  --config <path>              User TOML configuration file
  --no-color                   Disable color (NO_COLOR is also respected)
  --ascii                      Use ASCII-only glyphs
  --debug                      Show sanitized technical details
  --log-file <path>            Write a bounded, redacted log
  --export-diagnostics <path>  Export diagnostics without starting the TUI
  --export-diagnostics-json    Export JSON instead of text
  --no-tui                     Never start the TUI or mutate state; report a pending
                               operation on stderr (also implied without a terminal)
  --help, -h                   Show this help
  --version, -v                Show version, commit and build date

Environment:
  NO_COLOR, WPA_TUI_BACKEND, WPA_TUI_INTERFACE, WPA_TUI_CONFIG, WPA_TUI_DEBUG,
  WPA_TUI_LOG_FILE, WPA_TUI_LOG_LEVEL

Configuration:
  $XDG_CONFIG_HOME/wpa-tui/config.toml (default: ~/.config/wpa-tui/config.toml)

Exit codes:
  0 success; 1 generic error; 2 usage error; 3 backend unavailable;
  4 permission denied; 5 canceled; 6 invalid configuration; 7 export failed.

Keys: 1-6 sections, arrows/j/k move, Enter select, Esc back/cancel,
Tab next section, / filter, r refresh, ? help, q quit.

Privacy: no telemetry or analytics. Optional verification contacts only the
configured gateway, DNS host and HTTP URL. Disable it with verify_internet=false.
wpa-tui requires root privileges to run; start it with sudo. It never escalates.
`
}
