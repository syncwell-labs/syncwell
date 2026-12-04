(() => {
  const params = new URLSearchParams(location.search);
  if (!params.has("test")) return;
  class FakeSyncwell {
    constructor() {
      this.handlers = {};
      this.doc = new Map();
    }
    on(event, cb) {
      (this.handlers[event] ||= []).push(cb);
      return this;
    }
    _emit(event, payload) {
      for (const cb of this.handlers[event] || []) cb(payload);
    }
    connect() {
      queueMicrotask(() => {
        this._emit("open");
        this._emit("change", this.live());
      });
      return this;
    }
    close() {
      this._emit("close");
    }
    _touch(key, value) {
      if (value == null) this.doc.delete(key);
      else this.doc.set(key, value);
      this._emit("change", this.live());
    }
    set(key, value) { this._touch(key, value); }
    delete(key) { this._touch(key, null); }
    get(key) { return this.doc.get(key); }
    live() {
      const out = {};
      for (const [k, v] of this.doc.entries()) out[k] = v;
      return out;
    }
    presence() {}
  }
  window.__SYNCWELL_FACTORY__ = FakeSyncwell;
})();
