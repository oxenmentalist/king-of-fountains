package watch

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func awaitEvent(t *testing.T, ch <-chan Event) {
	t.Helper()
	select {
	case e := <-ch:
		if e.Err != nil {
			t.Fatal(e.Err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("watch event did not arrive")
	}
}
func TestDirectAtomicDeleteRecreateAndSharing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "é script.fountain")
	if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	manager, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	changes := make(chan Event, 20)
	if err := manager.Subscribe(1, []string{path}, func(e Event) { changes <- e }); err != nil {
		t.Fatal(err)
	}
	if err := manager.Subscribe(2, []string{filepath.Join(dir, "second.fountain")}, func(Event) {}); err != nil {
		t.Fatal(err)
	}
	if n, dirs := manager.Count(); n != 2 || dirs != 2 {
		t.Fatalf("subscriptions=%d dirs=%d", n, dirs)
	}
	if err := os.WriteFile(filepath.Join(dir, "unrelated"), []byte("noise"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changes:
		t.Fatal("neighbor file triggered reload")
	case <-time.After(250 * time.Millisecond):
	}
	if err := os.WriteFile(path, []byte("equal"), 0600); err != nil {
		t.Fatal(err)
	}
	awaitEvent(t, changes)
	replacement := filepath.Join(dir, "temporary")
	if err := os.WriteFile(replacement, []byte("atomic"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}
	awaitEvent(t, changes)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	awaitEvent(t, changes)
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	awaitEvent(t, changes)
	manager.Unsubscribe(1)
	if n, dirs := manager.Count(); n != 1 || dirs != 2 {
		t.Fatalf("shared directory prematurely closed: %d %d", n, dirs)
	}
	manager.Unsubscribe(2)
	if n, dirs := manager.Count(); n != 0 || dirs != 0 {
		t.Fatalf("leaked subscriptions: %d %d", n, dirs)
	}
}
func TestBurstCoalesces(t *testing.T) {
	s := &subscription{signal: make(chan Event, 20), stop: make(chan struct{})}
	out := make(chan Event, 10)
	go s.debounce(func(e Event) { out <- e })
	defer close(s.stop)
	for i := 0; i < 8; i++ {
		s.signal <- Event{}
		time.Sleep(10 * time.Millisecond)
	}
	awaitEvent(t, out)
	select {
	case <-out:
		t.Fatal("burst emitted multiple reloads")
	case <-time.After(200 * time.Millisecond):
	}
}
func TestContinuousWritesHaveMaximumDelay(t *testing.T) {
	s := &subscription{signal: make(chan Event, 20), stop: make(chan struct{})}
	out := make(chan Event, 20)
	go s.debounce(func(e Event) { out <- e })
	defer close(s.stop)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		tick := time.NewTicker(40 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				s.signal <- Event{}
			}
		}
	}()
	select {
	case <-out:
	case <-time.After(1500 * time.Millisecond):
		t.Fatal("continuous writes starved updates")
	}
}

func TestSupplementalWatcherRearmsAfterFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chosen.fountain")
	target := filepath.Join(dir, "target.fountain")
	os.WriteFile(target, []byte("one"), 0600)
	os.Symlink(target, path)
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	out := make(chan Event, 10)
	callback := func(e Event) { out <- e }
	if err := m.Subscribe(1, []string{path, target}, callback); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	old := m.directories
	old.mu.Lock()
	old.terminalErr = fmt.Errorf("injected kqueue failure")
	old.mu.Unlock()
	m.mu.Unlock()
	if err := m.Subscribe(1, []string{path, target}, callback); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	rearmed := m.directories != old
	m.mu.Unlock()
	if !rearmed {
		t.Fatal("did not replace failed directory event source")
	}
	next := filepath.Join(dir, "next.fountain")
	os.WriteFile(next, []byte("two"), 0600)
	link := filepath.Join(dir, "temporary-link")
	os.Symlink(next, link)
	os.Rename(link, path)
	awaitEvent(t, out)
}
func TestResubscriptionPreservesPendingPathChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "script.fountain")
	os.WriteFile(path, []byte("one"), 0600)
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err := m.Subscribe(1, []string{path}, func(Event) {}); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	prior := m.subscriptions[1].stamps[path]
	m.mu.Unlock()
	// Give the existing stamp a distinct value without depending on event order.
	m.mu.Lock()
	old := prior
	old.link = "pending-marker"
	m.subscriptions[1].stamps[path] = old
	m.mu.Unlock()
	if err := m.Subscribe(1, []string{path}, func(Event) {}); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	preserved := m.subscriptions[1].stamps[path].link == "pending-marker"
	m.mu.Unlock()
	if !preserved {
		t.Fatal("resubscription swallowed a pending file change")
	}
}
