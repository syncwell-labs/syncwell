const isTest = new URLSearchParams(location.search).has("test");
let Syncwell = window.__SYNCWELL_FACTORY__;
if (!Syncwell) {
  ({ Syncwell } = await import("/sdk/syncwell.js"));
}

const COLUMNS = [
  { id: "todo", label: "To Do" },
  { id: "doing", label: "Doing" },
  { id: "done", label: "Done" },
];
const PREFIX = "card:";
const clientIdKey = "syncwell-kanban-client-id";
const fallbackId = () => `kanban-${Math.floor(Math.random() * 1e9).toString(36)}`;
const protocolId = localStorage.getItem(clientIdKey) || (crypto.randomUUID?.() ?? fallbackId());
localStorage.setItem(clientIdKey, protocolId);

const roomId = SyncwellDemo.room("kanban");
if (!isTest) {
  SyncwellDemo.welcome();
  SyncwellDemo.share(roomId);
}
SyncwellDemo.nav();

const statusEl = document.getElementById("status");
const peersEl = document.getElementById("peers");
const boardEl = document.getElementById("board");
const shareBtn = document.getElementById("share-btn");
const st = SyncwellDemo.status(statusEl);

const myHue = SyncwellDemo.hueOf(protocolId);
const peers = new Map();

const token = new URLSearchParams(location.search).get("token") || undefined;
const sw = new Syncwell(`${location.protocol === "https:" ? "wss:" : "ws:"}//${location.host}/ws`, roomId, {
  clientId: protocolId,
  persist: true,
  token,
});

// --- ordering helper: monotonic-ish key so new cards land at the bottom ---
let lastOrd = 0;
function nextOrd() {
  const t = Date.now();
  lastOrd = t > lastOrd ? t : lastOrd + 1;
  return lastOrd;
}

// --- rendering ---------------------------------------------------------
function cards() {
  const live = sw.live();
  return Object.keys(live)
    .filter((k) => k.startsWith(PREFIX))
    .map((k) => ({ id: k.slice(PREFIX.length), ...live[k] }))
    .sort((a, b) => (a.ord || 0) - (b.ord || 0));
}

function render() {
  // Preserve focus and in-progress typing across the full re-render.
  const active = document.activeElement;
  let restore = null;
  if (active && boardEl.contains(active)) {
    if (active.tagName === "INPUT" && active.closest(".col")) {
      restore = {
        col: active.closest(".col").dataset.col,
        value: active.value,
        selStart: active.selectionStart,
        selEnd: active.selectionEnd,
      };
    } else if (active.classList?.contains("card") && active.dataset.id) {
      restore = { id: active.dataset.id };
    }
  }

  const all = cards();
  const sampleWrap = document.getElementById("sample-cards-wrap");
  if (sampleWrap) {
    sampleWrap.hidden = isTest || all.length > 0;
  }
  boardEl.innerHTML = "";
  for (const col of COLUMNS) {
    const colEl = document.createElement("div");
    colEl.className = "col";
    colEl.dataset.col = col.id;
    const header = document.createElement("h2");
    header.textContent = col.label;
    colEl.appendChild(header);

    for (const c of all.filter((x) => x.col === col.id)) {
      const card = document.createElement("div");
      card.className = "card";
      card.draggable = true;
      card.dataset.id = c.id;
      card.tabIndex = 0;
      card.setAttribute("role", "group");
      card.setAttribute("aria-label", `${c.text}. In ${col.label}. Press arrow keys to move, delete to remove.`);
      const row = document.createElement("div");
      row.className = "card-row";
      const text = document.createElement("span");
      text.className = "card-text";
      text.textContent = c.text;
      const del = document.createElement("button");
      del.className = "del";
      del.type = "button";
      del.title = "Delete card";
      del.setAttribute("aria-label", `Delete card ${c.text}`);
      del.textContent = "×";
      del.onclick = () => sw.delete(PREFIX + c.id);
      // Touch-friendly move control (HTML5 drag-and-drop does not fire on touch).
      const move = document.createElement("select");
      move.className = "move";
      move.setAttribute("aria-label", `Move card ${c.text} to column`);
      for (const dest of COLUMNS) {
        const opt = document.createElement("option");
        opt.value = dest.id;
        opt.textContent = dest.id === c.col ? "→ here" : `→ ${dest.label}`;
        opt.selected = dest.id === c.col;
        move.appendChild(opt);
      }
      move.onchange = () => {
        if (move.value === c.col) return;
        sw.set(PREFIX + c.id, { ...c, col: move.value, ord: nextOrd() });
      };
      row.append(text, move, del);
      card.appendChild(row);
      card.addEventListener("dragstart", (e) => e.dataTransfer.setData("text/plain", c.id));
      card.addEventListener("keydown", (e) => {
        if (e.key === "Delete" || e.key === "Backspace") {
          e.preventDefault();
          sw.delete(PREFIX + c.id);
          return;
        }
        const index = COLUMNS.findIndex((x) => x.id === c.col);
        if (e.key === "ArrowLeft" && index > 0) {
          e.preventDefault();
          sw.set(PREFIX + c.id, { ...c, col: COLUMNS[index - 1].id, ord: nextOrd() });
        }
        if (e.key === "ArrowRight" && index < COLUMNS.length - 1) {
          e.preventDefault();
          sw.set(PREFIX + c.id, { ...c, col: COLUMNS[index + 1].id, ord: nextOrd() });
        }
      });
      colEl.appendChild(card);
    }

    const add = document.createElement("div");
    add.className = "add";
    const input = document.createElement("input");
    input.type = "text";
    input.placeholder = "Add a card…";
    input.setAttribute("aria-label", `New card in ${col.label}`);
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = "Add";
    const commit = () => {
      const text = input.value.trim();
      if (!text) return;
      sw.set(PREFIX + crypto.randomUUID().slice(0, 8), { text, col: col.id, ord: nextOrd() });
      input.value = "";
    };
    button.onclick = commit;
    add.append(input, button);
    input.addEventListener("keydown", (e) => e.key === "Enter" && commit());
    colEl.appendChild(add);

    colEl.addEventListener("dragover", (e) => { e.preventDefault(); colEl.classList.add("drag-over"); });
    colEl.addEventListener("dragleave", () => colEl.classList.remove("drag-over"));
    colEl.addEventListener("drop", (e) => {
      e.preventDefault();
      colEl.classList.remove("drag-over");
      const id = e.dataTransfer.getData("text/plain");
      const cur = sw.get(PREFIX + id);
      if (cur && cur.col !== col.id) {
        sw.set(PREFIX + id, { ...cur, col: col.id, ord: nextOrd() });
      }
    });

    boardEl.appendChild(colEl);
  }

  if (restore?.col) {
    const col = boardEl.querySelector(`.col[data-col="${CSS.escape(restore.col)}"]`);
    const input = col?.querySelector("input");
    if (input) {
      input.focus();
      input.value = restore.value;
      try {
        input.setSelectionRange(restore.selStart, restore.selEnd);
      } catch {
        /* selection unsupported on input types without a selection */
      }
    }
  } else if (restore?.id) {
    const card = boardEl.querySelector(`.card[data-id="${CSS.escape(restore.id)}"]`);
    card?.focus();
  }
}

