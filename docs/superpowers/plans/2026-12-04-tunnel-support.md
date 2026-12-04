# Tunnel Support Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Trangly runs correctly behind a Cloudflare Tunnel or ngrok that the user runs: real client IPs for rate limiting, loopback-only listening, a saved public URL, and a `trangly check` that verifies the URL reaches this instance.

**Architecture:** A `TunnelMode` setting (`none` | `cloudflare` | `ngrok`) lives in `internal/config` and flows from `--tunnel` / `setup.conf` → `config.Config` → HTTP server (listen host, rate-limit client IP) and preflight (probe + advice). The setup wizard writes `setup.conf`; `install` reads it from the invoking user's home and writes the flags into systemd `ExecStart`.

**Tech Stack:** Go 1.25, Fiber v2.52.12, cobra, stdlib `net`, `net/http/httptest`, `os/user`.

**Spec:** `docs/superpowers/specs/2026-12-04-tunnel-support-design.md`

## Global Constraints

- Tunnel mode values exactly: `none` (default), `cloudflare`, `ngrok`. Empty input means `none`; anything else is an error listing the valid values.
- Tunnel mode listens on `127.0.0.1:<port>`; `none` keeps `:<port>`; `--listen <host>` overrides the host in either mode.
- Client IP: `none` → socket IP; `cloudflare` → `CF-Connecting-IP`; `ngrok` → rightmost `X-Forwarded-For` entry. Headers trusted **only** when the socket peer is loopback; an unparseable header falls back to the socket IP.
- Tunnel public URL is required and must be `https://`; public-IP mode URL is optional, `http://` or `https://`. Trailing `/` stripped.
- `setup.conf` keys: `PORT`, `BASE_URL`, `TUNNEL`. Files without `TUNNEL` keep working (mode `none`).
- The `/api/version` probe runs only from `trangly check`, never during server startup (the server is not listening yet and startup blocks on `fail`).
- No hardcoded `Trangly`, `2880`, `~/.trangly` — use `pkg/version` (`.github/copilot-instructions.md`).
- Go is not installed locally. Test command for every task:
  `docker run --rm -v D:/trangly:/src -v trangly-gomod:/go/pkg/mod -v trangly-gocache:/root/.cache/go-build -w /src golang:1.25 sh -c "go vet ./... && go test ./... -race -count=1"` (Git Bash: prefix `MSYS_NO_PATHCONV=1`). Referred to below as **TEST**; for a single test append `-run <Name>` to `go test`.
- Branch: `feat/tunnel-support`.

## Review Focus

- **Existing install upgraded** (no `TUNNEL` in `setup.conf`, no `--tunnel`) → behavior identical to today: listen on all interfaces, socket IP. Tests: `TestParseTunnelMode/empty`, `TestListenHost/none_default`, `TestLoadSetupConf/legacy_file_without_tunnel`.
- **Typo in mode** (`--tunnel cloudfare`) → startup error naming valid values, never silently `none`. Test: `TestParseTunnelMode/typo`.
- **cloudflared in a Docker bridge container** cannot reach host `127.0.0.1` → `trangly check` failure advice mentions `--listen`. Test: `TestCheckPublicURL/tunnel_unreachable_mentions_listen`.
- **Public URL typed as `tunnel.example.com/` or `https://x.com/`** → rejected / trailing slash stripped, so the webhook URL never becomes `https://x.com//webhooks/github`. Test: `TestValidatePublicURL`.
- **Spoofed or garbage `CF-Connecting-IP`** (non-loopback peer, or value `not-an-ip`, or IPv6 client) → socket IP / correct IPv6. Tests in `TestClientIP`.

---

### Task 1: Tunnel mode and listen host in config

**Files:**
- Modify: `internal/config/config.go` (add type, constants, two funcs, two `Config` fields)
- Create: `internal/config/config_test.go`

