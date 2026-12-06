//go:build unix

package okf

import (
	"syscall"
	"testing"
)

func TestFIFOMarkdownIsNeverOpened(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/a.md", "---\ntype: A\n---\n\nbody\n")
	if err := syscall.Mkfifo(dir+"/pipe.md", 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}
	assertPartialButConformant(t, readWithin(t, dir), CodeNonRegularEntry, dir)
}
