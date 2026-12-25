import assert from "node:assert/strict";
import { test } from "node:test";
import { connectShell } from "../static/connection.mjs";

test("reconnect reuses the shell ID without requesting a restart", () => {
  const originalWebSocket = globalThis.WebSocket;
  globalThis.WebSocket = class extends EventTarget {
    constructor(url) {
      super();
      this.url = url;
    }
    close() {}
  };

  try {
    const output = [];
    const statuses = [];
    const session = {
      key: "shell",
      terminal: { write: text => output.push(text) },
    };
    const options = { status: text => statuses.push(text), opened() {} };
    const origin = "https://example.test:3388";
    connectShell(session, origin, options);
    const initial = session.socket;
    initial.dispatchEvent(new Event("close"));
    assert.match(output[0], /Reconnect to resume/);

    connectShell(session, origin, { ...options, resume: true });
    assert.equal(session.socket.url.href, "wss://example.test:3388/ws?id=shell&resume=1");
    initial.dispatchEvent(new MessageEvent("message", { data: "outdated" }));
    assert.equal(output.length, 1);
    session.socket.dispatchEvent(new Event("open"));
    assert.equal(output.length, 1);
    session.socket.dispatchEvent(new MessageEvent("message", { data: "replay" }));
    session.socket.dispatchEvent(new MessageEvent("message", { data: "live" }));
    assert.deepEqual(output.slice(1), ["\x1bc", "replay", "live"]);

    session.socket.dispatchEvent(Object.assign(new Event("close"), { code: 4000 }));
    assert.equal(statuses.at(-1), "Shell ended");
    assert.match(output.at(-1), /no longer running/);

    connectShell(session, origin, { ...options, restart: true });
    assert.equal(session.socket.url.searchParams.get("restart"), "1");
  } finally {
    globalThis.WebSocket = originalWebSocket;
  }
});
