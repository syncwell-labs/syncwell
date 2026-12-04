import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { defineConfig } from "vitepress";

const rawBase = process.env.DOCS_BASE || "/";
const base = rawBase.endsWith("/") ? rawBase : `${rawBase}/`;
const origin = (process.env.DOCS_ORIGIN || "https://syncwell-labs.github.io").replace(/\/+$/, "");
const repo = "https://github.com/syncwell-labs/syncwell";

export default defineConfig({
  lang: "en-US",
  title: "Syncwell",
  titleTemplate: ":title · Syncwell",
  description:
    "Self-hostable real-time collaboration: conflict-free shared state, collaborative text, presence, offline sync, and a single Go binary.",
  base,
  sitemap: { hostname: `${origin}${base}` },
  srcExclude: ["README.md"],
  cleanUrls: true,
  lastUpdated: true,
  head: [
    ["link", { rel: "icon", href: `${base}logo.svg` }],
    ["link", { rel: "preconnect", href: "https://fonts.googleapis.com" }],
    ["link", { rel: "preconnect", href: "https://fonts.gstatic.com", crossorigin: "" }],
    [
      "link",
      {
        rel: "stylesheet",
        href: "https://fonts.googleapis.com/css2?family=IBM+Plex+Sans:wght@400;500;600&family=JetBrains+Mono:wght@400;500;600&family=Newsreader:ital,opsz,wght@0,6..72,500;0,6..72,600;1,6..72,400;1,6..72,500&display=swap",
      },
    ],
    ["meta", { name: "theme-color", content: "#f2eee6" }],
    ["meta", { property: "og:type", content: "website" }],
  ],
  transformHead({ pageData }) {
    const cleanPath = pageData.relativePath
      .replace(/(^|\/)index\.md$/, "$1")
      .replace(/\.md$/, "");
    const canonical = `${origin}${base}${cleanPath}`;
    const title = pageData.title ? `${pageData.title} · Syncwell` : "Syncwell";
    const description =
      pageData.description ||
      (typeof pageData.frontmatter?.description === "string" && pageData.frontmatter.description) ||
      "Self-hostable real-time collaboration engine in a single Go binary.";
    return [
      ["link", { rel: "canonical", href: canonical }],
      ["meta", { property: "og:title", content: title }],
      ["meta", { property: "og:description", content: description }],
      ["meta", { property: "og:url", content: canonical }],
    ];
  },
  buildEnd(siteConfig) {
    const robots = `User-agent: *\nAllow: /\n\nSitemap: ${origin}${base}sitemap.xml\n`;
    writeFileSync(join(siteConfig.outDir, "robots.txt"), robots, "utf8");
  },
  themeConfig: {
    logo: "/logo.svg",
    siteTitle: "Syncwell",
    nav: [
      { text: "Docs", link: "/guide/getting-started" },
      { text: "Playground", link: "/#convergence" },
      { text: "Architecture", link: "/#architecture" },
      { text: "GitHub", link: repo },
    ],
    sidebar: {
      "/guide/": [
        {
          text: "Guide",
          items: [
            { text: "Getting started", link: "/guide/getting-started" },
            { text: "Core concepts", link: "/guide/concepts" },
            { text: "JavaScript SDK", link: "/guide/sdk" },
            { text: "Text and awareness", link: "/guide/text-and-awareness" },
            { text: "Persistence and offline", link: "/guide/persistence" },
            { text: "Framework recipes", link: "/guide/recipes" },
            { text: "React integration", link: "/guide/react" },
            { text: "Collaborative lists", link: "/guide/array" },
            { text: "CRDT DevTools", link: "/guide/devtools" },
            { text: "Python client", link: "/guide/python" },
          ],
        },
      ],
      "/self-hosting/": [
        {
          text: "Self-hosting",
          items: [
            { text: "Quickstart", link: "/self-hosting/quickstart" },
            { text: "Configuration", link: "/self-hosting/configuration" },
            { text: "Operations", link: "/self-hosting/operations" },
            { text: "Security", link: "/self-hosting/security" },
            { text: "Clustering", link: "/self-hosting/clustering" },
            { text: "Kubernetes & Helm", link: "/self-hosting/helm" },
            { text: "Database sync (PostgreSQL)", link: "/self-hosting/database-sync" },
          ],
        },
      ],
      "/reference/": [
        {
          text: "Reference",
          items: [
            { text: "Wire protocol", link: "/reference/protocol" },
            { text: "Compatibility policy", link: "/reference/compatibility" },
            { text: "Admin and webhooks", link: "/reference/admin-and-webhooks" },
          ],
        },
      ],
      "/project/": [
        {
          text: "Project",
          items: [
            { text: "Roadmap", link: "/project/roadmap" },
            { text: "Governance", link: "/project/governance" },
            { text: "Contributing", link: "/project/contributing" },
            { text: "Launch runbook", link: "/project/launch" },
          ],
        },
      ],
    },
    search: {
      provider: "local",
      options: {
        translations: {
          button: {
            // visible text and accessible name are identical (WCAG 2.5.3);
            // the CSS keycap cluster is hidden in custom.css because its
            // kbd text was not part of the accessible name (axe 4.4.13).
            buttonText: "Search (Ctrl+K)",
            buttonAriaLabel: "Search (Ctrl+K)",
          },
        },
      },
    },
    editLink: {
      pattern: `${repo}/edit/main/website/:path`,
      text: "Edit this page",
    },
    footer: {
      message: "Released under the MIT License.",
      copyright: "Copyright © 2026 Syncwell contributors",
    },
    outline: { level: [2, 3] },
  },
});
