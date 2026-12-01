package follow

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testDirectory(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "kof-follow-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestRoundTripAndLifetime(t *testing.T) {
	dir := testDirectory(t)
	path := "/tmp/a draft 日本語;$(nothing).fountain"
	locations := make(chan request, 4)
	server, err := listen(dir, func(p string, line int) bool {
		locations <- request{Path: p, Line: line}
		return p == path
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	info, err := os.Stat(filepath.Join(dir, "follow.sock"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("socket permissions: %v %v", info, err)
	}
	if err := send(dir, path, 23); err != nil {
		t.Fatal(err)
	}
	if got := <-locations; got.Path != path || got.Line != 23 {
		t.Fatal(got)
	}
	if second, err := listen(dir, func(string, int) bool { return true }); err == nil {
		second.Close()
		t.Fatal("second listener replaced first")
	}
	if err := send(dir, "/tmp/closed.fountain", 1); err == nil || !strings.Contains(err.Error(), "open this screenplay") {
		t.Fatalf("closed document response: %v", err)
	}
	server.Close()
	server.Close()
	if _, err := os.Lstat(filepath.Join(dir, "follow.sock")); !os.IsNotExist(err) {
		t.Fatalf("socket retained: %v", err)
	}
	if err := send(dir, path, 1); err == nil {
		t.Fatal("sent to stopped server")
	}
	restarted, err := listen(dir, func(string, int) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	restarted.Close()
}

func TestInvalidRequestsNeverReachViewer(t *testing.T) {
	dir := testDirectory(t)
	var calls atomic.Int32
	server, err := listen(dir, func(string, int) bool { calls.Add(1); return true })
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	for _, payload := range []string{
		`{"version":2,"path":"/tmp/a","line":1}`,
		`{"version":1,"path":"relative","line":1}`,
		`{"version":1,"path":"/tmp/a","line":0}`,
		`{"version":1,"path":"/tmp/a","line":150001}`,
		`{"version":1,"path":"/tmp/a","line":1,"command":"open"}`,
		`{"version":1,"path":"/tmp/a","line":1} {}`,
		`{"version":1,"path":"/tmp/a","line":1.5}`,
		`{"version":1,"path":"/tmp/a\u0000b","line":1}`,
		`{"version":1,"path":"/` + strings.Repeat("x", maxMessage) + `","line":1}`,
		`invalid`,
	} {
		conn, err := net.Dial("unix", filepath.Join(dir, "follow.sock"))
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = conn.Write([]byte(payload + "\n"))
		var reply response
		err = json.NewDecoder(conn).Decode(&reply)
		conn.Close()
		if err != nil || reply.Accepted || reply.Error == "" {
			t.Fatalf("accepted invalid request %.100q: %+v %v", payload, reply, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid requests reached viewer")
	}
}

func TestPrivateDirectoryAndStaleSocket(t *testing.T) {
	dir := testDirectory(t)
	unsafe := filepath.Join(dir, "unsafe")
	if err := os.Mkdir(unsafe, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := listen(unsafe, nil); err == nil {
		t.Fatal("accepted non-private directory")
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := listen(alias, nil); err == nil {
		t.Fatal("accepted symlink directory")
	}
	socket := filepath.Join(dir, "follow.sock")
	if err := os.WriteFile(socket, []byte("preserve me"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := listen(dir, nil); err == nil {
		t.Fatal("replaced non-socket")
	}
	data, _ := os.ReadFile(socket)
	if string(data) != "preserve me" {
		t.Fatal("overwrote existing file")
	}
	os.Remove(socket)
	stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	stale.SetUnlinkOnClose(false)
	stale.Close()
	server, err := listen(dir, func(string, int) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	server.Close()
}

func TestIdleConnectionCannotBlockClose(t *testing.T) {
	dir := testDirectory(t)
	server, err := listen(dir, func(string, int) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("unix", filepath.Join(dir, "follow.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.Write([]byte("{"))
	done := make(chan struct{})
	go func() { server.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("idle client blocked shutdown")
	}
}
