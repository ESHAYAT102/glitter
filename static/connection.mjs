export function connectShell(session, origin, { restart = false, status, opened }) {
  session.socket?.close();
  status("Connecting");
  const url = new URL("/ws", origin);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  url.searchParams.set("id", session.key);
  if (restart) url.searchParams.set("restart", "1");
  const socket = new WebSocket(url);
  session.socket = socket;
  socket.binaryType = "arraybuffer";

  const current = () => session.socket === socket && !session.disposed;
  socket.addEventListener("open", () => {
    if (!current()) return;
    // The server replays its retained output after attaching to the shell.
    session.terminal.reset();
    status("Connected", "connected");
    opened();
  });
  socket.addEventListener("message", event => {
    if (!current()) return;
    session.terminal.write(event.data instanceof ArrayBuffer ? new Uint8Array(event.data) : event.data);
  });
  socket.addEventListener("close", () => {
    if (!current()) return;
    status("Disconnected", "disconnected");
    session.terminal.write("\r\n\x1b[31mDisconnected. Use Reconnect to resume the shell.\x1b[0m\r\n");
  });
  socket.addEventListener("error", () => {
    if (current()) status("Connection error", "disconnected");
  });
}
