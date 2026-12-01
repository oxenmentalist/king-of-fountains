// kof hands an explicitly selected local file to the native application.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/oxenmentalist/king-of-fountains/internal/follow"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "kof:", err)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("Usage: kof [--] <path.fountain>\n       kof --follow --line N [--] <path.fountain>\nOpen a local Fountain screenplay, or follow a saved-source line in an already-open viewer without activating it.")
		return nil
	}
	if len(args) > 0 && args[0] == "--follow" {
		path, line, err := parseFollow(args[1:])
		if err != nil {
			return err
		}
		return follow.Send(path, line)
	}
	path, err := parsePath(args)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	app := applicationPath()
	openArgs := []string{"-b", "dev.kingoffountains.app", path}
	if app != "" {
		openArgs = []string{"-a", app, path}
	}
	command := exec.Command("/usr/bin/open", openArgs...)
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("could not open KING OF FOUNTAINS; build the app beside kof or run make install: %w", err)
	}
	return nil
}
func parseFollow(args []string) (string, int, error) {
	if len(args) < 3 || args[0] != "--line" {
		return "", 0, fmt.Errorf("usage: kof --follow --line N [--] <path.fountain>")
	}
	line, err := strconv.Atoi(args[1])
	if err != nil || line < 1 || line > follow.MaxLine {
		return "", 0, fmt.Errorf("line must be between 1 and %d", follow.MaxLine)
	}
	path, err := parsePath(args[2:])
	return path, line, err
}
func parsePath(args []string) (string, error) {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	} else if len(args) > 0 && strings.HasPrefix(args[0], "-") {
		return "", fmt.Errorf("unknown option %q; use -- before filenames beginning with a dash", args[0])
	}
	if len(args) != 1 || args[0] == "" {
		return "", fmt.Errorf("usage: kof [--] <path.fountain>")
	}
	return filepath.Abs(args[0])
}
func applicationPath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	dir := filepath.Dir(exe)
	if data, err := os.ReadFile(filepath.Join(dir, "kof.app-path")); err == nil {
		path := strings.TrimSpace(string(data))
		if filepath.IsAbs(path) && isApp(path) {
			return path
		}
	}
	for _, path := range []string{filepath.Join(dir, "KING OF FOUNTAINS.app"), filepath.Join(dir, "King of Fountains.app"), filepath.Join(dir, "..", "..", "..", "KING OF FOUNTAINS.app")} {
		if isApp(path) {
			return path
		}
	}
	return ""
}
func isApp(path string) bool {
	info, err := os.Stat(filepath.Join(path, "Contents", "MacOS", "king-of-fountains"))
	return err == nil && info.Mode().IsRegular()
}
