package app

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

type followingUI struct {
	*testUI
	unchanged chan uiEvent
}

func (u *followingUI) Follow(id uint64, line int) {
	u.record("follow", id, 0, strconv.Itoa(line))
}
func (u *followingUI) Unchanged(id, rev uint64) {
	u.unchanged <- uiEvent{kind: "unchanged", id: id, revision: rev}
}

func TestFollowMatchesOpenAliasesWithoutActivation(t *testing.T) {
	dir := t.TempDir()
	path, alias, other := filepath.Join(dir, "draft 日本語.fountain"), filepath.Join(dir, "alias.fountain"), filepath.Join(dir, "other.fountain")
	for _, name := range []string{path, other} {
		if err := os.WriteFile(name, []byte("INT. ROOM - DAY\n\nA room.\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(path, alias); err != nil {
		t.Fatal(err)
	}
	ui := &followingUI{testUI: &testUI{updates: make(chan uiEvent, 20)}, unchanged: make(chan uiEvent, 20)}
	c := New(ui)
	defer c.Shutdown()
	id := c.Open(alias)
	e := awaitUpdate(t, ui.testUI)
	c.Loaded(id, e.revision)
	for _, name := range []string{alias, path} {
		if !c.Follow(name, 3) {
			t.Fatalf("did not follow open alias %s", name)
		}
	}
	if c.Follow(other, 1) || c.Follow(path, 0) || c.Follow(path, 150001) || c.Follow("", 1) {
		t.Fatal("follow accepted a closed document or invalid position")
	}
	newAlias := filepath.Join(dir, "new-alias")
	os.Symlink(other, newAlias)
	if err := os.Rename(newAlias, alias); err != nil {
		t.Fatal(err)
	}
	if c.Follow(path, 1) || !c.Follow(other, 1) {
		t.Fatal("follow used stale symlink identity")
	}
	ui.mu.Lock()
	shows, follows := 0, 0
	for _, event := range ui.events {
		switch event.kind {
		case "focus":
			t.Error("follow stole window focus")
		case "show":
			shows++
		case "follow":
			follows++
			if event.id != id {
				t.Error("follow routed to another document")
			}
		}
	}
	ui.mu.Unlock()
	if shows != 1 || follows != 3 {
		t.Fatalf("unexpected windows or follow events: %d %d", shows, follows)
	}
	c.Close(id)
	if c.Follow(other, 1) {
		t.Fatal("follow accepted a closed window")
	}
}

func TestUnchangedSnapshotAdvancesUIRevisionWithoutRendering(t *testing.T) {
	path := filepath.Join(t.TempDir(), "draft.fountain")
	if err := os.WriteFile(path, []byte("INT. ROOM - DAY\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ui := &followingUI{testUI: &testUI{updates: make(chan uiEvent, 10)}, unchanged: make(chan uiEvent, 10)}
	c := New(ui)
	defer c.Shutdown()
	id := c.Open(path)
	e := awaitUpdate(t, ui.testUI)
	c.Loaded(id, e.revision)
	c.Reload(id)
	select {
	case unchanged := <-ui.unchanged:
		if unchanged.id != id || unchanged.revision <= e.revision {
			t.Fatal(unchanged)
		}
		c.mu.Lock()
		if c.sessions[id].rendered != unchanged.revision {
			t.Error("unchanged revision was not recorded")
		}
		c.mu.Unlock()
	case <-time.After(5 * time.Second):
		t.Fatal("unchanged revision was not acknowledged")
	}
	select {
	case update := <-ui.updates:
		t.Fatalf("unchanged source was rendered again: %+v", update)
	default:
	}
}
