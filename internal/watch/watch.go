// Package watch shares directory watches and coalesces editor save bursts.
package watch

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const QuietPeriod = 150 * time.Millisecond
const MaximumDelay = time.Second

type Event struct{ Err error }
type pathStamp struct {
	info os.FileInfo
	link string
}

func stamp(path string) pathStamp {
	info, _ := os.Lstat(path)
	link := ""
	if info != nil && info.Mode()&os.ModeSymlink != 0 {
		link, _ = os.Readlink(path)
	}
	return pathStamp{info, link}
}
func sameStamp(a, b pathStamp) bool {
	if a.info == nil || b.info == nil {
		return a.info == nil && b.info == nil
	}
	return os.SameFile(a.info, b.info) && a.info.Mode() == b.info.Mode() && a.info.Size() == b.info.Size() && a.info.ModTime().Equal(b.info.ModTime()) && a.link == b.link
}

type subscription struct {
	fileDirs map[string]bool
	names    map[string]bool
	stamps   map[string]pathStamp
	dirs     map[string]bool
	signal   chan Event
	stop     chan struct{}
	once     sync.Once
}
type Manager struct {
	fileRefs      map[string]int
	wake          chan struct{}
	mu            sync.Mutex
	watcher       *fsnotify.Watcher
	directories   *directorySignals
	subscriptions map[uint64]*subscription
	refs          map[string]int
	closed        bool
	done          chan struct{}
}

func New() (*Manager, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	directories, err := newDirectorySignals()
	if err != nil {
		w.Close()
		return nil, err
	}
	m := &Manager{fileRefs: make(map[string]int), wake: make(chan struct{}, 1), watcher: w, directories: directories, subscriptions: make(map[uint64]*subscription), refs: make(map[string]int), done: make(chan struct{})}
	go m.run()
	return m, nil
}

// Subscribe installs the watch before returning. Paths include the selected alias
// and resolved target; callbacks are serialized per subscription, outside locks.
func (m *Manager) Subscribe(id uint64, paths []string, callback func(Event)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errors.New("watcher is closed")
	}
	s := m.subscriptions[id]
	if s == nil {
		s = &subscription{signal: make(chan Event, 8), stop: make(chan struct{})}
		m.subscriptions[id] = s
		go s.debounce(callback)
	}
	names, dirs := make(map[string]bool), make(map[string]bool)
	stamps := make(map[string]pathStamp)
	fileDirs := make(map[string]bool)
	for _, path := range paths {
		path = filepath.Clean(path)
		names[path] = true
		if previous, ok := s.stamps[path]; ok {
			stamps[path] = previous
		} else {
			stamps[path] = stamp(path)
		}
		parent := filepath.Dir(path)
		names[parent] = true
		dirs[parent] = true
		fileDirs[parent] = true
		dirs[filepath.Dir(parent)] = true
	}
	for dir := range s.dirs {
		if !dirs[dir] {
			m.refs[dir]--
			if m.refs[dir] == 0 {
				delete(m.refs, dir)
				m.directories.remove(dir)
			}
		}
	}
	for dir := range s.fileDirs {
		if !fileDirs[dir] {
			m.fileRefs[dir]--
			if m.fileRefs[dir] == 0 {
				delete(m.fileRefs, dir)
				_ = m.watcher.Remove(dir)
			}
		}
	}
	var errs []error
	if m.directories.failure() != nil {
		fresh, err := newDirectorySignals()
		if err != nil {
			errs = append(errs, err)
		} else {
			m.directories.close()
			m.directories = fresh
			for dir := range m.refs {
				if err := fresh.add(dir); err != nil {
					errs = append(errs, err)
				}
			}
			select {
			case m.wake <- struct{}{}:
			default:
			}
		}
	}
	watching := make(map[string]bool)
	for _, dir := range m.watcher.WatchList() {
		watching[dir] = true
	}
	for dir := range dirs {
		if err := m.directories.add(dir); err != nil {
			errs = append(errs, err)
		}
		if !s.dirs[dir] {
			m.refs[dir]++
		}
	}
	for dir := range fileDirs {
		if !s.fileDirs[dir] {
			m.fileRefs[dir]++
		}
		if !watching[dir] {
			if err := m.watcher.Add(dir); err != nil {
				errs = append(errs, err)
			}
		}
	}
	s.names, s.dirs, s.stamps, s.fileDirs = names, dirs, stamps, fileDirs
	return errors.Join(errs...)
}

