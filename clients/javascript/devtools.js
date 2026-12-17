// Visual CRDT DevTools: Lightweight browser inspector overlay for Syncwell.
//
// Shows live document state, Lamport clocks, tombstones, real-time op stream,
// and connected peers/awareness cursors.
//
// Usage:
//   import { mountDevTools } from "syncwell-client/devtools";
//   const devtools = mountDevTools(sw, { awareness });
//   // unmount when done:
//   devtools.unmount();

export function mountDevTools(syncwell, options = {}) {
  if (typeof document === "undefined") {
    return { unmount() {}, open() {}, close() {} };
  }

  const awareness = options.awareness || null;
  const position = options.position || "bottom-right";

  // Create host container with Shadow DOM isolation when available
  const host = document.createElement("div");
  host.id = "syncwell-devtools";
  host.style.cssText = `
    position: fixed;
    z-index: 999999;
    font-family: ui-sans-serif, system-ui, "Segoe UI", Helvetica, Arial, sans-serif;
    font-size: 12px;
    line-height: 1.4;
    color: #ece5d5;
    ${position.includes("bottom") ? "bottom: 16px;" : "top: 16px;"}
    ${position.includes("right") ? "right: 16px;" : "left: 16px;"}
  `;
  const mountRoot = typeof host.attachShadow === "function" ? host.attachShadow({ mode: "open" }) : host;

  const styleEl = document.createElement("style");
  styleEl.textContent = `
    * { box-sizing: border-box; }
    button {
      touch-action: manipulation;
      transition: border-color 0.16s cubic-bezier(0.23, 1, 0.32, 1),
        color 0.16s cubic-bezier(0.23, 1, 0.32, 1),
        background-color 0.16s cubic-bezier(0.23, 1, 0.32, 1),
        transform 0.12s cubic-bezier(0.23, 1, 0.32, 1);
    }
    button:active { transform: scale(0.97); }
    button:focus-visible { outline: 2px solid #d9825e; outline-offset: 2px; }
    @media (hover: hover) and (pointer: fine) {
      .sw-dt-btn:hover { border-color: #d9825e !important; color: #d9825e !important; }
    }
    @media (pointer: coarse) {
      .sw-dt-btn, .sw-dt-tab { min-height: 44px !important; }
    }
    @media (prefers-reduced-motion: reduce) {
      button { transition: none !important; }
    }
  `;
  mountRoot.appendChild(styleEl);

  const setAttr = (el, k, v) => {
    if (typeof el.setAttribute === "function") el.setAttribute(k, v);
  };

  // Toggle button (Editorial ink & paper trigger)
  const pill = document.createElement("button");
  pill.type = "button";
  pill.className = "sw-dt-btn";
  setAttr(pill, "aria-label", "Open Syncwell CRDT inspector");
  pill.textContent = "Syncwell CRDT";
  pill.style.cssText = `
    background: #17140f;
    color: #ece5d5;
    border: 1px solid rgba(236, 229, 213, 0.22);
    padding: 6px 12px;
    min-height: 32px;
    border-radius: 4px;
    cursor: pointer;
    font-family: ui-monospace, "SF Mono", Menlo, Consolas, monospace;
    font-size: 12px;
    font-weight: 600;
    display: flex;
    align-items: center;
    gap: 6px;
  `;

  // Main panel (responsive mobile-safe width & height)
  const panel = document.createElement("div");
  setAttr(panel, "role", "region");
  setAttr(panel, "aria-label", "Syncwell CRDT inspector");
  panel.style.cssText = `
    display: none;
    width: min(440px, calc(100vw - 32px));
    height: min(520px, calc(100dvh - 88px));
    background: #17140f;
    border: 1px solid rgba(236, 229, 213, 0.18);
    border-radius: 6px;
    flex-direction: column;
    overflow: hidden;
    margin-bottom: 8px;
  `;

  // Header
  const header = document.createElement("div");
  header.style.cssText = `
    background: #201c15;
    padding: 8px 12px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    border-bottom: 1px solid rgba(236, 229, 213, 0.15);
  `;
  header.innerHTML = `
    <div style="font-family: Georgia, serif; font-weight: 600; color: #ece5d5; letter-spacing: -0.01em;">
      Syncwell CRDT Inspector
    </div>
    <button id="sw-dt-close" class="sw-dt-btn" type="button" aria-label="Close CRDT inspector" style="background: transparent; border: 1px solid rgba(236, 229, 213, 0.18); border-radius: 4px; color: #a09684; cursor: pointer; font-size: 15px; min-width: 28px; min-height: 28px; line-height: 1;">&times;</button>
  `;

  // Navigation tabs
  const tabs = document.createElement("div");
  tabs.style.cssText = `
    display: flex;
    background: #201c15;
    border-bottom: 1px solid rgba(236, 229, 213, 0.15);
  `;
  const tabNames = ["State", "Clocks", "Op Stream", "Peers"];
  let activeTab = "State";

  const renderTabs = () => {
    tabs.innerHTML = "";
    for (const name of tabNames) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "sw-dt-tab";
      btn.textContent = name;
      const isActive = activeTab === name;
      btn.style.cssText = `
        flex: 1;
        min-height: 32px;
        padding: 6px 8px;
        background: ${isActive ? "#17140f" : "transparent"};
        color: ${isActive ? "#d9825e" : "#a09684"};
        border: none;
        border-bottom: 2px solid ${isActive ? "#d9825e" : "transparent"};
        cursor: pointer;
        font-weight: 600;
        font-size: 11px;
      `;
      btn.onclick = () => {
        activeTab = name;
        renderTabs();
        updateView();
      };
      tabs.appendChild(btn);
    }
  };

  // Content body
  const body = document.createElement("div");
  body.style.cssText = `
    flex: 1;
    overflow-y: auto;
    padding: 12px;
    background: #17140f;
  `;

  panel.appendChild(header);
  panel.appendChild(tabs);
  panel.appendChild(body);

  mountRoot.appendChild(panel);
  mountRoot.appendChild(pill);
  (options.container || document.body).appendChild(host);

  // Toggle visibility
  let isOpen = false;
  const toggle = (open = !isOpen) => {
    isOpen = open;
    panel.style.display = isOpen ? "flex" : "none";
    pill.style.display = isOpen ? "none" : "flex";
    if (isOpen) updateView();
  };

  pill.onclick = () => toggle(true);
  header.querySelector("#sw-dt-close").onclick = () => toggle(false);

  // Keyboard shortcut Ctrl+Shift+S / Cmd+Shift+S
  const keyHandler = (e) => {
    if ((e.ctrlKey || e.metaKey) && e.shiftKey && (e.key === "s" || e.key === "S")) {
      e.preventDefault();
      toggle();
    }
  };
  window.addEventListener("keydown", keyHandler);

  // Op history stream
  const opHistory = [];
  const recordOp = (direction, op) => {
    opHistory.unshift({
      time: new Date().toLocaleTimeString(),
      direction,
      op,
    });
    if (opHistory.length > 50) opHistory.pop();
    if (isOpen && activeTab === "Op Stream") updateView();
  };

  const updateView = () => {
    if (!isOpen) return;

    if (activeTab === "State") {
      const live = syncwell.live ? syncwell.live() : {};
      const snap = syncwell.doc?.snapshot ? syncwell.doc.snapshot() : {};
      body.innerHTML = `
        <div style="margin-bottom: 10px; color: #a09684; font-size: 11px; font-family: ui-monospace, Menlo, Consolas, monospace;">
          Room: <b style="color: #ece5d5;">${escapeHtml(syncwell.room)}</b> | Client ID: <b style="color: #ece5d5;">${escapeHtml(syncwell.clientId)}</b>
        </div>
        <div style="font-weight: 600; color: #d9825e; margin-bottom: 4px;">Live State (${Object.keys(live).length} keys)</div>
        <pre style="background: #201c15; border: 1px solid rgba(236, 229, 213, 0.14); padding: 8px; border-radius: 4px; overflow: auto; color: #ece5d5; font-family: ui-monospace, Menlo, Consolas, monospace;">${escapeHtml(JSON.stringify(live, null, 2))}</pre>
        <div style="font-weight: 600; color: #a09684; margin: 8px 0 4px;">All Registers Snapshot (${Object.keys(snap).length} entries)</div>
        <pre style="background: #201c15; border: 1px solid rgba(236, 229, 213, 0.14); padding: 8px; border-radius: 4px; overflow: auto; font-size: 10px; color: #a09684; font-family: ui-monospace, Menlo, Consolas, monospace;">${escapeHtml(JSON.stringify(snap, null, 2))}</pre>
      `;
    } else if (activeTab === "Clocks") {
      const snap = syncwell.doc?.snapshot ? syncwell.doc.snapshot() : {};
      let tombstones = 0;
      for (const reg of Object.values(snap)) {
        if (reg.d || reg.deleted) tombstones++;
      }
      body.innerHTML = `
        <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-bottom: 12px; font-variant-numeric: tabular-nums;">
          <div style="background: #201c15; border: 1px solid rgba(236, 229, 213, 0.14); padding: 10px; border-radius: 4px;">
            <div style="color: #a09684; font-size: 10px;">Lamport Clock Counter</div>
            <div style="font-size: 20px; font-weight: bold; color: #d9825e;">${escapeHtml(String(syncwell.clock?.counter ?? "N/A"))}</div>
          </div>
          <div style="background: #201c15; border: 1px solid rgba(236, 229, 213, 0.14); padding: 10px; border-radius: 4px;">
            <div style="color: #a09684; font-size: 10px;">Epoch</div>
            <div style="font-size: 20px; font-weight: bold; color: #d3a556;">${escapeHtml(String(syncwell.epoch ?? 1))}</div>
          </div>
          <div style="background: #201c15; border: 1px solid rgba(236, 229, 213, 0.14); padding: 10px; border-radius: 4px;">
            <div style="color: #a09684; font-size: 10px;">Active Registers</div>
            <div style="font-size: 20px; font-weight: bold; color: #7fb88a;">${Object.keys(snap).length - tombstones}</div>
          </div>
          <div style="background: #201c15; border: 1px solid rgba(236, 229, 213, 0.14); padding: 10px; border-radius: 4px;">
            <div style="color: #a09684; font-size: 10px;">Tombstones (GC pending)</div>
            <div style="font-size: 20px; font-weight: bold; color: #d97b7b;">${tombstones}</div>
          </div>
        </div>
        <div style="background: #201c15; border: 1px solid rgba(236, 229, 213, 0.14); padding: 8px; border-radius: 4px; color: #a09684; font-size: 11px;">
          <b style="color: #ece5d5;">Causal Ordering Rules:</b><br/>
          1. Higher logical counter wins.<br/>
          2. Ties broken lexicographically by Node ID.<br/>
          3. Tombstone deletes deterministically win on identical timestamp.<br/>
          4. Content tie-break ensures byte-identical convergence.
        </div>
      `;
    } else if (activeTab === "Op Stream") {
      if (opHistory.length === 0) {
        body.innerHTML = `<div style="color: #a09684; text-align: center; padding: 20px;">No operations recorded yet.</div>`;
      } else {
        body.innerHTML = `
          <div style="display: flex; flex-direction: column; gap: 6px;">
            ${opHistory
              .map(
                (item) => `
                <div style="background: #201c15; border: 1px solid rgba(236, 229, 213, 0.14); padding: 6px 8px; border-radius: 4px; font-size: 11px; border-left: 3px solid ${item.direction === "IN" ? "#7fb88a" : "#d9825e"};">
                  <div style="display: flex; justify-content: space-between; color: #a09684; margin-bottom: 2px; font-variant-numeric: tabular-nums;">
                    <span style="font-weight: 600; color: ${item.direction === "IN" ? "#7fb88a" : "#d9825e"};">${item.direction}</span>
                    <span>${item.time}</span>
                  </div>
                  <pre style="margin: 0; overflow: auto; color: #ece5d5; font-size: 10px; font-family: ui-monospace, Menlo, Consolas, monospace;">${escapeHtml(JSON.stringify(item.op))}</pre>
                </div>
              `
              )
              .join("")}
          </div>
        `;
      }
    } else if (activeTab === "Peers") {
      const states = awareness ? awareness.getStates() : [];
      body.innerHTML = `
        <div style="font-weight: 600; color: #d9825e; margin-bottom: 8px; font-variant-numeric: tabular-nums;">Connected Peers (${states.length})</div>
        <div style="display: flex; flex-direction: column; gap: 6px;">
          ${states
            .map(
              (peer) => `
              <div style="background: #201c15; border: 1px solid rgba(236, 229, 213, 0.14); padding: 8px; border-radius: 4px; display: flex; align-items: center; justify-content: space-between;">
                <div style="display: flex; align-items: center; gap: 8px;">
                  <span style="width: 10px; height: 10px; border-radius: 2px; background: ${sanitizeColor(peer.color)};"></span>
                  <div>
                    <div style="font-weight: 600; color: #ece5d5;">${escapeHtml(peer.user?.name || peer.clientId || "")} ${peer.self ? '<span style="color: #d9825e; font-size: 10px;">(You)</span>' : ""}</div>
                    <div style="color: #a09684; font-size: 10px;">ID: ${escapeHtml(peer.clientId)}</div>
                  </div>
                </div>
                <div style="color: #a09684; font-size: 11px; font-variant-numeric: tabular-nums;">
                  ${peer.cursor ? `Cursor: ${escapeHtml(peer.cursor.index)}` : "Idle"}
                </div>
              </div>
            `
            )
            .join("")}
        </div>
      `;
    }
  };

  renderTabs();

  // Attach Syncwell listeners to update reactive state
  const changeHandler = () => {
    recordOp("STATE", { type: "change" });
    updateView();
  };
  const presenceHandler = (e) => {
    recordOp("IN", { type: "presence", ...e });
    updateView();
  };

  syncwell.on("change", changeHandler);
  syncwell.on("presence", presenceHandler);
  if (awareness) {
    awareness.on("update", updateView);
  }

  return {
    open() {
      toggle(true);
    },
    close() {
      toggle(false);
    },
    unmount() {
      window.removeEventListener("keydown", keyHandler);
      syncwell.off("change", changeHandler);
      syncwell.off("presence", presenceHandler);
      if (awareness) awareness.off("update", updateView);
      if (host.parentNode) host.parentNode.removeChild(host);
    },
  };
}

export function escapeHtml(str) {
  if (typeof str !== "string") str = String(str ?? "");
  return str
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

export function sanitizeColor(color) {
  if (typeof color !== "string") return "#38bdf8";
  color = color.trim();
  if (/^#([0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/.test(color)) {
    return color;
  }
  if (/^rgba?\(\s*\d{1,3}\s*,\s*\d{1,3}\s*,\s*\d{1,3}\s*(?:,\s*(?:0|1|0?\.\d+)\s*)?\)$/i.test(color)) {
    return color;
  }
  if (/^hsla?\(\s*\d{1,3}\s*,\s*\d{1,3}%\s*,\s*\d{1,3}%\s*(?:,\s*(?:0|1|0?\.\d+)\s*)?\)$/i.test(color)) {
    return color;
  }
  return "#38bdf8";
}
