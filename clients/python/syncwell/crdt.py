"""Pure Python CRDT primitives for Syncwell.

Implements zero-allocation Lamport logical clocks and join-semilattice
Last-Write-Wins Maps (LWWMap) adhering to Syncwell CRDT commutativity,
associativity, and idempotence laws.
"""

from __future__ import annotations

import math
from typing import Any, Dict, Optional


def _format_es_number(num: float) -> str:
    """Format a number using ECMAScript Number::toString (RFC 8785 JCS)."""
    if isinstance(num, int) and not isinstance(num, bool):
        if abs(num) >= 10**21:
            return _format_es_number(float(num))
        return str(num)
    if num == 0.0:
        return "0"
    if not math.isfinite(num):
        raise ValueError(f"canonical JSON does not support non-finite float {num!r}")
    neg = math.copysign(1.0, num) < 0
    s = repr(abs(num))
    if "e" in s or "E" in s:
        mant, exp_str = s.lower().split("e", 1)
        exp = int(exp_str)
        digits = mant.replace(".", "")
    elif "." in s:
        int_part, frac_part = s.split(".", 1)
        if int_part != "0":
            digits = (int_part + frac_part).rstrip("0") or "0"
            exp = len(int_part) - 1
        else:
            stripped = frac_part.lstrip("0")
            leading_zeros = len(frac_part) - len(stripped)
            digits = stripped.rstrip("0") or "0"
            exp = -(leading_zeros + 1)
    else:
        digits = s.rstrip("0") or "0"
        exp = len(s) - 1

    n = exp + 1
    k = len(digits)
    if k <= n <= 21:
        out = digits + "0" * (n - k)
    elif 0 < n <= 21:
        out = digits[:n] + "." + digits[n:]
    elif -6 < n <= 0:
        out = "0." + "0" * (-n) + digits
    else:
        out = digits if k == 1 else f"{digits[0]}.{digits[1:]}"
        e = n - 1
        out += f"e+{e}" if e >= 0 else f"e-{abs(e)}"
    return f"-{out}" if neg else out


def _es_string(s: str) -> str:
    """Serialize a string with minimal RFC 8785 JCS escaping."""
    out = ['"']
    for ch in s:
        if ch == '"':
            out.append('\\"')
        elif ch == "\\":
            out.append("\\\\")
        elif ch == "\b":
            out.append("\\b")
        elif ch == "\f":
            out.append("\\f")
        elif ch == "\n":
            out.append("\\n")
        elif ch == "\r":
            out.append("\\r")
        elif ch == "\t":
            out.append("\\t")
        elif ord(ch) < 0x20:
            out.append(f"\\u{ord(ch):04x}")
        else:
            out.append(ch)
    out.append('"')
    return "".join(out)


def _utf16_key(s: str) -> bytes:
    """Return UTF-16BE bytes so Python sorting matches UTF-16 code-unit order."""
    return s.encode("utf-16-be")


def canonical_json(value: Any) -> str:
    """Deterministic RFC 8785 (JCS) JSON formatting for content tie-breaking."""
    if value is None:
        return "null"
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, (int, float)):
        return _format_es_number(value)
    if isinstance(value, str):
        return _es_string(value)
    if isinstance(value, (list, tuple)):
        return "[" + ",".join(canonical_json(item) for item in value) + "]"
    if isinstance(value, dict):
        keys = sorted((str(k) for k in value.keys()), key=_utf16_key)
        return "{" + ",".join(f"{_es_string(k)}:{canonical_json(value[k])}" for k in keys) + "}"
    raise TypeError(f"canonical_json: unsupported type {type(value).__name__}")


def register_after(a: Dict[str, Any], b: Dict[str, Any]) -> bool:
    """Deterministic total order for LWW register conflict resolution:

    1. Higher logical counter wins.
    2. Higher lexicographical node ID wins.
    3. Delete (tombstone) beats write on equal timestamp.
    4. Deterministic content tie-break (canonical JCS UTF-8 bytes).
    """
    ta, tb = a.get("t", {}), b.get("t", {})
    ca, cb = ta.get("c", 0), tb.get("c", 0)
    if ca != cb:
        return ca > cb
    na, nb = ta.get("n", ""), tb.get("n", "")
    if na != nb:
        return na > nb
    da, db = bool(a.get("d")), bool(b.get("d"))
    if da != db:
        return da
    return canonical_json(a.get("v")).encode("utf-8") > canonical_json(b.get("v")).encode("utf-8")


class Clock:
    """Lamport logical clock per node replica."""

    def __init__(self, node_id: str):
        self.node_id = str(node_id)
        self.counter = 0

    def tick(self) -> Dict[str, Any]:
        """Advance the clock and return a new timestamp dictionary."""
        self.counter += 1
        return {"c": self.counter, "n": self.node_id}

    def observe(self, ts: Optional[Dict[str, Any]]) -> None:
        """Observe a remote timestamp and ensure our clock stays strictly monotonic."""
        if isinstance(ts, dict):
            c = ts.get("c")
            if isinstance(c, int) and c > self.counter:
                self.counter = c


class LWWMap:
    """Last-Writer-Wins Map with tombstone-based deletion."""

    def __init__(self):
        self.entries: Dict[str, Dict[str, Any]] = {}

    def get(self, key: str, fallback: Any = None) -> Any:
        """Get live value or fallback if absent or deleted."""
        reg = self.entries.get(key)
        if reg is not None and not reg.get("d"):
            return reg.get("v")
        return fallback

    def set(self, key: str, value: Any, ts: Dict[str, Any]) -> bool:
        """Set a value with timestamp."""
        return self.merge_register(key, {"v": value, "t": ts})

    def delete(self, key: str, ts: Dict[str, Any]) -> bool:
        """Delete a key by inserting a tombstone."""
        return self.merge_register(key, {"d": True, "t": ts})

    def merge_register(self, key: str, register: Dict[str, Any]) -> bool:
        """Merge a single incoming register according to LWW total order rules."""
        cur = self.entries.get(key)
        if cur is None or register_after(register, cur):
            self.entries[key] = dict(register)
            return True
        return False

    def merge(self, state: Dict[str, Dict[str, Any]]) -> None:
        """Merge a complete dictionary of registers."""
        for k, reg in state.items():
            self.merge_register(k, reg)

    def live(self) -> Dict[str, Any]:
        """Return non-tombstone dictionary view."""
        return {k: reg.get("v") for k, reg in self.entries.items() if not reg.get("d")}

    def snapshot(self) -> Dict[str, Dict[str, Any]]:
        """Return full register state dictionary including tombstones."""
        return {k: dict(reg) for k, reg in self.entries.items()}
