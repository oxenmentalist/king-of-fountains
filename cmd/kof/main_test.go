package main

import (
	"path/filepath"
	"testing"
)

func TestParsePath(t *testing.T) {
	for _, name := range []string{"a script.fountain", "日本語.fountain", "-draft.fountain"} {
		got, err := parsePath([]string{"--", name})
		want, _ := filepath.Abs(name)
		if err != nil || got != want {
			t.Fatalf("%q: %q %v", name, got, err)
		}
	}
	for _, args := range [][]string{nil, {"a", "b"}, {"-draft.fountain"}, {"--"}, {""}} {
		if _, err := parsePath(args); err == nil {
			t.Errorf("accepted %#v", args)
		}
	}
}