**Interfaces:**
- Produces:
  - `type TunnelMode string`; `const TunnelNone TunnelMode = "none"`, `TunnelCloudflare = "cloudflare"`, `TunnelNgrok = "ngrok"`
  - `func ParseTunnelMode(s string) (TunnelMode, error)` — trims + lowercases; `""` → `TunnelNone`; unknown → error `config: unknown tunnel mode "<s>" (valid: none, cloudflare, ngrok)`
  - `func ListenHost(mode TunnelMode, override string) string` — override if non-empty; `"127.0.0.1"` if mode ≠ none; else `""`
  - `Config` fields: `Tunnel TunnelMode`, `ListenHost string` (set by callers after `Load`; zero value of `Tunnel` is treated as none everywhere — `Load` sets `Tunnel: TunnelNone`)

- [ ] **Step 1: Write failing tests** `TestParseTunnelMode` (cases: `empty` "" → none; `none`; `cloudflare`; `upper` "Cloudflare " → cloudflare; `ngrok`; `typo` "cloudfare" → error containing `cloudflare`) and `TestListenHost` (`none_default` (none,"") → ""; `tunnel_default` (cloudflare,"") → "127.0.0.1"; `override_wins` (ngrok,"0.0.0.0") → "0.0.0.0"; `override_in_none` (none,"10.0.0.5") → "10.0.0.5").
- [ ] **Step 2: Run** TEST `-run 'TestParseTunnelMode|TestListenHost'`. Expected: build failure `undefined: ParseTunnelMode`.
- [ ] **Step 3: Implement** the type, constants, both funcs and the two fields as specified.
- [ ] **Step 4: Run** same command. Expected: `ok`.
- [ ] **Step 5: Commit** `feat(config): add tunnel mode and listen host settings`.

### Task 2: Real client IP and listen host in the HTTP server

**Files:**
- Modify: `internal/api/http/middleware/ratelimit.go` (replace `trustProxy bool` and `clientIPFiber`)
- Create: `internal/api/http/middleware/ratelimit_test.go`
- Modify: `internal/api/http/server.go` (`Config`: remove `TrustProxy`, add `Tunnel config.TunnelMode`, `ListenHost string`; `Server` stores host; `Start` uses `net.JoinHostPort(host, strconv.Itoa(port))`; lines 133/137 pass `cfg.Tunnel`)
- Modify: `internal/bootstrap/container.go:116-130` (pass `Tunnel: cfg.Tunnel`, `ListenHost: cfg.ListenHost`)

**Interfaces:**
- Consumes: `config.TunnelMode` and constants (Task 1).
- Produces:
  - `func RateLimit(maxReq int, window time.Duration, tunnel config.TunnelMode, done <-chan struct{}) fiber.Handler`
  - `func clientIP(remoteIP, cfConnectingIP, xForwardedFor string, mode config.TunnelMode) string` (unexported, pure); the handler calls it with `c.Context().RemoteIP().String()`, `c.Get("CF-Connecting-IP")`, `c.Get("X-Forwarded-For")`.

- [ ] **Step 1: Write failing table test `TestClientIP`**:

| name | remote | cf | xff | mode | want |
|---|---|---|---|---|---|
| none_ignores_headers | 127.0.0.1 | 1.2.3.4 | 5.6.7.8 | none | 127.0.0.1 |
| cloudflare_from_loopback | 127.0.0.1 | 1.2.3.4 | | cloudflare | 1.2.3.4 |
| cloudflare_ipv6_client | ::1 | 2001:db8::7 | | cloudflare | 2001:db8::7 |
| cloudflare_spoofed_from_internet | 203.0.113.9 | 1.2.3.4 | | cloudflare | 203.0.113.9 |
| cloudflare_garbage_header | 127.0.0.1 | not-an-ip | | cloudflare | 127.0.0.1 |
| cloudflare_missing_header | 127.0.0.1 | | | cloudflare | 127.0.0.1 |
| ngrok_rightmost | 127.0.0.1 | | 9.9.9.9, 1.2.3.4 | ngrok | 1.2.3.4 |
| ngrok_single | 127.0.0.1 | | 1.2.3.4 | ngrok | 1.2.3.4 |
| ngrok_spoofed_from_internet | 203.0.113.9 | | 1.2.3.4 | ngrok | 203.0.113.9 |

