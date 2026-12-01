package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const MaxFileBytes = 8 << 20

var errChanging = errors.New("file changed while it was being read")

type Snapshot struct {
	Bytes    []byte
	Identity string
	Info     os.FileInfo
}

func Normalize(path string) (string, string, error) {
	if path == "" {
		return "", "", errors.New("choose a Fountain file")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	absolute = filepath.Clean(absolute)
	target, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		target = absolute
	}
	return absolute, target, nil
}
func ReadSnapshot(ctx context.Context, path string) (Snapshot, error) {
	delays := []time.Duration{0, 50 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond}
	var last error
	for _, delay := range delays {
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return Snapshot{}, ctx.Err()
			case <-timer.C:
			}
		}
		if err := ctx.Err(); err != nil {
			return Snapshot{}, err
		}
		snapshot, err := readOnce(path)
		if err == nil {
			return snapshot, nil
		}
		last = err
		if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errChanging) {
			break
		}
	}
	return Snapshot{}, last
}
func readOnce(path string) (Snapshot, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return Snapshot{}, err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return Snapshot{}, err
	}
	if !before.Mode().IsRegular() {
		return Snapshot{}, errors.New("choose a regular text file")
	}
	if before.Size() > MaxFileBytes {
		return Snapshot{}, fmt.Errorf("file exceeds the %d MiB limit", MaxFileBytes>>20)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return Snapshot{}, err
	}
	if len(data) > MaxFileBytes {
		return Snapshot{}, fmt.Errorf("file exceeds the %d MiB limit", MaxFileBytes>>20)
	}
	after, err := f.Stat()
	if err != nil {
		return Snapshot{}, err
	}
	_, identity, _ := Normalize(path)
	targetInfo, err := os.Stat(identity)
	if err != nil {
		return Snapshot{}, err
	}
	atPath, err := os.Stat(path)
	if err != nil {
		return Snapshot{}, err
	}
	if !os.SameFile(before, after) || !os.SameFile(after, atPath) || !os.SameFile(after, targetInfo) || before.Size() != after.Size() || after.Size() != int64(len(data)) || !before.ModTime().Equal(after.ModTime()) || !after.ModTime().Equal(atPath.ModTime()) {
		return Snapshot{}, errChanging
	}
	if !utf8.Valid(data) {
		return Snapshot{}, errors.New("file is not UTF-8; save it as UTF-8 in your editor and reload")
	}
	for _, b := range data {
		if b == 0 || b < 9 || (b > 13 && b < 32) {
			return Snapshot{}, errors.New("file contains binary control characters; choose a UTF-8 screenplay")
		}
	}
	return Snapshot{Bytes: data, Identity: identity, Info: after}, nil
}
func loadError(err error, hasView bool) string {
	prefix := "Could not open file"
	if hasView {
		prefix = "Changed on disk — reload failed; showing the previous revision"
	}
	if errors.Is(err, os.ErrNotExist) {
		prefix = "File missing — recreate it or choose Open"
		if hasView {
			prefix += "; showing the previous revision"
		}
	}
	message := strings.ReplaceAll(err.Error(), "\n", " ")
	return prefix + ". " + message
}