func (m *Manager) Unsubscribe(id uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.subscriptions[id]
	if s == nil {
		return
	}
	delete(m.subscriptions, id)
	s.once.Do(func() { close(s.stop) })
	for dir := range s.dirs {
		m.refs[dir]--
		if m.refs[dir] == 0 {
			delete(m.refs, dir)
			m.directories.remove(dir)
		}
	}
	for dir := range s.fileDirs {
		m.fileRefs[dir]--
		if m.fileRefs[dir] == 0 {
			delete(m.fileRefs, dir)
			_ = m.watcher.Remove(dir)
		}
	}
}
func (m *Manager) Close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	for _, s := range m.subscriptions {
		s.once.Do(func() { close(s.stop) })
	}
	m.subscriptions = make(map[uint64]*subscription)
	m.refs = make(map[string]int)
	m.fileRefs = make(map[string]int)
	m.mu.Unlock()
	m.directories.close()
	err := m.watcher.Close()
	<-m.done
	return err
}
func (m *Manager) Count() (int, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.subscriptions), len(m.refs)
}
func (m *Manager) run() {
	defer close(m.done)
	for {
		m.mu.Lock()
		directoryChanges := m.directories.changes
		m.mu.Unlock()
		select {
		case <-m.wake:
			continue
		case err := <-directoryChanges:
			m.mu.Lock()
			for _, s := range m.subscriptions {
				changed := err != nil
				for path, previous := range s.stamps {
					current := stamp(path)
					if !sameStamp(previous, current) {
						changed = true
						s.stamps[path] = current
					}
				}
				if changed {
					select {
					case s.signal <- Event{Err: err}:
					default:
					}
				}
			}
			m.mu.Unlock()
		case event, ok := <-m.watcher.Events:
			if !ok {
				return
			}
			m.mu.Lock()
			for _, s := range m.subscriptions {
				if s.names[filepath.Clean(event.Name)] {
					select {
					case s.signal <- Event{}:
					default:
					}
				}
			}
			m.mu.Unlock()
		case err, ok := <-m.watcher.Errors:
			if !ok {
				return
			}
			m.mu.Lock()
			for _, s := range m.subscriptions {
				select {
				case s.signal <- Event{Err: err}:
				default:
				}
			}
			m.mu.Unlock()
		}
	}
}
func (s *subscription) debounce(callback func(Event)) {
	var quiet, maximum *time.Timer
	var quietC, maximumC <-chan time.Time
	var pending Event
	stop := func() {
		if quiet != nil {
			quiet.Stop()
		}
		if maximum != nil {
			maximum.Stop()
		}
		quietC = nil
		maximumC = nil
	}
	defer stop()
	for {
		select {
		case <-s.stop:
			return
		case e := <-s.signal:
			if e.Err != nil {
				pending.Err = e.Err
			}
			if quiet == nil {
				quiet = time.NewTimer(QuietPeriod)
			} else {
				if !quiet.Stop() {
					select {
					case <-quiet.C:
					default:
					}
				}
				quiet.Reset(QuietPeriod)
			}
			quietC = quiet.C
			if maximumC == nil {
				if maximum == nil {
					maximum = time.NewTimer(MaximumDelay)
				} else {
					maximum.Reset(MaximumDelay)
				}
				maximumC = maximum.C
			}
		case <-quietC:
			stop()
			callback(pending)
			pending = Event{}
		case <-maximumC:
			stop()
			callback(pending)
			pending = Event{}
		}
	}
}
