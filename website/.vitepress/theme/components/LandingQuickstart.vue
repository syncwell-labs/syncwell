<script setup lang="ts">
import { onBeforeUnmount, ref } from "vue";

interface RuntimeTab {
  id: string;
  label: string;
  filename: string;
  note: string;
  code: string;
}

const TABS: RuntimeTab[] = [
  {
    id: "go",
    label: "Go Binary",
    filename: "terminal",
    note: "Loopback binds without credentials so you can open multi-tab demos immediately.",
    code: `# 1. Start the single-binary server (Go 1.26+)
go run ./cmd/syncwell -addr 127.0.0.1:8080

# 2. Open two browser tabs to test live sync
#    http://localhost:8080/               structured state & presence
#    http://localhost:8080/playground.html offline/online convergence
#    http://localhost:8080/kanban.html     collaborative board
#    http://localhost:8080/sequence.html   collaborative text & cursors`,
  },
  {
    id: "react",
    label: "JavaScript / React",
    filename: "Workspace.tsx",
    note: "SSR-safe React 18+ hooks and drop-in multiplayer components over the same LWWMap & CRDTArray engine.",
    code: `import {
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
    <SyncwellProvider url="ws://localhost:8080/ws" room="my-room">
      <LiveCursors />
      <header>
        <input value={title} onChange={(e) => setTitle(e.target.value)} />
        <LiveAvatars limit={5} size={32} />
      </header>
      <button onClick={() => taskList.push({ text: "Ship sync" })}>+ Add</button>
    </SyncwellProvider>
  );
}`,
  },
  {
    id: "python",
    label: "Python",
    filename: "worker.py",
    note: "Dependency-free Python 3.10+ standard-library client sharing the exact same LWW merge rule.",
    code: `from syncwell_client import Syncwell

sw = Syncwell("ws://localhost:8080/ws", "my-room", client_id="py-worker")
sw.on("change", lambda live: print("state:", live))
sw.connect()
assert sw.wait_ready(5)

sw.set("title", "Hello from Python")
sw.presence({"cursor": {"index": 4}})
print(sw.live())
sw.close()`,
  },
  {
    id: "docker",
    label: "Docker",
    filename: "shell",
    note: "Multi-stage distroless, non-root ~10 MB container image with persistent data volume and room token.",
    code: `# Build local image (or use docker-compose.yml for full self-host stack)
make docker VERSION=0.5.0

SECRET=$(openssl rand -hex 32)
ADMIN=$(openssl rand -hex 32)

docker run --rm -p 8080:8080 \\
  -e SYNCWELL_SECRET=$SECRET \\
  -e SYNCWELL_ADMIN_TOKEN=$ADMIN \\
  -v syncwell_data:/data \\
  syncwell -data /data

# Mint a signed 24h room token for authenticated clients:
docker run --rm -e SYNCWELL_SECRET=$SECRET syncwell -mint demo`,
  },
];

const activeIndex = ref(0);
const copiedId = ref<string | null>(null);
let copyTimer: ReturnType<typeof setTimeout> | null = null;

function selectTab(index: number) {
  activeIndex.value = index;
}

function onTabKeydown(event: KeyboardEvent, index: number) {
  let next = index;
  if (event.key === "ArrowRight") {
    next = (index + 1) % TABS.length;
  } else if (event.key === "ArrowLeft") {
    next = (index - 1 + TABS.length) % TABS.length;
  } else if (event.key === "Home") {
    next = 0;
  } else if (event.key === "End") {
    next = TABS.length - 1;
  } else {
    return;
  }
  event.preventDefault();
  activeIndex.value = next;
  const el = document.getElementById(`qs-tab-${TABS[next].id}`);
  el?.focus();
}

async function copyTab(tab: RuntimeTab) {
  try {
    await navigator.clipboard.writeText(tab.code);
    copiedId.value = tab.id;
    if (copyTimer) clearTimeout(copyTimer);
    copyTimer = setTimeout(() => {
      copiedId.value = null;
    }, 2000);
  } catch {
    copiedId.value = null;
  }
}

onBeforeUnmount(() => {
  if (copyTimer) clearTimeout(copyTimer);
});
</script>