function renderPeers() {
  peersEl.innerHTML = "";
  if (peers.size === 0) {
    const empty = document.createElement("span");
    empty.className = "peers-empty";
    empty.textContent = "You're alone — click Share to invite someone";
    peersEl.appendChild(empty);
    if (!isTest) shareBtn.classList.add("solo");
    return;
  }
  if (!isTest) shareBtn.classList.remove("solo");
  for (const [clientId, hue] of peers) {
    const a = document.createElement("span");
    a.className = "peer";
    a.style.setProperty("--peer-color", `hsl(${hue} 70% 55%)`);
    a.textContent = SyncwellDemo.peerName(clientId, protocolId);
    peersEl.appendChild(a);
  }
}

function seedSampleCards() {
  const samples = [
    { text: "Review state-vector delta spec", col: "todo" },
    { text: "Benchmark monotonic sequence CRDT", col: "doing" },
    { text: "Deploy edge replication cluster", col: "done" },
  ];
  for (const s of samples) {
    const id = Math.random().toString(36).slice(2, 10);
    sw.set(PREFIX + id, { id, text: s.text, col: s.col, ord: nextOrd() });
  }
}

let hasCheckedSeed = false;
function maybeSeed() {
  if (isTest || hasCheckedSeed) return;
  hasCheckedSeed = true;
  if (cards().length === 0) {
    seedSampleCards();
  }
}

const loadSamplesBtn = document.getElementById("load-samples-btn");
if (loadSamplesBtn) {
  loadSamplesBtn.onclick = () => seedSampleCards();
}

// --- wiring ------------------------------------------------------------
sw.on("open", () => {
  st.live();
  sw.presence({ hue: myHue });
  renderPeers();
  maybeSeed();
});
sw.on("close", () => st.offline());
sw.on("change", render);
sw.on("presence", ({ clientId, data }) => {
  if (data?.hue != null) {
    peers.set(clientId, data.hue);
    renderPeers();
  }
});
sw.on("leave", ({ clientId }) => { peers.delete(clientId); renderPeers(); });
sw.on("error", (err) => st.error(err));

async function waitFor(check, timeout = 3000) {
  const start = performance.now();
  while (performance.now() - start < timeout) {
    if (check()) return;
    await new Promise(requestAnimationFrame);
  }
  throw new Error("timed out waiting for test condition");
}

async function runE2E() {
  const addInput = () => boardEl.querySelector(".col[data-col='todo'] .add input");
  const addButton = () => boardEl.querySelector(".col[data-col='todo'] .add button");
  const firstCard = () => boardEl.querySelector(".col[data-col='todo'] .card");
  const movedCard = () => boardEl.querySelector(".col[data-col='doing'] .card");

  await waitFor(() => addInput() && addButton());

  const input = addInput();
  input.value = "Browser E2E";
  input.dispatchEvent(new Event("input", { bubbles: true }));
  addButton().click();

  await waitFor(() => firstCard());
  const card = firstCard();
  card.focus();
  card.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));

  await waitFor(() => movedCard());
  movedCard().focus();
  movedCard().dispatchEvent(new KeyboardEvent("keydown", { key: "Delete", bubbles: true }));

  await waitFor(() => !boardEl.querySelector(".card"));
  const overflowOk = document.documentElement.scrollWidth <= window.innerWidth + 1;
  if (!overflowOk) throw new Error("layout overflow");
  document.body.dataset.e2e = "pass";
  statusEl.textContent = "browser e2e passed";
  statusEl.className = "live";
}

render();
renderPeers();
sw.connect();
if (isTest) {
  runE2E().catch((err) => {
    document.body.dataset.e2e = "fail";
    statusEl.textContent = `browser e2e failed: ${err.message}`;
    statusEl.className = "";
    console.error(err);
  });
}
