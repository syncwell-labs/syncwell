<script setup lang="ts">
import { withBase } from "vitepress";
</script>

<template>
  <footer class="sw-colophon" aria-label="Site colophon and navigation">
    <div class="sw-container">
      <div class="sw-colophon-grid">
        <div class="sw-colophon-brand">
          <div class="sw-colophon-mark">
            <img :src="withBase('/logo.svg')" alt="" width="24" height="24" />
            <span class="sw-colophon-name">Syncwell</span>
          </div>
          <p class="sw-colophon-desc">
            Self-hostable real-time collaboration engine in a single Go binary.
          </p>
        </div>

        <div class="sw-colophon-cols">
          <div class="sw-colophon-col">
            <h3 class="sw-colophon-heading">Documentation</h3>
            <ul>
              <li><a :href="withBase('/guide/getting-started')">Getting started</a></li>
              <li><a :href="withBase('/guide/concepts')">Core concepts</a></li>
              <li><a :href="withBase('/reference/protocol')">Wire protocol</a></li>
            </ul>
          </div>

          <div class="sw-colophon-col">
            <h3 class="sw-colophon-heading">SDKs</h3>
            <ul>
              <li><a :href="withBase('/guide/sdk')">JavaScript SDK</a></li>
              <li><a :href="withBase('/guide/react')">React integration</a></li>
              <li><a :href="withBase('/guide/python')">Python client</a></li>
            </ul>
          </div>

          <div class="sw-colophon-col">
            <h3 class="sw-colophon-heading">Self-Hosting</h3>
            <ul>
              <li><a :href="withBase('/self-hosting/quickstart')">Quickstart</a></li>
              <li><a :href="withBase('/self-hosting/configuration')">Configuration</a></li>
              <li><a :href="withBase('/self-hosting/operations')">Operations</a></li>
            </ul>
          </div>

          <div class="sw-colophon-col">
            <h3 class="sw-colophon-heading">GitHub</h3>
            <ul>
              <li>
                <a
                  href="https://github.com/syncwell-labs/syncwell"
                  target="_blank"
                  rel="noopener"
                >
                  Repository
                </a>
              </li>
              <li><a :href="withBase('/project/roadmap')">Roadmap</a></li>
              <li><a :href="withBase('/project/governance')">Governance</a></li>
            </ul>
          </div>
        </div>
      </div>

      <div class="sw-colophon-rule">
        <span>Released under the MIT License.</span>
        <span class="sw-tabular">Copyright © 2026 Syncwell contributors</span>
      </div>
    </div>
  </footer>
</template>

<style scoped>
.sw-container {
  max-width: 1200px;
  margin: 0 auto;
  padding: 0 24px;
}

.sw-colophon {
  padding: 40px 0 32px;
  background-color: var(--sw-bg);
  color: var(--sw-ink);
}

.sw-colophon-grid {
  display: grid;
  grid-template-columns: minmax(220px, 280px) minmax(0, 1fr);
  gap: 32px 48px;
  padding-bottom: 28px;
  border-bottom: 1px solid var(--sw-border);
}

@media (max-width: 839px) {
  .sw-colophon-grid {
    grid-template-columns: 1fr;
  }
}

.sw-colophon-mark {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 10px;
}

.sw-colophon-name {
  font-family: var(--sw-font-serif);
  font-weight: 600;
  font-size: 19px;
  letter-spacing: -0.012em;
  color: var(--sw-ink);
}

.sw-colophon-desc {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.55;
  color: var(--sw-ink-2);
  text-wrap: pretty;
}

.sw-colophon-cols {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 24px;
}

@media (max-width: 639px) {
  .sw-colophon-cols {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

.sw-colophon-heading {
  margin: 0 0 10px;
  font-family: var(--sw-font-mono);
  font-size: 11px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.1em;
  color: var(--sw-ink-2);
}

.sw-colophon-col ul {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.sw-colophon-col a {
  display: inline-flex;
  align-items: center;
  min-height: 24px;
  font-size: 13.5px;
  color: var(--sw-ink);
  text-decoration: none;
}

@media (max-width: 767px) {
  .sw-colophon-col a {
    min-height: 36px;
  }
}

@media (hover: hover) and (pointer: fine) {
  .sw-colophon-col a {
    transition: color 0.16s var(--sw-ease);
  }
  .sw-colophon-col a:hover {
    color: var(--sw-accent);
  }
}

.sw-colophon-rule {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 8px 24px;
  padding-top: 18px;
  font-family: var(--sw-font-mono);
  font-size: 12px;
  color: var(--sw-ink-2);
}
</style>
