# Syncwell

[![CI](https://github.com/syncwell-labs/syncwell/actions/workflows/ci.yml/badge.svg)](https://github.com/syncwell-labs/syncwell/actions/workflows/ci.yml)
&nbsp;![Go](https://img.shields.io/badge/Go-1.26-00ADD8) ![License](https://img.shields.io/badge/license-MIT-blue)

**Add multiplayer — live cursors, presence, and conflict-free shared state — to any app with a few lines of code. Self-hostable, single binary, language-agnostic.**

**Live demo:** https://syncwell-demo.onrender.com · **Playground:** [/playground.html](examples/demos/playground.html) · **Docs:** https://syncwell-labs.github.io/syncwell/

The demo runs on a free Render instance: it sleeps after 15 minutes idle (about a minute to wake), rooms are in-memory, and `SYNCWELL_INSECURE=1` is intentional for the throwaway demo.

Syncwell is an open-source, self-hostable real-time collaboration engine — an alternative to closed SaaS like Liveblocks and PartyKit. Drop in the client SDK, point it at a Syncwell server, and your users get Google-Docs-style live sync. The server compiles to a single static binary with no runtime dependencies — no database, cache, or message broker to operate.

```
┌──────────┐   ws    ┌──────────────────────┐   ws   ┌──────────┐
│ Client A │◀───────▶│  Syncwell server     │◀──────▶│ Client B │
│ (browser)│         │  • conflict-free doc │        │ (browser)│
└──────────┘         │  • presence relay    │        └──────────┘
                     │  • one ~21 MB binary │
                     └──────────────────────┘
```

## Quickstart

You need **Go 1.26+** on your PATH (the compiled server has zero runtime
dependencies). Then:

```bash
# Local dev: bind loopback so no credentials are needed.
go run ./cmd/syncwell -addr 127.0.0.1:8080
# open http://localhost:8080/playground.html → side-by-side offline/online convergence playground
# open http://localhost:8080                 → simple state demo (two windows)
# open http://localhost:8080/kanban.html     → collaborative kanban (drag cards live)
# open http://localhost:8080/sequence.html   → collaborative text, cursors, undo/redo
```

A **room token** is a short-lived signed pass that lets a client join one room.
A **public bind** (the default `:8080`, Docker, or a platform's `PORT`) with no
`-secret`/`-admin-token` generates the signing secret and an admin token once and
prints them to stderr in a copy-now banner; set the flags/env yourself for
stable credentials:

```bash
export SYNCWELL_SECRET=$(openssl rand -hex 32)
export SYNCWELL_ADMIN_TOKEN=$(openssl rand -hex 32)
make build && ./bin/syncwell -addr :8080
# in another shell: mint a pass for the bundled demo page:
./bin/syncwell -secret "$SYNCWELL_SECRET" -mint demo
# Demo-only URL convention (SDK clients pass the token in SDK options):
# http://localhost:8080/?room=demo&token=<token>
```

### Production knobs (all optional)

```bash
syncwell \
  -data ./data \
  -secret "$SECRET" \
  -admin-token "$ADMIN_TOKEN" \
  -admin-allowlist 10.0.0.0/8 \
  -secret-previous "$OLD" \
  -oidc-issuer https://idp.example \
  -otel-endpoint http://collector:4318 \
  -origins https://app.example \
  -max-clients 200 \
  -max-messages-per-second 120 \
  -fsync batch \
  -max-log-bytes 67108864 \
  -node-id node-a \
  -cluster-peers http://b:8080
```

What each flag does: `-data` persists to disk (survives restart) · `-secret`
requires room tokens (signed, expiring passes) · `-admin-token` protects
`/stats`, `/metrics`, `/cluster/event` · `-admin-allowlist` is an optional CIDR
allow-list for the admin API · `-secret-previous` keeps old tokens valid during
rotation · `-oidc-issuer` accepts IdP JWTs (room + admin caps) ·
`-otel-endpoint` streams optional OTLP/HTTP traces · `-origins` allow-lists
browser origins · `-max-clients` caps clients per room ·
`-max-messages-per-second` rate-limits each client · `-fsync` is `os` |
`batch` (default) | `every` (power-loss safe) · `-max-log-bytes` compacts a
room log at 64 MiB (0 = unlimited) · `-node-id` is a unique id (required when
clustering) · `-cluster-peers` lists full-mesh replication peers.

```bash
# offline backup / verify / restore (checksummed manifest):
syncwell -data ./data -backup ./backup -backup-recipient age1...
syncwell -verify-backup ./backup -restore-identity ./backup-identity.txt
syncwell -restore ./backup -data ./data

# issue a 24h token for a room:
syncwell -secret "$SECRET" -mint my-room
# clients connect with:
# new Syncwell("wss://host/ws", "my-room", { token })
```

Or build the single binary:

```bash
make build      # -> ./bin/syncwell
./bin/syncwell -addr 127.0.0.1:8080   # local dev (no credentials)
./bin/syncwell -version
```

Or run it in Docker (multi-stage build → distroless, non-root, ~10 MB image):

```bash
make docker VERSION=0.2.0
# local demo only (explicitly opts out of generated credentials):
docker run --rm -p 127.0.0.1:8080:8080 -e SYNCWELL_INSECURE=1 syncwell
# production-style run with explicit, reusable credentials:
SECRET=$(openssl rand -hex 32); ADMIN=$(openssl rand -hex 32)
docker run --rm -p 8080:8080 -e SYNCWELL_SECRET=$SECRET -e SYNCWELL_ADMIN_TOKEN=$ADMIN syncwell
# mint a room token for the bundled demo page:
docker run --rm -e SYNCWELL_SECRET=$SECRET syncwell -mint demo
# Demo-only URL convention (SDK clients pass the token in SDK options):
# http://localhost:8080/?room=demo&token=<token>
# or the full self-host stack (secrets + persistent volume + volume chown):
cp .env.example .env   # set SYNCWELL_SECRET and SYNCWELL_ADMIN_TOKEN
docker compose up -d --build
docker compose run --rm syncwell -mint demo   # room token for the demo pages
# Demo-only URL convention (SDK clients pass the token in SDK options):
# http://localhost:8080/?room=demo&token=<token>
```

Once a release is tagged, prebuilt archives for Linux, macOS, and Windows
(amd64/arm64) attach to each
[release](https://github.com/syncwell-labs/syncwell/releases/latest)
automatically, with `checksums.txt` and SPDX SBOMs (until then, build from
source as above). Platform templates live in
[`render.yaml`](render.yaml), [`docker-compose.yml`](docker-compose.yml), and
[`deploy/`](deploy/).

### TLS without a proxy

```bash
syncwell -tls-cert /etc/letsencrypt/live/HOST/fullchain.pem \
         -tls-key  /etc/letsencrypt/live/HOST/privkey.pem
```

Or set `SYNCWELL_TLS_CERT`/`SYNCWELL_TLS_KEY`. TLS 1.2+ and HTTP/2 are enabled;
certificate issuance/renewal stays with your proxy or ACME client.

Use it from the SDK copy served by the engine (works today, no install):

```js
import { Syncwell } from "/sdk/syncwell.js";

const sw = new Syncwell("ws://localhost:8080/ws", "my-room", {
  token,              // required when the server runs with -secret (or OIDC)
  clientId: userId,   // keep stable if you enable persistence
  persist: true,      // localStorage; or pass IndexedDB/file adapters
  delta: true,        // reconnect with a state-vector diff (default)
});
const render = (live) => console.log(live); // paint your UI from the live state
sw.on("change", (live) => render(live));
sw.on("error", (err) => console.error(err.code, err.message));
sw.connect();

sw.set("title", "Hello, multiplayer");   // syncs to everyone in "my-room"
sw.undo();                               // grouped, won't clobber newer remote writes
sw.presence({ cursor: { x: 12, y: 40 } }); // ephemeral, not persisted
```

Need character-level text or typed cursors? Use the helpers:

```js
import { SequenceText } from "/sdk/text.js";
import { Awareness } from "/sdk/awareness.js";

const text = new SequenceText(sw);        // collaborative character sequence
const peers = new Awareness(sw, { user: { id: userId, name: "Ada" } });
text.insertAt(0, "Hello");
peers.setSelection(5);
text.on("change", () => console.log(text.text()));
```

### First-class React 18+ Integration & Multiplayer UI (`syncwell-client/react`)

SSR-safe hooks and ready-to-use drop-in UI components:

```tsx
import {
  SyncwellProvider,
  useStorage,
  useArray,
  LiveCursors,
  LiveAvatars,
} from "syncwell-client/react";

function Workspace() {
  const [title, setTitle] = useStorage("title", "Untitled");
  const [tasks, taskList] = useArray("tasks:");

  return (
    <div style={{ position: "relative", minHeight: "100vh" }}>
      {/* 1. Live pointer arrows for all participants */}
      <LiveCursors />

      {/* 2. Top bar with active avatars */}
      <header className="flex justify-between items-center p-4">
        <input value={title} onChange={(e) => setTitle(e.target.value)} />
        <LiveAvatars limit={5} size={32} />
      </header>

      {/* 3. Conflict-free collaborative list with re-ordering */}
      <ul>
        {tasks.map((task, idx) => (
          <li key={taskList.getId(idx)}>
            <span>{task.text}</span>
            <button onClick={() => taskList.move(idx, idx - 1)}>↑</button>
            <button onClick={() => taskList.delete(idx)}>✕</button>
          </li>
        ))}
      </ul>
      <button onClick={() => taskList.push({ text: "New Item" })}>+ Add</button>
    </div>
  );
}
```

### Collaborative Lists & Re-ordering (`CRDTArray`)

Conflict-free ordered array CRDT with fractional indexing:
- `insert(index, val)`, `push(...vals)`, `unshift(...vals)`
- `move(fromIndex, toIndex)`: atomic drag-and-drop re-ordering without duplication
- `delete(index)`, `deleteById(id)`

### Database Sync & Webhooks (PostgreSQL / Supabase)

Syncwell notifies external services through HMAC-SHA256 signed webhooks (`room.persisted`, `room.evicted`). Backends query `GET /admin/api/rooms/{room}/state` to upsert live document JSON into PostgreSQL `jsonb` or SQLite automatically. See [docs/self-hosting/database-sync](./website/self-hosting/database-sync.md).

### Visual CRDT DevTools

- **CRDT DevTools Overlay** (`syncwell-client/devtools`): Press `Ctrl+Shift+S` to inspect live CRDT registers, Lamport clocks, causal tombstones, and the incoming op stream directly in the browser.

### Python Client

Install from local source or GitHub:

```bash
pip install ./clients/python
# or from GitHub:
# pip install git+https://github.com/syncwell-labs/syncwell.git#subdirectory=clients/python
```

```python
from syncwell import Syncwell, Clock, LWWMap

client = Syncwell("ws://localhost:8080/ws", "my-room", token="pass")
client.connect()
client.set("status", "ready")
```

### Kubernetes Helm Chart (`deploy/helm/syncwell`)

Deploy an auto-scaling, HA collaborative cluster:

```bash
helm install syncwell ./deploy/helm/syncwell \
  --namespace syncwell --create-namespace \
  --set config.secret="$SECRET" \
  --set config.adminToken="$ADMIN"
```
Features zero-downtime rolling deploys via `preStop` WebSocket connection draining, Prometheus metric scraping, and optional Redis pub/sub relay.

For a bundler/Node setup, install the package locally (`npm install ./clients/javascript`), from GitHub (`npm install github:syncwell-labs/syncwell#clients/javascript`), or import the copy the server serves directly from `/sdk/` (zero install needed, TypeScript types included).

For hosted deployments, put Syncwell behind TLS, configure `-origins`, require
room tokens with `-secret`, protect `/stats` with `-admin-token`, use
`/healthz` and `/readyz` for probes, and back up the `-data` directory. See
[docs/operations/OPERATIONS.md](./docs/operations/OPERATIONS.md) and the
[threat model](./docs/operations/THREAT_MODEL.md) (including residual risks). Inspect and
repair live rooms at `/admin` and subscribe to signed room milestones with
`-webhook-urls`; see [docs/operations/ADMIN_AND_WEBHOOKS.md](./docs/operations/ADMIN_AND_WEBHOOKS.md).
Metrics use Prometheus histograms; a Grafana dashboard, alert rules, SLOs, and
load results ship in [docs/operations/ALERTS.md](./docs/operations/ALERTS.md), [docs/operations/SLO.md](./docs/operations/SLO.md),
and [docs/operations/LOAD_TEST.md](./docs/operations/LOAD_TEST.md).

## Why it exists

Real-time collaboration is something every product wants and few build well: concurrent edits, offline clients, and reconnection are genuinely hard. The hosted options are proprietary and per-seat priced. Syncwell gives you the same capability as an MIT-licensed binary you own.

## Status & numbers

Offline-capable, durable, and bounded-memory. Clients edit locally (even while
disconnected) and converge on reconnect; the server persists to disk, survives
`kill -9` (and power loss with `-fsync every`), and garbage-collects tombstones (the bookkeeping left by deletes) so a long-lived room stays small.

**Indicative, not a service-level benchmark** (50 concurrent clients, one room, single box — reproduce with `make bench`):

| metric | value |
| --- | --- |
| sync latency p50 / p95 / p99 | **1.5 / 2.6 / 3.2 ms** |
| delivery throughput | **~6,100 msg/s** |
| server memory (RSS) | **18.8 MB** |
| binary size | single **~21 MB** static binary, zero runtime deps |

**Proven correct** (`make all` runs the fast set; each line also runs standalone):
- ⚡ CRDT laws (the merge rules that keep concurrent edits conflict-free) — commutativity, associativity, idempotence (Go + JS suites)
- 💥 **Convergence under chaos** — 5 replicas × 3000 ops with partitions,
  reordering, and duplicate delivery converge byte-identical (`make chaos`)
- 🔌 **Offline → reconnect** convergence with no lost edits (`make e2e`)
- 💾 **Durability** across `kill -9` + restart (`make persist`), plus checksummed backup/restore (`make restore-drill`)
- 🗑️ **Tombstone GC** — 40 deletes collapse to ≤5 via a causal-stability
  low-water mark (`make gc`)
- 🌐 **Two-node convergence** through the HTTP relay, with anti-entropy healing
  dropped events (Go integration test in `internal/server`)
- ✍️ **Collaborative text** — character-level sequence CRDT, rich-text marks,
  undo/redo, and live cursors (`clients/javascript/text.js`, `clients/javascript/awareness.js`, `make test-js`)
- 🐍 **Language-agnostic** — a dependency-free Python client converges with the
  browser SDK against the real server (`make test-python`)

_Phase 7 code is in place: the VitePress site under [`website/`](website/) builds
in CI, protocol v1 is frozen, and the launch/demo runbook is written. Still
owner-only (see [docs/product/LAUNCH.md](./docs/product/LAUNCH.md) and
[docs/product/MILESTONES.md](./docs/product/MILESTONES.md)): enable GitHub Pages, publish the
release tags/GHCR image, deploy the tag-pinned demo with a status
page, refresh the live metrics, and publish the launch post._

## Architecture & Engineering Trade-offs

Syncwell prioritizes operational simplicity, bounded memory, and mathematical correctness over feature sprawl:

- **Single-Goroutine Lock-Free Room Actor Model:** Each room document is owned by a single dedicated goroutine that processes all mutation and broadcast messages sequentially via Go channels. This eliminates lock contention, mutex deadlocks, and data races while providing predictable sub-millisecond latency without complex transactional overhead.
- **RFC 8785 Canonical JSON Deterministic Tie-Breaking:** When concurrent writes share identical Lamport timestamps and node IDs (e.g. offline replicas generating simultaneous edits), conflicts are resolved using RFC 8785 JSON Canonicalization Scheme (JCS). This guarantees all nodes converge to byte-identical state regardless of peer arrival order or platform JSON serialization differences.
- **Causal-Stability Tombstone Garbage Collection:** Deletes in CRDTs introduce tombstones that accumulate over time. Syncwell computes a causal-stability low-water mark across all participating clients to safely collect and prune tombstones without risking resurrecting deleted data on late-arriving packets.
- **Redis Fenced Leases for Split-Brain Prevention:** In clustered deployments, room ownership is arbitrated via fenced Redis leases with monotonically increasing epoch counters. In the event of network partitions or failovers, stale leaders attempting to publish updates are rejected at the protocol boundary.
- **SSRF & DNS-Rebinding-Safe Webhooks:** Event notifications and database sync webhooks validate destination IPs through a dedicated dialer that resolves DNS records at connect time and blocks loopback, link-local, private RFC 1918, cloud metadata addresses (169.254.169.254), and TOCTOU DNS rebinding attacks.

## How it works

A **room** is one collaborative document, backed by a [CRDT](./docs/architecture/DESIGN.md) so concurrent edits merge without conflicts. Each room is owned by a single goroutine that is the only code allowed to touch the document — so there are **no locks**, and concurrency is structured as message passing. Clients get a full **snapshot** on first join; returning clients can opt into a state-vector **delta** so only missed registers cross the wire, then a stream of **ops**. Ephemeral **presence** (cursors, who's-online) is relayed but never stored.

Read the design rationale and trade-offs in **[docs/architecture/DESIGN.md](./docs/architecture/DESIGN.md)** — including why CRDT over Operational Transform, and the tombstone-growth problem and how GC bounds it. Wire changes follow the frozen **[protocol compatibility policy](./docs/protocol/PROTOCOL_COMPATIBILITY.md)**; HTTP/Admin endpoints are documented in **[docs/api/openapi.yaml](./docs/api/openapi.yaml)**; contribution, support, accessibility, and release process are in **[CONTRIBUTING.md](CONTRIBUTING.md)**, **[SUPPORT.md](SUPPORT.md)**, **[ACCESSIBILITY.md](ACCESSIBILITY.md)**, and **[docs/product/GOVERNANCE.md](./docs/product/GOVERNANCE.md)**.

## Layout

```
cmd/syncwell/        single-binary entrypoint (HTTP + WebSocket)
cmd/loadtest/        load/soak harness
internal/crdt/       the CRDT core + property test suite  ← the heart
internal/server/     room hub, websocket pumps, presence relay, admin, webhooks
internal/store/      append-only persistence, snapshots, backup/restore
clients/javascript/  typed browser/Node client: map, text, awareness, react, devtools
clients/python/      pure-Python client: LWWMap, Clock, client
examples/            React, Vue, Svelte, vanilla, and Node integrations
examples/demos/      multiplayer state, kanban, collaborative text, and convergence playground
tests/               e2e/, a11y/, bench/, conformance/ harnesses
deploy/              helm/, proxies/, systemd/, monitoring/ deployment artifacts
website/             VitePress docs site (quickstart, SDK, self-hosting, reference)
docs/                architecture/ protocol/ operations/ product/ standards/ adr/
```

## Roadmap

Phased so each step is independently shippable — see **[docs/product/ROADMAP.md](./docs/product/ROADMAP.md)**.
Phases 1–6 ✅ shared state + presence · offline CRDT + persistence · typed SDK,
auth, Docker release · security & observability · product features (text,
awareness, undo, delta sync, admin, webhooks, Python client). Phase 7 local work
is complete — docs site, frozen v1 policy, governance, and launch runbook — with
hosting and publishing owner-only. See [docs/product/MILESTONES.md](./docs/product/MILESTONES.md).

## License

MIT — see [LICENSE](LICENSE).
