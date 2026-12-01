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

func TestParseFollow(t *testing.T) {
	for _, name := range []string{"a script.fountain", "日本語.fountain", "-draft.fountain", "$(not-a-command).fountain"} {
		got, line, err := parseFollow([]string{"--line", "23", "--", name})
		want, _ := filepath.Abs(name)
		if err != nil || got != want || line != 23 {
			t.Fatalf("%q: %q %d %v", name, got, line, err)
		}
	}
	for _, args := range [][]string{
		nil, {"--line"}, {"--line", "1"}, {"--line", "0", "a"},
		{"--line", "-1", "a"}, {"--line", "150001", "a"}, {"--line", "1.5", "a"},
		{"--line", "999999999999999999999999", "a"}, {"--line", "2", "a", "b"},
		{"--line", "2", "-a"}, {"--unknown", "2", "a"},
	} {
		if _, _, err := parseFollow(args); err == nil {
			t.Errorf("accepted %#v", args)
		}
	}
}
