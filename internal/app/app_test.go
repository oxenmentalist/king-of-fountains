package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type uiEvent struct {
	kind         string
	id, revision uint64
	value        string
}
type testUI struct {
	mu      sync.Mutex
	events  []uiEvent
	updates chan uiEvent
}

func (u *testUI) record(kind string, id, rev uint64, value string) {
	u.mu.Lock()
	u.events = append(u.events, uiEvent{kind, id, rev, value})
	u.mu.Unlock()
}
func (u *testUI) Show(id uint64, value string)        { u.record("show", id, 0, value) }
func (u *testUI) Focus(id uint64)                     { u.record("focus", id, 0, "") }
func (u *testUI) Close(id uint64)                     { u.record("close", id, 0, "") }
func (u *testUI) Begin(id, rev uint64)                { u.record("begin", id, rev, "") }
func (u *testUI) Status(id, rev uint64, value string) { u.record("status", id, rev, value) }
func (u *testUI) Error(id, rev uint64, value string)  { u.record("error", id, rev, value) }
func (u *testUI) Update(id, rev uint64, value string) {
	u.record("update", id, rev, value)
	u.updates <- uiEvent{"update", id, rev, value}
}
func awaitUpdate(t *testing.T, u *testUI) uiEvent {
	t.Helper()
	select {
	case e := <-u.updates:
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("update timed out")
		return uiEvent{}
	}
}
func TestLatestRevisionWinsAndCloseCancels(t *testing.T) {
	ui := &testUI{updates: make(chan uiEvent, 10)}
	c := New(ui)
	defer c.Shutdown()
	started := make(chan struct{})
	release := make(chan struct{})
	var calls int
	c.read = func(ctx context.Context, path string) (Snapshot, error) {
		calls++
		if calls == 1 {
			close(started)
			<-release
		}
		return Snapshot{Bytes: []byte(fmt.Sprint(calls)), Identity: path}, nil
	}
	c.render = func(b []byte, _ string, _ uint64) (string, error) { return string(b), nil }
	id := c.Open(filepath.Join(t.TempDir(), "script.fountain"))
	<-started
	c.Reload(id)
	close(release)
	update := awaitUpdate(t, ui)
	if update.revision != 2 || update.value != "2" {
		t.Fatalf("old result committed: %+v", update)
	}
	c.Loaded(id, 1)
	c.mu.Lock()
	if c.sessions[id].hasGood {
		t.Fatal("old layout callback committed")
	}
	c.mu.Unlock()
	c.Loaded(id, 2)
	c.Close(id)
	c.Loaded(id, 2)
	c.Reload(id)
	select {
	case e := <-ui.updates:
		t.Fatalf("unexpected update after close: %+v", e)
	case <-time.After(50 * time.Millisecond):
	}
}
func TestOpenAliasesDeduplicatesAndAtomicSaveReloads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "script.fountain")
	alias := filepath.Join(dir, "alias.fountain")
	os.WriteFile(path, []byte("first"), 0600)
	os.Symlink(path, alias)
	ui := &testUI{updates: make(chan uiEvent, 10)}
	c := New(ui)
	defer c.Shutdown()
	c.render = func(b []byte, _ string, _ uint64) (string, error) { return string(b), nil }
	id := c.Open(path)
	e := awaitUpdate(t, ui)
	c.Loaded(id, e.revision)
	if got := c.Open(alias); got != id {
		t.Fatalf("duplicate window %d != %d", got, id)
	}
	temp := filepath.Join(dir, "new")
	os.WriteFile(temp, []byte("second"), 0600)
	os.Rename(temp, path)
	e = awaitUpdate(t, ui)
	if e.value != "second" {
		t.Fatalf("atomic replacement: %+v", e)
	}
	c.Loaded(id, e.revision)
	c.Reload(id)
	time.Sleep(100 * time.Millisecond)
	select {
	case e := <-ui.updates:
		t.Fatalf("identical content was rerendered: %+v", e)
	default:
	}
}
func TestFailedReloadRetainsGoodAndRecreationRecovers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "script.fountain")
	os.WriteFile(path, []byte("good"), 0600)
	ui := &testUI{updates: make(chan uiEvent, 10)}
	c := New(ui)
	defer c.Shutdown()
	c.render = func(b []byte, _ string, _ uint64) (string, error) { return string(b), nil }
	id := c.Open(path)
	e := awaitUpdate(t, ui)
	c.Loaded(id, e.revision)
	os.WriteFile(path, []byte{0xff}, 0600)
	time.Sleep(350 * time.Millisecond)
	c.mu.Lock()
	if string(c.sessions[id].good) != "good" {
		t.Fatal("failed reload replaced view")
	}
	c.mu.Unlock()
	os.Remove(path)
	time.Sleep(200 * time.Millisecond)
	os.WriteFile(path, []byte("recreated"), 0600)
	e = awaitUpdate(t, ui)
	if e.value != "recreated" {
		t.Fatalf("recreation: %+v", e)
	}
}

