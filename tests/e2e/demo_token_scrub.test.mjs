import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

const DEMOS_DIR = path.resolve(import.meta.dirname, "../../examples/demos");

test("SyncwellDemo.consumeToken returns token, scrubs URL, and inviteURL strips token", () => {
  const code = fs.readFileSync(path.join(DEMOS_DIR, "demo-common.js"), "utf8");
  let replacedUrl = null;
  const location = {
    href: "https://sync.example/kanban.html?room=demo&token=secret-tok#top",
    pathname: "/kanban.html",
    search: "?room=demo&token=secret-tok",
    hash: "#top",
    hostname: "sync.example",
  };
  const windowObj = {};
  const context = {
    window: windowObj,
    location,
    URL,
    URLSearchParams,
    history: {
      replaceState(_state, _title, url) {
        replacedUrl = url;
        const parsed = new URL(url, "https://sync.example");
        location.search = parsed.search;
        location.href = parsed.href;
      },
    },
    document: { getElementById: () => null, querySelector: () => null },
    localStorage: { getItem: () => null, setItem: () => {} },
  };
  vm.runInNewContext(code, context);

  const token = windowObj.SyncwellDemo.consumeToken();
  assert.equal(token, "secret-tok");
  assert.equal(replacedUrl, "/kanban.html?room=demo#top");
  assert.equal(location.search, "?room=demo");

  location.href = "https://sync.example/kanban.html?room=demo&token=leak";
  assert.equal(windowObj.SyncwellDemo.inviteURL("demo"), "https://sync.example/kanban.html?room=demo");
});

test("every demo page consumes ?token= and passes token to Syncwell", () => {
  for (const file of ["index.js", "kanban.js", "sequence.js", "playground.js"]) {
    const src = fs.readFileSync(path.join(DEMOS_DIR, file), "utf8");
    assert.match(src, /SyncwellDemo\.consumeToken\(\)/, `${file} must call SyncwellDemo.consumeToken()`);
    assert.match(src, /new Syncwell\([^;]*\btoken\b/s, `${file} must pass token to Syncwell`);
  }
});