- [ ] **Step 2: Run** TEST `-run TestClientIP`. Expected: `undefined: clientIP`.
- [ ] **Step 3: Implement** — first confirm in current ngrok docs that the agent appends the client IP to `X-Forwarded-For` (rightmost); if it replaces the header instead, the rightmost rule still holds, so only record what you found in the ledger. Then `clientIP` (loopback via `net.ParseIP(remote).IsLoopback()`; candidate must satisfy `net.ParseIP != nil`, returned in canonical `.String()` form), change `RateLimit`'s signature, update server and container wiring, delete `clientIPFiber` and the `TrustProxy` field/comment.
- [ ] **Step 4: Run** full TEST. Expected: vet clean, all `ok`.
- [ ] **Step 5: Commit** `feat(http): use tunnel client IP for rate limiting and listen on loopback in tunnel mode`.

### Task 3: Tunnel-aware preflight and public URL probe

**Files:**
- Modify: `internal/infra/system/preflight.go` (`RunChecks` signature; new `checkPublicURL`; `checkPublicReachability` gains tunnel mode)
- Create: `internal/infra/system/preflight_test.go`
- Modify: `internal/bootstrap/app.go:43` (startup call: `system.RunChecks(ctx, system.CheckOptions{Tunnel: a.cfg.Tunnel})`)

**Interfaces:**
- Consumes: `config.TunnelMode` (Task 1).
- Produces:
  - `type CheckOptions struct { PublicURL string; Tunnel config.TunnelMode; Port int; ProbePublicURL bool }` (`Port` 0 → `version.AppPort`)
  - `func RunChecks(ctx context.Context, opts CheckOptions) []CheckResult` — the reachability slot is `checkPublicURL` when `opts.ProbePublicURL && opts.PublicURL != ""`, otherwise `checkPublicReachability(ctx, port, opts.Tunnel)`.
  - `func checkPublicURL(ctx context.Context, client *http.Client, publicURL string, port int, tunnel config.TunnelMode) CheckResult` — `GET <publicURL>/api/version`, 10 s timeout; `ok` when status 200 and JSON field `version` equals `version.Version`; otherwise `fail`. Name stays `"Public reachability"`.
  - Tunnel-mode advice (both funcs, `Fix` field): ``Is `cloudflared`/`ngrok` running and pointed at http://127.0.0.1:<port>? If it runs in a Docker container, start Trangly with --listen <docker host IP>.`` `checkPublicReachability` in tunnel mode returns `skip` with Detail `Tunnel mode — run "<AppBinary> check" once the tunnel is up to verify the public URL.`

- [ ] **Step 1: Write failing tests** `TestCheckPublicURL` using `httptest.NewServer`:
  - `reachable_same_version` — handler returns `{"version": version.Version}` → `Status == "ok"`.
  - `other_instance` — returns `{"version":"0.0.0-other"}` → `fail`, Detail mentions both versions.
  - `tunnel_unreachable_mentions_listen` — URL of a closed server (start then `Close()`), mode cloudflare → `fail`, `strings.Contains(Fix, "--listen")`.
  - `public_unreachable_mentions_firewall` — same, mode none → `fail`, Fix contains `ufw allow`.
  And `TestCheckPublicReachabilityTunnelSkips` — mode ngrok → `Status == "skip"`.
