const tokenEl = document.getElementById("token");
const filterEl = document.getElementById("filter");
const autoRefreshEl = document.getElementById("auto-refresh");
const summaryEl = document.getElementById("summary");
const roomsEl = document.getElementById("rooms");
const errorEl = document.getElementById("error");
const stateDialog = document.getElementById("state-dialog");
const stateTitleEl = document.getElementById("state-title");
const stateJsonEl = document.getElementById("state-json");
const stateCopyBtn = document.getElementById("state-copy");
const stateCloseBtn = document.getElementById("state-close");
const evictDialog = document.getElementById("evict-dialog");
const evictMessageEl = document.getElementById("evict-message");
const evictCancelBtn = document.getElementById("evict-cancel");
const evictConfirmBtn = document.getElementById("evict-confirm");

let allRooms = [];
let lastNode = "";
let autoTimer = null;
let pendingEvictRoom = null;

try {
  sessionStorage.removeItem("syncwell-admin-token");
} catch {
  /* ignore storage access errors */
}
window.addEventListener("pagehide", () => {
  tokenEl.value = "";
});

function headers() {
  return tokenEl.value ? { Authorization: `Bearer ${tokenEl.value}` } : {};
}

function clearError() { errorEl.textContent = ""; }
function showError(message) { errorEl.textContent = message; }

async function readErrorMessage(res, fallback) {
  try {
    const ct = res.headers.get("content-type") || "";
    if (ct.includes("application/problem+json") || ct.includes("application/json")) {
      const problem = await res.json();
      if (problem && (problem.detail || problem.title)) {
        return problem.detail || problem.title;
      }
    }
  } catch {
    /* fall back to status message */
  }
  return fallback;
}

function row(room) {
  const tr = document.createElement("tr");
  for (const value of [room.id, room.clients, room.live, room.tombstones, room.lowWater, room.owner || "—"]) {
    const td = document.createElement("td");
    td.textContent = String(value);
    tr.appendChild(td);
  }
  const actions = document.createElement("td");
  actions.className = "actions";
  for (const [label, action, className] of [
    ["State", "state", ""],
    ["Resnapshot", "resnapshot", ""],
    ["Evict", "evict", "danger"],
  ]) {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = label;
    button.className = className;
    if (action === "state") {
      button.addEventListener("click", () => inspectState(room.id));
    } else if (action === "evict") {
      button.addEventListener("click", () => confirmEvict(room));
    } else {
      button.addEventListener("click", () => act(room.id, action));
    }
    actions.appendChild(button);
  }
  tr.appendChild(actions);
  return tr;
}

function renderRooms() {
  const query = filterEl.value.trim().toLowerCase();
  const filtered = query
    ? allRooms.filter((r) =>
        r.id.toLowerCase().includes(query) ||
        (r.owner || "").toLowerCase().includes(query)
      )
    : allRooms;

  const totalClients = filtered.reduce((acc, r) => acc + (Number(r.clients) || 0), 0);
  if (allRooms.length > 0 || lastNode) {
    const nodePart = lastNode ? `node ${lastNode} · ` : "";
    summaryEl.textContent = `${nodePart}${filtered.length}/${allRooms.length} rooms · ${totalClients} clients`;
  } else {
    summaryEl.textContent = "";
  }

  roomsEl.innerHTML = "";
  if (!filtered.length) {
    const tr = document.createElement("tr");
    const td = document.createElement("td");
    td.colSpan = 7;
    td.textContent = allRooms.length ? "No rooms match the filter." : "No live rooms.";
    tr.appendChild(td);
    roomsEl.appendChild(tr);
    return;
  }
  for (const room of filtered) roomsEl.appendChild(row(room));
}

async function refresh() {
  clearError();
  const refreshBtn = document.getElementById("refresh");
  refreshBtn.disabled = true;
  try {
    const res = await fetch("/admin/api/rooms", { headers: headers() });
    if (!res.ok) {
      allRooms = [];
      lastNode = "";
      summaryEl.textContent = "";
      roomsEl.innerHTML = "";
      const fallback = res.status === 401 ? "Unauthorized: check the admin token." : `Request failed (${res.status}).`;
      showError(await readErrorMessage(res, fallback));
      return;
    }
    const data = await res.json();
    lastNode = data.node || "";
    allRooms = Array.isArray(data.rooms) ? data.rooms.slice() : [];
    allRooms.sort((a, b) => a.id.localeCompare(b.id));
    renderRooms();
  } catch (err) {
    allRooms = [];
    summaryEl.textContent = "";
    roomsEl.innerHTML = "";
    showError(`Network error: ${err?.message || err} — is the server reachable?`);
  } finally {
    refreshBtn.disabled = false;
  }
}

async function inspectState(room) {
  clearError();
  try {
    const res = await fetch(`/admin/api/rooms/${encodeURIComponent(room)}/state`, {
      headers: headers(),
    });
    if (!res.ok) {
      showError(await readErrorMessage(res, `Load state failed (${res.status}).`));
      return;
    }
    const data = await res.json();
    stateTitleEl.textContent = `Room state — ${room}`;
    stateJsonEl.textContent = JSON.stringify(data, null, 2);
    stateCopyBtn.textContent = "Copy JSON";
    if (!stateDialog.open) stateDialog.showModal();
    stateCloseBtn.focus();
  } catch (err) {
    showError(`Network error: ${err?.message || err} — is the server reachable?`);
  }
}

function confirmEvict(room) {
  pendingEvictRoom = room.id;
  const count = Number(room.clients) || 0;
  const clientLabel = count === 1 ? "1 client" : `${count} clients`;
  evictMessageEl.textContent = `Evict room “${room.id}” and disconnect ${clientLabel}?`;
  if (!evictDialog.open) evictDialog.showModal();
  evictCancelBtn.focus();
}

async function act(room, action) {
  clearError();
  try {
    const res = await fetch(`/admin/api/rooms/${encodeURIComponent(room)}/${action}`, {
      method: "POST",
      headers: headers(),
    });
    if (!res.ok) {
      showError(await readErrorMessage(res, `${action} failed (${res.status}).`));
      return;
    }
  } catch (err) {
    showError(`Network error: ${err?.message || err} — is the server reachable?`);
    return;
  }
  await refresh();
}

stateCloseBtn.addEventListener("click", () => stateDialog.close());
stateDialog.addEventListener("click", (e) => {
  if (e.target === stateDialog) stateDialog.close();
});
stateCopyBtn.addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText(stateJsonEl.textContent || "");
    stateCopyBtn.textContent = "Copied!";
    setTimeout(() => { stateCopyBtn.textContent = "Copy JSON"; }, 1500);
  } catch {
    stateCopyBtn.textContent = "Copy failed";
  }
});

evictCancelBtn.addEventListener("click", () => {
  pendingEvictRoom = null;
  evictDialog.close();
});
evictDialog.addEventListener("click", (e) => {
  if (e.target === evictDialog) {
    pendingEvictRoom = null;
    evictDialog.close();
  }
});
evictConfirmBtn.addEventListener("click", async () => {
  const room = pendingEvictRoom;
  pendingEvictRoom = null;
  evictDialog.close();
  if (room) await act(room, "evict");
});

filterEl.addEventListener("input", renderRooms);
autoRefreshEl.addEventListener("change", () => {
  if (autoTimer) {
    clearInterval(autoTimer);
    autoTimer = null;
  }
  if (autoRefreshEl.checked) {
    refresh();
    autoTimer = setInterval(refresh, 5000);
  }
});

document.getElementById("refresh").addEventListener("click", refresh);
if (tokenEl.value) refresh();
