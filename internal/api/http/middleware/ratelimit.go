package middleware

import (
	"net"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/udaypankhaniya/trangly/internal/config"
)

// RateLimit returns a per-IP token-bucket rate limiter Fiber middleware.
// maxReq is the maximum number of requests allowed per window duration.
// tunnel selects where the client IP comes from (see clientIP): behind a tunnel
// every request arrives from the local tunnel process, so the tunnel's header
// is used instead of the socket address.
//
// The done channel controls the cleanup goroutine's lifetime; close it to stop the goroutine.
// Typically pass the server's shutdown signal (e.g. context.Done()).
func RateLimit(maxReq int, window time.Duration, tunnel config.TunnelMode, done <-chan struct{}) fiber.Handler {
	type bucket struct {
		count   int
		resetAt time.Time
	}
	var mu sync.Mutex
	buckets := make(map[string]*bucket)

	// Periodic cleanup of stale entries every 5 minutes.
	ticker := time.NewTicker(5 * time.Minute)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				mu.Lock()
				now := time.Now()
				for ip, b := range buckets {
					if now.After(b.resetAt) {
						delete(buckets, ip)
					}
				}
				mu.Unlock()
			}
		}
	}()

	return func(c *fiber.Ctx) error {
		// Read only the header this tunnel mode uses, so requests without a
		// tunnel do no extra work.
		var cfConnectingIP, xForwardedFor string
		switch tunnel {
		case config.TunnelCloudflare:
			cfConnectingIP = c.Get("CF-Connecting-IP")
		case config.TunnelNgrok:
			xForwardedFor = forwardedFor(c)
		}
		ip := clientIP(c.Context().RemoteIP().String(), cfConnectingIP, xForwardedFor, tunnel)
		mu.Lock()
		b, ok := buckets[ip]
		now := time.Now()
		if !ok || now.After(b.resetAt) {
			b = &bucket{count: 0, resetAt: now.Add(window)}
			buckets[ip] = b
		}
		b.count++
		count := b.count
		mu.Unlock()

		if count > maxReq {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"error": "rate limit exceeded"})
		}
		return c.Next()
	}
}

// forwardedFor returns every X-Forwarded-For header line joined with ", ".
// c.Get returns only the first line, which a client can send itself; the
// entry a tunnel adds may arrive on a later line.
func forwardedFor(c *fiber.Ctx) string {
	var values []string
	for _, v := range c.Request().Header.PeekAll(fiber.HeaderXForwardedFor) {
		values = append(values, string(v))
	}
	return strings.Join(values, ", ")
}

// clientIP picks the IP address used as the rate-limit key.
//
//   - none: the socket address (remoteIP).
//   - cloudflare: the CF-Connecting-IP header.
//   - ngrok: the rightmost X-Forwarded-For entry, which is the one ngrok
//     appended; entries to its left were sent by the client and can be forged.
//
// Headers are trusted only when the socket peer is loopback, i.e. the request
// came from the local tunnel process. A request that reaches the server
// directly, or a header that is not a valid IP, falls back to remoteIP.
func clientIP(remoteIP, cfConnectingIP, xForwardedFor string, mode config.TunnelMode) string {
	peer := net.ParseIP(remoteIP)
	if peer == nil || !peer.IsLoopback() {
		return remoteIP
	}

	var candidate string
	switch mode {
	case config.TunnelCloudflare:
		candidate = cfConnectingIP
	case config.TunnelNgrok:
		entries := strings.Split(xForwardedFor, ",")
		candidate = entries[len(entries)-1]
	default:
		return remoteIP
	}

	ip := net.ParseIP(strings.TrimSpace(candidate))
	if ip == nil {
		return remoteIP
	}
	// One IPv6 host usually owns a whole /64, so key IPv6 clients by their
	// /64; otherwise rotating addresses would give an unlimited number of
	// fresh buckets.
	if ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String()
	}
	return ip.String()
}
