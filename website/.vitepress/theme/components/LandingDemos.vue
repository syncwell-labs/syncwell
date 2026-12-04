<script setup lang="ts">
import { withBase } from "vitepress";

interface DemoItem {
  kicker: string;
  title: string;
  description: string;
  href: string;
  pathLabel: string;
}

const DEMOS: DemoItem[] = [
  {
    kicker: "CONVERGENCE",
    title: "Offline & Online Playground",
    description:
      "Side-by-side rooms with simulated network partitions, live Lamport clock inspection, and deterministic delta merge.",
    href: "https://syncwell-demo.onrender.com/playground.html",
    pathLabel: "/playground.html",
  },
  {
    kicker: "ORDERED LISTS",
    title: "Collaborative Kanban",
    description:
      "Drag-and-drop cards powered by CRDTArray fractional indexing so concurrent moves never duplicate or collide.",
    href: "https://syncwell-demo.onrender.com/kanban.html",
    pathLabel: "/kanban.html",
  },
  {
    kicker: "TEXT & CURSORS",
    title: "Shared Document",
    description:
      "Character-level SequenceText editing with live People here selections, cursors, and per-user undo/redo.",
    href: "https://syncwell-demo.onrender.com/sequence.html",
    pathLabel: "/sequence.html",
  },
];
</script>

<template>
  <section class="sw-section" aria-labelledby="sw-demos-heading">
    <div class="sw-container">
      <div class="sw-section-head">
        <div>
          <p class="sw-kicker">LIVE DEMOS &amp; DEVTOOLS</p>
          <h2 id="sw-demos-heading" class="sw-section-title">
            Zero-build browser demos
          </h2>
        </div>
        <p class="sw-section-sub">
          Every bundled demo runs as dependency-free static HTML and ES modules directly
          off <code>/sdk/syncwell.js</code> — no bundler required.
        </p>
      </div>

      <div class="sw-demos-grid">
        <a
          v-for="demo in DEMOS"
          :key="demo.pathLabel"
          :href="demo.href"
          target="_blank"
          rel="noopener"
          class="sw-demo-card"
        >
          <span class="sw-demo-kicker">{{ demo.kicker }}</span>
          <h3 class="sw-demo-title">{{ demo.title }}</h3>
          <p class="sw-demo-desc">{{ demo.description }}</p>
          <span class="sw-demo-foot">
            <code class="sw-demo-path">{{ demo.pathLabel }}</code>
            <span class="sw-demo-arrow" aria-hidden="true">→</span>
          </span>
        </a>
      </div>

      <div class="sw-devtools-callout">
        <div class="sw-devtools-copy">
          <span class="sw-devtools-kicker">CRDT DEVTOOLS OVERLAY</span>
          <p class="sw-devtools-text">
            Press <kbd class="sw-kbd">Ctrl+Shift+S</kbd> in any app using
            <code>syncwell-client/devtools</code> to inspect live registers, Lamport
            clocks, tombstones, and the incoming wire stream in-browser.
          </p>
        </div>
        <a class="sw-btn sw-btn-secondary" :href="withBase('/guide/devtools')">
          DevTools guide
        </a>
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

.sw-section-sub code {
  font-family: var(--sw-font-mono);
  font-size: 13px;
  color: var(--sw-ink);
}

.sw-demos-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  border: 1px solid var(--sw-border-strong);
  border-radius: 6px;
  background-color: var(--sw-surface);
  overflow: hidden;
  margin-bottom: 20px;
}

@media (max-width: 959px) {
  .sw-demos-grid {
    grid-template-columns: 1fr;
  }
}

.sw-demo-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 22px;
  border-right: 1px solid var(--sw-border);
  text-decoration: none;
  color: inherit;
  min-height: 44px;
}

.sw-demo-card:last-child {
  border-right: none;
}

@media (max-width: 959px) {
  .sw-demo-card {
    border-right: none;
    border-bottom: 1px solid var(--sw-border);
  }
  .sw-demo-card:last-child {
    border-bottom: none;
  }
}

.sw-demo-kicker {
  font-family: var(--sw-font-mono);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.12em;
  color: var(--sw-accent);
}

.sw-demo-title {
  margin: 0;
  font-family: var(--sw-font-serif);
  font-weight: 600;
  font-size: 20px;
  line-height: 1.2;
  color: var(--sw-ink);
}

.sw-demo-desc {
  margin: 0;
  font-size: 14px;
  line-height: 1.55;
  color: var(--sw-ink-2);
  text-wrap: pretty;
}

.sw-demo-foot {
  margin-top: auto;
  padding-top: 10px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  border-top: 1px solid var(--sw-border);
}

.sw-demo-path {
  font-family: var(--sw-font-mono);
  font-size: 12.5px;
  color: var(--sw-ink);
}

.sw-demo-arrow {
  font-family: var(--sw-font-mono);
  font-size: 14px;
  color: var(--sw-ink-2);
  transition: transform 0.12s var(--sw-ease);
}

@media (hover: hover) and (pointer: fine) {
  .sw-demo-card {
    transition: background-color 0.16s var(--sw-ease);
  }
  .sw-demo-card:hover {
    background-color: var(--sw-bg);
  }
  .sw-demo-card:hover .sw-demo-title {
    color: var(--sw-accent);
  }
  .sw-demo-card:hover .sw-demo-arrow {
    color: var(--sw-accent);
    transform: translateX(3px);
  }
}

.sw-devtools-callout {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 20px;
  border: 1px solid var(--sw-border-strong);
  border-radius: 6px;
  background-color: var(--sw-surface);
}

.sw-devtools-copy {
  max-width: 72ch;
}

.sw-devtools-kicker {
  display: block;
  margin-bottom: 4px;
  font-family: var(--sw-font-mono);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.12em;
  color: var(--sw-ink-2);
}

.sw-devtools-text {
  margin: 0;
  font-size: 14.5px;
  line-height: 1.5;
  color: var(--sw-ink);
}

.sw-devtools-text code {
  font-family: var(--sw-font-mono);
  font-size: 13px;
  color: var(--sw-accent);
}

.sw-kbd {
  display: inline-block;
  padding: 1px 6px;
  border: 1px solid var(--sw-border-strong);
  border-radius: 4px;
  background-color: var(--sw-bg);
  font-family: var(--sw-font-mono);
  font-size: 12px;
  color: var(--sw-ink);
}
</style>
