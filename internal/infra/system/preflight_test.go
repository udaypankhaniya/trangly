package system

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/udaypankhaniya/trangly/internal/config"
	"github.com/udaypankhaniya/trangly/pkg/version"
)

// versionServer returns a test server whose /api/version reports v.
func versionServer(t *testing.T, v string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"version": v})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// closedServerURL returns the URL of a server that is no longer listening.
func closedServerURL() string {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	return url
}

func TestCheckPublicURL(t *testing.T) {
	ctx := context.Background()

	t.Run("reachable_same_version", func(t *testing.T) {
		srv := versionServer(t, version.Version)
		got := checkPublicURL(ctx, srv.Client(), srv.URL, version.AppPort, config.TunnelCloudflare)
		if got.Status != "ok" {
			t.Errorf("Status = %q, want ok (detail: %s)", got.Status, got.Detail)
		}
	})

	t.Run("other_instance", func(t *testing.T) {
		srv := versionServer(t, "0.0.0-other")
		got := checkPublicURL(ctx, srv.Client(), srv.URL, version.AppPort, config.TunnelNone)
		if got.Status != "fail" {
			t.Errorf("Status = %q, want fail", got.Status)
		}
		if !strings.Contains(got.Detail, "0.0.0-other") || !strings.Contains(got.Detail, version.Version) {
			t.Errorf("Detail %q should mention both versions", got.Detail)
		}
	})

	t.Run("tunnel_unreachable_mentions_network_host", func(t *testing.T) {
		got := checkPublicURL(ctx, http.DefaultClient, closedServerURL(), version.AppPort, config.TunnelCloudflare)
		if got.Status != "fail" {
			t.Errorf("Status = %q, want fail", got.Status)
		}
		// A Docker-run tunnel must use host networking so requests still come
		// from loopback; --listen on a bridge IP would defeat the rate limiter.
		if !strings.Contains(got.Fix, "--network host") {
			t.Errorf("Fix %q should mention --network host", got.Fix)
		}
	})

	t.Run("public_unreachable_mentions_firewall", func(t *testing.T) {
		got := checkPublicURL(ctx, http.DefaultClient, closedServerURL(), version.AppPort, config.TunnelNone)
		if got.Status != "fail" {
			t.Errorf("Status = %q, want fail", got.Status)
		}
		if !strings.Contains(got.Fix, "ufw allow") {
			t.Errorf("Fix %q should mention ufw allow", got.Fix)
		}
	})
}

func TestResolvePortCheck(t *testing.T) {
	portBusy := CheckResult{Name: "Port 2880 available", Status: "fail"}
	portFree := CheckResult{Name: "Port 2880 available", Status: "ok"}
	reachOK := CheckResult{Name: "Public reachability", Status: "ok"}
	reachFail := CheckResult{Name: "Public reachability", Status: "fail"}

	t.Run("busy_port_used_by_this_server", func(t *testing.T) {
		got := resolvePortCheck(portBusy, reachOK, 2880)
		if got.Status != "ok" {
			t.Errorf("Status = %q, want ok", got.Status)
		}
	})
	t.Run("busy_port_unreachable_stays_failed", func(t *testing.T) {
		got := resolvePortCheck(portBusy, reachFail, 2880)
		if got.Status != "fail" {
			t.Errorf("Status = %q, want fail", got.Status)
		}
	})
	t.Run("free_port_unchanged", func(t *testing.T) {
		got := resolvePortCheck(portFree, reachFail, 2880)
		if got != portFree {
			t.Errorf("got %+v, want %+v", got, portFree)
		}
	})
}

func TestCheckPublicReachabilityTunnelSkips(t *testing.T) {
	got := checkPublicReachability(context.Background(), version.AppPort, config.TunnelNgrok)
	if got.Status != "skip" {
		t.Errorf("Status = %q, want skip", got.Status)
	}
}
