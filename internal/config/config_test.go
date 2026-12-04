package config

import (
	"os"
	"os/user"
	"strings"
	"testing"
)

func TestIsTunnel(t *testing.T) {
	tests := []struct {
		mode TunnelMode
		want bool
	}{
		{mode: TunnelCloudflare, want: true},
		{mode: TunnelNgrok, want: true},
		{mode: TunnelNone, want: false},
		{mode: "", want: false},
	}
	for _, tt := range tests {
		if got := tt.mode.IsTunnel(); got != tt.want {
			t.Errorf("TunnelMode(%q).IsTunnel() = %v, want %v", tt.mode, got, tt.want)
		}
	}
}

func TestHomeForUser(t *testing.T) {
	ownHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		uid      int
		sudoUser string
	}{
		{name: "non_root_ignores_sudo_user", uid: 1000, sudoUser: "nobody"},
		{name: "root_without_sudo_user", uid: 0, sudoUser: ""},
		{name: "root_sudo_root", uid: 0, sudoUser: "root"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := homeForUser(tt.uid, tt.sudoUser)
			if err != nil {
				t.Fatalf("homeForUser: %v", err)
			}
			if got != ownHome {
				t.Errorf("homeForUser(%d, %q) = %q, want %q", tt.uid, tt.sudoUser, got, ownHome)
			}
		})
	}

	t.Run("root_with_sudo_user", func(t *testing.T) {
		nobody, err := user.Lookup("nobody")
		if err != nil {
			t.Skip("no 'nobody' user on this system")
		}
		got, err := homeForUser(0, "nobody")
		if err != nil {
			t.Fatalf("homeForUser: %v", err)
		}
		if got != nobody.HomeDir {
			t.Errorf("homeForUser(0, \"nobody\") = %q, want %q", got, nobody.HomeDir)
		}
	})
}

func TestParseTunnelMode(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    TunnelMode
		wantErr bool
	}{
		{name: "empty", input: "", want: TunnelNone},
		{name: "none", input: "none", want: TunnelNone},
		{name: "cloudflare", input: "cloudflare", want: TunnelCloudflare},
		{name: "upper", input: "Cloudflare ", want: TunnelCloudflare},
		{name: "ngrok", input: "ngrok", want: TunnelNgrok},
		{name: "typo", input: "cloudfare", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTunnelMode(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseTunnelMode(%q) error = nil, want error", tt.input)
				}
				if !strings.Contains(err.Error(), "cloudflare") {
					t.Errorf("error %q does not list valid modes", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseTunnelMode(%q) error = %v", tt.input, err)
			}
			if got != tt.want {
				t.Errorf("ParseTunnelMode(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestListenHost(t *testing.T) {
	tests := []struct {
		name     string
		mode     TunnelMode
		override string
		want     string
	}{
		{name: "none_default", mode: TunnelNone, override: "", want: ""},
		{name: "tunnel_default", mode: TunnelCloudflare, override: "", want: "127.0.0.1"},
		{name: "override_wins", mode: TunnelNgrok, override: "0.0.0.0", want: "0.0.0.0"},
		{name: "override_in_none", mode: TunnelNone, override: "10.0.0.5", want: "10.0.0.5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ListenHost(tt.mode, tt.override)
			if got != tt.want {
				t.Errorf("ListenHost(%q, %q) = %q, want %q", tt.mode, tt.override, got, tt.want)
			}
		})
	}
}
