<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref } from "vue";
import { Clock, LWWMap, type Register, type StateSnapshot } from "./crdtEngine";

interface FrameEntry {
  id: number;
  op: "set" | "del" | "delta" | "presence";
  actor: string;
  detail: string;
  queued?: boolean;
}

interface ClientReplicaState {
  id: "client-a" | "client-b";
  label: string;
  clock: Clock;
  map: LWWMap<string>;
  online: boolean;
  queuedOps: number;
  justSynced: boolean;
  draftKey: string;
  draftVal: string;
  syncTimer: ReturnType<typeof setTimeout> | null;
}

const QUICKSTART_CMD = "go run ./cmd/syncwell -addr 127.0.0.1:8080";
const STATUS_OPTIONS = ["Draft", "In review", "Ready to ship"] as const;

const copiedCmd = ref(false);
let copyTimer: ReturnType<typeof setTimeout> | null = null;

// Shared central relay replica & protocol frame log
const relayMap = new LWWMap<string>();
const frames = ref<FrameEntry[]>([]);
let nextFrameId = 1;

function makeInitialSeed(): StateSnapshot<string> {
  return {
    title: { v: "Q4 Architecture Spec", t: { c: 1, n: "client-a" } },
    status: { v: "Draft", t: { c: 2, n: "client-a" } },
    owner: { v: "Platform team", t: { c: 2, n: "client-b" } },
  };
}

function createReplica(id: "client-a" | "client-b", label: string): ClientReplicaState {
  return {
    id,
    label,
    clock: new Clock(id, 2),
    map: new LWWMap<string>(),
    online: true,
    queuedOps: 0,
    justSynced: false,
    draftKey: "",
    draftVal: "",
    syncTimer: null,
  };
}

const clientA = reactive(createReplica("client-a", "Client A")) as ClientReplicaState;
const clientB = reactive(createReplica("client-b", "Client B")) as ClientReplicaState;
const renderTick = ref(0);

function pushFrame(op: FrameEntry["op"], actor: string, detail: string, queued = false) {
  frames.value = [
    { id: nextFrameId++, op, actor, detail, queued },
    ...frames.value.slice(0, 7),
  ];
}

function seedRoom() {
  if (clientA.syncTimer) clearTimeout(clientA.syncTimer);
  if (clientB.syncTimer) clearTimeout(clientB.syncTimer);

  const seed = makeInitialSeed();
  relayMap.mergeState(seed);

  clientA.clock = new Clock("client-a", 2);
  clientA.map = new LWWMap<string>();
  clientA.map.mergeState(seed);
  clientA.online = true;
  clientA.queuedOps = 0;
  clientA.justSynced = false;
  clientA.draftKey = "";
  clientA.draftVal = "";

  clientB.clock = new Clock("client-b", 2);
  clientB.map = new LWWMap<string>();
  clientB.map.mergeState(seed);
  clientB.online = true;
  clientB.queuedOps = 0;
  clientB.justSynced = false;
  clientB.draftKey = "";
  clientB.draftVal = "";

  frames.value = [];
  pushFrame("presence", "relay", "People here: 2");
  pushFrame("delta", "relay", "seeded 3 initial registers");
  renderTick.value += 1;
}

seedRoom();

const peopleHereCount = computed(() => {
  void renderTick.value;
  return (clientA.online ? 1 : 0) + (clientB.online ? 1 : 0);
});

const relayStateVector = computed(() => {
  void renderTick.value;
  const sv = relayMap.stateVector();
  return `a:${sv["client-a"] ?? 0} · b:${sv["client-b"] ?? 0}`;
});

function getLiveValue(replica: ClientReplicaState, key: string): string {
  void renderTick.value;
  return replica.map.get(key) ?? "";
}

function getAllRegisters(replica: ClientReplicaState): Array<{ key: string; reg: Register<string> }> {
  void renderTick.value;
  const snap = replica.map.snapshot();
  return Object.keys(snap)
    .sort()
    .map((key) => ({ key, reg: snap[key] }));
}

