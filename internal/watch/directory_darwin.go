package watch

import (
	"errors"
	"os"
	"sync"

	"golang.org/x/sys/unix"
)

// fsnotify's kqueue backend follows symlinks and can miss replacement of an
// already-known symlink directory entry. Raw directory notifications trigger a
// stat of subscribed paths only; this is event-driven, never an idle poll.
type directorySignals struct {
	terminalErr error
	mu          sync.Mutex
	queue       int
	pipes       [2]int
	fds         map[string]int
	infos       map[string]os.FileInfo
	changes     chan error
	done        chan struct{}
	closed      bool
}

func newDirectorySignals() (*directorySignals, error) {
	q, err := unix.Kqueue()
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(q)
	d := &directorySignals{queue: q, fds: make(map[string]int), infos: make(map[string]os.FileInfo), changes: make(chan error, 8), done: make(chan struct{})}
	if err = unix.Pipe(d.pipes[:]); err != nil {
		unix.Close(q)
		return nil, err
	}
	unix.CloseOnExec(d.pipes[0])
	unix.CloseOnExec(d.pipes[1])
	event := unix.Kevent_t{Ident: uint64(d.pipes[0]), Filter: unix.EVFILT_READ, Flags: unix.EV_ADD | unix.EV_CLEAR}
	if _, err = unix.Kevent(q, []unix.Kevent_t{event}, nil, nil); err != nil {
		unix.Close(q)
		unix.Close(d.pipes[0])
		unix.Close(d.pipes[1])
		return nil, err
	}
	go d.run()
	return d, nil
}
func (d *directorySignals) add(path string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return errors.New("directory watcher closed")
	}
	if d.terminalErr != nil {
		return d.terminalErr
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if previous := d.infos[path]; previous != nil && os.SameFile(info, previous) {
		return nil
	}
	if fd, ok := d.fds[path]; ok {
		unix.Close(fd)
		delete(d.fds, path)
		delete(d.infos, path)
	}
	fd, err := unix.Open(path, unix.O_EVTONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	event := unix.Kevent_t{Ident: uint64(fd), Filter: unix.EVFILT_VNODE, Flags: unix.EV_ADD | unix.EV_CLEAR, Fflags: unix.NOTE_WRITE | unix.NOTE_DELETE | unix.NOTE_RENAME | unix.NOTE_REVOKE | unix.NOTE_ATTRIB}
	if _, err = unix.Kevent(d.queue, []unix.Kevent_t{event}, nil, nil); err != nil {
		unix.Close(fd)
		return err
	}
	d.fds[path] = fd
	d.infos[path] = info
	return nil
}
func (d *directorySignals) remove(path string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if fd, ok := d.fds[path]; ok {
		unix.Close(fd)
		delete(d.fds, path)
		delete(d.infos, path)
	}
}
func (d *directorySignals) close() {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.closed = true
	_, _ = unix.Write(d.pipes[1], []byte{1})
	d.mu.Unlock()
	<-d.done
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, fd := range d.fds {
		unix.Close(fd)
	}
	unix.Close(d.pipes[0])
	unix.Close(d.pipes[1])
	unix.Close(d.queue)
}
func (d *directorySignals) run() {
	defer close(d.done)
	events := make([]unix.Kevent_t, 32)
	for {
		n, err := unix.Kevent(d.queue, nil, events, nil)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			d.mu.Lock()
			d.terminalErr = err
			d.mu.Unlock()
			select {
			case d.changes <- err:
			default:
			}
			return
		}
		for _, event := range events[:n] {
			if event.Ident == uint64(d.pipes[0]) {
				return
			}
			var eventErr error
			if event.Fflags&unix.NOTE_REVOKE != 0 {
				eventErr = errors.New("directory watch revoked; reopen the file to reestablish watching")
				d.mu.Lock()
				d.terminalErr = eventErr
				d.mu.Unlock()
			}
			select {
			case d.changes <- eventErr:
			default:
			}
		}
	}
}

func (d *directorySignals) failure() error { d.mu.Lock(); defer d.mu.Unlock(); return d.terminalErr }
