// Package follow carries cursor locations between the launcher and a running
// viewer. Its private Unix socket never opens a document or activates a window.
package follow

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const MaxLine = 150000
const maxMessage = 16384
const timeout = 2 * time.Second

type request struct {
	Version int    `json:"version"`
	Path    string `json:"path"`
	Line    int    `json:"line"`
}
type response struct {
	Accepted bool   `json:"accepted"`
	Error    string `json:"error,omitempty"`
}

// Server owns the listener and its lock until Close finishes all handlers.
type Server struct {
	listener *net.UnixListener
	lock     *os.File
	wg       sync.WaitGroup
	once     sync.Once
}

func directory() string {
	// A short, shared path avoids macOS's 104-byte Unix socket path limit and
	// differences between a GUI application's and a terminal's TMPDIR.
	return filepath.Join("/tmp", fmt.Sprintf("king-of-fountains-%d", os.Getuid()))
}

func privateDirectory(dir string, create bool) error {
	if create {
		if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || info.Mode().Perm() != 0700 || !ok || stat.Uid != uint32(os.Getuid()) {
		return fmt.Errorf("follow directory must be a private directory owned by this user")
	}
	return nil
}

// Listen starts one local bridge for the current user. A second viewer process
// cannot replace a running listener. The callback must finish promptly.
func Listen(accept func(path string, line int) bool) (*Server, error) {
	return listen(directory(), accept)
}

func listen(dir string, accept func(string, int) bool) (*Server, error) {
	if err := privateDirectory(dir, true); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "follow.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("another viewer already owns the Neovim bridge: %w", err)
	}
	socket := filepath.Join(dir, "follow.sock")
	if info, err := os.Lstat(socket); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			lock.Close()
			return nil, fmt.Errorf("follow socket path is occupied by a non-socket file")
		}
		if err = os.Remove(socket); err != nil {
			lock.Close()
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		lock.Close()
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		lock.Close()
		return nil, err
	}
	if err := os.Chmod(socket, 0600); err != nil {
		listener.Close()
		lock.Close()
		return nil, err
	}
	s := &Server{listener: listener, lock: lock}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		workers := make(chan struct{}, 8)
		for {
			conn, err := listener.AcceptUnix()
			if err != nil {
				return
			}
			select {
			case workers <- struct{}{}:
			default:
				conn.Close()
				continue
			}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				defer func() { <-workers }()
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(timeout))
				var req request
				frame, frameErr := bufio.NewReaderSize(conn, maxMessage+1).ReadSlice('\n')
				decoder := json.NewDecoder(bytes.NewReader(frame))
				decoder.DisallowUnknownFields()
				reply := response{}
				if frameErr != nil || len(frame) > maxMessage {
					reply.Error = "invalid or oversized follow request"
				} else if err := decoder.Decode(&req); err != nil {
					reply.Error = "invalid follow request"
				} else if err := decoder.Decode(new(any)); err != io.EOF {
					reply.Error = "follow request must contain exactly one location"
				} else if err := validate(req); err != nil {
					reply.Error = err.Error()
				} else if accept(req.Path, req.Line) {
					reply.Accepted = true
				} else {
					reply.Error = "open this screenplay in KING OF FOUNTAINS first"
				}
				_ = json.NewEncoder(conn).Encode(reply)
			}()
		}
	}()
	return s, nil
}

func validate(req request) error {
	if req.Version != 1 {
		return fmt.Errorf("unsupported follow protocol version")
	}
	if !filepath.IsAbs(req.Path) || len(req.Path) > 8192 || strings.ContainsRune(req.Path, 0) {
		return fmt.Errorf("follow requires an absolute local file path")
	}
	if req.Line < 1 || req.Line > MaxLine {
		return fmt.Errorf("line must be between 1 and %d", MaxLine)
	}
	return nil
}

func (s *Server) Close() {
	s.once.Do(func() {
		s.listener.Close() // Removes only this listener's socket before releasing its lock.
		s.wg.Wait()
		s.lock.Close()
	})
}

// Send moves only an already-open document, and returns a useful CLI error when
// the app or requested document is unavailable.
func Send(path string, line int) error { return send(directory(), path, line) }

func send(dir, path string, line int) error {
	req := request{Version: 1, Path: path, Line: line}
	if err := validate(req); err != nil {
		return err
	}
	if err := privateDirectory(dir, false); err != nil {
		return fmt.Errorf("Neovim bridge unavailable; open KING OF FOUNTAINS first: %w", err)
	}
	conn, err := net.DialTimeout("unix", filepath.Join(dir, "follow.sock"), timeout)
	if err != nil {
		return fmt.Errorf("Neovim bridge unavailable; open KING OF FOUNTAINS first: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return err
	}
	var reply response
	if err := json.NewDecoder(io.LimitReader(conn, maxMessage)).Decode(&reply); err != nil {
		return fmt.Errorf("could not read follow response: %w", err)
	}
	if !reply.Accepted {
		return fmt.Errorf("%s", reply.Error)
	}
	return nil
}
