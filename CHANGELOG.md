# Changelog

## [0.6.0] - 2026-12-19

### Breaking & behavior changes
- **Query-string token gating (`-allow-query-token`):** Legacy `?token=` authentication on `/ws` is now rejected (`401 Unauthorized`) by default; pass `-allow-query-token` / `SYNCWELL_ALLOW_QUERY_TOKEN=true` to opt in for older clients, or use `Authorization: Bearer` / `Sec-WebSocket-Protocol: syncwell.token.<token>`.
- **Fail-fast environment configuration:** Malformed non-empty `SYNCWELL_*` numeric, duration, and boolean environment variables now fail fast at startup with a clear error instead of logging a warning and falling back to defaults.
- **RFC 9457 Problem Details:** HTTP error responses on `/route`, `/stats`, `/metrics`, `/admin/api/*`, `/cluster/*`, and rate-limit/allowlist rejections now return `application/problem+json` payloads (`type`, `title`, `status`, `detail`, `instance`).

### Security, observability & API
- **Pure JSON structured logging:** `LogEvent` and `AuditLogger.Record` now emit single-line JSON without leading Go `log.Print` timestamp prefixes and include an explicit UTC `RFC3339Nano` `"ts"` field.
- **Kubernetes `/livez` & `RateLimit-*` headers:** Added `/livez` as an in-process liveness alias for `/healthz`, and added standard `RateLimit-Limit`, `RateLimit-Remaining`, and `RateLimit-Reset` headers on rate-limited endpoints.
- **OpenAPI 3.1 contract:** Published [`docs/api/openapi.yaml`](docs/api/openapi.yaml) documenting all 14 HTTP endpoints, `ProblemDetails`, and `RateLimit-*` headers.
- **Supply chain & CI hardening:** Added MIT `gitleaks` CLI secret scanning, `golangci-lint` v2 CI enforcement (`.golangci.yml`), PyPI OIDC Trusted Publishing, `lefthook.yml`, `.github/CODEOWNERS`, `SUPPORT.md`, `ACCESSIBILITY.md`, `<=14-day` security SLA in `SECURITY.md`, `.devcontainer/devcontainer.json`, and an optional Redis cluster profile in `docker-compose.yml`.

### UI & accessibility
- **WCAG 2.2 AA & CSS token consolidation:** Consolidated demo `:root` tokens and `.btn` primitives into `examples/demos/demo-common.css`, added `44x44px` coarse-pointer touch targets in `kanban.css`, replaced hardcoded `#fff` in `sequence.css`, and upgraded `tests/a11y/axe_a11y.py` to `wcag22aa`.

## v0.5.3

### Security, reliability & SDK fixes
- **Shutdown durability (`AUD-01`):** Prevent `SIGTERM`/`SIGINT` shutdown from compacting `FileStore` or overwriting Redis snapshots when room load failed (`r.loadErr != nil`), preserving failed-load logs intact.
- **Python CRDT conformance (`AUD-02`):** Implement RFC 8785 JCS (`_format_es_number`, `_es_string`, UTF-16 key ordering, UTF-8 byte comparison) in `clients/python/syncwell/crdt.py` so Python tie-breaks match Go and JavaScript.
- **Demo token hygiene (`AUD-03`):** Scrub `?token=` via `history.replaceState` across all bundled demo pages (`index.js`, `kanban.js`, `sequence.js`, `playground.js`) and `inviteURL()`.
- **Proxy auth guard (`AUD-04`):** Refuse startup when `-trust-proxy` is enabled without `-secret` or `-oidc-issuer` (unless `-insecure` is set), and log `loopback_no_auth` on unauthenticated loopback binds.
- **Admin UI token isolation (`AUD-05`):** Keep the admin token in memory only (removed `sessionStorage` persistence, cleared on `pagehide`, and opened demo links with `rel="noopener noreferrer"`).
- **OIDC admin scope (`AUD-08`):** Reject room-scoped OIDC tokens (`syncwell_room != "*"`) on cluster-wide `*` admin endpoints.
- **Store error recovery (`AUD-07`):** Reset cached `bufio.Writer`/file handles on `FileStore.Append` write/flush errors so subsequent appends can recover cleanly.
- **Toolchain & dependencies:** Upgrade Go toolchain to `1.26.12` and `golang.org/x/net` to `v0.64.0` (resolving `govulncheck` CVEs); fix `scripts/redis-recovery-drill.sh` cleanup exit code when `SYNCWELL_REDIS_URL` is set.

## Unreleased

### Breaking changes

- The JavaScript SDK now sends room tokens through the WebSocket subprotocol by
  default, and the Python SDK sends them in an `Authorization: Bearer` header.
  Both SDKs keep credentials out of the URL by default. Set
  `tokenTransport: "query"` in JavaScript or `allow_query_token=True` in Python
  only when connecting to a legacy server that requires query tokens.
- **Action required:** TLS now defaults to a TLS 1.3 minimum. Set
  `-tls-min 1.2` / `SYNCWELL_TLS_MIN=1.2` for clients that require TLS 1.2.
- **Action required:** `-backup` now requires `-backup-recipient age1...` and
  writes encrypted backups. Existing format-1 plaintext backups remain
  restorable; `-backup-plaintext` is an explicit migration-only option.
- **Action required:** `/metrics` no longer exposes room IDs in metric labels;
  use authenticated `/stats` for per-room inspection.

### Security and operations

- `/sdk/` now serves only direct, regular SDK assets from an extension
  allow-list; directories, symlinks, dotfiles, traversal, and other extensions
  return 404. Root static serving also rejects dotfiles and directories without
  an index instead of exposing listings. **Action required:** move any custom
  nested or non-allow-listed SDK assets to a separate static host.
- Added a default process-wide cap of 4096 WebSocket connections with 503
  admission responses; `-max-conns 0` remains unlimited. **Action required:**
  raise the cap if a single process must serve more than 4096 concurrent clients.
- Added encrypted room purge, age-based retention controls (disabled by
  default), room metadata sidecars, audit events, request IDs, and
  `room.purged` webhooks.
- Query-token use remains an explicit compatibility path; the server emits a
  rate-limited deprecation event and `syncwell_token_in_query_total` without
  recording token values.
- Added a 30 second graceful shutdown budget, room queue overload close code
  1013, and persistence descriptor accounting. **Action required:** align
  `-shutdown-timeout` with the process manager's termination grace period.
- Added aggregate process, connection, storage, anti-entropy, and relay
  metrics, saturation alerts, and a Grafana dashboard.
- The HTTP cluster relay exchanges per-register digests in bounded pages,
  sends bidirectional missing-register deltas, and chunks oversized snapshot
  fallbacks to the event body limit.
- Cluster relay requests now use a dedicated no-proxy transport, a 2 second
  timeout, TLS 1.2 minimum, and reject redirects. Peer URLs must be absolute
  host URLs; plain HTTP requires `-cluster-insecure`. **Action required:**
  remove paths/query strings from peer URLs and explicitly allow insecure HTTP
  only for trusted private networks.
- Added generated/validated `X-Request-ID` propagation into response headers,
  server spans, request logs, and room-admin command logs.
- Added weekly scheduled fuzzing and nightly dedicated-runner load/soak jobs.
- Added pinned GitHub Actions, documentation link checks, browser coverage, and
  a `make vuln` target for govulncheck.
- Current repository and package ownership moves to `syncwell-labs`; Render
  image cutover requires the newly published digest.

See [`MIGRATION_0.5.0.md`](docs/operations/MIGRATION_0.5.0.md) before upgrading.
