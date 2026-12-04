# Tunnel support — design

## Why

Users without a public IP (or who don't want to expose one) put Trangly
behind Cloudflare Tunnel or ngrok. Most things already work (HTTPS detection,
cookies, SSE, terminal WebSocket, webhooks), but:

- every request arrives from the tunnel process (`127.0.0.1`), so all clients
  share one rate-limit bucket: anyone can lock the admin out of login
  (5/min) or starve GitHub webhooks (60/min);
- the dashboard still listens on every interface, so port 2880 stays open
  on the public IP;
- `trangly check` tells tunnel users to open a firewall port;
- nothing persists the public URL (`setup` says "configured via the web UI",
  which does not exist; `saveSetupConf` is never called).

## Goals

- A user runs `cloudflared` or `ngrok` themselves; `trangly setup` asks how
  Trangly is reached and saves it; the service then runs correctly behind it.
- Rate limiting sees the real client IP behind a tunnel, and that IP cannot be
  spoofed by the client.
- Behind a tunnel, Trangly listens on `127.0.0.1` only.
- `trangly check` verifies the public URL actually reaches this instance.

## Non-goals

- Trangly installing, configuring or running the tunnel (approach B, below).
- The other review findings (Retry-After, body limits, release pipeline).

## Approaches

- **A. Work behind a tunnel the user runs** — *chosen*. Small, works with any
  tunnel, no tunnel secrets stored by Trangly.
- **B. Trangly runs `cloudflared` itself** — rejected for now: downloads and
  updates a second binary, stores a tunnel token, Cloudflare-only. Can be
  layered on A later.

## Design

**Setting: tunnel mode.** One value: `none` (default, today's behavior),
`cloudflare`, or `ngrok`. Comes from a new `--tunnel` flag or `TUNNEL=` in
`setup.conf`, next to the existing `--base-url` / `BASE_URL=`.

**Setup wizard.** After the admin account, `trangly setup` asks:
how will people reach Trangly — public IP/domain, Cloudflare Tunnel, or ngrok —
then the public URL (required for tunnels, must be `https://`). It writes
`setup.conf` via the existing `saveSetupConf` (extended with `TUNNEL`).

**Data dir under sudo.** `sudo trangly install` resolves `~` to the invoking
user's home (`SUDO_USER`) instead of `/root`, so it finds the `setup.conf` and
database that `trangly setup` created. Without this the tunnel settings never
reach the service.

**Listen address.** Tunnel mode listens on `127.0.0.1:<port>`; `none` keeps
`:<port>`. A `--listen` flag overrides the host. A Docker-run tunnel should use
host networking (`--network host`) rather than `--listen <bridge IP>`: headers
are trusted only from loopback, so a bridge peer would put every visitor in one
rate-limit bucket. (Changed after final review.)

**Client IP for rate limiting** (replaces the unused `TrustProxy` bool and the
leftmost-`X-Forwarded-For` logic in `ratelimit.go`):

- `none` → socket IP (today's behavior).
- `cloudflare` → `CF-Connecting-IP`.
- `ngrok` → the rightmost `X-Forwarded-For` entry (the one ngrok added).
- Headers are trusted only when the TCP peer is loopback; otherwise the
  socket IP is used. With the default listen address that is always true, and
  with `--listen 0.0.0.0` a direct hit on the public IP cannot spoof its IP.

**`trangly check`.** When a public URL is set, the reachability check requests
`<url>/api/version` and expects this instance's version back: `ok` if it does,
`fail` if not. In tunnel mode the "open port N in your firewall" advice is
replaced with "is `cloudflared`/`ngrok` running and pointed at
`http://127.0.0.1:<port>`?". With no public URL the check stays a warning.

**`trangly install`.** Writes `--tunnel` and `--base-url` into the systemd
`ExecStart` alongside `--port`.

## Left to the builder

- Confirm ngrok's `X-Forwarded-For` behavior (appends vs. replaces) against
  current ngrok docs; if it replaces, any entry it sets is trustworthy and the
  rightmost rule still holds.
- Exact prompt wording and flag help text.
- Whether the `/api/version` probe needs a short timeout and a single retry.

## Verification

- Unit tests: client-IP selection for each mode × loopback/non-loopback peer,
  including a spoofed `CF-Connecting-IP` / `X-Forwarded-For` from a non-loopback
  peer; `setup.conf` round-trip with `TUNNEL`; `SUDO_USER` home resolution.
- Manual: run behind `cloudflared` on a test box — login works, 6 bad logins
  from one browser are limited while another browser can still log in,
  port 2880 is not reachable on the public IP, `trangly check` reports ok.
