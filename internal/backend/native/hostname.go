package native

import (
	"context"
	"os"
	"strings"
)

func (b *Backend) Hostname(ctx context.Context) (string, error) {
	if data, err := os.ReadFile(b.options.HostnameFile); err == nil {
		if hostname := strings.TrimSpace(string(data)); hostname != "" {
			return hostname, nil
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	result, err := b.run(ctx, []string{"hostname"}, b.options.CommandTimeout)
	if err != nil || result.ExitCode != 0 {
		return "", commandError(result, err, "The hostname could not be read.")
	}
	return strings.TrimSpace(result.Stdout), nil
}

func (b *Backend) SetHostname(ctx context.Context, hostname string) error {
	return b.mutate(ctx, "hostname", func() error {
		hostname = strings.TrimSpace(hostname)
		if err := ValidateHostname(hostname); err != nil {
			return err
		}
		current, err := b.Hostname(ctx)
		if err == nil && current == hostname {
			return nil
		}
		original, readErr := os.ReadFile(b.options.HostnameFile)
		if readErr != nil && !os.IsNotExist(readErr) {
			return readErr
		}
		if err := b.config.ApplyAtomic(ctx, b.options.HostnameFile, []byte(hostname+"\n"), 0, nil); err != nil {
			return err
		}
		argv := []string{"hostname", hostname}
		if b.initSystem == "systemd" {
			argv = []string{"hostnamectl", "set-hostname", hostname}
		}
		result, err := b.run(ctx, argv, b.options.CommandTimeout)
		if err != nil || result.ExitCode != 0 {
			_ = b.config.ApplyAtomic(context.Background(), b.options.HostnameFile, original, 0, nil)
			return commandError(result, err, "The hostname could not be changed.")
		}
		b.addLog("info", "Hostname changed to "+hostname)
		return nil
	})
}
