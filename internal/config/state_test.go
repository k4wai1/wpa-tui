package config

import (
	"path/filepath"
	"testing"
)

func TestDefaultStateDir(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    string
		wantErr bool
	}{
		{
			name: "XDG_STATE_HOME set",
			env:  map[string]string{"XDG_STATE_HOME": "/tmp/xdg-state", "HOME": "/home/user"},
			want: filepath.Join("/tmp/xdg-state", "wpa-tui"),
		},
		{
			name: "fallback to HOME",
			env:  map[string]string{"HOME": "/home/user"},
			want: filepath.Join("/home/user", ".local", "state", "wpa-tui"),
		},
		{
			name: "empty XDG_STATE_HOME falls back to HOME",
			env:  map[string]string{"XDG_STATE_HOME": "", "HOME": "/home/user"},
			want: filepath.Join("/home/user", ".local", "state", "wpa-tui"),
		},
		{
			name: "relative XDG_STATE_HOME is ignored",
			env:  map[string]string{"XDG_STATE_HOME": "relative/state", "HOME": "/home/user"},
			want: filepath.Join("/home/user", ".local", "state", "wpa-tui"),
		},
		{
			name:    "neither variable set",
			env:     map[string]string{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DefaultStateDir(tt.env)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("DefaultStateDir(%v) = %q, want error", tt.env, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("DefaultStateDir(%v): %v", tt.env, err)
			}
			if got != tt.want {
				t.Fatalf("DefaultStateDir(%v) = %q, want %q", tt.env, got, tt.want)
			}
		})
	}
}
