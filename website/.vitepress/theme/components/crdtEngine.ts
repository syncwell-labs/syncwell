// Deterministic browser TypeScript mirror of Syncwell's Go/JS LWWMap CRDT
// (see clients/javascript/crdt.js & internal/crdt/lwwmap.go).

export interface LamportTimestamp {
  c: number;
  n: string;
}

export interface Register<T = string> {
  v?: T;
  t: LamportTimestamp;
  d?: boolean;
}

export type StateSnapshot<T = string> = Record<string, Register<T>>;
export type StateVector = Record<string, number>;

export function tsAfter(a: LamportTimestamp, b: LamportTimestamp): boolean {
  if (a.c !== b.c) return a.c > b.c;
  return a.n > b.n;
}

export function stableJSON(value: unknown): string | undefined {
  if (value === null || typeof value !== "object") {
    return JSON.stringify(value);
  }
  if (Array.isArray(value)) {
    return `[${value.map((item) => stableJSON(item) ?? "null").join(",")}]`;
  }
  const obj = value as Record<string, unknown>;
  const pairs = Object.keys(obj)
    .sort()
    .flatMap((key) => {
      const encoded = stableJSON(obj[key]);
      return encoded === undefined ? [] : [`${JSON.stringify(key)}:${encoded}`];
    });
  return `{${pairs.join(",")}}`;
}

function compareCodePoints(a: string, b: string): number {
  const ia = a[Symbol.iterator]();
  const ib = b[Symbol.iterator]();
  for (;;) {
    const ca = ia.next();
    const cb = ib.next();
    if (ca.done || cb.done) return ca.done ? (cb.done ? 0 : -1) : 1;
    const pa = ca.value.codePointAt(0) ?? 0;
    const pb = cb.value.codePointAt(0) ?? 0;
    if (pa !== pb) return pa < pb ? -1 : 1;
  }
}

export function registerAfter<T>(a: Register<T>, b: Register<T>): boolean {
  if (a.t.c !== b.t.c || a.t.n !== b.t.n) return tsAfter(a.t, b.t);
  if (Boolean(a.d) !== Boolean(b.d)) return Boolean(a.d);
  return (
    compareCodePoints(stableJSON(a.v) ?? "", stableJSON(b.v) ?? "") > 0
  );
}

export class Clock {
  readonly node: string;
  counter: number;

  constructor(node: string, initial = 0) {
    this.node = node;
    this.counter = initial;
  }

  tick(): LamportTimestamp {
    this.counter += 1;
    return { c: this.counter, n: this.node };
  }

  observe(ts?: LamportTimestamp): void {
    if (ts && ts.c > this.counter) {
      this.counter = ts.c;
    }
  }
}

export class LWWMap<T = string> {
  private entries = new Map<string, Register<T>>();

  private apply(key: string, reg: Register<T>): boolean {
    const cur = this.entries.get(key);
    if (!cur || registerAfter(reg, cur)) {
      this.entries.set(key, { ...reg, t: { ...reg.t } });
      return true;
    }
    return false;
  }

  set(key: string, value: T, ts: LamportTimestamp): Register<T> {
    const reg: Register<T> = { v: value, t: { ...ts } };
    this.apply(key, reg);
    return reg;
  }

  delete(key: string, ts: LamportTimestamp): Register<T> {
    const reg: Register<T> = { t: { ...ts }, d: true };
    this.apply(key, reg);
    return reg;
  }

  mergeRegister(key: string, reg: Register<T>): boolean {
    return this.apply(key, reg);
  }

  mergeState(state: StateSnapshot<T>): number {
    let changed = 0;
    for (const k of Object.keys(state)) {
      if (this.apply(k, state[k])) {
        changed += 1;
      }
    }
    return changed;
  }

  get(key: string): T | undefined {
    const reg = this.entries.get(key);
    return !reg || reg.d ? undefined : reg.v;
  }

  getRegister(key: string): Register<T> | undefined {
    return this.entries.get(key);
  }

  snapshot(): StateSnapshot<T> {
    const out: StateSnapshot<T> = {};
    for (const [k, r] of this.entries) {
      out[k] = { ...r, t: { ...r.t } };
    }
    return out;
  }

  live(): Record<string, T> {
    const out: Record<string, T> = {};
    for (const [k, r] of this.entries) {
      if (!r.d && r.v !== undefined) {
        out[k] = r.v;
      }
    }
    return out;
  }

  stateVector(): StateVector {
    const sv: StateVector = {};
    for (const [, r] of this.entries) {
      const prev = sv[r.t.n] ?? 0;
      if (r.t.c > prev) {
        sv[r.t.n] = r.t.c;
      }
    }
    return sv;
  }

  // Returns only registers newer than the peer's state vector or missing on peer.
  deltaSince(peerSnapshot: StateSnapshot<T>): StateSnapshot<T> {
    const delta: StateSnapshot<T> = {};
    for (const [k, reg] of this.entries) {
      const peerReg = peerSnapshot[k];
      if (!peerReg || registerAfter(reg, peerReg)) {
        delta[k] = { ...reg, t: { ...reg.t } };
      }
    }
    return delta;
  }
}
