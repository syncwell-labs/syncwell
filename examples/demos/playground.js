import { Syncwell } from "/sdk/syncwell.js";
import { SequenceText } from "/sdk/text.js";

// Choose a unique room per playground session so users get an isolated sandbox
const urlParams = new URLSearchParams(location.search);
let room = urlParams.get("room");
if (!room) {
  room = "playground-" + Math.floor(Math.random() * 1e8).toString(36);
  const nextUrl = new URL(location.href);
  nextUrl.searchParams.set("room", room);
  history.replaceState(null, "", nextUrl.toString());
}
SyncwellDemo.nav();

const wsProtocol = location.protocol === "https:" ? "wss:" : "ws:";
const serverUrl = `${wsProtocol}//${location.host}/ws`;

// Memory storage to keep client A and B independent within the same tab
class LocalMemoryStorage {
  constructor() { this.items = new Map(); }
  getItem(k) { return this.items.get(k) ?? null; }
  setItem(k, v) { this.items.set(k, String(v)); }
  removeItem(k) { this.items.delete(k); }
  clear() { this.items.clear(); }
}

const token = SyncwellDemo.consumeToken();
const clientA = new Syncwell(serverUrl, room, {
  clientId: "client-a",
  storage: new LocalMemoryStorage(),
  delta: true,
  token,
});

const clientB = new Syncwell(serverUrl, room, {
  clientId: "client-b",
  storage: new LocalMemoryStorage(),
  delta: true,
  token,
});

const textA = new SequenceText(clientA, { prefix: "text:" });
const textB = new SequenceText(clientB, { prefix: "text:" });

window.clientA = clientA;
window.clientB = clientB;
window.textA = textA;
window.textB = textB;

let isConnectedA = false;
let isConnectedB = false;

// DOM elements
const badgeConvergence = document.getElementById("convergenceBadge");

// Client A elements
const cardA = document.getElementById("cardA");
const statusBadgeA = document.getElementById("statusBadgeA");
const btnToggleA = document.getElementById("btnToggleA");
const clockA = document.getElementById("clockA");
const epochA = document.getElementById("epochA");
const dirtyA = document.getElementById("dirtyA");
const titleA = document.getElementById("titleA");
const statusA = document.getElementById("statusA");
const notesA = document.getElementById("notesA");
const debugA = document.getElementById("debugA");

// Client B elements
const cardB = document.getElementById("cardB");
const statusBadgeB = document.getElementById("statusBadgeB");
const btnToggleB = document.getElementById("btnToggleB");
const clockB = document.getElementById("clockB");
const epochB = document.getElementById("epochB");
const dirtyB = document.getElementById("dirtyB");
const titleB = document.getElementById("titleB");
const statusB = document.getElementById("statusB");
const notesB = document.getElementById("notesB");
const debugB = document.getElementById("debugB");

const taskCheckA = [
  document.getElementById("taskCheckA1"),
  document.getElementById("taskCheckA2"),
  document.getElementById("taskCheckA3"),
];
const taskCheckB = [
  document.getElementById("taskCheckB1"),
  document.getElementById("taskCheckB2"),
  document.getElementById("taskCheckB3"),
];

function updateStatusUI() {
  // Status Client A
  if (isConnectedA) {
    cardA.classList.remove("is-offline");
    statusBadgeA.textContent = "● Online";
    statusBadgeA.className = "client-status-pill online";
    btnToggleA.textContent = "Go Offline";
    btnToggleA.className = "btn ghost";
  } else {
    cardA.classList.add("is-offline");
    statusBadgeA.textContent = "○ Offline — queuing local ops";
    statusBadgeA.className = "client-status-pill offline";
    btnToggleA.textContent = "Reconnect & Sync";
    btnToggleA.className = "btn primary";
  }

  // Status Client B
  if (isConnectedB) {
    cardB.classList.remove("is-offline");
    statusBadgeB.textContent = "● Online";
    statusBadgeB.className = "client-status-pill online";
    btnToggleB.textContent = "Go Offline";
    btnToggleB.className = "btn ghost";
  } else {
    cardB.classList.add("is-offline");
    statusBadgeB.textContent = "○ Offline — queuing local ops";
    statusBadgeB.className = "client-status-pill offline";
    btnToggleB.textContent = "Reconnect & Sync";
    btnToggleB.className = "btn primary";
  }

  // Metrics
  clockA.textContent = `C=${clientA.clock.counter}`;
  epochA.textContent = clientA.epoch;
  dirtyA.textContent = clientA._dirty ? clientA._dirty.size : 0;

  clockB.textContent = `C=${clientB.clock.counter}`;
  epochB.textContent = clientB.epoch;
  dirtyB.textContent = clientB._dirty ? clientB._dirty.size : 0;

  // Check Convergence
  const liveA = clientA.live();
  const liveB = clientB.live();
  const keysA = Object.keys(liveA).sort();
  const keysB = Object.keys(liveB).sort();
  const sameKeys = keysA.length === keysB.length && keysA.every((k, i) => k === keysB[i]);
  const sameValues = sameKeys && keysA.every((k) => JSON.stringify(liveA[k]) === JSON.stringify(liveB[k]));
  const txtA = textA.text();
  const txtB = textB.text();
  const dirtyCountA = clientA._dirty ? clientA._dirty.size : 0;
  const dirtyCountB = clientB._dirty ? clientB._dirty.size : 0;

  const isConverged = sameValues && txtA === txtB && dirtyCountA === 0 && dirtyCountB === 0;
  if (isConverged) {
    badgeConvergence.className = "convergence-badge synced";
    badgeConvergence.innerHTML = '<span>●</span> <span id="convergenceText">Replicas Converged</span>';
  } else {
    badgeConvergence.className = "convergence-badge diverged";
    badgeConvergence.innerHTML = '<span>▲</span> <span id="convergenceText">Diverged (Sync Pending)</span>';
  }

  debugA.textContent = JSON.stringify(clientA.doc.snapshot(), null, 2);
  debugB.textContent = JSON.stringify(clientB.doc.snapshot(), null, 2);
}