- [ ] **Step 2: Run** TEST `-run 'TestCheckPublicURL|TestCheckPublicReachabilityTunnelSkips'`. Expected: `undefined: checkPublicURL`.
- [ ] **Step 3: Implement** as specified; update the startup caller in `app.go`; `cmd/trangly/main.go:680` temporarily calls `system.RunChecks(ctx, system.CheckOptions{})` (Task 5 fills it in).
- [ ] **Step 4: Run** full TEST. Expected: all `ok`.
- [ ] **Step 5: Commit** `feat(preflight): probe public URL in trangly check and skip port advice in tunnel mode`.

### Task 4: setup.conf, invoking-user home, and service ExecStart

**Files:**
- Modify: `cmd/trangly/main.go` — `saveSetupConf`/`loadSetupConf` (~806-837), `expandHome` (~839), `installLinuxService` ExecStart (~408-411), `runInstall` (~362-397)
- Create: `cmd/trangly/main_test.go`

**Interfaces:**
- Consumes: `config.TunnelMode`, `config.ParseTunnelMode` (Task 1).
- Produces:
  - `type setupConf struct { Port int; BaseURL string; Tunnel string }`
  - `func saveSetupConf(dataDir string, conf setupConf) error` — writes `PORT=`, `BASE_URL=`, `TUNNEL=` lines, mode 0600
  - `func loadSetupConf(dataDir string) setupConf` — missing file / unknown keys → zero values
  - `func homeForUser(uid int, sudoUser string) (string, error)` — when `uid == 0` and `sudoUser` is non-empty and not `"root"`: `user.Lookup(sudoUser)` → `HomeDir`; otherwise `os.UserHomeDir()`. `expandHome` calls it with `os.Getuid()`, `os.Getenv("SUDO_USER")`.
  - `func buildExecStart(binPath, dataDir string, port int, baseURL string, tunnel config.TunnelMode, listen string) string` — `<bin> start --data-dir <dir> --port <port>`, then ` --base-url <url>` if set, ` --tunnel <mode>` if mode ≠ none, ` --listen <host>` if set.
  - `installLinuxService(binPath, dataDir string, port int, baseURL string, tunnel config.TunnelMode, listen string) error`; `runInstall(dataDir string, port int, baseURL, tunnel, listen string) error` — falls back to `setupConf.Tunnel` like it does for `BaseURL`, parses with `ParseTunnelMode`, returns its error. Also stop discarding the `filepath.Abs` error at line 377 (return it).