function broadcastFrom(source: ClientReplicaState, key: string, reg: Register<string>) {
  const peer = source.id === "client-a" ? clientB : clientA;
  relayMap.mergeRegister(key, reg);

  if (peer.online) {
    peer.map.mergeRegister(key, reg);
    peer.clock.observe(reg.t);
  }
}

function applySet(replica: ClientReplicaState, key: string, value: string) {
  const cleanKey = key.trim();
  if (!cleanKey) return;
  const ts = replica.clock.tick();
  const reg = replica.map.set(cleanKey, value, ts);

  if (replica.online) {
    broadcastFrom(replica, cleanKey, reg);
    pushFrame("set", replica.id, `${cleanKey}="${value}" @ ${ts.c}:${ts.n}`);
  } else {
    replica.queuedOps += 1;
    pushFrame("set", replica.id, `${cleanKey}="${value}" @ ${ts.c}:${ts.n}`, true);
  }
  renderTick.value += 1;
}

function applyDelete(replica: ClientReplicaState, key: string) {
  const ts = replica.clock.tick();
  const reg = replica.map.delete(key, ts);

  if (replica.online) {
    broadcastFrom(replica, key, reg);
    pushFrame("del", replica.id, `${key} (tombstone) @ ${ts.c}:${ts.n}`);
  } else {
    replica.queuedOps += 1;
    pushFrame("del", replica.id, `${key} (tombstone) @ ${ts.c}:${ts.n}`, true);
  }
  renderTick.value += 1;
}

function addCustomKey(replica: ClientReplicaState) {
  const k = replica.draftKey.trim();
  if (!k) return;
  applySet(replica, k, replica.draftVal.trim() || "true");
  replica.draftKey = "";
  replica.draftVal = "";
}

function toggleOnline(replica: ClientReplicaState) {
  const peer = replica.id === "client-a" ? clientB : clientA;

  if (replica.online) {
    replica.online = false;
    replica.justSynced = false;
    if (replica.syncTimer) {
      clearTimeout(replica.syncTimer);
      replica.syncTimer = null;
    }
    pushFrame("presence", replica.id, `disconnected · People here: ${peopleHereCount.value}`);
    renderTick.value += 1;
    return;
  }

  // Reconnect: exchange state-vector deltas deterministically
  replica.online = true;
  const clientDelta = replica.map.deltaSince(relayMap.snapshot());
  const clientOps = Object.keys(clientDelta).length;

  relayMap.mergeState(clientDelta);
  const relayDelta = relayMap.deltaSince(replica.map.snapshot());
  const relayOps = Object.keys(relayDelta).length;

  replica.map.mergeState(relayDelta);
  for (const reg of Object.values(relayDelta)) {
    replica.clock.observe(reg.t);
  }

  if (peer.online) {
    const peerDelta = relayMap.deltaSince(peer.map.snapshot());
    peer.map.mergeState(peerDelta);
    for (const reg of Object.values(peerDelta)) {
      peer.clock.observe(reg.t);
    }
  }

  const totalExchanged = clientOps + relayOps;
  replica.queuedOps = 0;
  replica.justSynced = true;
  if (replica.syncTimer) clearTimeout(replica.syncTimer);
  replica.syncTimer = setTimeout(() => {
    replica.justSynced = false;
  }, 4000);

  pushFrame("presence", replica.id, `rejoined · People here: ${peopleHereCount.value}`);
  pushFrame(
    "delta",
    replica.id,
    totalExchanged > 0
      ? `merged ${totalExchanged} register${totalExchanged === 1 ? "" : "s"} via state vector`
      : "in sync (0 missed registers)"
  );
  renderTick.value += 1;
}

function triggerConflictDemo() {
  seedRoom();
  clientB.online = false;
  pushFrame("presence", "client-b", "partitioned · People here: 1");
  applySet(clientA, "title", "Release Checklist (A)");
  applySet(clientB, "title", "Launch Architecture (B)");
  applySet(clientB, "status", "In review");
  renderTick.value += 1;
}