function syncInputsFromCRDT(client, titleEl, statusEl, taskChecks, textCRDT, notesEl) {
  if (document.activeElement !== titleEl) {
    titleEl.value = client.get("title") ?? "";
  }
  if (document.activeElement !== statusEl) {
    statusEl.value = client.get("status") ?? "planning";
  }
  for (let i = 0; i < taskChecks.length; i++) {
    const val = client.get(`task:${i}`);
    taskChecks[i].checked = Boolean(val);
    taskChecks[i].parentElement.classList.toggle("completed", Boolean(val));
  }
  if (document.activeElement !== notesEl) {
    notesEl.value = textCRDT.text();
  }
}

function onAChange() {
  syncInputsFromCRDT(clientA, titleA, statusA, taskCheckA, textA, notesA);
  updateStatusUI();
}

function onBChange() {
  syncInputsFromCRDT(clientB, titleB, statusB, taskCheckB, textB, notesB);
  updateStatusUI();
}

function seedInitialStateIfEmpty() {
  if (!clientA.get("title") && textA.length === 0) {
    clientA.set("title", "Q4 Launch Spec");
    clientA.set("status", "in_progress");
    clientA.set("task:0", true);
    clientA.set("task:1", true);
    clientA.set("task:2", false);
    textA.replaceRange(
      0,
      0,
      "Syncwell converges across network partitions using state-vector deltas.\nTake Client A offline and edit concurrently to verify reconciliation."
    );
    onAChange();
  }
}

// Client A events
clientA.on("open", () => {
  isConnectedA = true;
  seedInitialStateIfEmpty();
  updateStatusUI();
});
clientA.on("close", () => { isConnectedA = false; updateStatusUI(); });
clientA.on("change", onAChange);
textA.on("change", onAChange);

// Client B events
clientB.on("open", () => { isConnectedB = true; updateStatusUI(); });
clientB.on("close", () => { isConnectedB = false; updateStatusUI(); });
clientB.on("change", onBChange);
textB.on("change", onBChange);

// Input handlers Client A
titleA.addEventListener("input", (e) => { clientA.set("title", e.target.value); updateStatusUI(); });
statusA.addEventListener("change", (e) => { clientA.set("status", e.target.value); updateStatusUI(); });
taskCheckA.forEach((chk, idx) => {
  chk.addEventListener("change", (e) => {
    clientA.set(`task:${idx}`, e.target.checked);
    chk.parentElement.classList.toggle("completed", e.target.checked);
    updateStatusUI();
  });
});
notesA.addEventListener("input", (e) => {
  textA.replaceRange(0, textA.length, e.target.value);
  updateStatusUI();
});

// Input handlers Client B
titleB.addEventListener("input", (e) => { clientB.set("title", e.target.value); updateStatusUI(); });
statusB.addEventListener("change", (e) => { clientB.set("status", e.target.value); updateStatusUI(); });
taskCheckB.forEach((chk, idx) => {
  chk.addEventListener("change", (e) => {
    clientB.set(`task:${idx}`, e.target.checked);
    chk.parentElement.classList.toggle("completed", e.target.checked);
    updateStatusUI();
  });
});
notesB.addEventListener("input", (e) => {
  textB.replaceRange(0, textB.length, e.target.value);
  updateStatusUI();
});

// Toggle connect/disconnect buttons
btnToggleA.addEventListener("click", () => {
  if (isConnectedA) {
    clientA.close();
  } else {
    clientA.connect();
  }
});

btnToggleB.addEventListener("click", () => {
  if (isConnectedB) {
    clientB.close();
  } else {
    clientB.connect();
  }
});

// Initialize defaults
seedInitialStateIfEmpty();

// Connect both initially
clientA.connect();
clientB.connect();

// Convergence Drill Runner
const btnAuto = document.getElementById("btnAutoScenario");
btnAuto.addEventListener("click", async () => {
  btnAuto.disabled = true;
  btnAuto.textContent = "Running drill…";

  // Step 1: Disconnect Client A
  clientA.close();
  await new Promise((r) => setTimeout(r, 450));

  // Step 2: Edit Client A while offline
  clientA.set("title", "Q4 Launch Spec (Offline Draft)");
  clientA.set("task:2", true);
  textA.replaceRange(
    0,
    textA.length,
    "Syncwell converges across network partitions using state-vector deltas.\n\n[Client A offline edit: Added security verification notes]"
  );
  onAChange();
  await new Promise((r) => setTimeout(r, 700));

  // Step 3: Concurrently edit Client B while online
  clientB.set("status", "review");
  textB.replaceRange(
    0,
    textB.length,
    "Syncwell converges across network partitions using state-vector deltas.\n\n[Client B online edit: Added performance benchmark metrics]"
  );
  onBChange();
  await new Promise((r) => setTimeout(r, 900));

  // Step 4: Reconnect Client A
  clientA.connect();
  await new Promise((r) => setTimeout(r, 700));

  btnAuto.disabled = false;
  btnAuto.textContent = "Run Convergence Drill";
});

document.getElementById("btnResetRoom").addEventListener("click", () => {
  const nextUrl = new URL(location.href);
  nextUrl.searchParams.set("room", "playground-" + Math.floor(Math.random() * 1e8).toString(36));
  location.href = nextUrl.toString();
});