- [ ] **Step 1: Write failing tests**:
  - `TestLoadSetupConf` — `round_trip` (save `{2881,"https://t.example.com","cloudflare"}`, load equal), `legacy_file_without_tunnel` (write `PORT=2880\nBASE_URL=\n` by hand → `Tunnel == ""`), `missing_file` (zero value). Use `t.TempDir()`.
  - `TestHomeForUser` — `non_root_ignores_sudo_user` (uid 1000, "nobody" → equals `os.UserHomeDir()`), `root_without_sudo_user` (0, "" → `os.UserHomeDir()`), `root_sudo_root` (0, "root" → `os.UserHomeDir()`), `root_with_sudo_user` (0, "nobody" → `user.Lookup("nobody")`'s `HomeDir`; `t.Skip` if lookup fails).
  - `TestBuildExecStart` — `minimal` (none, no url/listen → `/usr/local/bin/trangly start --data-dir /home/u/.trangly --port 2880`), `tunnel_full` (cloudflare, url, listen `172.17.0.1` → ends with ` --base-url https://t.example.com --tunnel cloudflare --listen 172.17.0.1`).
- [ ] **Step 2: Run** TEST `-run 'TestLoadSetupConf|TestHomeForUser|TestBuildExecStart'`. Expected: build failure (`undefined: setupConf`).
- [ ] **Step 3: Implement** as specified; update `runInstall`'s existing `loadSetupConf` caller and `installCmd` to pass the new args (flag values come in Task 5 — pass `""` for tunnel/listen until then).
- [ ] **Step 4: Run** full TEST. Expected: all `ok`.
- [ ] **Step 5: Commit** `fix(install): read setup.conf from the invoking user's home and write tunnel flags to the service`.

### Task 5: Flags, setup wizard, start and check wiring, docs

**Files:**
- Modify: `cmd/trangly/main.go` — persistent flags (~53-55), `startCmd`/`serveCmd`/`runServe` (~73-115), `setupCmd`/`runSetup` (~130-210), `installCmd` (~350), `checkCmd`/`runCheck` (~659-680)
- Modify: `cmd/trangly/main_test.go`
- Modify: `README.md` (add "Running behind a tunnel" under the install/network section near line 218), `.github/copilot-instructions.md:388,394` (reachability: hard gate when a public URL is set; tunnel mode verified by `trangly check`)

**Interfaces:**
- Consumes: everything above.
- Produces:
  - Persistent flags `--tunnel` (string, default `""`, help `"tunnel in front of this server: none, cloudflare, ngrok"`) and `--listen` (string, default `""`, help `"host/IP to listen on (default: all interfaces, or 127.0.0.1 with --tunnel)"`).
  - `func validatePublicURL(raw string, tunnel config.TunnelMode) (string, error)` — trim spaces and trailing `/`; tunnel: required, must start with `https://`; none: empty allowed, else must start with `http://` or `https://`; must parse with `url.Parse` and have a non-empty `Host`.
  - `runServe(dataDir string, port int, baseURL, tunnel, listen string) error` — fills empty `baseURL`/`tunnel` from `loadSetupConf(expandHome(dataDir))`, parses tunnel, sets `cfg.Tunnel` and `cfg.ListenHost = config.ListenHost(mode, listen)` after `config.Load`.
  - `runCheck(dataDir string) error` — loads `setupConf`, calls `system.RunChecks(ctx, system.CheckOptions{PublicURL, Tunnel, Port, ProbePublicURL: true})`.
  - `runSetup` — after the password: prompt `How will people reach <AppName>? [1] public IP / domain  [2] Cloudflare Tunnel  [3] ngrok` (retry until 1–3), then `Public URL` (retry until `validatePublicURL` passes), then `saveSetupConf`. Replace the "configured via the web UI" line with a summary of mode + URL.

- [ ] **Step 1: Write failing test `TestValidatePublicURL`**: `tunnel_https_ok` ("https://t.example.com" → same); `trailing_slash_stripped` ("https://t.example.com/" → "https://t.example.com"); `tunnel_http_rejected`; `tunnel_empty_rejected`; `bare_host_rejected` ("t.example.com", none); `public_empty_ok` ("", none → ""); `public_http_ok` ("http://1.2.3.4:2880" → same).
- [ ] **Step 2: Run** TEST `-run TestValidatePublicURL`. Expected: `undefined: validatePublicURL`.
- [ ] **Step 3: Implement** `validatePublicURL`, the flags, and the `runServe` / `runCheck` / `runSetup` / `installCmd` wiring as specified.
- [ ] **Step 4: Run** full TEST, then smoke-check the CLI in the container: `go run ./cmd/trangly --help` lists `--tunnel` and `--listen`; `go run ./cmd/trangly start --tunnel cloudfare --data-dir /tmp/t` exits non-zero with `unknown tunnel mode`. Expected: both as stated.
- [ ] **Step 5: Update README and copilot-instructions** as listed (README: when to use, `trangly setup` choice, point the tunnel at `http://127.0.0.1:<port>`, `--listen` for Docker-run tunnels, run `trangly check`).
- [ ] **Step 6: Commit** `feat(cli): tunnel setup in wizard, --tunnel and --listen flags, URL probe in check`.
- [ ] **Step 7: Manual verification on a test box** (owner: user): behind `cloudflared` — login works; 6 bad logins from one browser get 429 while a second network can still log in; `curl http://<public-ip>:<port>` is refused; `trangly check` shows Public reachability ok.
