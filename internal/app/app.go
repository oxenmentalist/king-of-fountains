// Package app owns document lifetimes and revision-coupled loading. Native UI
// calls are asynchronous; the UI must reject revisions older than Begin.
package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/oxenmentalist/king-of-fountains/internal/fountain"
	"github.com/oxenmentalist/king-of-fountains/internal/render"
	"github.com/oxenmentalist/king-of-fountains/internal/watch"
)

type UI interface {
	Show(uint64, string)
	Focus(uint64)
	Close(uint64)
	Begin(uint64, uint64)
	Update(uint64, uint64, string)
	Status(uint64, uint64, string)
	Error(uint64, uint64, string)
}
type session struct {
	id              uint64
	path, identity  string
	info            os.FileInfo
	revision        uint64
	cancel          context.CancelFunc
	wake            chan struct{}
	stop            chan struct{}
	closed          bool
	good            []byte
	hasGood         bool
	pending         []byte
	pendingRevision uint64
	watchErr        error
	rendered        uint64
}
type Controller struct {
	mu       sync.Mutex
	ui       UI
	sessions map[uint64]*session
	next     uint64
	watcher  *watch.Manager
	watchErr error
	workers  chan struct{}
	wg       sync.WaitGroup
	closed   bool
	// read/render hooks allow deterministic asynchronous-order tests.
	read   func(context.Context, string) (Snapshot, error)
	render func([]byte, string, uint64) (string, error)
}

func New(ui UI) *Controller {
	watcher, err := watch.New()
	return &Controller{ui: ui, sessions: make(map[uint64]*session), watcher: watcher, watchErr: err, workers: make(chan struct{}, 2), read: ReadSnapshot, render: renderBytes}
}
func renderBytes(source []byte, path string, revision uint64) (payload string, err error) {
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("screenplay parsing failed; reload to retry")
		}
	}()
	document, err := fountain.Parse(source)
	if err != nil {
		return "", err
	}
	return render.Payload(document, path, revision)
}
func (c *Controller) Open(path string) uint64 {
	path, identity, err := Normalize(path)
	if err != nil {
		return 0
	}
	info, _ := os.Stat(path)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return 0
	}
	for _, s := range c.sessions {
		if s.path == path || s.identity == identity || (info != nil && s.info != nil && os.SameFile(info, s.info)) {
			id := s.id
			c.mu.Unlock()
			c.ui.Focus(id)
			return id
		}
	}
	c.next++
	s := &session{id: c.next, path: path, identity: identity, info: info, wake: make(chan struct{}, 1), stop: make(chan struct{}), watchErr: c.watchErr}
	c.sessions[s.id] = s
	// The worker establishes its subscription before the first read.
	c.ui.Show(s.id, path)
	c.wg.Add(1)
	go c.run(s)
	c.requestLocked(s)
	c.mu.Unlock()
	return s.id
}