async function copyCommand() {
  try {
    await navigator.clipboard.writeText(QUICKSTART_CMD);
    copiedCmd.value = true;
    if (copyTimer) clearTimeout(copyTimer);
    copyTimer = setTimeout(() => {
      copiedCmd.value = false;
    }, 2000);
  } catch {
    copiedCmd.value = false;
  }
}

onBeforeUnmount(() => {
  if (copyTimer) clearTimeout(copyTimer);
  if (clientA.syncTimer) clearTimeout(clientA.syncTimer);
  if (clientB.syncTimer) clearTimeout(clientB.syncTimer);
});

const replicas = [clientA, clientB];
</script>

<template>
  <section class="sw-hero" aria-labelledby="sw-hero-heading">
    <div class="sw-container">
      <div class="sw-hero-head">
        <p class="sw-kicker">SELF-HOSTABLE REAL-TIME ENGINE</p>
        <h1 id="sw-hero-heading" class="sw-hero-title">
          Multiplayer without the backend tax
        </h1>
        <p class="sw-hero-lead">
          One ~21&nbsp;MB Go binary for live shared state, collaborative text, and cursors.
          Each client holds a local conflict-free replica (a <strong>CRDT</strong> — a data
          structure that merges concurrent edits automatically without locks) so edits apply
          instantly and converge after offline partitions.
        </p>

        <div class="sw-hero-actions">
          <div class="sw-cmd-bar" role="group" aria-label="Loopback quickstart command">
            <span class="sw-cmd-prompt" aria-hidden="true">$</span>
            <code class="sw-cmd-code">{{ QUICKSTART_CMD }}</code>
            <button
              type="button"
              class="sw-cmd-copy"
              :aria-label="copiedCmd ? 'Command copied' : 'Copy quickstart command'"
              @click="copyCommand"
            >
              <svg
                width="14"
                height="14"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.5"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <rect v-if="!copiedCmd" x="9" y="9" width="13" height="13" rx="2" />
                <path v-if="!copiedCmd" d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
                <polyline v-else points="20 6 9 17 4 12" />
              </svg>
              <span class="sw-tabular">{{ copiedCmd ? "Copied" : "Copy" }}</span>
            </button>
          </div>

          <div class="sw-cta-pair">
            <a class="sw-btn sw-btn-primary" href="#quickstart">Run in 5 minutes</a>
            <a
              class="sw-btn sw-btn-secondary"
              href="https://syncwell-demo.onrender.com/playground.html"
              target="_blank"
              rel="noopener"
            >
              Open full playground
              <span class="sw-mono-hint" aria-hidden="true">↗</span>
            </a>
          </div>
        </div>
      </div>

      <!-- Interactive Convergence Split-Pane -->
      <div
        id="convergence"
        class="sw-conv-wrap"
        role="region"
        aria-label="Interactive LWWMap offline and online convergence simulator"
      >
        <div class="sw-conv-toolbar">
          <div class="sw-conv-meta">
            <span class="sw-conv-room">room: <strong>editorial-draft</strong></span>
            <span class="sw-sep" aria-hidden="true">·</span>
            <span class="sw-status" role="status">
              <span
                class="sw-dot"
                :class="peopleHereCount === 2 ? 'sw-dot-ok' : peopleHereCount === 1 ? 'sw-dot-warn' : 'sw-dot-err'"
              />
              <span>People here: {{ peopleHereCount }}</span>
            </span>
          </div>

          <div class="sw-conv-controls">
            <button type="button" class="sw-btn sw-btn-secondary sw-btn-compact" @click="triggerConflictDemo">
              Stage offline conflict
            </button>
            <button type="button" class="sw-btn sw-btn-secondary sw-btn-compact" @click="seedRoom">
              Reset room
            </button>
          </div>
        </div>

        <p class="sw-gloss-line">
          <strong>How this split-pane works:</strong> Each panel runs Syncwell's
          <code>LWWMap</code> (last-write-wins key–value map) paired with a
          <em>Lamport clock</em> (logical step counter <code>c:node</code> that orders
          concurrent writes without wall-clock drift). Take a client offline, edit both
          sides, then reconnect to watch <em>state-vector</em> delta sync converge.
        </p>

        <div class="sw-split-grid">
          <!-- Client A & Client B Panels -->
          <template v-for="(replica, idx) in replicas" :key="replica.id">
            <article
              class="sw-replica-card"
              :class="{ 'is-offline': !replica.online }"
              :style="{ order: idx === 0 ? 1 : 3 }"
              :aria-label="`${replica.label} local replica`"
            >
              <header class="sw-replica-head">
                <div>
                  <span class="sw-replica-id">{{ replica.id }}</span>
                  <h2 class="sw-replica-title">{{ replica.label }}</h2>
                </div>

                <div class="sw-status" role="status" aria-live="polite">
                  <span
                    class="sw-dot"
                    :class="replica.online ? 'sw-dot-ok' : 'sw-dot-warn'"
                  />
                  <span v-if="!replica.online">
                    offline · queued locally ({{ replica.queuedOps }})
                  </span>
                  <span v-else-if="replica.justSynced">
                    back live — synced
                  </span>
                  <span v-else>
                    live · clock t={{ replica.clock.counter }}
                  </span>
                </div>
              </header>

              <div class="sw-partition-row">
                <button
                  type="button"
                  class="sw-btn sw-btn-secondary sw-partition-btn"
                  :aria-pressed="!replica.online"
                  @click="toggleOnline(replica)"
                >
                  <svg
                    width="14"
                    height="14"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.5"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <template v-if="replica.online">
                      <line x1="2" y1="2" x2="22" y2="22" />
                      <path d="M8.5 16.5a5 5 0 0 1 7 0" />
                      <path d="M2 8.82a15 15 0 0 1 4.17-2.65" />
                      <path d="M10.66 5c4.01-.36 8.14.9 11.34 3.76" />
                    </template>
                    <template v-else>
                      <path d="M5 12.55a11 11 0 0 1 14.08 0" />
                      <path d="M8.53 16.11a6 6 0 0 1 6.95 0" />
                      <line x1="12" y1="20" x2="12.01" y2="20" />
                    </template>
                  </svg>
                  <span>
                    {{ replica.online ? "Simulate offline partition" : "Reconnect & merge delta" }}
                  </span>
                </button>
              </div>

              <div class="sw-fields">
                <div class="sw-field">
                  <label :for="`${replica.id}-title`" class="sw-label">title</label>
                  <input
                    :id="`${replica.id}-title`"
                    type="text"
                    class="sw-input"
                    :value="getLiveValue(replica, 'title')"
                    @input="applySet(replica, 'title', ($event.target as HTMLInputElement).value)"
                  />
                </div>

                <div class="sw-field">
                  <label :for="`${replica.id}-status`" class="sw-label">status</label>
                  <select
                    :id="`${replica.id}-status`"
                    class="sw-input"
                    :value="getLiveValue(replica, 'status')"
                    @change="applySet(replica, 'status', ($event.target as HTMLSelectElement).value)"
                  >
                    <option v-for="opt in STATUS_OPTIONS" :key="opt" :value="opt">
                      {{ opt }}
                    </option>
                  </select>
                </div>

                <div class="sw-field">
                  <label :for="`${replica.id}-owner`" class="sw-label">owner</label>
                  <input
                    :id="`${replica.id}-owner`"
                    type="text"
                    class="sw-input"
                    :value="getLiveValue(replica, 'owner')"
                    @input="applySet(replica, 'owner', ($event.target as HTMLInputElement).value)"
                  />
                </div>
              </div>

              <form class="sw-add-row" @submit.prevent="addCustomKey(replica)">
                <label :for="`${replica.id}-new-key`" class="sw-sr-only">New key name</label>
                <input
                  :id="`${replica.id}-new-key`"
                  v-model="replica.draftKey"
                  type="text"
                  class="sw-input sw-input-sm"
                  placeholder="key (e.g. tag)"
                />
                <label :for="`${replica.id}-new-val`" class="sw-sr-only">New key value</label>
                <input
                  :id="`${replica.id}-new-val`"
                  v-model="replica.draftVal"
                  type="text"
                  class="sw-input sw-input-sm"
                  placeholder="value"
                />
                <button type="submit" class="sw-btn sw-btn-secondary sw-btn-compact">
                  Set
                </button>
              </form>

              <div class="sw-registers">
                <div class="sw-registers-head">
                  <span>Local CRDT registers</span>
                  <span class="sw-tabular">c:node</span>
                </div>
                <ul class="sw-reg-list">
                  <li
                    v-for="item in getAllRegisters(replica)"
                    :key="item.key"
                    class="sw-reg-item"
                    :class="{ 'is-tombstone': item.reg.d }"
                  >
                    <span class="sw-reg-key">{{ item.key }}</span>
                    <span class="sw-reg-val">
                      {{ item.reg.d ? "∅ tombstone" : item.reg.v }}
                    </span>
                    <span class="sw-reg-ts sw-tabular">
                      {{ item.reg.t.c }}:{{ item.reg.t.n === "client-a" ? "a" : "b" }}
                    </span>
                    <button
                      v-if="!item.reg.d && !['title', 'status', 'owner'].includes(item.key)"
                      type="button"
                      class="sw-reg-del"
                      :aria-label="`Delete ${item.key} on ${replica.label}`"
                      @click="applyDelete(replica, item.key)"
                    >
                      del
                    </button>
                  </li>
                </ul>
              </div>
            </article>

            <!-- Central Relay Column between A and B -->
            <aside
              v-if="idx === 0"
              class="sw-relay-col"
              style="order: 2"
              aria-label="Syncwell relay protocol stream"
            >
              <div class="sw-relay-head">
                <span class="sw-kicker sw-relay-kicker">SYNCWELL RELAY</span>
                <div class="sw-relay-sv sw-tabular">
                  State vector: {{ relayStateVector }}
                </div>
                <p class="sw-relay-note">
                  Compact version summary sent on reconnect so only missed keys transfer.
                </p>
              </div>

              <div class="sw-relay-log-wrap">
                <div class="sw-relay-log-label">Wire frame log</div>
                <ol class="sw-frame-list" aria-live="polite">
                  <li v-for="frame in frames" :key="frame.id" class="sw-frame-item">
                    <span class="sw-frame-op" :class="`op-${frame.op}`">
                      {{ frame.queued ? "local" : frame.op }}
                    </span>
                    <span class="sw-frame-text">{{ frame.detail }}</span>
                  </li>
                </ol>
              </div>
            </aside>
          </template>
        </div>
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

