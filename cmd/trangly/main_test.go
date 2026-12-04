package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/udaypankhaniya/trangly/internal/config"
	"github.com/udaypankhaniya/trangly/pkg/version"
)

func TestLoadSetupConf(t *testing.T) {
	t.Run("round_trip", func(t *testing.T) {
		dir := t.TempDir()
		want := setupConf{Port: 2881, BaseURL: "https://t.example.com", Tunnel: "cloudflare"}
		if err := saveSetupConf(dir, want); err != nil {
			t.Fatalf("saveSetupConf: %v", err)
		}
		got := loadSetupConf(dir)
		if got != want {
			t.Errorf("loadSetupConf = %+v, want %+v", got, want)
		}
	})

	t.Run("legacy_file_without_tunnel", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "setup.conf"), []byte("PORT=2880\nBASE_URL=\n"), 0600); err != nil {
			t.Fatal(err)
		}
		got := loadSetupConf(dir)
		if got.Port != 2880 || got.Tunnel != "" {
			t.Errorf("loadSetupConf = %+v, want Port 2880 and empty Tunnel", got)
		}
	})

	t.Run("missing_file", func(t *testing.T) {
		got := loadSetupConf(t.TempDir())
		if got != (setupConf{}) {
			t.Errorf("loadSetupConf = %+v, want zero value", got)
		}
	})
}

func TestValidatePublicURL(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		tunnel  config.TunnelMode
		want    string
		wantErr bool
	}{
		{name: "tunnel_https_ok", raw: "https://t.example.com", tunnel: config.TunnelCloudflare, want: "https://t.example.com"},
		{name: "trailing_slash_stripped", raw: "https://t.example.com/", tunnel: config.TunnelCloudflare, want: "https://t.example.com"},
		{name: "tunnel_http_rejected", raw: "http://t.example.com", tunnel: config.TunnelNgrok, wantErr: true},
		{name: "tunnel_empty_rejected", raw: "", tunnel: config.TunnelCloudflare, wantErr: true},
		{name: "bare_host_rejected", raw: "t.example.com", tunnel: config.TunnelNone, wantErr: true},
		{name: "public_empty_ok", raw: "", tunnel: config.TunnelNone, want: ""},
		{name: "public_http_ok", raw: "http://1.2.3.4:2880", tunnel: config.TunnelNone, want: "http://1.2.3.4:2880"},
		// The URL is also the CORS origin, which Fiber rejects (panics) if it
		// has a path, query or fragment.
		{name: "path_rejected", raw: "https://t.example.com/app", tunnel: config.TunnelCloudflare, wantErr: true},
		{name: "query_rejected", raw: "https://t.example.com?a=1", tunnel: config.TunnelCloudflare, wantErr: true},
		{name: "fragment_rejected", raw: "https://t.example.com#x", tunnel: config.TunnelCloudflare, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validatePublicURL(tt.raw, tt.tunnel)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("validatePublicURL(%q, %q) = %q, want error", tt.raw, tt.tunnel, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("validatePublicURL(%q, %q) error = %v", tt.raw, tt.tunnel, err)
			}
			if got != tt.want {
				t.Errorf("validatePublicURL(%q, %q) = %q, want %q", tt.raw, tt.tunnel, got, tt.want)
			}
		})
	}
}

func TestResolveSettings(t *testing.T) {
	dir := t.TempDir()
	if err := saveSetupConf(dir, setupConf{Port: 2881, BaseURL: "https://saved.example.com/", Tunnel: "ngrok"}); err != nil {
		t.Fatal(err)
	}

	t.Run("setup_conf_fills_missing_flags", func(t *testing.T) {
		got, err := resolveSettings(dir, version.AppPort, "", "")
		if err != nil {
			t.Fatalf("resolveSettings: %v", err)
		}
		want := settings{BaseURL: "https://saved.example.com", Tunnel: config.TunnelNgrok, Port: 2881}
		if got != want {
			t.Errorf("resolveSettings = %+v, want %+v", got, want)
		}
	})

	t.Run("flags_override_setup_conf", func(t *testing.T) {
		got, err := resolveSettings(dir, 2882, "https://flag.example.com", "cloudflare")
		if err != nil {
			t.Fatalf("resolveSettings: %v", err)
		}
		if got.BaseURL != "https://flag.example.com" || got.Tunnel != config.TunnelCloudflare || got.Port != 2882 {
			t.Errorf("resolveSettings = %+v, want flag values", got)
		}
	})

	t.Run("invalid_flag_url_rejected", func(t *testing.T) {
		if _, err := resolveSettings(dir, version.AppPort, "https://flag.example.com/app", "cloudflare"); err == nil {
			t.Error("resolveSettings accepted a URL with a path")
		}
	})

	t.Run("typo_rejected", func(t *testing.T) {
		if _, err := resolveSettings(dir, version.AppPort, "", "cloudfare"); err == nil {
			t.Error("resolveSettings accepted an unknown tunnel mode")
		}
	})

	t.Run("no_setup_conf", func(t *testing.T) {
		got, err := resolveSettings(t.TempDir(), version.AppPort, "", "")
		if err != nil {
			t.Fatalf("resolveSettings: %v", err)
		}
		if got != (settings{Tunnel: config.TunnelNone, Port: version.AppPort}) {
			t.Errorf("resolveSettings = %+v, want defaults", got)
		}
	})
}

func TestDataDirConflict(t *testing.T) {
	unit := "[Service]\nType=simple\nExecStart=/usr/local/bin/trangly start --data-dir /root/.trangly --port 2880\nRestart=on-failure\n"

	t.Run("same_dir", func(t *testing.T) {
		if err := dataDirConflict(unit, "/root/.trangly"); err != nil {
			t.Errorf("dataDirConflict: %v, want nil", err)
		}
	})
	t.Run("different_dir", func(t *testing.T) {
		err := dataDirConflict(unit, "/home/u/.trangly")
		if err == nil {
			t.Fatal("dataDirConflict = nil, want error")
		}
		if !strings.Contains(err.Error(), "/root/.trangly") || !strings.Contains(err.Error(), "--data-dir") {
			t.Errorf("error %q should name the existing dir and --data-dir", err)
		}
	})
	t.Run("no_unit", func(t *testing.T) {
		if err := dataDirConflict("", "/home/u/.trangly"); err != nil {
			t.Errorf("dataDirConflict: %v, want nil", err)
		}
	})
}

func TestBuildExecStart(t *testing.T) {
	t.Run("minimal", func(t *testing.T) {
		got := buildExecStart("/usr/local/bin/trangly", "/home/u/.trangly", 2880, "", config.TunnelNone, "")
		want := "/usr/local/bin/trangly start --data-dir /home/u/.trangly --port 2880"
		if got != want {
			t.Errorf("buildExecStart = %q, want %q", got, want)
		}
	})

	t.Run("tunnel_full", func(t *testing.T) {
		got := buildExecStart("/usr/local/bin/trangly", "/home/u/.trangly", 2880, "https://t.example.com", config.TunnelCloudflare, "172.17.0.1")
		wantSuffix := " --base-url https://t.example.com --tunnel cloudflare --listen 172.17.0.1"
		if !strings.HasSuffix(got, wantSuffix) {
			t.Errorf("buildExecStart = %q, want suffix %q", got, wantSuffix)
		}
	})
}
