import { Syncwell } from "/sdk/syncwell.js";
import { SequenceText } from "/sdk/text.js";
import { Awareness } from "/sdk/awareness.js";

const statusEl = document.getElementById("status");
const docEl = document.getElementById("doc");
const caretsEl = document.getElementById("carets");
const peersEl = document.getElementById("peers");
const previewEl = document.getElementById("preview");
const nameEl = document.getElementById("name");
const undoEl = document.getElementById("undo");
const redoEl = document.getElementById("redo");
const boldEl = document.getElementById("bold");
const shareBtn = document.getElementById("share-btn");
const st = SyncwellDemo.status(statusEl);

const room = SyncwellDemo.room("text");
SyncwellDemo.welcome();
SyncwellDemo.share(room);
SyncwellDemo.nav();

const clientIdKey = "syncwell-text-client-id";
const fallbackId = () => `text-${Math.floor(Math.random() * 1e9).toString(36)}`;
const clientId = localStorage.getItem(clientIdKey) || (crypto.randomUUID?.() ?? fallbackId());
localStorage.setItem(clientIdKey, clientId);

const nameKey = "syncwell-text-name";
const myName = nameEl.value = localStorage.getItem(nameKey) || `Guest ${clientId.slice(-4)}`;
nameEl.addEventListener("input", () => {
  localStorage.setItem(nameKey, nameEl.value || "Guest");
  awareness.setUser({ id: clientId, name: nameEl.value || "Guest" });
});

const token = new URLSearchParams(location.search).get("token") || undefined;
const sw = new Syncwell(`${location.protocol === "https:" ? "wss:" : "ws:"}//${location.host}/ws`, room, {
  clientId,
  persist: true,
  token,
  storageKey: `syncwell:text:${room}:${clientId}`,
});
const text = new SequenceText(sw, { prefix: "text:" });
const awareness = new Awareness(sw, {
  user: { id: clientId, name: myName },
  start: false,
});

const canvas = document.createElement("canvas");
const ctx = canvas.getContext("2d");
let lastSelection = { index: 0, selectionEnd: 0 };
let awarenessFrame = 0;
let syncing = false;

function peers() {
  return awareness.getStates().filter((peer) => !peer.self);
}

function renderPreview() {
  previewEl.innerHTML = "";
  for (const id of text.visibleIds()) {
    const node = text.doc.nodes.get(id);
    if (!node) continue;
    let el = document.createTextNode(node.text);
    if (node.marks?.bold) {
      el = document.createElement("strong");
      el.textContent = node.text;
    } else if (node.marks?.italic) {
      el = document.createElement("em");
      el.textContent = node.text;
    }
    previewEl.appendChild(el);
  }
}

function renderPeers() {
  peersEl.innerHTML = "";
  if (peers().length === 0) {
    const empty = document.createElement("span");
    empty.className = "peers-empty";
    empty.textContent = "You're alone — click Share to invite someone";
    peersEl.appendChild(empty);
    shareBtn.classList.add("solo");
    return;
  }
  shareBtn.classList.remove("solo");
  for (const peer of peers()) {
    const chip = document.createElement("span");
    chip.className = "peer";
    chip.style.setProperty("--peer-color", peer.color || "var(--accent)");
    const name = peer.user?.name || SyncwellDemo.peerName(peer.clientId, clientId);
    const cursor = peer.cursor;
    chip.textContent = `${name}${cursor ? ` · ${cursor.index}` : ""}`;
    peersEl.appendChild(chip);
  }
}

function caretMetrics(index) {
  const style = getComputedStyle(docEl);
  ctx.font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
  const value = docEl.value.slice(0, Math.max(0, Math.min(index, docEl.value.length)));
  const lines = value.split("\n");
  const lineHeight = parseFloat(style.lineHeight) || parseFloat(style.fontSize) * 1.65;
  return {
    x: ctx.measureText(lines[lines.length - 1]).width + parseFloat(style.paddingLeft) - docEl.scrollLeft,
    y: (lines.length - 1) * lineHeight + parseFloat(style.paddingTop) - docEl.scrollTop,
    height: lineHeight,
  };
}

