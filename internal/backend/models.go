package backend

import "time"

// Capabilities describes optional operations supported by a backend.
type Capabilities struct {
	Scan           bool
	WPA3           bool
	Enterprise     bool
	StaticIPv4     bool
	IPv6           bool
	Hostname       bool
	RadioControl   bool
	ServiceControl bool
	BackupRestore  bool
	CaptivePortal  bool
}

// Detection describes the host environment observed by a backend.
type Detection struct {
	Backend     string
	InitSystem  string
	Tools       map[string]ToolInfo
	Missing     []string
	ControlPath string
	ReadOnly    bool
}

type ToolInfo struct {
	Path    string
	Version string
	Present bool
}

type InterfaceInfo struct {
	Name        string
	MAC         string
	Driver      string
	LinkUp      bool
	IPv4        []string
	IPv6        []string
	SSID        string
	SignalDBM   int
	SignalKnown bool
}

type RadioState string

const (
	RadioOn          RadioState = "on"
	RadioOff         RadioState = "off"
	RadioSoftBlocked RadioState = "soft-blocked"
	RadioHardBlocked RadioState = "hard-blocked"
)

type ConnectionStatus string

const (
	ConnectionDisconnected  ConnectionStatus = "disconnected"
	ConnectionConnecting    ConnectionStatus = "connecting"
	ConnectionConnected     ConnectionStatus = "connected"
	ConnectionNoInternet    ConnectionStatus = "no-internet"
	ConnectionNoDNS         ConnectionStatus = "no-dns"
	ConnectionNoGateway     ConnectionStatus = "no-gateway"
	ConnectionCaptivePortal ConnectionStatus = "captive-portal"
)

type ConnectionState struct {
	Status      ConnectionStatus
	SSID        string
	IPv4        string
	Gateway     string
	DNS         []string
	SignalDBM   int
	SignalKnown bool
}

type OperationStatus struct {
	Stage    string
	Substate string
	Progress float64
	Message  string
	Err      error
}

type BSS struct {
	BSSID     string
	Frequency int
	Band      string
	Channel   int
	SignalDBM int
	Security  string
	SSID      string
	Privacy   bool
	WPS       bool
}

type Network struct {
	SSID        string
	RawSSID     string
	Security    string
	SignalDBM   int
	SignalKnown bool
	Band        string
	Channel     int
	Saved       bool
	Connected   bool
	InRange     bool
	BSSs        []BSS
}

type ScanResult struct {
	Networks  []Network
	Timestamp time.Time
	Interface string
	Truncated bool
}

type Security string

const (
	SecurityOpen       Security = "Open"
	SecurityWEP        Security = "WEP"
	SecurityWPA        Security = "WPA"
	SecurityWPA2       Security = "WPA2"
	SecurityWPA3       Security = "WPA3"
	SecurityMixed      Security = "WPA2/WPA3"
	SecurityEnterprise Security = "Enterprise"
)

type IPv4Mode string

const (
	IPv4DHCP     IPv4Mode = "dhcp"
	IPv4Manual   IPv4Mode = "manual"
	IPv4Disabled IPv4Mode = "disabled"
)

type IPv6Mode string

const (
	IPv6Auto      IPv6Mode = "auto"
	IPv6Manual    IPv6Mode = "manual"
	IPv6LinkLocal IPv6Mode = "link-local"
	IPv6Disabled  IPv6Mode = "disabled"
)

type Route struct {
	Destination string
	Gateway     string
	Device      string
	Metric      int
}

type IPv4Config struct {
	Mode    IPv4Mode
	Address string
	Prefix  int
	Gateway string
	DNS     []string
	Domains []string
	Routes  []Route
}

type IPv6Config struct {
	Mode    IPv6Mode
	Address string
	Prefix  int
	Gateway string
	DNS     []string
}

type Profile struct {
	ID               string
	SSID             string
	Security         Security
	Secret           Secret
	Identity         string
	AnonymousID      string
	EAPMethod        string
	CACert           string
	ClientCert       string
	PrivateKey       string
	PrivateKeySecret Secret
	Managed          bool
	Autoconnect      bool
	Priority         int
	Disabled         bool
	LastConnected    time.Time
	IPv4             IPv4Config
	IPv6             IPv6Config
	MTU              int
	MAC              string
	BSSID            string
	Hidden           bool
}

type InterfaceDetail struct {
	InterfaceInfo
	Radio RadioState
}

type ConfigPreview struct {
	Files []FileDiff
}

type FileDiff struct {
	Path   string
	Before string
	After  string
	Diff   string
}

type Verification struct {
	Status        ConnectionStatus
	GatewayOK     bool
	DNSOK         bool
	HTTPOK        bool
	PortalURL     string
	Message       string
	ChecksSkipped bool
}

type VerifyOptions struct {
	Interface      string
	VerifyInternet bool
	DNSHost        string
	HTTPURL        string
	Timeout        time.Duration
}

type PreflightResult struct {
	Root         bool
	Interface    bool
	Driver       bool
	Radio        RadioState
	Supplicant   bool
	ControlReady bool
	Conflicts    []string
	MissingTools []string
}

type Snapshot struct {
	ID        string
	CreatedAt time.Time
	Files     map[string][]byte
	State     ConnectionState
	Pending   bool
}

type ServiceState string

const (
	ServiceUnknown  ServiceState = "unknown"
	ServiceActive   ServiceState = "active"
	ServiceInactive ServiceState = "inactive"
	ServiceFailed   ServiceState = "failed"
)

type ServiceAction string

const (
	ServiceStart   ServiceAction = "start"
	ServiceStop    ServiceAction = "stop"
	ServiceRestart ServiceAction = "restart"
)

type LogEntry struct {
	Time    time.Time
	Level   string
	Message string
}

type HealthCheck struct {
	ID                   string
	Title                string
	Layer                string
	Status               string
	Detail               string
	Remediation          string
	ErrorCode            string
	RequiresConfirmation bool
}

type Report struct {
	Version       string
	GeneratedAt   time.Time
	Detection     Detection
	Capabilities  Capabilities
	Checks        []HealthCheck
	Logs          []LogEntry
	Configuration string
}
