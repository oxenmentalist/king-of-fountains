package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestSnapshotPreservesBytesAndMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "-北 fountain.fountain")
	source := []byte("\xef\xbb\xbfTitle: Étude\r\n\r\nINT. HOME - DAY\r\n")
	if err := os.WriteFile(path, source, 0640); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(path)
	got, err := ReadSnapshot(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(path)
	if !bytes.Equal(got.Bytes, source) || before.Mode() != after.Mode() || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("reading changed source")
	}
}
func TestSnapshotRejectsInvalidInput(t *testing.T) {
	cases := map[string][]byte{"invalid UTF-8": {0xff}, "binary": {'a', 0, 'b'}, "control": {1}, "oversized": bytes.Repeat([]byte{'x'}, MaxFileBytes+1)}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad.fountain")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadSnapshot(context.Background(), path); err == nil {
				t.Fatal("accepted invalid input")
			}
		})
	}
	if _, err := ReadSnapshot(context.Background(), t.TempDir()); err == nil {
		t.Fatal("accepted directory")
	}
}
func TestNormalizeSymlinkAndCanceledRead(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "script.fountain")
	alias := filepath.Join(dir, "alias.fountain")
	os.WriteFile(target, nil, 0600)
	if err := os.Symlink(target, alias); err != nil {
		t.Fatal(err)
	}
	selected, identity, err := Normalize(alias)
	if err != nil || selected != alias {
		t.Fatalf("normalize: %s %s %v", selected, identity, err)
	}
	_, resolved, _ := Normalize(target)
	if identity != resolved {
		t.Fatal("symlink identity not resolved")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ReadSnapshot(ctx, target); err != context.Canceled {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestFIFORejectedWithoutBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipe.fountain")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { _, err := ReadSnapshot(context.Background(), path); result <- err }()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("accepted FIFO")
		}
	case <-time.After(time.Second):
		t.Fatal("file open blocked on FIFO")
	}
}
