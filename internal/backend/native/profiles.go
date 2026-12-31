package native

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

type profileMetadataFile struct {
	Networks map[string]backend.Profile `json:"networks"`
}

// UnmarshalJSON drops credential fields before decoding backend.Profile.
// backend.Secret intentionally has no JSON unmarshaler; accepting its redacted
// marshaled form directly would both fail decoding and risk trusting a
// hand-edited metadata file as a credential source.
func (f *profileMetadataFile) UnmarshalJSON(data []byte) error {
	var wire struct {
		Networks map[string]json.RawMessage `json:"networks"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	f.Networks = make(map[string]backend.Profile, len(wire.Networks))
	for id, raw := range wire.Networks {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return err
		}
		delete(fields, "Secret")
		delete(fields, "PrivateKeySecret")
		delete(fields, "secret")
		delete(fields, "private_key_secret")
		cleaned, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		var profile backend.Profile
		if err := json.Unmarshal(cleaned, &profile); err != nil {
			return err
		}
		f.Networks[id] = profile
	}
	return nil
}

type wpaBlock struct {
	ID      string
	Managed bool
	Start   int
	End     int
	Values  map[string]string
}

func profileIDFromSSID(ssid string) string {
	sum := sha256.Sum256([]byte(ssid))
	return hex.EncodeToString(sum[:16])
}

// ProfileIDFromSSID returns the stable identifier used for managed blocks.
func ProfileIDFromSSID(ssid string) string { return profileIDFromSSID(ssid) }

func (b *Backend) loadMetadata() (profileMetadataFile, error) {
	metadata := profileMetadataFile{Networks: make(map[string]backend.Profile)}
	if b.state == nil {
		return metadata, nil
	}
	err := b.state.LoadJSON("networks.json", &metadata)
	if os.IsNotExist(err) {
		return profileMetadataFile{Networks: make(map[string]backend.Profile)}, nil
	}
	if err != nil {
		return metadata, invalidConfig("Profile metadata is invalid")
	}
	if metadata.Networks == nil {
		metadata.Networks = make(map[string]backend.Profile)
	}
	// Secrets are never accepted from metadata, even if a hand-edited file
	// contains a redacted placeholder or unexpected data.
	for id, profile := range metadata.Networks {
		profile.Secret = backend.Secret{}
		profile.PrivateKeySecret = backend.Secret{}
		metadata.Networks[id] = profile
	}
	return metadata, nil
}

func (b *Backend) saveMetadata(metadata profileMetadataFile) error {
	if b.state == nil {
		return nil
	}
	clean := profileMetadataFile{Networks: make(map[string]backend.Profile, len(metadata.Networks))}
	for id, profile := range metadata.Networks {
		profile.Secret = backend.Secret{}
		profile.PrivateKeySecret = backend.Secret{}
		clean.Networks[id] = profile
	}
	return b.state.SaveJSON("networks.json", clean)
}

func (b *Backend) ListProfiles(context.Context) ([]backend.Profile, error) {
	data, err := os.ReadFile(b.options.WPAConfig)
	if os.IsNotExist(err) {
		return []backend.Profile{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read supplicant configuration: %w", err)
	}
	metadata, err := b.loadMetadata()
	if err != nil {
		return nil, err
	}
	blocks := parseWPABlocks(data)
	profiles := make([]backend.Profile, 0, len(blocks))
	for _, block := range blocks {
		profile := profileFromWPABlock(block)
		if meta, ok := metadata.Networks[block.ID]; ok {
			profile.Autoconnect = meta.Autoconnect
			profile.Priority = meta.Priority
			profile.Disabled = meta.Disabled
			profile.LastConnected = meta.LastConnected
			profile.IPv4 = meta.IPv4
			profile.IPv6 = meta.IPv6
			profile.MTU = meta.MTU
			profile.Managed = block.Managed
			profile.ID = block.ID
		}
		profiles = append(profiles, profile)
	}
	sort.SliceStable(profiles, func(i, j int) bool {
		if profiles[i].Priority != profiles[j].Priority {
			return profiles[i].Priority > profiles[j].Priority
		}
		return strings.ToLower(profiles[i].SSID) < strings.ToLower(profiles[j].SSID)
	})
	return profiles, nil
}

func (b *Backend) GetProfile(ctx context.Context, idOrSSID string) (backend.Profile, error) {
	profiles, err := b.ListProfiles(ctx)
	if err != nil {
		return backend.Profile{}, err
	}
	for _, profile := range profiles {
		if profile.ID == idOrSSID || profile.SSID == idOrSSID {
			return profile, nil
		}
	}
	return backend.Profile{}, backend.NewError("E008", "Profile not found", "No saved profile matches the requested ID or SSID.", "Choose a saved profile and try again.", "")
}

func (b *Backend) SaveProfile(ctx context.Context, profile backend.Profile) error {
	return b.mutate(ctx, "profile", func() error {
		return b.saveProfileLocked(ctx, profile, true)
	})
}

func (b *Backend) saveProfileLocked(ctx context.Context, profile backend.Profile, apply bool) error {
	if profile.Security == "" {
		profile.Security = backend.SecurityOpen
	}
	if err := ValidateProfile(profile); err != nil {
		return err
	}
	original, err := os.ReadFile(b.options.WPAConfig)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read supplicant configuration: %w", err)
	}
	metadata, err := b.loadMetadata()
	if err != nil {
		return err
	}
	beforeMetadata := profileMetadataFile{Networks: copyProfileMap(metadata.Networks)}
	updated, changed, err := renderWPAManaged(original, &profile)
	if err != nil {
		return err
	}
	meta := metadata.Networks[profile.ID]
	meta.ID = profile.ID
	meta.SSID = profile.SSID
	meta.Managed = true
	meta.Autoconnect = profile.Autoconnect
	meta.Priority = profile.Priority
	meta.Disabled = profile.Disabled
	meta.LastConnected = profile.LastConnected
	meta.IPv4, meta.IPv6 = profile.IPv4, profile.IPv6
	meta.MTU, meta.MAC, meta.BSSID, meta.Hidden = profile.MTU, profile.MAC, profile.BSSID, profile.Hidden
	metadata.Networks[profile.ID] = meta
	metadataChanged := !reflect.DeepEqual(beforeMetadata.Networks, metadata.Networks)
	if !changed && !metadataChanged {
		return nil
	}
	if changed {
		if err := b.config.ApplyAtomic(ctx, b.options.WPAConfig, updated, 0o600, b.config.ValidateWPA); err != nil {
			return err
		}
	}
	if metadataChanged {
		if err := b.saveMetadata(metadata); err != nil {
			_ = b.config.ApplyAtomic(ctx, b.options.WPAConfig, original, 0o600, nil)
			return fmt.Errorf("save profile metadata: %w", err)
		}
	}
	if apply && changed {
		if err := b.applyWPAConfiguration(ctx); err != nil {
			_ = b.config.ApplyAtomic(context.Background(), b.options.WPAConfig, original, 0o600, nil)
			_ = b.saveMetadata(beforeMetadata)
			return err
		}
	}
	b.addLog("info", "Saved Wi-Fi profile "+profile.ID)
	return nil
}

func copyProfileMap(input map[string]backend.Profile) map[string]backend.Profile {
	output := make(map[string]backend.Profile, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}

func (b *Backend) DeleteProfile(ctx context.Context, idOrSSID string) error {
	return b.mutate(ctx, "profile", func() error {
		profile, err := b.GetProfile(ctx, idOrSSID)
		if err != nil {
			return err
		}
		if !profile.Managed {
			return invalidConfig("Unmanaged profiles cannot be deleted safely")
		}
		original, err := os.ReadFile(b.options.WPAConfig)
		if err != nil {
			return err
		}
		metadata, err := b.loadMetadata()
		if err != nil {
			return err
		}
		beforeMetadata := profileMetadataFile{Networks: copyProfileMap(metadata.Networks)}
		updated, found := removeWPABlock(original, profile.ID)
		if !found {
			return invalidConfig("Managed profile block not found")
		}
		delete(metadata.Networks, profile.ID)
		if err := b.config.ApplyAtomic(ctx, b.options.WPAConfig, updated, 0o600, b.config.ValidateWPA); err != nil {
			return err
		}
		if err := b.saveMetadata(metadata); err != nil {
			_ = b.config.ApplyAtomic(ctx, b.options.WPAConfig, original, 0o600, nil)
			return err
		}
		if err := b.applyWPAConfiguration(ctx); err != nil {
			_ = b.config.ApplyAtomic(context.Background(), b.options.WPAConfig, original, 0o600, nil)
			_ = b.saveMetadata(beforeMetadata)
			return err
		}
		return nil
	})
}

func (b *Backend) ReorderProfiles(ctx context.Context, ids []string) error {
	return b.mutate(ctx, "profile", func() error {
		profiles, err := b.ListProfiles(ctx)
		if err != nil {
			return err
		}
		byID := make(map[string]backend.Profile, len(profiles))
		for _, profile := range profiles {
			byID[profile.ID] = profile
		}
		if len(ids) != len(byID) {
			return invalidConfig("Reorder must include every saved profile exactly once")
		}
		seen := make(map[string]bool, len(ids))
		metadata, err := b.loadMetadata()
		if err != nil {
			return err
		}
		beforeMetadata := copyProfileMap(metadata.Networks)
		original, err := os.ReadFile(b.options.WPAConfig)
		if err != nil {
			return err
		}
		updated := original
		for index, id := range ids {
			profile, ok := byID[id]
			if !ok || seen[id] || !profile.Managed {
				return invalidConfig("Reorder contains an unknown, duplicate, or unmanaged profile")
			}
			seen[id] = true
			profile.Priority = len(ids) - index
			if profile.Priority > 100 {
				profile.Priority = 100
			}
			updated, _, err = renderWPAManaged(updated, &profile)
			if err != nil {
				return err
			}
			meta := metadata.Networks[id]
			meta.Priority = profile.Priority
			metadata.Networks[id] = meta
		}
		if bytes.Equal(original, updated) && reflect.DeepEqual(beforeMetadata, metadata.Networks) {
			return nil
		}
		if err := b.config.ApplyAtomic(ctx, b.options.WPAConfig, updated, 0o600, b.config.ValidateWPA); err != nil {
			return err
		}
		if err := b.saveMetadata(metadata); err != nil {
			_ = b.config.ApplyAtomic(ctx, b.options.WPAConfig, original, 0o600, nil)
			return err
		}
		if err := b.applyWPAConfiguration(ctx); err != nil {
			_ = b.config.ApplyAtomic(context.Background(), b.options.WPAConfig, original, 0o600, nil)
			_ = b.saveMetadata(profileMetadataFile{Networks: beforeMetadata})
			return err
		}
		return nil
	})
}

func bytesEqual(a, b []byte) bool { return bytes.Equal(a, b) }

func (b *Backend) PreviewProfile(ctx context.Context, profile backend.Profile) (backend.ConfigPreview, error) {
	if profile.Security == "" {
		profile.Security = backend.SecurityOpen
	}
	if err := ValidateProfile(profile); err != nil {
		return backend.ConfigPreview{}, err
	}
	original, err := os.ReadFile(b.options.WPAConfig)
	if err != nil && !os.IsNotExist(err) {
		return backend.ConfigPreview{}, err
	}
	updated, _, err := renderWPAManaged(original, &profile)
	if err != nil {
		return backend.ConfigPreview{}, err
	}
	before, after := redactConfigSecrets(string(original)), redactConfigSecrets(string(updated))
	preview := backend.ConfigPreview{Files: []backend.FileDiff{{
		Path: b.options.WPAConfig, Before: before, After: after,
		Diff: UnifiedDiff(b.options.WPAConfig, before, after),
	}}}
	return preview, nil
}

func (b *Backend) applyWPAConfiguration(ctx context.Context) error {
	// Omitting -i lets wpa_cli use its default control interface. Connection
	// operations use the explicit interface-specific form instead.
	base := []string{"wpa_cli", "-p", b.options.ControlDir, "-i", b.wpaInterface()}
	result, runErr := b.run(ctx, appendArgv(base, "reconfigure"), b.options.CommandTimeout)
	if runErr == nil && result.ExitCode == 0 {
		return nil
	}
	// Restart is the documented fallback. The profile save/restart is one
	// explicitly requested mutation and is rolled back if it fails.
	if err := b.services.Control(ctx, "wpa_supplicant", backend.ServiceRestart); err != nil {
		if runErr != nil {
			return runErr
		}
		return commandError(result, nil, "The supplicant configuration could not be applied.")
	}
	return nil
}

type configLine struct {
	text       string
	start, end int
}

func splitConfigLines(data []byte) []configLine {
	var lines []configLine
	for start := 0; start < len(data); {
		end := start
		for end < len(data) && data[end] != '\n' {
			end++
		}
		if end < len(data) {
			end++
		}
		lines = append(lines, configLine{text: string(data[start:end]), start: start, end: end})
		start = end
	}
	return lines
}

func parseWPABlocks(data []byte) []wpaBlock {
	lines := splitConfigLines(data)
	var blocks []wpaBlock
	pendingID, pendingStart := "", -1
	for index := 0; index < len(lines); index++ {
		trimmed := strings.TrimSpace(lines[index].text)
		if strings.HasPrefix(trimmed, "# wpa-tui:") {
			pendingID = strings.TrimSpace(strings.TrimPrefix(trimmed, "# wpa-tui:"))
			pendingStart = lines[index].start
			continue
		}
		if !strings.HasPrefix(trimmed, "network={") {
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				pendingID, pendingStart = "", -1
			}
			continue
		}
		block := wpaBlock{ID: pendingID, Managed: pendingID != "", Start: lines[index].start, Values: make(map[string]string)}
		if block.Managed {
			block.Start = pendingStart
		}
		closed := false
		for index < len(lines) {
			line := strings.TrimSpace(lines[index].text)
			block.End = lines[index].end
			if !strings.HasPrefix(line, "network={") {
				if key, value, ok := strings.Cut(line, "="); ok {
					block.Values[strings.TrimSpace(key)] = strings.TrimSpace(value)
				}
			}
			if line == "}" {
				closed = true
				break
			}
			index++
		}
		if !closed {
			// Never rewrite an incomplete block: doing so could discard the
			// remainder of a file being edited by another process.
			break
		}
		if block.ID == "" {
			block.ID = "external-" + profileIDFromSSID(unquoteWPA(block.Values["ssid"]))[:12]
		}
		blocks = append(blocks, block)
		pendingID, pendingStart = "", -1
	}
	return blocks
}

func profileFromWPABlock(block wpaBlock) backend.Profile {
	values := block.Values
	profile := backend.Profile{
		ID: block.ID, SSID: unquoteWPA(values["ssid"]), Managed: block.Managed,
		Autoconnect: true, Hidden: values["scan_ssid"] == "1", BSSID: values["bssid"], MAC: values["macaddr"],
		Disabled: values["disabled"] == "1",
	}
	profile.Autoconnect = !profile.Disabled
	profile.Priority, _ = strconv.Atoi(values["priority"])
	keyManagement := strings.ToUpper(values["key_mgmt"])
	protocols := strings.ToUpper(values["proto"])
	hasRSNProto := strings.Contains(protocols, "RSN") || strings.Contains(protocols, "WPA2")
	hasLegacyWPAProto := strings.Contains(protocols, "WPA") && !hasRSNProto
	// wpa_supplicant defaults key_mgmt to WPA-PSK when psk is present, so
	// external blocks that omit key_mgmt (common in hand-written configs)
	// must not be reported as Open. Likewise, proto=RSN means WPA2 and a bare
	// WPA proto means WPA.
	hasPSK := strings.Contains(keyManagement, "PSK") || keyManagement == "" && values["psk"] != ""
	switch {
	case strings.Contains(keyManagement, "SAE") && (strings.Contains(keyManagement, "PSK") || keyManagement == "" && values["psk"] != ""):
		profile.Security = backend.SecurityMixed
	case strings.Contains(keyManagement, "SAE"):
		profile.Security = backend.SecurityWPA3
	case strings.Contains(keyManagement, "EAP"):
		profile.Security = backend.SecurityEnterprise
	case hasPSK:
		if hasLegacyWPAProto {
			profile.Security = backend.SecurityWPA
		} else {
			profile.Security = backend.SecurityWPA2
		}
	case values["wep_key0"] != "":
		profile.Security = backend.SecurityWEP
	default:
		profile.Security = backend.SecurityOpen
	}
	if values["psk"] != "" {
		profile.Secret = backend.NewSecret(unquoteWPA(values["psk"]))
	} else if values["wep_key0"] != "" {
		profile.Secret = backend.NewSecret(unquoteWPA(values["wep_key0"]))
	} else if values["password"] != "" {
		profile.Secret = backend.NewSecret(unquoteWPA(values["password"]))
	}
	profile.PrivateKeySecret = backend.NewSecret(unquoteWPA(values["private_key_passwd"]))
	profile.Identity = unquoteWPA(values["identity"])
	profile.AnonymousID = unquoteWPA(values["anonymous_identity"])
	profile.EAPMethod = strings.ToUpper(unquoteWPA(values["eap"]))
	profile.CACert = unquoteWPA(values["ca_cert"])
	profile.ClientCert = unquoteWPA(values["client_cert"])
	profile.PrivateKey = unquoteWPA(values["private_key"])
	return profile
}

func renderWPAManaged(original []byte, profile *backend.Profile) ([]byte, bool, error) {
	if profile.ID == "" {
		profile.ID = profileIDFromSSID(profile.SSID)
	}
	if !profileID.MatchString(profile.ID) {
		return nil, false, invalidConfig("Invalid profile ID")
	}
	blocks := parseWPABlocks(original)
	var existing *wpaBlock
	for index := range blocks {
		if blocks[index].Managed && blocks[index].ID == profile.ID || unquoteWPA(blocks[index].Values["ssid"]) == profile.SSID {
			existing = &blocks[index]
			break
		}
	}
	if existing != nil {
		if !existing.Managed && !profile.Managed {
			return nil, false, invalidConfig("Converting an unmanaged profile requires explicit managed mode")
		}
		profile.ID = existing.ID
		profile.Managed = true
	}
	rendered := renderWPABlock(*profile)
	if existing != nil {
		updated := make([]byte, 0, len(original)-(existing.End-existing.Start)+len(rendered))
		updated = append(updated, original[:existing.Start]...)
		updated = append(updated, rendered...)
		updated = append(updated, original[existing.End:]...)
		return updated, !bytesEqual(original, updated), nil
	}
	updated := append([]byte(nil), original...)
	if len(updated) != 0 && updated[len(updated)-1] != '\n' {
		updated = append(updated, '\n')
	}
	updated = append(updated, rendered...)
	return updated, true, nil
}

func renderWPABlock(profile backend.Profile) []byte {
	var out strings.Builder
	fmt.Fprintf(&out, "# wpa-tui:%s\nnetwork={\n", profile.ID)
	fmt.Fprintf(&out, "    ssid=%s\n", quoteWPA(profile.SSID))
	switch profile.Security {
	case backend.SecurityOpen:
		out.WriteString("    key_mgmt=NONE\n")
	case backend.SecurityWEP:
		out.WriteString("    key_mgmt=NONE\n    wep_tx_keyidx=0\n")
		secret := profile.Secret.Reveal()
		if isHexString(secret) && (len(secret) == 10 || len(secret) == 26) {
			fmt.Fprintf(&out, "    wep_key0=%s\n", secret)
		} else {
			fmt.Fprintf(&out, "    wep_key0=%s\n", quoteWPA(secret))
		}
	case backend.SecurityWPA, backend.SecurityWPA2:
		out.WriteString("    key_mgmt=WPA-PSK\n")
		if profile.Security == backend.SecurityWPA {
			out.WriteString("    proto=WPA\n")
		} else {
			out.WriteString("    proto=RSN\n")
		}
		secret := profile.Secret.Reveal()
		if len(secret) == 64 && isHexString(secret) {
			fmt.Fprintf(&out, "    psk=%s\n", secret)
		} else {
			fmt.Fprintf(&out, "    psk=%s\n", deriveWPAPSK(secret, profile.SSID))
		}
	case backend.SecurityWPA3, backend.SecurityMixed:
		if profile.Security == backend.SecurityWPA3 {
			out.WriteString("    key_mgmt=SAE\n")
		} else {
			out.WriteString("    key_mgmt=WPA-PSK SAE\n")
		}
		fmt.Fprintf(&out, "    psk=%s\n", quoteWPA(profile.Secret.Reveal()))
	case backend.SecurityEnterprise:
		out.WriteString("    key_mgmt=WPA-EAP\n")
		fmt.Fprintf(&out, "    eap=%s\n", quoteWPA(strings.ToUpper(profile.EAPMethod)))
		fmt.Fprintf(&out, "    identity=%s\n", quoteWPA(profile.Identity))
		if profile.AnonymousID != "" {
			fmt.Fprintf(&out, "    anonymous_identity=%s\n", quoteWPA(profile.AnonymousID))
		}
		if profile.CACert != "" {
			fmt.Fprintf(&out, "    ca_cert=%s\n", quoteWPA(profile.CACert))
		}
		if profile.ClientCert != "" {
			fmt.Fprintf(&out, "    client_cert=%s\n", quoteWPA(profile.ClientCert))
		}
		if profile.PrivateKey != "" {
			fmt.Fprintf(&out, "    private_key=%s\n", quoteWPA(profile.PrivateKey))
		}
		if profile.Secret.Set() {
			fmt.Fprintf(&out, "    password=%s\n", quoteWPA(profile.Secret.Reveal()))
		}
		if profile.PrivateKeySecret.Set() {
			fmt.Fprintf(&out, "    private_key_passwd=%s\n", quoteWPA(profile.PrivateKeySecret.Reveal()))
		}
	}
	if profile.Priority != 0 {
		fmt.Fprintf(&out, "    priority=%d\n", profile.Priority)
	}
	if profile.Disabled {
		out.WriteString("    disabled=1\n")
	}
	if profile.Hidden {
		out.WriteString("    scan_ssid=1\n")
	}
	if profile.BSSID != "" {
		fmt.Fprintf(&out, "    bssid=%s\n", profile.BSSID)
	}
	if profile.MAC != "" {
		fmt.Fprintf(&out, "    macaddr=%s\n", profile.MAC)
	}
	out.WriteString("}\n")
	return []byte(out.String())
}

func removeWPABlock(original []byte, id string) ([]byte, bool) {
	for _, block := range parseWPABlocks(original) {
		if block.Managed && block.ID == id {
			updated := append([]byte(nil), original[:block.Start]...)
			updated = append(updated, original[block.End:]...)
			return updated, true
		}
	}
	return original, false
}

func quoteWPA(value string) string {
	var out strings.Builder
	out.WriteByte('"')
	for index := 0; index < len(value); index++ {
		ch := value[index]
		switch ch {
		case '\\', '"':
			out.WriteByte('\\')
			out.WriteByte(ch)
		case '\n', '\r', '\t':
			fmt.Fprintf(&out, "\\x%02x", ch)
		default:
			if ch < 0x20 || ch == 0x7f {
				fmt.Fprintf(&out, "\\x%02x", ch)
			} else {
				out.WriteByte(ch)
			}
		}
	}
	out.WriteByte('"')
	return out.String()
}

func unquoteWPA(value string) string {
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		if unquoted, err := strconv.Unquote(value); err == nil {
			return unquoted
		}
		return value[1 : len(value)-1]
	}
	return value
}

func isHexString(value string) bool {
	if value == "" {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func redactConfigSecrets(input string) string {
	lines := strings.SplitAfter(input, "\n")
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		key, _, _ := strings.Cut(trimmed, "=")
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "psk", "password", "private_key_passwd", "wep_key0", "wep_key1", "wep_key2", "wep_key3":
			indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			ending := ""
			if strings.HasSuffix(line, "\n") {
				ending = "\n"
			}
			lines[index] = indent + strings.TrimSpace(key) + "=" + backend.Redacted + ending
		}
	}
	return strings.Join(lines, "")
}

func deriveWPAPSK(password, ssid string) string {
	// WPA/WPA2 PSK is PBKDF2-HMAC-SHA1(password, SSID, 4096, 32).
	// SHA-1 produces 20-byte blocks, so a 32-byte derived key needs two
	// blocks (T1 full, T2 truncated to 12 bytes).
	const (
		iterations = 4096
		keyLen     = 32
		hashLen    = 20
	)
	passwordBytes, ssidBytes := []byte(password), []byte(ssid)
	blocks := (keyLen + hashLen - 1) / hashLen
	derived := make([]byte, 0, blocks*hashLen)
	for block := 1; block <= blocks; block++ {
		u := hmacSHA1(passwordBytes, append(append([]byte(nil), ssidBytes...), 0, 0, 0, byte(block)))
		result := append([]byte(nil), u...)
		for round := 1; round < iterations; round++ {
			u = hmacSHA1(passwordBytes, u)
			for index := range result {
				result[index] ^= u[index]
			}
		}
		derived = append(derived, result...)
	}
	return hex.EncodeToString(derived[:keyLen])
}

func hmacSHA1(key, data []byte) []byte {
	h := hmac.New(sha1.New, key)
	_, _ = h.Write(data)
	return h.Sum(nil)
}

// wpaInterface returns the wireless interface used for global wpa_cli
// operations. Without -i wpa_cli fails when the control directory contains
// a per-interface socket (for example wlp2s0). Empty falls back to the old
// behaviour on hosts with a single global socket.
func (b *Backend) wpaInterface() string {
	entries, err := os.ReadDir(b.options.ControlDir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSocket != 0 {
			return entry.Name()
		}
	}
	return ""
}
