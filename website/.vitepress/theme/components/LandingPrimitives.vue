<script setup lang="ts">
import { withBase } from "vitepress";

interface PrimitiveSpec {
  id: string;
  symbol: string;
  title: string;
  gloss: string;
  snippet: string;
  href: string;
  linkLabel: string;
}

const PRIMITIVES: PrimitiveSpec[] = [
  {
    id: "lwwmap",
    symbol: "LWWMap",
    title: "Conflict-free key–value state",
    gloss:
      "A last-write-wins map (a CRDT — conflict-free replicated data type) where every key stores a value and logical clock, so concurrent edits converge identically on every client.",
    snippet: `sw.set("title", "Q4 Spec")
sw.undo() // grouped, preserves remote writes`,
    href: "/guide/concepts",
    linkLabel: "Core concepts",
  },
  {
    id: "sequencetext",
    symbol: "SequenceText",
    title: "Character-level collaborative text",
    gloss:
      "Ordered character sequence backed by unique element IDs and tombstones (hidden deletion markers) for cursor-safe editing, marks, and per-user undo/redo.",
    snippet: `const text = new SequenceText(sw)
text.insertAt(0, "Hello, multiplayer")`,
    href: "/guide/text-and-awareness",
    linkLabel: "Text and awareness",
  },
  {
    id: "crdtarray",
    symbol: "CRDTArray",
    title: "Fractional-indexed ordered lists",
    gloss:
      "Conflict-free ordered collection where concurrent inserts, deletions, and drag-and-drop move() calls never duplicate items or clobber array indices.",
    snippet: `const list = new CRDTArray(sw, { prefix: "tasks:" })
list.move(2, 0) // atomic re-order`,
    href: "/guide/array",
    linkLabel: "Collaborative lists",
  },
  {
    id: "awareness",
    symbol: "Awareness",
    title: "Ephemeral presence & cursors",
    gloss:
      "In-memory presence relay for People here avatars, live cursors, and text selections with automatic heartbeats and stale-peer pruning — never persisted to disk.",
    snippet: `const peers = new Awareness(sw, { user: { name: "Ada" } })
peers.setSelection(12, 18)`,
    href: "/guide/react",
    linkLabel: "Presence & React UI",
  },
];
</script>

<template>
  <section class="sw-section" aria-labelledby="sw-primitives-heading">
    <div class="sw-container">
      <div class="sw-section-head">
        <div>
          <p class="sw-kicker">CORE PRIMITIVES</p>
          <h2 id="sw-primitives-heading" class="sw-section-title">
            Four building blocks, one wire protocol
          </h2>
        </div>
        <p class="sw-section-sub">
          Every primitive runs locally first, syncs over a single WebSocket room, and
          reconciles deterministically on reconnect.
        </p>
      </div>

      <div class="sw-spec-grid">
        <article
          v-for="(item, idx) in PRIMITIVES"
          :key="item.id"
          class="sw-spec-cell"
        >
          <div class="sw-spec-top">
            <span class="sw-spec-num sw-tabular">0{{ idx + 1 }}</span>
            <code class="sw-spec-symbol">{{ item.symbol }}</code>
          </div>
          <h3 class="sw-spec-title">{{ item.title }}</h3>
          <p class="sw-spec-gloss">{{ item.gloss }}</p>
          <pre class="sw-spec-code"><code>{{ item.snippet }}</code></pre>
          <a class="sw-spec-link" :href="withBase(item.href)">
            <span>{{ item.linkLabel }}</span>
            <span class="sw-spec-arrow" aria-hidden="true">→</span>
          </a>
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

.sw-spec-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  border: 1px solid var(--sw-border-strong);
  border-radius: 6px;
  background-color: var(--sw-surface);
}

@media (max-width: 767px) {
  .sw-spec-grid {
    grid-template-columns: 1fr;
  }
}

.sw-spec-cell {
  position: relative;
  padding: 24px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  border-right: 1px solid var(--sw-border);
  border-bottom: 1px solid var(--sw-border);
}