.sw-hero {
  padding: 48px 0 56px;
  border-bottom: 1px solid var(--sw-border);
}

.sw-hero-head {
  max-width: 780px;
}

.sw-hero-title {
  margin: 0 0 16px;
  font-family: var(--sw-font-serif);
  font-weight: 600;
  font-size: clamp(34px, 4.6vw, 54px);
  line-height: 1.08;
  letter-spacing: -0.015em;
  color: var(--sw-ink);
  text-wrap: balance;
}

.sw-hero-lead {
  margin: 0 0 24px;
  font-family: var(--sw-font-sans);
  font-size: 16.5px;
  line-height: 1.6;
  color: var(--sw-ink-2);
  text-wrap: pretty;
}

.sw-hero-lead strong {
  color: var(--sw-ink);
  font-weight: 600;
}

.sw-hero-actions {
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin-bottom: 36px;
}

.sw-cmd-bar {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  max-width: 100%;
  width: fit-content;
  padding: 6px 8px 6px 14px;
  border: 1px solid var(--sw-border-strong);
  border-radius: 4px;
  background-color: var(--sw-surface);
}

.sw-cmd-prompt {
  font-family: var(--sw-font-mono);
  font-size: 13.5px;
  color: var(--sw-accent);
  user-select: none;
}

.sw-cmd-code {
  font-family: var(--sw-font-mono);
  font-size: 13.5px;
  color: var(--sw-ink);
  overflow-x: auto;
  white-space: nowrap;
}

