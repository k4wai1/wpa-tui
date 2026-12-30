package fake

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/k4wai1/wpa-tui/internal/backend"
)

func cloneProfile(input backend.Profile) backend.Profile {
	input.IPv4.DNS = append([]string(nil), input.IPv4.DNS...)
	input.IPv4.Domains = append([]string(nil), input.IPv4.Domains...)
	input.IPv4.Routes = append([]backend.Route(nil), input.IPv4.Routes...)
	input.IPv6.DNS = append([]string(nil), input.IPv6.DNS...)
	return input
}
func cloneProfiles(input []backend.Profile) []backend.Profile {
	output := make([]backend.Profile, len(input))
	for index, profile := range input {
		output[index] = cloneProfile(profile)
	}
	return output
}

func (b *Backend) ListProfiles(ctx context.Context) ([]backend.Profile, error) {
	if err := b.beginContext(ctx, "ListProfiles"); err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	profiles := cloneProfiles(b.ProfilesValue)
	sort.SliceStable(profiles, func(i, j int) bool {
		if profiles[i].Priority != profiles[j].Priority {
			return profiles[i].Priority > profiles[j].Priority
		}
		return strings.ToLower(profiles[i].SSID) < strings.ToLower(profiles[j].SSID)
	})
	return profiles, nil
}

func (b *Backend) GetProfile(ctx context.Context, idOrSSID string) (backend.Profile, error) {
	if err := b.beginContext(ctx, "GetProfile", idOrSSID); err != nil {
		return backend.Profile{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, profile := range b.ProfilesValue {
		if profile.ID == idOrSSID || profile.SSID == idOrSSID {
			return cloneProfile(profile), nil
		}
	}
	return backend.Profile{}, backend.NewError("E008", "Profile not found", "No saved profile matches the request.", "Choose a saved profile.", "")
}

func validateProfile(profile backend.Profile) error {
	return validateFakeProfile(profile)
}

func (b *Backend) SaveProfile(ctx context.Context, profile backend.Profile) error {
	if err := b.beginContext(ctx, "SaveProfile", profile.ID, profile.SSID); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	if profile.Security == "" {
		profile.Security = backend.SecurityOpen
	}
	if err := validateProfile(profile); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for index := range b.ProfilesValue {
		if b.ProfilesValue[index].ID == profile.ID && profile.ID != "" || b.ProfilesValue[index].SSID == profile.SSID {
			profile.ID = b.ProfilesValue[index].ID
			profile.Managed = true
			b.ProfilesValue[index] = cloneProfile(profile)
			return nil
		}
	}
	if profile.ID == "" {
		profile.ID = fmt.Sprintf("profile-%d", b.nextProfile)
		b.nextProfile++
	}
	profile.Managed = true
	b.ProfilesValue = append(b.ProfilesValue, cloneProfile(profile))
	return nil
}

func (b *Backend) saveProfileLocked(profile backend.Profile) error {
	if profile.Security == "" {
		profile.Security = backend.SecurityOpen
	}
	if err := validateProfile(profile); err != nil {
		return err
	}
	for index := range b.ProfilesValue {
		if profile.ID != "" && b.ProfilesValue[index].ID == profile.ID || b.ProfilesValue[index].SSID == profile.SSID {
			profile.ID = b.ProfilesValue[index].ID
			profile.Managed = true
			b.ProfilesValue[index] = cloneProfile(profile)
			return nil
		}
	}
	if profile.ID == "" {
		profile.ID = fmt.Sprintf("profile-%d", b.nextProfile)
		b.nextProfile++
	}
	profile.Managed = true
	b.ProfilesValue = append(b.ProfilesValue, cloneProfile(profile))
	return nil
}

func (b *Backend) DeleteProfile(ctx context.Context, idOrSSID string) error {
	if err := b.beginContext(ctx, "DeleteProfile", idOrSSID); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for index, profile := range b.ProfilesValue {
		if profile.ID == idOrSSID || profile.SSID == idOrSSID {
			b.ProfilesValue = append(b.ProfilesValue[:index], b.ProfilesValue[index+1:]...)
			return nil
		}
	}
	return backend.NewError("E008", "Profile not found", "No saved profile matches the request.", "Choose a saved profile.", "")
}

func (b *Backend) ReorderProfiles(ctx context.Context, ids []string) error {
	if err := b.beginContext(ctx, "ReorderProfiles", ids...); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(ids) != len(b.ProfilesValue) {
		return backend.NewError("E006", "Invalid configuration", "Reorder must include every profile exactly once.", "Include every saved profile.", "")
	}
	byID := make(map[string]int, len(b.ProfilesValue))
	for index, profile := range b.ProfilesValue {
		byID[profile.ID] = index
	}
	ordered := make([]backend.Profile, 0, len(ids))
	seen := make(map[string]bool)
	for index, id := range ids {
		profileIndex, ok := byID[id]
		if !ok || seen[id] {
			return backend.NewError("E006", "Invalid configuration", "Reorder contains an unknown or duplicate profile.", "Include every saved profile exactly once.", "")
		}
		seen[id] = true
		profile := b.ProfilesValue[profileIndex]
		profile.Priority = len(ids) - index
		ordered = append(ordered, profile)
	}
	b.ProfilesValue = ordered
	return nil
}

func (b *Backend) PreviewProfile(ctx context.Context, profile backend.Profile) (backend.ConfigPreview, error) {
	if err := b.beginContext(ctx, "PreviewProfile", profile.ID, profile.SSID); err != nil {
		return backend.ConfigPreview{}, err
	}
	if profile.Security == "" {
		profile.Security = backend.SecurityOpen
	}
	if err := validateProfile(profile); err != nil {
		return backend.ConfigPreview{}, err
	}
	after := "ssid=" + fmt.Sprintf("%q", profile.SSID) + "\nsecurity=" + string(profile.Security) + "\nsecret=" + backend.Redacted + "\n"
	return backend.ConfigPreview{Files: []backend.FileDiff{{Path: "/fake/wpa_supplicant.conf", After: after, Diff: "+" + strings.ReplaceAll(after, "\n", "\n+")}}}, nil
}

var hostnameLabelPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

func (b *Backend) Hostname(ctx context.Context) (string, error) {
	if err := b.beginContext(ctx, "Hostname"); err != nil {
		return "", err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.HostnameValue, nil
}

func validFakeHostname(hostname string) bool {
	if hostname == "" || len(hostname) > 253 {
		return false
	}
	for _, label := range strings.Split(hostname, ".") {
		if !hostnameLabelPattern.MatchString(label) {
			return false
		}
	}
	return true
}

func (b *Backend) SetHostname(ctx context.Context, hostname string) error {
	if err := b.beginContext(ctx, "SetHostname", hostname); err != nil {
		return err
	}
	if err := b.mutationAllowed(); err != nil {
		return err
	}
	if !validFakeHostname(hostname) {
		return backend.NewError("E006", "Invalid configuration", "The hostname is invalid.", "Enter a valid RFC 1123 hostname.", "")
	}
	b.mu.Lock()
	b.HostnameValue = hostname
	b.mu.Unlock()
	return nil
}
