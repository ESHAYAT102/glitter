// Sent by the server when the shell has exited or is not running.
const SHELL_ENDED = 4000;

export function connectShell(session, origin, { restart = false, resume = false, status, opened }) {
  session.socket?.close();
  status("Connecting");
  const url = new URL("/ws", origin);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  url.searchParams.set("id", session.key);
  if (restart) url.searchParams.set("restart", "1");
  if (resume) url.searchParams.set("resume", "1");
  const socket = new WebSocket(url);
  session.socket = socket;
  socket.binaryType = "arraybuffer";

  let replaying = true;
  const current = () => session.socket === socket && !session.disposed;
  socket.addEventListener("open", () => {
    if (!current()) return;
    status("Connected", "connected");
    opened();
  });
  socket.addEventListener("message", event => {
    if (!current()) return;
    if (replaying) {
      // The server replays its retained output first. Reset in-band so that
      // output still queued from the previous socket is cleared as well.
      replaying = false;
      session.terminal.write("\x1bc");
    }
    session.terminal.write(event.data instanceof ArrayBuffer ? new Uint8Array(event.data) : event.data);
  });
  socket.addEventListener("close", event => {
    if (!current()) return;
    if (event.code === SHELL_ENDED) {
      status("Shell ended", "ended");
      session.terminal.write("\r\n\x1b[31mThis shell is no longer running. Use Restart to open a new one.\x1b[0m\r\n");
      return;
    }
    status("Disconnected", "disconnected");
    session.terminal.write("\r\n\x1b[31mDisconnected. Use Reconnect to resume the shell.\x1b[0m\r\n");
  });
  socket.addEventListener("error", () => {
    if (current()) status("Connection error", "disconnected");
  });
}
