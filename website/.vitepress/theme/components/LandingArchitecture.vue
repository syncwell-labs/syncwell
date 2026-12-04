<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";

interface ArchStage {
  step: string;
  title: string;
  summary: string;
  details: string[];
}

const STAGES: ArchStage[] = [
  {
    step: "01",
    title: "CRDT State",
    summary:
      "Every client holds a local conflict-free replica, so writes apply immediately without waiting on a server round-trip.",
    details: [
      "LWWMap (last-write-wins key–value map) orders concurrent edits deterministically by Lamport clock and client ID.",
      "SequenceText and CRDTArray handle character-level text and fractional-indexed lists with grouped undo/redo.",
      "Awareness relays ephemeral People here presence and cursors in memory without touching disk.",
    ],
  },
  {
    step: "02",
    title: "Delta Sync",
    summary:
      "Reconnecting clients exchange a state vector (a compact version summary of what each node has already seen) so only missed changes transfer.",
    details: [
      "A delta (the exact subset of registers newer than the peer's state vector) avoids replaying full documents.",
      "Clients buffer local edits while offline and converge identically on reconnect over a single WebSocket room.",
      "Optional Redis pub/sub clustering routes rooms across nodes when scaling horizontally.",
    ],
  },
  {
    step: "03",
    title: "Persistence & Observability",
    summary:
      "One ~21 MB static Go binary owns rooms, append-only logs, auth, metrics, and backups with zero external database required.",
    details: [
      "Append-only room logs with configurable fsync (os, batch, or every) and automatic compaction.",
      "Signed expiring room tokens (HMAC-SHA256) or OIDC JWTs, plus CIDR allowlists for admin endpoints.",
      "Built-in Prometheus metrics, OpenTelemetry traces, and HMAC-signed webhooks for PostgreSQL/SQLite sync.",
    ],
  },
];

const stageRefs = ref<HTMLElement[]>([]);
const visibleStages = ref<boolean[]>([false, false, false]);
let observer: IntersectionObserver | null = null;

onMounted(() => {
  const prefersReduced =
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  if (prefersReduced || typeof IntersectionObserver === "undefined") {
    visibleStages.value = [true, true, true];
    return;
  }

  observer = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        const idx = Number((entry.target as HTMLElement).dataset.stageIndex);
        if (!Number.isNaN(idx)) {
          visibleStages.value[idx] = true;
          observer?.unobserve(entry.target);
        }
      }
    },
    { threshold: 0.15 }
  );

  for (const el of stageRefs.value) {
    if (el) observer.observe(el);
  }
});

onBeforeUnmount(() => {
  observer?.disconnect();
});
</script>

<template>
  <section id="architecture" class="sw-section" aria-labelledby="sw-arch-heading">
    <div class="sw-container">
      <div class="sw-section-head">
        <div>
          <p class="sw-kicker">ARCHITECTURE &amp; PROTOCOL RELAY</p>
          <h2 id="sw-arch-heading" class="sw-section-title">
            How state converges end to end
          </h2>
        </div>
        <p class="sw-section-sub">
          From local replica writes to delta reconnect and durable append-only storage,
          the same merge rules run in both the client SDK and the Go server.
        </p>
      </div>

      <div class="sw-arch-grid">
        <article
          v-for="(stage, idx) in STAGES"
          :key="stage.step"
          ref="stageRefs"
          :data-stage-index="idx"
          class="sw-arch-stage"
          :class="{ 'is-visible': visibleStages[idx] }"
        >
          <div class="sw-arch-top">
            <span class="sw-arch-step sw-tabular">STAGE {{ stage.step }}</span>
            <span v-if="idx < STAGES.length - 1" class="sw-arch-arrow" aria-hidden="true">→</span>
          </div>
          <h3 class="sw-arch-title">{{ stage.title }}</h3>
          <p class="sw-arch-summary">{{ stage.summary }}</p>
          <ul class="sw-arch-list">
            <li v-for="point in stage.details" :key="point">{{ point }}</li>
          </ul>
        </article>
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

.sw-arch-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  border: 1px solid var(--sw-border-strong);
  border-radius: 6px;
  background-color: var(--sw-surface);
}

@media (max-width: 959px) {
  .sw-arch-grid {
    grid-template-columns: 1fr;
  }
}

.sw-arch-stage {
  position: relative;
  cursor: default;
  padding: 24px;
  border-right: 1px solid var(--sw-border);
  opacity: 0;
  transform: translateY(8px);
  transition: opacity 0.2s var(--sw-ease), transform 0.2s var(--sw-ease);
}

.sw-arch-stage::after {
  content: "";
  position: absolute;
  inset: -1px;
  pointer-events: none;
  border: 1px solid color-mix(in srgb, var(--sw-accent) 65%, transparent);
  border-radius: inherit;
  opacity: 0;
  transition: opacity 150ms cubic-bezier(0.23, 1, 0.32, 1);
  z-index: 2;
}

.sw-arch-stage:first-child {
  border-top-left-radius: 5px;
  border-bottom-left-radius: 5px;
}

.sw-arch-stage:last-child {
  border-right: none;
  border-top-right-radius: 5px;
  border-bottom-right-radius: 5px;
}

.sw-arch-stage.is-visible {
  opacity: 1;
  transform: translateY(0);
}

@media (hover: hover) and (pointer: fine) {
  .sw-arch-stage:hover::after {
    opacity: 1;
  }
}

@media (max-width: 959px) {
  .sw-arch-stage {
    border-right: none;
    border-bottom: 1px solid var(--sw-border);
    border-radius: 0;
  }
  .sw-arch-stage:first-child {
    border-top-left-radius: 5px;
    border-top-right-radius: 5px;
  }
  .sw-arch-stage:last-child {
    border-bottom: none;
    border-bottom-left-radius: 5px;
    border-bottom-right-radius: 5px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .sw-arch-stage,
  .sw-arch-stage::after {
    opacity: 1;
    transform: none;
    transition: none;
  }
}

.sw-arch-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
}

.sw-arch-step {
  font-family: var(--sw-font-mono);
  font-size: 11.5px;
  font-weight: 600;
  letter-spacing: 0.08em;
  color: var(--sw-accent);
}

.sw-arch-arrow {
  font-family: var(--sw-font-mono);
  font-size: 14px;
  color: var(--sw-ink-2);
}

@media (max-width: 959px) {
  .sw-arch-arrow {
    display: none;
  }
}

.sw-arch-title {
  margin: 0 0 10px;
  font-family: var(--sw-font-serif);
  font-weight: 600;
  font-size: 21px;
  line-height: 1.2;
  letter-spacing: -0.008em;
  color: var(--sw-ink);
}

.sw-arch-summary {
  margin: 0 0 14px;
  font-size: 14.5px;
  line-height: 1.55;
  color: var(--sw-ink);
  text-wrap: pretty;
}

.sw-arch-list {
  margin: 0;
  padding-left: 18px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--sw-ink-2);
}
</style>
