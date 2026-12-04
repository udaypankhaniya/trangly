// Package config provides the runtime configuration for Trangly.
// All paths are derived from AppDataDir (defined in pkg/version) — never hardcoded.
package config

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/udaypankhaniya/trangly/pkg/version"
)

// Config holds all runtime configuration values resolved at startup.
type Config struct {
	// DataDir is the root directory for all Trangly data (~/.trangly by default).
	DataDir string
	// Port is the TCP port the HTTP server listens on.
	Port int
	// DBPath is the absolute path to the SQLite database file.
	DBPath string
	// MasterKeyPath is the absolute path to the AES-256 master key file.
	MasterKeyPath string
	// LogsDir is the directory where per-job log files are stored.
	LogsDir string
	// WorkspacesDir is the directory where git workspaces are cloned.
	WorkspacesDir string
	// Tunnel is the tunnel in front of this server (none, cloudflare, ngrok).
	// Set by the caller after Load.
	Tunnel TunnelMode
	// ListenHost is the host/IP the HTTP server binds to; empty means all
	// interfaces. Set by the caller after Load (see ListenHost).
	ListenHost string
}

// TunnelMode names the tunnel that sits in front of the server, if any.
type TunnelMode string

const (
	// TunnelNone means the server is reached directly (public IP or domain).
	TunnelNone TunnelMode = "none"
	// TunnelCloudflare means the server sits behind a Cloudflare Tunnel.
	TunnelCloudflare TunnelMode = "cloudflare"
	// TunnelNgrok means the server sits behind an ngrok tunnel.
	TunnelNgrok TunnelMode = "ngrok"
)

// IsTunnel reports whether m is a real tunnel (cloudflare or ngrok). The zero
// value and TunnelNone are not.
func (m TunnelMode) IsTunnel() bool {
	return m == TunnelCloudflare || m == TunnelNgrok
}

// ParseTunnelMode converts user input to a TunnelMode. Empty input means
// TunnelNone; any unknown value is an error so typos are not silently ignored.
func ParseTunnelMode(s string) (TunnelMode, error) {
	value := strings.ToLower(strings.TrimSpace(s))
	switch value {
	case "", string(TunnelNone):
		return TunnelNone, nil
	case string(TunnelCloudflare):
		return TunnelCloudflare, nil
	case string(TunnelNgrok):
		return TunnelNgrok, nil
	default:
		return "", fmt.Errorf("config: unknown tunnel mode %q (valid: none, cloudflare, ngrok)", s)
	}
}

// ListenHost returns the host the HTTP server should bind to. An explicit
// override always wins; behind a tunnel the default is loopback only, so the
// port is not exposed on the public IP; otherwise all interfaces ("").
func ListenHost(mode TunnelMode, override string) string {
	if override != "" {
		return override
	}
	if mode.IsTunnel() {
		return "127.0.0.1"
	}
	return ""
}

// Load resolves configuration from the given data directory and port.
// If dataDir is empty, it defaults to version.AppDataDir (~/.trangly) with
// the home directory expanded.
func Load(dataDir string, port int) (Config, error) {
	if dataDir == "" {
		dataDir = version.AppDataDir
	}
	dataDir = ExpandHome(dataDir)

	if port == 0 {
		port = version.AppPort
	}

	// Create all required directories up front so later code can assume they exist.
	dirs := []string{
		dataDir,
		filepath.Join(dataDir, "logs"),
		filepath.Join(dataDir, "workspaces"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0700); err != nil {
			return Config{}, fmt.Errorf("config: create dir %s: %w", d, err)
		}
	}

	return Config{
		DataDir:       dataDir,
		Port:          port,
		DBPath:        filepath.Join(dataDir, "config.db"),
		MasterKeyPath: filepath.Join(dataDir, "master.key"),
		LogsDir:       filepath.Join(dataDir, "logs"),
		WorkspacesDir: filepath.Join(dataDir, "workspaces"),
		Tunnel:        TunnelNone,
	}, nil
}

// homeForUser returns the home directory "~" should mean. Under sudo (uid 0
// with SUDO_USER set to someone other than root) it is the invoking user's
// home, so `sudo trangly install` finds the data `trangly setup` created;
// otherwise it is the current user's home.
func homeForUser(uid int, sudoUser string) (string, error) {
	if uid == 0 && sudoUser != "" && sudoUser != "root" {
		u, err := user.Lookup(sudoUser)
		if err != nil {
			return "", fmt.Errorf("look up sudo user %s: %w", sudoUser, err)
		}
		return u.HomeDir, nil
	}
	return os.UserHomeDir()
}

// ExpandHome replaces a leading "~" with the user's home directory
// (the invoking user's home when run under sudo, see homeForUser).
func ExpandHome(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}
	home, err := homeForUser(os.Getuid(), os.Getenv("SUDO_USER"))
	if err != nil {
		return path
	}
	return filepath.Join(home, path[1:])
}
