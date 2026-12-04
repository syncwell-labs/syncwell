<script setup lang="ts">
interface SpecRow {
  capability: string;
  surface: string;
  detail: string;
  flagOrPath: string;
}

const SPECS: SpecRow[] = [
  {
    capability: "Runtime footprint",
    surface: "Single Go binary",
    detail: "Static binary (~21 MB) with zero external database, cache, or broker required.",
    flagOrPath: "make build → ./bin/syncwell",
  },
  {
    capability: "Container image",
    surface: "Docker & Compose",
    detail: "Multi-stage distroless, non-root image (~10 MB) with persistent volume templates.",
    flagOrPath: "make docker · docker-compose.yml",
  },
  {
    capability: "Kubernetes",
    surface: "Helm chart",
    detail: "Production chart with readiness probes, persistent volume claims, and TLS ingress.",
    flagOrPath: "deploy/helm/syncwell/",
  },
  {
    capability: "Linux service",
    surface: "systemd unit",
    detail: "Hardened service unit, environment file template, and logrotate config.",
    flagOrPath: "deploy/systemd/syncwell.service",
  },
  {
    capability: "Encrypted backups",
    surface: "age-encrypted snapshots",
    detail: "Offline checksummed backup, cryptographic verify, and full restore drill.",
    flagOrPath: "-backup -backup-recipient age1...",
  },
  {
    capability: "Authentication",
    surface: "Room tokens & OIDC",
    detail: "HMAC-SHA256 expiring room passes, secret rotation, and OIDC IdP JWT verification.",
    flagOrPath: "-secret · -oidc-issuer",
  },
  {
    capability: "Observability",
    surface: "Prometheus & OTel",
    detail: "Per-room stats, /metrics endpoint, OpenTelemetry HTTP traces, and admin UI.",
    flagOrPath: "-otel-endpoint · /admin · /metrics",
  },
  {
    capability: "Database sync",
    surface: "Signed webhooks",
    detail: "HMAC-SHA256 webhooks (room.persisted, room.evicted) for PostgreSQL/Supabase upsert.",
    flagOrPath: "GET /admin/api/rooms/{room}/state",
  },
];
</script>

<template>
  <section class="sw-section" aria-labelledby="sw-specs-heading">
    <div class="sw-container">
      <div class="sw-section-head">
        <div>
          <p class="sw-kicker">SELF-HOSTING &amp; OPERATIONS</p>
          <h2 id="sw-specs-heading" class="sw-section-title">
            Built to run on your own metal
          </h2>
        </div>
        <p class="sw-section-sub">
          Deploy as a single binary, container, or Helm release with first-class backups,
          authentication, and observability.
        </p>
      </div>

      <div
        class="sw-table-scroll"
        role="region"
        aria-label="Self-hosting and operations specifications"
        tabindex="0"
      >
        <table class="sw-spec-table">
          <thead>
            <tr>
              <th scope="col">Capability</th>
              <th scope="col">Surface</th>
              <th scope="col">Operational behavior</th>
              <th scope="col">Flag or template</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in SPECS" :key="row.capability">
              <th scope="row" class="sw-spec-cap">{{ row.capability }}</th>
              <td class="sw-spec-surf">{{ row.surface }}</td>
              <td class="sw-spec-desc">{{ row.detail }}</td>
              <td class="sw-spec-flag">
                <code>{{ row.flagOrPath }}</code>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>

<style scoped>
.sw-container {
  max-width: 1200px;
  margin: 0 auto;
  padding: 0 24px;
}

.sw-section {
  padding: 56px 0;
  border-bottom: 1px solid var(--sw-border);
}

.sw-section-head {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: flex-end;
  gap: 16px 32px;
  margin-bottom: 24px;
}

.sw-section-title {
  margin: 0;
  font-family: var(--sw-font-serif);
  font-weight: 600;
  font-size: clamp(26px, 3vw, 34px);
  line-height: 1.12;
  letter-spacing: -0.012em;
  color: var(--sw-ink);
  text-wrap: balance;
}

.sw-section-sub {
  margin: 0;
  max-width: 48ch;
  font-size: 15px;
  line-height: 1.55;
  color: var(--sw-ink-2);
  text-wrap: pretty;
}

.sw-table-scroll {
  width: 100%;
  overflow-x: auto;
  border: 1px solid var(--sw-border-strong);
  border-radius: 6px;
  background-color: var(--sw-surface);
}

.sw-spec-table {
  width: 100%;
  min-width: 720px;
  border-collapse: collapse;
  font-variant-numeric: tabular-nums;
  text-align: left;
}

.sw-spec-table thead th {
  padding: 12px 16px;
  border-bottom: 1px solid var(--sw-border-strong);
  background-color: var(--sw-surface-muted);
  font-family: var(--sw-font-mono);
  font-size: 11.5px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.08em;
  color: var(--sw-ink-2);
}

.sw-spec-table tbody tr {
  border-bottom: 1px solid var(--sw-border);
}

.sw-spec-table tbody tr:last-child {
  border-bottom: none;
}

.sw-spec-table tbody th,
.sw-spec-table tbody td {
  padding: 13px 16px;
  vertical-align: top;
  font-size: 14px;
  line-height: 1.5;
}

.sw-spec-cap {
  font-family: var(--sw-font-serif);
  font-weight: 600;
  font-size: 15.5px;
  color: var(--sw-ink);
  white-space: nowrap;
}

.sw-spec-surf {
  font-weight: 500;
  color: var(--sw-ink);
  white-space: nowrap;
}

.sw-spec-desc {
  color: var(--sw-ink-2);
}

.sw-spec-flag code {
  font-family: var(--sw-font-mono);
  font-size: 12px;
  color: var(--sw-accent);
  white-space: nowrap;
}
</style>
