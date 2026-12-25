package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestMain(m *testing.M) {
	writeTimeout = 500 * time.Millisecond
	os.Exit(m.Run())
}

func TestOmarchyTheme(t *testing.T) {
	stateHome := t.TempDir()
	t.Setenv("XDG_STATE_HOME", stateHome)
	path := filepath.Join(stateHome, "omarchy", "current", "theme", "colors.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("mode = \"dark\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	omarchyTheme(response, httptest.NewRequest(http.MethodGet, "/api/theme", nil))
	if response.Code != http.StatusOK || response.Body.String() != "mode = \"dark\"\n" {
		t.Fatalf("unexpected theme response: %d %q", response.Code, response.Body.String())
	}
}

func TestTerminalEnvironmentDoesNotImpersonateHost(t *testing.T) {
	t.Setenv("TERMINAL", "ghostty")
	t.Setenv("GHOSTTY_RESOURCES_DIR", "/tmp/ghostty")

	env := terminalEnv()
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "TERMINAL=ghostty") || strings.Contains(joined, "GHOSTTY_RESOURCES_DIR=") {
		t.Fatal("host terminal identity leaked into shell")
	}
	if !strings.Contains(joined, "TERMINAL=glitter") || !strings.Contains(joined, "TERM_PROGRAM=Glitter") {
		t.Fatal("Glitter terminal identity is missing")
	}
}

func TestTerminalRunsShell(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	server := httptest.NewServer(http.HandlerFunc(terminal))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "?id=persistence-test"
	header := http.Header{"Origin": {server.URL}}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	if err := conn.WriteJSON(message{Type: "input", Data: "glitter_value=persisted\r"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	_ = conn.Close()

	conn, _, err = websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := conn.WriteJSON(message{Type: "input", Data: "printf 'restored:%s' \"$glitter_value\"\r"}); err != nil {
		t.Fatal(err)
	}
	for {
		_, output, err := conn.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(output), "restored:persisted") {
			_ = conn.WriteJSON(message{Type: "close"})
			return
		}
	}
}

func dialShell(t *testing.T, server *httptest.Server, query string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "?" + query
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Origin": {server.URL}})
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	return conn
}

func expectShellEnded(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			if !websocket.IsCloseError(err, closeShellEnded) {
				t.Fatalf("expected shell ended close, got %v", err)
			}
			return
		}
	}
}

func TestResumeDoesNotStartShell(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	server := httptest.NewServer(http.HandlerFunc(terminal))
	defer server.Close()

	unknown := dialShell(t, server, "id=resume-test&resume=1")
	defer unknown.Close()
	expectShellEnded(t, unknown)

	conn := dialShell(t, server, "id=resume-test")
	defer conn.Close()
	if err := conn.WriteJSON(message{Type: "input", Data: "exit\r"}); err != nil {
		t.Fatal(err)
	}
	expectShellEnded(t, conn)

	finished := dialShell(t, server, "id=resume-test&resume=1")
	defer finished.Close()
	expectShellEnded(t, finished)
}

func TestStalledClientDoesNotBlockResume(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	server := httptest.NewUnstartedServer(http.HandlerFunc(terminal))
	server.Config.ConnState = func(conn net.Conn, state http.ConnState) {
		if state == http.StateNew {
			_ = conn.(*net.TCPConn).SetWriteBuffer(4096)
		}
	}
	server.Start()
	defer server.Close()

	dialer := websocket.Dialer{NetDial: func(network, addr string) (net.Conn, error) {
		conn, err := net.Dial(network, addr)
		if err == nil {
			err = conn.(*net.TCPConn).SetReadBuffer(4096)
		}
		return conn, err
	}}
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "?id=stalled-test"
	stalled, _, err := dialer.Dial(wsURL, http.Header{"Origin": {server.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	if err := stalled.WriteJSON(message{Type: "input", Data: "yes\r"}); err != nil {
		t.Fatal(err)
	}
	// Let the unread output fill the small socket buffers.
	time.Sleep(3 * time.Second)

	conn := dialShell(t, server, "id=stalled-test&resume=1")
	defer conn.Close()
	if _, _, err := conn.ReadMessage(); err != nil {
		t.Fatalf("stalled client blocked the shell: %v", err)
	}
	_ = conn.WriteJSON(message{Type: "close"})
}