.sw-cmd-copy {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 30px;
  padding: 4px 10px;
  border: 1px solid var(--sw-border);
  border-radius: 4px;
  background-color: var(--sw-bg);
  color: var(--sw-ink);
  font-family: var(--sw-font-mono);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  flex-shrink: 0;
  transition: transform 0.12s var(--sw-ease);
}

@media (max-width: 767px) {
  .sw-cmd-copy {
    min-height: 44px;
    padding: 8px 12px;
  }
}

.sw-cmd-copy:active {
  transform: scale(0.97);
}

@media (hover: hover) and (pointer: fine) {
  .sw-cmd-copy {
    transition: border-color 0.16s var(--sw-ease),
      color 0.16s var(--sw-ease),
      transform 0.12s var(--sw-ease);
  }
  .sw-cmd-copy:hover {
    border-color: var(--sw-accent);
    color: var(--sw-accent);
  }
}

.sw-cta-pair {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.sw-mono-hint {
  font-family: var(--sw-font-mono);
  font-size: 12px;
}

/* Split-pane Convergence Simulator */
.sw-conv-wrap {
  border: 1px solid var(--sw-border-strong);
  border-radius: 6px;
  background-color: var(--sw-surface);
  overflow: hidden;
}

.sw-conv-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--sw-border);
  background-color: var(--sw-surface-muted);
}

