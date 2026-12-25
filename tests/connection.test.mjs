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
    let resets = 0;
    const session = {
      key: "shell",
      terminal: { reset: () => resets++, write: text => output.push(text) },
    };
    const options = { status() {}, opened() {} };
    const origin = "https://example.test:3388";
    connectShell(session, origin, options);
    const initial = session.socket;
    initial.dispatchEvent(new Event("close"));
    assert.match(output[0], /Reconnect to resume/);

    connectShell(session, origin, options);
    assert.equal(session.socket.url.href, "wss://example.test:3388/ws?id=shell");
    initial.dispatchEvent(new MessageEvent("message", { data: "outdated" }));
    assert.equal(output.length, 1);
    assert.equal(resets, 0);
    session.socket.dispatchEvent(new Event("open"));
    assert.equal(resets, 1);

    connectShell(session, origin, { ...options, restart: true });
    assert.equal(session.socket.url.searchParams.get("restart"), "1");
  } finally {
    globalThis.WebSocket = originalWebSocket;
  }
});