.sw-spec-cell::after {
  content: "";
  position: absolute;
  inset: -1px;
  pointer-events: none;
  border: 1px solid var(--sw-accent);
  border-radius: inherit;
  opacity: 0;
  transition: opacity 150ms cubic-bezier(0.23, 1, 0.32, 1);
  z-index: 2;
}

.sw-spec-cell:nth-child(1) {
  border-top-left-radius: 5px;
}

.sw-spec-cell:nth-child(2) {
  border-top-right-radius: 5px;
}

.sw-spec-cell:nth-child(3) {
  border-bottom-left-radius: 5px;
}

.sw-spec-cell:nth-child(4) {
  border-bottom-right-radius: 5px;
}

.sw-spec-cell:nth-child(2n) {
  border-right: none;
}

.sw-spec-cell:nth-child(n + 3) {
  border-bottom: none;
}

@media (max-width: 767px) {
  .sw-spec-cell {
    border-right: none;
    border-bottom: 1px solid var(--sw-border);
    border-radius: 0;
  }
  .sw-spec-cell:first-child {
    border-top-left-radius: 5px;
    border-top-right-radius: 5px;
  }
  .sw-spec-cell:last-child {
    border-bottom: none;
    border-bottom-left-radius: 5px;
    border-bottom-right-radius: 5px;
  }
}

.sw-spec-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.sw-spec-num {
  font-family: var(--sw-font-mono);
  font-size: 12px;
  color: var(--sw-ink-2);
}

.sw-spec-symbol {
  font-family: var(--sw-font-mono);
  font-size: 13px;
  font-weight: 600;
  color: var(--sw-accent);
  background-color: var(--sw-accent-soft);
  padding: 2px 8px;
  border-radius: 4px;
}

.sw-spec-title {
  margin: 0;
  font-family: var(--sw-font-serif);
  font-weight: 600;
  font-size: 21px;
  line-height: 1.2;
  letter-spacing: -0.008em;
  color: var(--sw-ink);
  text-wrap: balance;
}

.sw-spec-gloss {
  margin: 0;
  font-size: 14.5px;
  line-height: 1.55;
  color: var(--sw-ink-2);
  text-wrap: pretty;
}

.sw-spec-code {
  margin: auto 0 0;
  padding: 10px 12px;
  border: 1px solid var(--sw-border);
  border-radius: 4px;
  background-color: var(--sw-bg);
  color: var(--sw-ink);
  font-family: var(--sw-font-mono);
  font-size: 12.5px;
  line-height: 1.5;
  overflow-x: auto;
}

.sw-spec-link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  width: fit-content;
  min-height: 28px;
  font-family: var(--sw-font-serif);
  font-size: 15px;
  font-weight: 500;
  color: var(--sw-ink);
  text-decoration: underline;
  text-underline-offset: 3px;
  text-decoration-color: var(--sw-border-strong);
}

@media (max-width: 767px) {
  .sw-spec-link {
    min-height: 44px;
  }
}

.sw-spec-arrow {
  display: inline-block;
  transition: transform 150ms cubic-bezier(0.23, 1, 0.32, 1);
}

.sw-spec-cell:focus-within::after {
  opacity: 1;
}

.sw-spec-cell:focus-within .sw-spec-arrow {
  transform: translateX(3px);
}

@media (hover: hover) and (pointer: fine) {
  .sw-spec-cell:hover::after {
    opacity: 1;
  }
  .sw-spec-cell:hover .sw-spec-arrow {
    transform: translateX(3px);
  }
  .sw-spec-link {
    transition: color 0.16s var(--sw-ease),
      text-decoration-color 0.16s var(--sw-ease);
  }
  .sw-spec-link:hover {
    color: var(--sw-accent);
    text-decoration-color: var(--sw-accent);
  }
}

@media (prefers-reduced-motion: reduce) {
  .sw-spec-cell::after,
  .sw-spec-arrow {
    transition: none;
  }
}
</style>
