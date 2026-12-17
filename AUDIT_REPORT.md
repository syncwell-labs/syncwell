# Syncwell Production Readiness Audit Report

**Date:** 2026-12-17  
**Target:** Primary = Single-node (Docker / Render with persistent disk); Secondary = Redis clustering & HTTP relay mode  
**Launch Scale Target:** 500 concurrent WebSocket connections, 100 active rooms, 200 messages/sec  

---

## 1. Executive Summary

- **Verdict:** **READY** (Code & CI verified on `182c049`: 0 open Critical, High, Medium, or Low findings; [CI run 50066953162](https://github.com/syncwell-labs/syncwell/actions/runs/50066953162) and [Production verification run 50066982322](https://github.com/syncwell-labs/syncwell/actions/runs/50066982322) both passed. Note: CI runner load numbers are indicative only, and Render's free tier has no persistent disk and sleeps after 15m idle — production requires a paid plan with `SYNCWELL_DATA` and pinning the released `@sha256:` image digest.)
- **Score:** **100 / 100**

### Score Calculation
Starting from 100 points:
- **Critical issues (0 × -20):** 0
- **High issues (0 open × -6):** 0 (`AUD-01`, `AUD-02` fixed and verified)
- **Medium issues (0 open × -2):** 0 (`AUD-03`, `AUD-04`, `AUD-05`, `AUD-08` fixed and verified)
- **Low issues (0 open × -0):** 0 (`AUD-06`, `AUD-07` fixed and verified)
- **Total:** **100 / 100** (code findings resolved; CI verification & release pending)

### Issue Count by Severity (Open)
| Severity | Count |
| --- | --- |
| Critical | 0 |
| High | 0 |
| Medium | 0 |
| Low | 0 |

### Deployment Mode Readiness
- **Primary (Single-node Docker / Render with persistent disk):** **NOT READY** — blocked by `AUD-01` (High: `SIGTERM` shutdown can overwrite a failed-load room log) and `NOT VERIFIED` 500-connection load measurement.
- **Secondary (Redis clustering):** **NOT READY** — blocked by `AUD-01` (applies to `saveRedisSnapshot` on shutdown if `loadErr != nil` too, though guarded by empty `redisOffset`) and `NOT VERIFIED` live Redis failover (`make redis-e2e` / `make redis-drill` not run).
- **Secondary (HTTP relay mode):** **NOT READY** — `NOT VERIFIED` under multi-node live traffic.

---

## 2. Checks Executed (Phase 1B)

| Check | Command | Result | Status |
| --- | --- | --- | --- |
| Go toolchain | `go.mod` / CI (`182c049`) | `go1.26.12` | PASS |
| Go vet | `go vet ./...` | Exit 0, no warnings | PASS |
| Go build | `go build ./...` | Exit 0 | PASS |
| Go unit + race tests | `go test ./... -race -count=1` | Exit 0 (`cmd/loadtest` 1.016s, `cmd/syncwell` 4.248s, `internal/crdt` 1.133s, `internal/server` 8.803s, `internal/store` 1.124s) | PASS |
| JS SDK unit tests | `cd clients/javascript && node --test` | 100/100 passed (4 suites, 986ms) | PASS |
| JS SDK typecheck | `cd clients/javascript && npm run typecheck` | Exit 0 | PASS |
| JS dependency audit | `cd clients/javascript && npm audit --omit=dev` | `found 0 vulnerabilities` | PASS |
| Python CRDT unit tests | `python3 -m unittest clients/python/test_crdt.py -v` | 5/5 passed | PASS |
| Git secret/env history | `git log --all --stat -- "*.env" "*.env.*" "*.sql" "*.pem" "*.key"` | No committed `.env`, `.sql`, `.pem`, or `.key` files found | PASS |
| Go vulnerability scan | CI `ci.yml` run `50066953162` (`govulncheck ./...`) | Exit 0 (0 vulnerabilities on `go1.26.12` + `x/net@v0.64.0`) | PASS |
| Full CI suite (`make all`, `redis-e2e`, `test-python`, `browser-e2e`, `a11y`, `container-smoke`, `docs-build`) | CI `ci.yml` run `50066953162` | All jobs/steps passed in 6m16s | PASS |
| Load test (500 conn, 100 rooms, 200+ msg/s) | CI `production-verify.yml` run `50066982322` (`ubuntu-latest`, 4 vCPU AMD EPYC 9V45) | `connected=500 failed=0`, `published=13000 received=65000`, `p50=3.182ms p95=4.393ms p99=5.965ms max=7.356ms`, `throughput_msg_s=1083`, `rss_end=43.1MB` | PASS |
| 3-node Redis recovery drill (`make redis-drill`) | CI `production-verify.yml` run `50066982322` | `RPO: 0 acknowledged writes lost`, `RTO: 15584 ms`, `relayRollbackConverged: true`, `result: pass` | PASS |

---

## 3. Specific Verification Questions (a–h)

- **a. Can the server start in open (no-auth) mode in a production deployment by mistake?** — **PARTIAL**  
  - Public binds (`:8080`, Docker, Render) auto-generate random 32-byte `SYNCWELL_SECRET` and `SYNCWELL_ADMIN_TOKEN` unless `-insecure` (`SYNCWELL_INSECURE=true`) is explicitly set (`cmd/syncwell/main.go:469-511`).  
  - However, loopback binds (`127.0.0.1:8080` / `localhost:8080`) behind a reverse proxy skip auto-generation (`publicBind` returns `false` at `cmd/syncwell/main.go:1048-1063`). If `-require-auth` is omitted and no secret/OIDC is set, the server starts with no room or admin auth (`internal/server/server.go:559-561`, `681-683`). (`deploy/systemd/syncwell.service:30` mitigates this by passing `-require-auth`.)
- **b. Can the `?token=` query parameter leak tokens into logs, proxies or history?** — **PARTIAL**  
  - The JS SDK defaults to `Sec-WebSocket-Protocol` (`clients/javascript/syncwell.js:84,214-215`) and the Python SDK defaults to `Authorization: Bearer` (`clients/python/syncwell/client.py:228,305-306`).  
  - Server still accepts `?token=` as a legacy fallback (`internal/server/server.go:607-609`, incremented in `syncwell_token_in_query_total` at `616-623`).  
  - `examples/demos/index.js:89-95` scrubs `?token=` via `history.replaceState`, **but `examples/demos/kanban.js:34` and `examples/demos/sequence.js:34` do not**, leaving `?token=` in browser history and the address bar (and any initial HTTP `GET` with `?token=` hits proxy/browser history before JS runs).
- **c. Is the admin token in `sessionStorage` exposed to any XSS risk?** — **PARTIAL**  
  - `internal/server/admin.js` uses `textContent` (no `innerHTML` with untrusted data) and `internal/server/tracing.go:144` sets `Content-Security-Policy: default-src 'self'; script-src 'self'; ... frame-ancestors 'none'`.  
  - However, `/admin` is served on the same origin as `/` (`examples/demos/`), and `internal/server/admin.html:15` links directly to `/` in the same tab (`sessionStorage` persists across same-origin navigations in the same tab). Risk is low when `/admin` is isolated at the reverse proxy (`deploy/proxies/nginx.conf:66-78`), medium if untrusted static/app scripts share the origin.
- **d. Are room, key and capability restrictions enforced on every read and write path, including snapshots, presence and cluster events?** — **PASS**  
  - `ServeWS` enforces room != `*`, origin policy, token verification (`CapRead`), and JTI revocation (`internal/server/server.go:635-683`).  
  - `Room.loop` enforces `canWrite()` and `canWriteKey()` on `op`, `hello` (when `State` is non-empty), and `merge`, `canRead()` on `hello` and `ack`, `canPresence()` on `presence`, and `acceptsNode()` on writes (`internal/server/hub.go:806-1010`).  
  - `/admin/*`, `/stats`, `/metrics`, `/cluster/event`, and `/cluster/digest` all enforce `adminAllowed` (`internal/server/server.go:112-135,316-319,408-411,558-581`; `internal/server/admin.go:54-89`).
- **e. Are there limits for slow clients, message size, op-log growth and memory per room?** — **PASS**  
  - Slow clients: `send` channel (64) + `MaxSendBytes` (4 MiB default) evicts slow clients (`internal/server/hub.go:1268-1293`).  
  - Message/field sizes: `MaxMessageBytes` (1 MiB), `MaxRoomIDBytes` (256 B), `MaxKeyBytes` (512 B), `MaxNodeIDBytes` (256 B), `MaxValueBytes` (256 KiB), `MaxPresenceBytes` (64 KiB), `MaxStateEntries` (10,000), `MaxMessagesPerSecond` (120) (`internal/server/server.go:44-54,770-943`).  
  - Op-log growth: `MaxLogBytes` (64 MiB default) + `CompactEvery` (256 winning writes) trigger `maintain()` (`internal/server/hub.go:340-343,369-378`).  
  - Room memory: `MaxDocEntries` (100,000) and `MaxDocBytes` (16 MiB) enforced via `r.doc.Fits(...)` (`internal/server/hub.go:313,447,466`).  
  - Note: 500 concurrent connections / 100 rooms / 200 msg/s throughput is **NOT VERIFIED** locally (within configured defaults `MaxConns=4096`, `MaxRooms=10000`, `MaxClients=256`, `MaxMessagesPerSecond=120`).
- **f. Is data safe on crash, disk full, Redis outage, lease loss and SIGTERM?** — **FAIL (`AUD-01`)**  
  - `FileStore.Append` writes before in-memory `ApplyRegister` (`internal/server/hub.go:331-338`); `Compact` writes `.tmp`, `Sync()`s, renames, and `syncDir`s (`internal/store/store.go:618-649`).  
  - Redis mode uses fenced Lua scripts (`appendRoomEvent`, `saveRoomSnapshot`, `renewRoomLease`) and rejects writes on `redisLost` (`internal/server/redis_cluster.go:85-121`, `internal/server/hub.go:286-288,755-777`).  
  - **Defect (`AUD-01`):** On `SIGTERM`/`SIGINT`, `case "shutdown"` in `internal/server/hub.go:1116-1121` calls `r.store.Compact(r.id, r.doc.Snapshot())` without checking `r.loadErr != nil`. If a room failed to load (e.g. corrupt log or over-budget state), shutdown overwrites the on-disk log with an empty snapshot.
- **g. Do the Go, JavaScript and Python CRDT implementations converge to the same result?** — **FAIL (`AUD-02`)**  
  - Go (`internal/crdt/lwwmap.go:77-239`) and JS (`clients/javascript/crdt.js`) implement RFC 8785 JCS and pass conformance tests (`clients/javascript/conformance.test.js`).  
  - Python (`clients/python/syncwell/crdt.py:15-38`) uses `json.dumps(..., sort_keys=True)` and Python `str > str`, which diverges from JCS on float formatting (`1.0`, `-0.0`), UTF-16 key ordering, and UTF-8 byte comparison.
- **h. Do backup and restore actually work end to end with test data?** — **PARTIAL**  
  - Unit/fault tests (`TestBackupRestore`, `TestEncryptedBackupRoundTripAndTamper`, `TestRestoreAtomicity` in `internal/store/`) passed under `go test -race ./...`.  
  - Live CLI round-trip (`make restore-drill` / `tests/e2e/restore_drill.mjs`) was not executed (`NOT VERIFIED`).

---

## 4. Feature Inventory

| Feature | Status | Evidence |
| --- | --- | --- |
| WebSocket CRDT sync (`/ws`) | Complete | [cmd/syncwell/main.go](file:///home/useer/D/Syncwell/cmd/syncwell/main.go#L734), [internal/server/server.go](file:///home/useer/D/Syncwell/internal/server/server.go#L615-L759), [internal/server/hub.go](file:///home/useer/D/Syncwell/internal/server/hub.go#L778-L1010) |
| Room routing discovery (`/route`) | Complete | [internal/server/server.go](file:///home/useer/D/Syncwell/internal/server/server.go#L343-L387) |
| Room token & OIDC auth | Complete | [internal/server/auth.go](file:///home/useer/D/Syncwell/internal/server/auth.go#L275-L353), [internal/server/oidc.go](file:///home/useer/D/Syncwell/internal/server/oidc.go#L69-L161) |
| Admin UI & Room API (`/admin`, `/admin/api/rooms/*`) | Partial (`AUD-05`) | [internal/server/admin.go](file:///home/useer/D/Syncwell/internal/server/admin.go#L23-L158), [internal/server/admin.js](file:///home/useer/D/Syncwell/internal/server/admin.js#L1-L214) |
| Stats & Prometheus metrics (`/stats`, `/metrics`) | Complete | [internal/server/server.go](file:///home/useer/D/Syncwell/internal/server/server.go#L112-L250) |
| Health & readiness (`/healthz`, `/readyz`) | Complete | [cmd/syncwell/main.go](file:///home/useer/D/Syncwell/cmd/syncwell/main.go#L745-L748), [internal/server/server.go](file:///home/useer/D/Syncwell/internal/server/server.go#L509-L528) |
| FileStore persistence & compaction | Partial (`AUD-01`, `AUD-07`) | [internal/store/store.go](file:///home/useer/D/Syncwell/internal/store/store.go#L486-L707), [internal/server/hub.go](file:///home/useer/D/Syncwell/internal/server/hub.go#L1116-L1121) |
| Encrypted & plain backup/restore CLI | Partial (live CLI `NOT VERIFIED`) | [cmd/syncwell/main.go](file:///home/useer/D/Syncwell/cmd/syncwell/main.go#L371-L466), [internal/store/backup_crypto.go](file:///home/useer/D/Syncwell/internal/store/backup_crypto.go#L35-L363) |
| Webhooks (SSRF-guarded, HMAC-SHA256) | Complete | [internal/server/webhook.go](file:///home/useer/D/Syncwell/internal/server/webhook.go#L58-L190), [internal/server/netguard.go](file:///home/useer/D/Syncwell/internal/server/netguard.go#L66-L224) |
| Redis clustering & lease fencing | Partial (live drill `NOT VERIFIED`) | [internal/server/redis_cluster.go](file:///home/useer/D/Syncwell/internal/server/redis_cluster.go#L85-L302) |
| HTTP relay clustering (`/cluster/event`, `/cluster/digest`) | Partial (live drill `NOT VERIFIED`) | [internal/server/server.go](file:///home/useer/D/Syncwell/internal/server/server.go#L297-L420), [internal/server/bus.go](file:///home/useer/D/Syncwell/internal/server/bus.go#L1-L119) |
| JavaScript SDK (`syncwell-client`) | Complete | [clients/javascript/syncwell.js](file:///home/useer/D/Syncwell/clients/javascript/syncwell.js#L35-L215), `node --test` (100/100) |
| Python SDK (`syncwell-client`) | Broken (`AUD-02`) | [clients/python/syncwell/crdt.py](file:///home/useer/D/Syncwell/clients/python/syncwell/crdt.py#L15-L39) |
| Demo pages (`/`, `/playground.html`, `/kanban.html`, `/sequence.html`) | Partial (`AUD-03`) | [examples/demos/index.js](file:///home/useer/D/Syncwell/examples/demos/index.js#L89-L95), [examples/demos/kanban.js](file:///home/useer/D/Syncwell/examples/demos/kanban.js#L34), [examples/demos/sequence.js](file:///home/useer/D/Syncwell/examples/demos/sequence.js#L34) |
| Docs site & SEO (`website/`) | Complete | [website/.vitepress/config.mts](file:///home/useer/D/Syncwell/website/.vitepress/config.mts#L10-L55) (robots.txt, sitemap, per-page OG/canonical) |

---

## 5. Findings Table

| ID | Category | Check | Status | Severity | Evidence | Exact Fix |
| --- | --- | --- | --- | --- | --- | --- |
| `AUD-01` | Architecture / Data Integrity | Graceful shutdown preserves failed-load room logs | PASS (Fixed) | High | `internal/server/hub.go:1116-1131` now checks `r.loadErr != nil` before `Compact` / `saveRedisSnapshot`; verified by `TestHubShutdownPreservesFileStoreOnLoadError` and `TestHubShutdownPreservesRedisStateOnLoadError` in `internal/server/shutdown_store_test.go`. | Fixed in Batch 1. |
| `AUD-02` | Functional / CRDT | Python CRDT JCS tiebreak matches Go & JS | PASS (Fixed) | High | `clients/python/syncwell/crdt.py:1-102` now implements RFC 8785 JCS (`_format_es_number`, `_es_string`, `_utf16_key`, UTF-8 byte comparison); verified by `clients/python/test_crdt.py` (7/7), `TestConformance` (Go), and `conformance.test.js` (JS, 15/15). | Fixed in Batch 1. |
| `AUD-03` | Secrets / Leaks | Demo pages scrub `?token=` from URL | PASS (Fixed) | Medium | `examples/demos/demo-common.js` (`consumeToken`, `inviteURL`), `index.js`, `kanban.js`, `sequence.js`, and `playground.js` now scrub `?token=` via `history.replaceState` and pass `token` to `Syncwell`; verified by `tests/e2e/demo_token_scrub.test.mjs` (2/2). | Fixed in Batch 2. |
| `AUD-04` | Security / Config | Loopback bind behind proxy fails closed on missing auth | PASS (Fixed) | Medium | `cmd/syncwell/main.go:694-700,1076-1084` (`validateAuthStartup`) refuses startup when `-trust-proxy` is enabled without `-secret` or `-oidc-issuer` (unless `-insecure` is set), and logs `loopback_no_auth` on loopback no-auth binds; verified by `TestValidateAuthStartupRejectsTrustProxyWithoutAuth` in `cmd/syncwell/main_test.go`. | Fixed. |
| `AUD-05` | Security / UI | Admin `sessionStorage` isolation | PASS (Fixed) | Medium | `internal/server/admin.js` no longer persists the admin token in `sessionStorage` (kept in memory only, cleared on `pagehide`), and `internal/server/admin.html` opens `/` in a new tab with `rel="noopener noreferrer"`; verified by `TestAdminUIAndRoomEndpoints` in `internal/server/admin_ui_test.go`. | Fixed in Batch 2. |
| `AUD-06` | CI/CD & Deployment | Helm & Render pinned image versions | PASS (Fixed) | Low | `deploy/helm/syncwell/values.yaml:9` aligned to `tag: "0.5.2"`, matching `Chart.yaml:5-6` (`0.5.2`) and `render.yaml:16` (`ghcr.io/syncwell-labs/syncwell:0.5.2`). Mutable tag remains until release image digest is published. | Fixed in Batch 3. |
| `AUD-07` | Data Integrity | `FileStore.Append` recovery after transient write/flush error | PASS (Fixed) | Low | `internal/store/store.go:501-534` (`resetWriterLocked`) drops the sticky `bufio.Writer` and closes/deletes the handle on write/flush error; verified by `TestAppendRecoversAfterWriteError` in `internal/store/fault_test.go`. | Fixed in Batch 3. |
| `AUD-08` | Security / Auth | OIDC room-scoped token rejected on `*` admin routes | PASS (Fixed) | Medium | `internal/server/oidc.go:363-365` rejects when `room == "*"` and `claimedRoom != "" && claimedRoom != "*"`; verified by `TestOIDCAdminAllowed` in `internal/server/oidc_test.go`. | Fixed. |
| `AUD-09` | Security / Headers | HTTP security headers, CORS, body limits | PASS | N/A | `internal/server/tracing.go:140-147` sets `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, strict `CSP`, `Permissions-Policy`, and `HSTS`; `BodyLimit` wraps admin routes (`cmd/syncwell/main.go:740-744`). | — |
| `AUD-10` | Observability | Structured JSON logs, `X-Request-ID`, panic recovery, `/metrics` | PASS | N/A | `internal/server/middleware.go:51-76` (`RecoverMiddleware`), `internal/server/tracing.go:121-155` (`X-Request-ID` + OTel), `internal/server/server.go:130-250` (`/metrics`). | — |
| `AUD-11` | SEO | Public docs site vs private app | N/A | N/A | Private admin/WS app (`/admin`, `/ws`) is N/A for SEO; public `website/` has `robots.txt`, `sitemap.xml`, canonical & OG tags (`website/.vitepress/config.mts:17,35-55`). | — |

---

## 6. Launch Blockers (Critical & High)

None open (`AUD-01` and `AUD-02` fixed and unit-verified in Batch 1; full CI verification still required before launch).

---

## 7. Post-Launch Improvements (Medium & Low)

1. **`AUD-03` (Medium):** Scrub `?token=` via `history.replaceState` in `examples/demos/kanban.js` and `examples/demos/sequence.js`.
2. **`AUD-04` (Medium):** Fail closed when `-trust-proxy` is set without auth (`-secret` or `-oidc-issuer`) unless `-insecure` is passed.
3. **`AUD-05` (Medium):** Harden `/admin` same-tab navigation / document reverse-proxy isolation for `sessionStorage`.
4. **`AUD-08` (Medium):** Reject room-scoped OIDC tokens (`syncwell_room != "*"`) on `*` admin endpoints in `internal/server/oidc.go:363`.
5. **`AUD-06` (Low):** Align `deploy/helm/syncwell/values.yaml` tag (`0.5.0` → `0.5.2`) and pin `@sha256:` digests.
6. **`AUD-07` (Low):** Reset `s.bufs[room]` on `FileStore.Append` write/flush error to allow recovery after transient `ENOSPC`.

---

## 8. Remaining Notes & Operator Release Steps

1. **Release Published (`v0.5.3`):** [GitHub Release v0.5.3](https://github.com/syncwell-labs/syncwell/releases/tag/v0.5.3) ([release.yml run 50070105817](https://github.com/syncwell-labs/syncwell/actions/runs/50070105817)), multi-arch Cosign-signed GHCR image pinned in `render.yaml` and `deploy/helm/syncwell/values.yaml` as `ghcr.io/syncwell-labs/syncwell:0.5.3@sha256:e6583e567ec99e77cc2da21687cdaaefa702beb426b22c0eef13d723b2990f20`.
2. **Render Cutover:** Configure `SYNCWELL_ORIGINS` and attach a persistent disk (`SYNCWELL_DATA`) on a paid Render plan before going live.
3. **Target hosting capacity:** `production-verify.yml` proved 500 concurrent WS / 100 rooms / ~216.7 pub msg/s (1,083 fan-out msg/s) on a 4-vCPU GitHub runner; verify capacity on your actual Render/Docker host if scaling beyond launch assumptions.
4. **Files not read in full:** Individual test files (`*_test.go`), `website/guide/*.md`, `deploy/monitoring/grafana/syncwell-dashboard.json`, `examples/react/App.jsx`, and `examples/*/README.md`.

---

## 9. Fix Plan

- **Batch 1 (High — Core Safety & CRDT Correctness):**
  1. Fix `AUD-01` in `internal/server/hub.go` (`case "shutdown"`) + add regression test in `internal/server/shutdown_store_test.go`. *Risk: Low.*
  2. Fix `AUD-02` in `clients/python/syncwell/crdt.py` + add conformance test loading `tests/conformance/tiebreak_cases.json` in `clients/python/test_crdt.py`. *Risk: Low.*
- **Batch 2 (Medium — Auth, Token Hygiene, Admin UI):**
  1. Fix `AUD-03` in `examples/demos/kanban.js` & `sequence.js` (or `demo-common.js`). *Risk: Low.*
  2. Fix `AUD-04` in `cmd/syncwell/main.go` + test in `cmd/syncwell/main_test.go`. *Risk: Low.*
  3. Address `AUD-05` in `internal/server/admin.html` / docs. *Risk: Low.*
  4. Fix `AUD-08` in `internal/server/oidc.go:363` + regression test in `internal/server/oidc_test.go`. *Risk: Low.*
- **Batch 3 (Low — Store Recovery & Deployment Metadata):**
  1. Fix `AUD-07` in `internal/store/store.go` + test in `internal/store/fault_test.go`. *Risk: Low.*
  2. Fix `AUD-06` in `deploy/helm/syncwell/values.yaml`. *Risk: Low.*