.sw-conv-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  font-family: var(--sw-font-mono);
  font-size: 12.5px;
  color: var(--sw-ink-2);
}

.sw-conv-room strong {
  color: var(--sw-ink);
  font-weight: 600;
}

.sw-sep {
  color: var(--sw-ink-3);
}

.sw-conv-controls {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.sw-btn-compact {
  min-height: 30px;
  padding: 5px 11px;
  font-size: 12.5px;
}

@media (max-width: 767px) {
  .sw-btn-compact {
    min-height: 44px;
    padding: 8px 12px;
  }
}

.sw-gloss-line {
  margin: 0;
  padding: 10px 16px;
  border-bottom: 1px solid var(--sw-border);
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--sw-ink-2);
  background-color: var(--sw-bg);
}

.sw-gloss-line strong {
  color: var(--sw-ink);
  font-weight: 600;
}

.sw-gloss-line code {
  font-family: var(--sw-font-mono);
  font-size: 12.5px;
  color: var(--sw-ink);
}

.sw-split-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 250px minmax(0, 1fr);
}

@media (max-width: 959px) {
  .sw-split-grid {
    grid-template-columns: 1fr;
  }
}

.sw-replica-card {
  padding: 16px;
  background-color: var(--sw-surface);
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.sw-replica-card.is-offline {
  background-color: var(--sw-bg);
}

.sw-replica-head {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: flex-start;
  gap: 8px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--sw-border);
}

.sw-replica-id {
  display: block;
  font-family: var(--sw-font-mono);
  font-size: 11px;
  color: var(--sw-ink-2);
  letter-spacing: 0.04em;
}

.sw-replica-title {
  margin: 2px 0 0;
  font-family: var(--sw-font-serif);
  font-weight: 600;
  font-size: 20px;
  line-height: 1.2;
  color: var(--sw-ink);
}

.sw-partition-row {
  display: flex;
}

.sw-partition-btn {
  width: 100%;
  justify-content: center;
  font-size: 13px;
}

.sw-partition-btn[aria-pressed="true"] {
  border-color: var(--sw-warn);
  background-color: var(--sw-warn-soft);
  color: var(--sw-ink);
}

.sw-fields {
  display: grid;
  gap: 10px;
}

.sw-field {
  display: grid;
  gap: 4px;
}

.sw-label {
  font-family: var(--sw-font-mono);
  font-size: 11.5px;
  font-weight: 500;
  color: var(--sw-ink-2);
}