// Follow routes an editor's saved-source cursor to an existing document without
// focusing or opening a window. Resolve aliases again so retargeted symlinks and
// atomic saves cannot keep matching an obsolete file identity.
func (c *Controller) Follow(path string, line int) bool {
	if line < 1 || line > fountain.MaxLines {
		return false
	}
	path, identity, err := Normalize(path)
	if err != nil {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ui, supported := c.ui.(interface{ Follow(uint64, int) })
	if c.closed || !supported {
		return false
	}
	for _, s := range c.sessions {
		_, currentIdentity, _ := Normalize(s.path)
		currentInfo, _ := os.Stat(s.path)
		if !s.closed && (s.path == path || currentIdentity == identity || (currentInfo != nil && os.SameFile(info, currentInfo))) {
			ui.Follow(s.id, line)
			return true
		}
	}
	return false
}
func (c *Controller) subscribeLocked(s *session) {
	if c.watcher == nil {
		return
	}
	_, currentTarget, _ := Normalize(s.path)
	s.watchErr = c.watcher.Subscribe(s.id, []string{s.path, s.identity, currentTarget}, func(event watch.Event) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if s.closed {
			return
		}
		if event.Err != nil {
			s.watchErr = event.Err
		}
		c.requestLocked(s)
	})
}
func (c *Controller) requestLocked(s *session) {
	if s.closed {
		return
	}
	s.revision++
	if s.cancel != nil {
		s.cancel()
	}
	c.ui.Begin(s.id, s.revision)
	c.ui.Status(s.id, s.revision, "Updating")
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (c *Controller) Reload(id uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.sessions[id]; s != nil {
		c.requestLocked(s)
	}
}

// Activate rescans without polling; it also rearms any lost directory watches.
func (c *Controller) Activate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.sessions {
		c.requestLocked(s)
	}
}
func (c *Controller) run(s *session) {
	defer c.wg.Done()
	for {
		select {
		case <-s.stop:
			return
		case <-s.wake:
		}
		c.mu.Lock()
		if s.closed {
			c.mu.Unlock()
			return
		}
		revision := s.revision
		ctx, cancel := context.WithCancel(context.Background())
		s.cancel = cancel
		c.mu.Unlock()
		select {
		case c.workers <- struct{}{}:
		case <-ctx.Done():
			continue
		case <-s.stop:
			cancel()
			return
		}
		c.mu.Lock()
		if !s.closed && s.revision == revision {
			c.subscribeLocked(s)
		}
		c.mu.Unlock()
		snapshot, err := c.read(ctx, s.path)
		if err == nil && len(snapshot.Bytes) == 0 { // A stable empty file is valid; briefly truncated saves get one recheck.
			timer := time.NewTimer(50 * time.Millisecond)
			select {
			case <-timer.C:
				snapshot, err = c.read(ctx, s.path)
			case <-ctx.Done():
				timer.Stop()
				err = ctx.Err()
			}
		}
		c.mu.Lock()
		current := !s.closed && s.revision == revision && ctx.Err() == nil
		same := current && err == nil && s.hasGood && bytes.Equal(snapshot.Bytes, s.good)
		hasGood := s.hasGood
		if current && err == nil {
			s.identity, s.info = snapshot.Identity, snapshot.Info
			c.subscribeLocked(s)
			// A retargeted alias may now refer to an already-open document.
			for _, other := range c.sessions {
				if other != s && other.identity == s.identity {
					c.mu.Unlock()
					<-c.workers
					cancel()
					c.Close(s.id)
					c.ui.Close(s.id)
					c.ui.Focus(other.id)
					current = false
					goto next
				}
			}
		}
		c.mu.Unlock()
		if !current {
			<-c.workers
			cancel()
			continue
		}
		if same {
			c.mu.Lock()
			if !s.closed && s.revision == revision {
				if ui, ok := c.ui.(interface{ Unchanged(uint64, uint64) }); ok {
					ui.Unchanged(s.id, revision)
				}
				s.rendered = revision
				c.ui.Status(s.id, revision, c.statusLocked(s))
			}
			c.mu.Unlock()
			<-c.workers
			cancel()
			continue
		}
		if err != nil {
			c.mu.Lock()
			if !s.closed && s.revision == revision {
				c.ui.Error(s.id, revision, loadError(err, hasGood))
			}
			c.mu.Unlock()
			<-c.workers
			cancel()
			continue
		}
		{
			payload, renderErr := c.render(snapshot.Bytes, s.path, revision)
			c.mu.Lock()
			if !s.closed && s.revision == revision && ctx.Err() == nil {
				if renderErr != nil {
					c.ui.Error(s.id, revision, loadError(renderErr, s.hasGood))
				} else {
					s.pending = append([]byte(nil), snapshot.Bytes...)
					s.pendingRevision = revision
					c.ui.Update(s.id, revision, payload)
				}
			}
			c.mu.Unlock()
		}
		<-c.workers
		cancel()
	next:
	}
}
func (c *Controller) statusLocked(s *session) string {
	if s.watchErr != nil {
		return "Watch unavailable — manual reload (⌘R)"
	}
	return "Watching"
}

// Loaded is called only after WebKit atomically installs a complete revision.
func (c *Controller) Loaded(id, revision uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.sessions[id]
	if s == nil || s.closed || s.revision != revision || s.pendingRevision != revision {
		return
	}
	s.good = s.pending
	s.pending = nil
	s.pendingRevision = 0
	s.hasGood = true
	s.rendered = revision
	c.ui.Status(id, revision, c.statusLocked(s))
}
func (c *Controller) LayoutError(id, revision uint64, message string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.sessions[id]
	if s == nil || s.closed || s.revision != revision {
		return
	}
	c.ui.Error(id, revision, loadError(fmt.Errorf("layout failed: %s", message), s.hasGood))
}
func (c *Controller) Close(id uint64) {
	c.mu.Lock()
	s := c.sessions[id]
	if s == nil {
		c.mu.Unlock()
		return
	}
	delete(c.sessions, id)
	s.closed = true
	close(s.stop)
	if s.cancel != nil {
		s.cancel()
	}
	c.mu.Unlock()
	if c.watcher != nil {
		c.watcher.Unsubscribe(id)
	}
}
func (c *Controller) Shutdown() {
	c.mu.Lock()
	c.closed = true
	ids := make([]uint64, 0, len(c.sessions))
	for id := range c.sessions {
		ids = append(ids, id)
	}
	c.mu.Unlock()
	for _, id := range ids {
		c.Close(id)
	}
	if c.watcher != nil {
		_ = c.watcher.Close()
	}
	c.wg.Wait()
}

// RendererReset invalidates the layout cache after a WebKit process restart.
func (c *Controller) RendererReset(id uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.sessions[id]; s != nil {
		s.hasGood = false
		s.pending = nil
		s.pendingRevision = 0
		c.requestLocked(s)
	}
}