function renderCarets() {
  caretsEl.innerHTML = "";
  for (const peer of peers()) {
    const cursor = peer.cursor;
    if (!cursor) continue;
    const { x, y, height } = caretMetrics(cursor.index);
    if (x < -10 || y < -20 || y > docEl.clientHeight + 10) continue;
    const caret = document.createElement("div");
    caret.className = "caret";
    caret.style.left = `${x}px`;
    caret.style.top = `${y}px`;
    caret.style.height = `${height}px`;
    caret.style.background = peer.color || "var(--accent)";
    const label = document.createElement("span");
    label.className = "label";
    label.style.background = peer.color || "var(--accent)";
    label.textContent = peer.user?.name || SyncwellDemo.peerName(peer.clientId, clientId);
    caret.appendChild(label);
    caretsEl.appendChild(caret);
  }
}

function renderSelection() {
  const start = docEl.selectionStart ?? 0;
  const end = docEl.selectionEnd ?? start;
  lastSelection = { index: start, selectionEnd: end };
  if (awarenessFrame) return;
  awarenessFrame = requestAnimationFrame(() => {
    awarenessFrame = 0;
    awareness.setCursor(lastSelection);
  });
}

function render() {
  if (document.activeElement !== docEl) docEl.value = text.text();
  renderPreview();
  renderCarets();
  undoEl.disabled = !sw.canUndo();
  redoEl.disabled = !sw.canRedo();
}

function syncFromText(next) {
  const cur = text.text();
  if (next === cur) return;
  let prefix = 0;
  while (prefix < cur.length && prefix < next.length && cur[prefix] === next[prefix]) prefix++;
  let suffix = 0;
  while (
    suffix < cur.length - prefix &&
    suffix < next.length - prefix &&
    cur[cur.length - 1 - suffix] === next[next.length - 1 - suffix]
  ) suffix++;
  const remove = cur.length - prefix - suffix;
  const insert = next.slice(prefix, next.length - suffix);
  syncing = true;
  try {
    text.replaceRange(prefix, remove, insert);
  } finally {
    syncing = false;
  }
}

docEl.addEventListener("input", () => {
  if (!syncing) syncFromText(docEl.value);
  renderSelection();
  renderCarets();
});
for (const event of ["keyup", "click", "select", "focus"]) {
  docEl.addEventListener(event, renderSelection);
}
docEl.addEventListener("scroll", renderCarets);

document.addEventListener("keydown", (event) => {
  const mod = event.metaKey || event.ctrlKey;
  if (!mod) return;
  if (event.key.toLowerCase() === "z") {
    event.preventDefault();
    if (event.shiftKey) sw.redo();
    else sw.undo();
    render();
  } else if (event.key.toLowerCase() === "y") {
    event.preventDefault();
    sw.redo();
    render();
  }
});

undoEl.addEventListener("click", () => {
  sw.undo();
  render();
});
redoEl.addEventListener("click", () => {
  sw.redo();
  render();
});
boldEl.addEventListener("click", () => {
  const start = docEl.selectionStart ?? 0;
  const end = docEl.selectionEnd ?? start;
  if (end <= start) return;
  const first = text.doc.nodes.get(text.visibleIds()[start]);
  const makeBold = !first?.marks?.bold;
  text.markRange(start, end - start, makeBold ? { bold: true } : undefined);
  render();
});

sw.on("open", () => {
  st.live();
  awareness.start();
  renderSelection();
});
sw.on("close", () => st.offline());
sw.on("error", (err) => st.error(err));
sw.on("history", render);

text.on("change", render);
awareness.on("update", () => {
  renderPeers();
  renderCarets();
});
awareness.on("remove", () => {
  renderPeers();
  renderCarets();
});

renderPeers();
render();
sw.connect().ready?.then(render);