func TestSymlinkRetargetTracksNewTarget(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	first := filepath.Join(dir, "first.fountain")
	second := filepath.Join(other, "second.fountain")
	alias := filepath.Join(dir, "chosen.fountain")
	if err := os.WriteFile(first, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("second"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(first, alias); err != nil {
		t.Fatal(err)
	}
	ui := &testUI{updates: make(chan uiEvent, 20)}
	c := New(ui)
	defer c.Shutdown()
	c.render = func(b []byte, _ string, _ uint64) (string, error) { return string(b), nil }
	id := c.Open(alias)
	e := awaitUpdate(t, ui)
	c.Loaded(id, e.revision)
	replacement := filepath.Join(dir, "newlink")
	os.Symlink(second, replacement)
	os.Rename(replacement, alias)
	e = awaitUpdate(t, ui)
	if e.value != "second" {
		t.Fatalf("retarget: %+v", e)
	}
	c.Loaded(id, e.revision)
	os.WriteFile(second, []byte("third"), 0600)
	e = awaitUpdate(t, ui)
	if e.value != "third" {
		t.Fatalf("new target not watched: %+v", e)
	}
}
func TestRendererResetRebuildsIdenticalContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "script.fountain")
	os.WriteFile(path, []byte("unchanged"), 0600)
	ui := &testUI{updates: make(chan uiEvent, 10)}
	c := New(ui)
	defer c.Shutdown()
	c.render = func(b []byte, _ string, _ uint64) (string, error) { return string(b), nil }
	id := c.Open(path)
	e := awaitUpdate(t, ui)
	c.Loaded(id, e.revision)
	c.RendererReset(id)
	e = awaitUpdate(t, ui)
	if e.value != "unchanged" {
		t.Fatal(e)
	}
}
func TestCloseDuringParseDiscardsResult(t *testing.T) {
	path := filepath.Join(t.TempDir(), "script.fountain")
	os.WriteFile(path, []byte("text"), 0600)
	ui := &testUI{updates: make(chan uiEvent, 10)}
	c := New(ui)
	started := make(chan struct{})
	release := make(chan struct{})
	c.render = func([]byte, string, uint64) (string, error) { close(started); <-release; return "late", nil }
	id := c.Open(path)
	<-started
	c.Close(id)
	close(release)
	c.Shutdown()
	select {
	case e := <-ui.updates:
		t.Fatalf("closed document got result: %+v", e)
	default:
	}
	if n, dirs := c.watcher.Count(); n != 0 || dirs != 0 {
		t.Fatalf("watch leak %d %d", n, dirs)
	}
}

func TestRepeatedLayoutNotificationCannotEraseSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "script.fountain")
	os.WriteFile(path, []byte("nonempty"), 0600)
	ui := &testUI{updates: make(chan uiEvent, 10)}
	c := New(ui)
	defer c.Shutdown()
	c.render = func(b []byte, _ string, _ uint64) (string, error) { return string(b), nil }
	id := c.Open(path)
	e := awaitUpdate(t, ui)
	c.Loaded(id, e.revision)
	c.Loaded(id, e.revision)
	c.mu.Lock()
	good := string(c.sessions[id].good)
	c.mu.Unlock()
	if good != "nonempty" {
		t.Fatal("zoom layout notification erased last-good bytes")
	}
	os.WriteFile(path, nil, 0600)
	e = awaitUpdate(t, ui)
	if e.value != "" {
		t.Fatal("stable empty file was not rendered")
	}
}
