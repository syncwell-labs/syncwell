import { Syncwell } from "/sdk/syncwell.js";

const statusEl = document.getElementById("status");
const titleEl = document.getElementById("title");
const docEl = document.getElementById("doc");
const peersEl = document.getElementById("peers");
const shareBtn = document.getElementById("share-btn");
const st = SyncwellDemo.status(statusEl);

const peers = new Map();

const clientIdKey = "syncwell-demo-client-id";
const fallbackId = () => `demo-${Math.floor(Math.random() * 1e9).toString(36)}`;
const savedClientId = localStorage.getItem(clientIdKey) || (crypto.randomUUID?.() ?? fallbackId());
localStorage.setItem(clientIdKey, savedClientId);
const myHue = SyncwellDemo.hueOf(savedClientId);

const roomId = SyncwellDemo.room("demo");
SyncwellDemo.welcome();
SyncwellDemo.share(roomId);
SyncwellDemo.nav();

const token = new URLSearchParams(location.search).get("token") || undefined;
const sw = new Syncwell(`${location.protocol === "https:" ? "wss:" : "ws:"}//${location.host}/ws`, roomId, {
  clientId: savedClientId,
  persist: true,
  token,
});

function renderPeers() {
  peersEl.innerHTML = "";
  if (peers.size === 0) {
    const empty = document.createElement("span");
    empty.className = "peers-empty";
    empty.textContent = "You're alone — click Share to invite someone";
    peersEl.appendChild(empty);
    shareBtn.classList.add("solo");
    return;
  }
  shareBtn.classList.remove("solo");
  for (const [clientId, hue] of peers) {
    const d = document.createElement("span");
    d.className = "peer";
    d.style.setProperty("--peer-color", `hsl(${hue} 70% 55%)`);
    d.append(SyncwellDemo.peerName(clientId, savedClientId));
    peersEl.appendChild(d);
  }
}

function paint(live) {
  if (document.activeElement !== titleEl) titleEl.value = live.title ?? "";
  if (document.activeElement !== docEl) docEl.value = live.doc ?? "";
}

function render(live) {
  paint(live);
}

// When the user leaves a field, apply anything that was skipped while
// it was focused (their own unsent input already won via last-write-wins).
titleEl.addEventListener("blur", () => paint(sw.live()));
docEl.addEventListener("blur", () => paint(sw.live()));

sw.on("open", () => {
  st.live();
  sw.presence({ hue: myHue });
  renderPeers();
});
sw.on("close", () => st.offline());
sw.on("change", render);
sw.on("presence", ({ clientId, data }) => {
  if (data?.hue != null) {
    peers.set(clientId, data.hue);
    renderPeers();
  }
});
sw.on("leave", ({ clientId }) => {
  peers.delete(clientId);
  renderPeers();
});
sw.on("error", (err) => st.error(err));

titleEl.addEventListener("input", () => sw.set("title", titleEl.value));
docEl.addEventListener("input", () => sw.set("doc", docEl.value));

// Hydrate from persisted local state so a reopened offline tab is not empty.
sw.ready.then(() => render(sw.live())).catch(() => {});

// Scrub the one-time token from the address bar and history.
if (token) {
  const params = new URLSearchParams(location.search);
  params.delete("token");
  const qs = params.toString();
  history.replaceState(null, "", qs ? `${location.pathname}?${qs}` : location.pathname);
}

sw.connect();