.sw-input {
  width: 100%;
  min-height: 38px;
  padding: 7px 10px;
  border: 1px solid var(--sw-border-strong);
  border-radius: 4px;
  background-color: var(--sw-bg);
  color: var(--sw-ink);
  font-family: var(--sw-font-sans);
  font-size: 16px;
  line-height: 1.35;
}

.sw-input-sm {
  min-height: 34px;
  padding: 6px 8px;
  font-size: 16px;
}

.sw-add-row {
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: 6px;
  align-items: center;
}

.sw-sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.sw-registers {
  margin-top: auto;
  border: 1px solid var(--sw-border);
  border-radius: 4px;
  background-color: var(--sw-bg);
}

.sw-registers-head {
  display: flex;
  justify-content: space-between;
  padding: 6px 10px;
  border-bottom: 1px solid var(--sw-border);
  font-family: var(--sw-font-mono);
  font-size: 11px;
  color: var(--sw-ink-2);
}

.sw-reg-list {
  list-style: none;
  margin: 0;
  padding: 4px 10px;
}

.sw-reg-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 0;
  border-bottom: 1px solid var(--sw-border);
  font-family: var(--sw-font-mono);
  font-size: 11.5px;
}

.sw-reg-item:last-child {
  border-bottom: none;
}

.sw-reg-item.is-tombstone .sw-reg-val {
  color: var(--sw-ink-3);
  font-style: italic;
}

.sw-reg-key {
  color: var(--sw-accent);
  font-weight: 500;
  flex-shrink: 0;
}

.sw-reg-val {
  color: var(--sw-ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex: 1;
}

.sw-reg-ts {
  color: var(--sw-ink-2);
  flex-shrink: 0;
}

.sw-reg-del {
  border: 1px solid var(--sw-border);
  border-radius: 4px;
  background: transparent;
  color: var(--sw-ink-2);
  font-family: var(--sw-font-mono);
  font-size: 10.5px;
  padding: 2px 6px;
  min-height: 24px;
  cursor: pointer;
}

@media (max-width: 767px) {
  .sw-reg-del {
    min-height: 36px;
    padding: 4px 10px;
  }
}

/* Central Relay Strip */
.sw-relay-col {
  border-left: 1px solid var(--sw-border);
  border-right: 1px solid var(--sw-border);
  background-color: var(--sw-surface-muted);
  padding: 16px 14px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

@media (max-width: 959px) {
  .sw-relay-col {
    border-left: none;
    border-right: none;
    border-top: 1px solid var(--sw-border);
    border-bottom: 1px solid var(--sw-border);
  }
}

.sw-relay-kicker {
  margin-bottom: 4px;
}

.sw-relay-sv {
  font-family: var(--sw-font-mono);
  font-size: 12px;
  font-weight: 600;
  color: var(--sw-ink);
}

.sw-relay-note {
  margin: 6px 0 0;
  font-size: 12px;
  line-height: 1.45;
  color: var(--sw-ink-2);
}

.sw-relay-log-label {
  font-family: var(--sw-font-mono);
  font-size: 11px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.08em;
  color: var(--sw-ink-2);
  margin-bottom: 8px;
}

.sw-frame-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.sw-frame-item {
  display: grid;
  grid-template-columns: 54px minmax(0, 1fr);
  gap: 6px;
  align-items: baseline;
  padding: 5px 7px;
  border: 1px solid var(--sw-border);
  border-radius: 4px;
  background-color: var(--sw-surface);
  font-family: var(--sw-font-mono);
  font-size: 11px;
  line-height: 1.35;
}

.sw-frame-op {
  font-weight: 600;
  text-transform: uppercase;
  color: var(--sw-ink-2);
}

.sw-frame-op.op-set {
  color: var(--sw-accent);
}

.sw-frame-op.op-delta {
  color: var(--sw-ok);
}

.sw-frame-op.op-del {
  color: var(--sw-err);
}

.sw-frame-text {
  color: var(--sw-ink);
  word-break: break-word;
}
</style>
