//go:build windows

package supervisor

import (
	"net"
	"path/filepath"
	"regexp"

	"github.com/Microsoft/go-winio"
)

var unsafePipeChars = regexp.MustCompile(`[^a-zA-Z0-9\-]`)

// pipeNameFromRunFile derives a per-instance named-pipe path from the
// run-file's parent directory, mirroring the Unix supervise.sock placement.
// ~/.delegient/running.json  → \\.\pipe\delegient-supervise          (default, backward-compatible)
// ~/.delegient/dev/running.json → \\.\pipe\delegient-supervise-dev   (dev isolation)
func pipeNameFromRunFile(runFilePath string) string {
	if runFilePath == "" {
		return `\\.\pipe\delegient-supervise`
	}
	dir := filepath.Base(filepath.Dir(runFilePath))
	if dir == ".delegient" || dir == "." || dir == "" {
		return `\\.\pipe\delegient-supervise`
	}
	return `\\.\pipe\delegient-supervise-` + unsafePipeChars.ReplaceAllString(dir, "-")
}

// Listen creates a Windows named pipe listener for the supervisor watchdog.
// The pipe name is derived from runFilePath so dev and installed-app instances
// use separate pipes and cannot collide.
func Listen(runFilePath string) (net.Listener, string, error) {
	name := pipeNameFromRunFile(runFilePath)
	ln, err := winio.ListenPipe(name, nil)
	if err != nil {
		return nil, "", err
	}
	return ln, name, nil
}
