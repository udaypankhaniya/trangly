package middleware

import (
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/udaypankhaniya/trangly/internal/config"
)

// TestForwardedFor checks that every X-Forwarded-For header line is read, so a
// client-sent line cannot hide the one the tunnel added after it.
func TestForwardedFor(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error {
		return c.SendString(forwardedFor(c))
	})

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Add("X-Forwarded-For", "9.9.9.9")
	req.Header.Add("X-Forwarded-For", "1.2.3.4")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(body), "9.9.9.9, 1.2.3.4"; got != want {
		t.Errorf("forwardedFor = %q, want %q", got, want)
	}
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		name   string
		remote string
		cf     string
		xff    string
		mode   config.TunnelMode
		want   string
	}{
		{name: "none_ignores_headers", remote: "127.0.0.1", cf: "1.2.3.4", xff: "5.6.7.8", mode: config.TunnelNone, want: "127.0.0.1"},
		{name: "cloudflare_from_loopback", remote: "127.0.0.1", cf: "1.2.3.4", mode: config.TunnelCloudflare, want: "1.2.3.4"},
		// IPv6 clients are keyed by their /64: one host usually owns a whole /64,
		// so per-address buckets would let it rotate addresses past the limit.
		{name: "cloudflare_ipv6_client", remote: "::1", cf: "2001:db8::7", mode: config.TunnelCloudflare, want: "2001:db8::"},
		{name: "cloudflare_ipv6_same_64", remote: "127.0.0.1", cf: "2001:db8::ffff:1234", mode: config.TunnelCloudflare, want: "2001:db8::"},
		{name: "cloudflare_ipv6_other_64", remote: "127.0.0.1", cf: "2001:db8:0:1::7", mode: config.TunnelCloudflare, want: "2001:db8:0:1::"},
		{name: "cloudflare_spoofed_from_internet", remote: "203.0.113.9", cf: "1.2.3.4", mode: config.TunnelCloudflare, want: "203.0.113.9"},
		{name: "cloudflare_garbage_header", remote: "127.0.0.1", cf: "not-an-ip", mode: config.TunnelCloudflare, want: "127.0.0.1"},
		{name: "cloudflare_missing_header", remote: "127.0.0.1", mode: config.TunnelCloudflare, want: "127.0.0.1"},
		{name: "ngrok_rightmost", remote: "127.0.0.1", xff: "9.9.9.9, 1.2.3.4", mode: config.TunnelNgrok, want: "1.2.3.4"},
		{name: "ngrok_single", remote: "127.0.0.1", xff: "1.2.3.4", mode: config.TunnelNgrok, want: "1.2.3.4"},
		{name: "ngrok_spoofed_from_internet", remote: "203.0.113.9", xff: "1.2.3.4", mode: config.TunnelNgrok, want: "203.0.113.9"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := clientIP(tt.remote, tt.cf, tt.xff, tt.mode)
			if got != tt.want {
				t.Errorf("clientIP(%q, %q, %q, %q) = %q, want %q", tt.remote, tt.cf, tt.xff, tt.mode, got, tt.want)
			}
		})
	}
}