<template>
  <section id="quickstart" class="sw-section" aria-labelledby="sw-quickstart-heading">
    <div class="sw-container">
      <div class="sw-section-head">
        <div>
          <p class="sw-kicker">FIVE-MINUTE QUICKSTART</p>
          <h2 id="sw-quickstart-heading" class="sw-section-title">
            From zero to live multiplayer
          </h2>
        </div>
        <p class="sw-section-sub">
          Run the Go server locally with zero config, or drop the typed client into React,
          vanilla JS, Python, or Docker.
        </p>
      </div>

      <div class="sw-qs-box">
        <div class="sw-qs-bar">
          <div class="sw-tablist" role="tablist" aria-label="Runtime quickstart examples">
            <button
              v-for="(tab, idx) in TABS"
              :id="`qs-tab-${tab.id}`"
              :key="tab.id"
              type="button"
              role="tab"
              class="sw-tab"
              :aria-selected="activeIndex === idx"
              :aria-controls="`qs-panel-${tab.id}`"
              :tabindex="activeIndex === idx ? 0 : -1"
              @click="selectTab(idx)"
              @keydown="onTabKeydown($event, idx)"
            >
              {{ tab.label }}
            </button>
          </div>

          <button
            type="button"
            class="sw-qs-copy"
            :aria-label="
              copiedId === TABS[activeIndex].id
                ? `Copied ${TABS[activeIndex].label} snippet`
                : `Copy ${TABS[activeIndex].label} snippet`
            "
            @click="copyTab(TABS[activeIndex])"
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
              <rect
                v-if="copiedId !== TABS[activeIndex].id"
                x="9"
                y="9"
                width="13"
                height="13"
                rx="2"
              />
              <path
                v-if="copiedId !== TABS[activeIndex].id"
                d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"
              />
              <polyline v-else points="20 6 9 17 4 12" />
            </svg>
            <span class="sw-tabular">
              {{ copiedId === TABS[activeIndex].id ? "Copied" : "Copy" }}
            </span>
          </button>
        </div>

        <Transition name="sw-tab-fade" mode="out-in">
          <div
            :id="`qs-panel-${TABS[activeIndex].id}`"
            :key="TABS[activeIndex].id"
            role="tabpanel"
            :aria-labelledby="`qs-tab-${TABS[activeIndex].id}`"
            tabindex="0"
            class="sw-qs-panel"
          >
            <div class="sw-qs-meta">
              <span class="sw-qs-file">{{ TABS[activeIndex].filename }}</span>
              <span class="sw-qs-note">{{ TABS[activeIndex].note }}</span>
            </div>
            <pre class="sw-qs-pre"><code>{{ TABS[activeIndex].code }}</code></pre>
          </div>
        </Transition>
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

.sw-qs-box {
  border: 1px solid var(--sw-border-strong);
  border-radius: 6px;
  background-color: var(--sw-surface);
  overflow: hidden;
}

.sw-qs-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 0 12px 0 0;
  border-bottom: 1px solid var(--sw-border);
  background-color: var(--sw-surface-muted);
}

.sw-tablist {
  display: flex;
  flex-wrap: wrap;
  align-items: stretch;
}

.sw-tab {
  position: relative;
  min-height: 44px;
  padding: 10px 16px;
  border: none;
  border-right: 1px solid var(--sw-border);
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--sw-ink-2);
  font-family: var(--sw-font-sans);
  font-size: 13.5px;
  font-weight: 500;
  cursor: pointer;
  transition: transform 0.12s var(--sw-ease);
}

.sw-tab[aria-selected="true"] {
  background-color: var(--sw-surface);
  color: var(--sw-ink);
  font-weight: 600;
  border-bottom-color: var(--sw-accent);
}

.sw-tab:active {
  transform: scale(0.97);
}

@media (hover: hover) and (pointer: fine) {
  .sw-tab {
    transition: color 0.16s var(--sw-ease),
      background-color 0.16s var(--sw-ease),
      transform 0.12s var(--sw-ease);
  }
  .sw-tab:hover:not([aria-selected="true"]) {
    color: var(--sw-ink);
    background-color: var(--sw-bg);
  }
}

.sw-qs-copy {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 32px;
  padding: 5px 11px;
  margin: 4px 0;
  border: 1px solid var(--sw-border-strong);
  border-radius: 4px;
  background-color: var(--sw-surface);
  color: var(--sw-ink);
  font-family: var(--sw-font-mono);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: transform 0.12s var(--sw-ease);
}

@media (max-width: 767px) {
  .sw-qs-copy {
    min-height: 44px;
    padding: 8px 12px;
  }
}

.sw-qs-copy:active {
  transform: scale(0.97);
}

@media (hover: hover) and (pointer: fine) {
  .sw-qs-copy {
    transition: border-color 0.16s var(--sw-ease),
      color 0.16s var(--sw-ease),
      transform 0.12s var(--sw-ease);
  }
  .sw-qs-copy:hover {
    border-color: var(--sw-accent);
    color: var(--sw-accent);
  }
}

.sw-qs-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px 16px;
  padding: 10px 16px;
  border-bottom: 1px solid var(--sw-border);
  background-color: var(--sw-bg);
}

.sw-qs-file {
  font-family: var(--sw-font-mono);
  font-size: 12px;
  font-weight: 600;
  color: var(--sw-accent);
}

.sw-qs-note {
  font-size: 13px;
  color: var(--sw-ink-2);
}

.sw-qs-pre {
  margin: 0;
  padding: 18px 20px;
  overflow-x: auto;
  background-color: var(--sw-surface);
  color: var(--sw-ink);
  font-family: var(--sw-font-mono);
  font-size: 13.5px;
  line-height: 1.65;
  tab-size: 2;
}

.sw-tab-fade-enter-active,
.sw-tab-fade-leave-active {
  transition: opacity 0.16s var(--sw-ease), transform 0.16s var(--sw-ease);
}

.sw-tab-fade-enter-from {
  opacity: 0;
  transform: translateY(4px);
}

.sw-tab-fade-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}
</style>
