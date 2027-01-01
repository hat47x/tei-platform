//go:build unix

package externalcall

import (
	"fmt"
	"os"
	"syscall"
)

func requireSingleJournalLink(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.Mode().IsRegular() || !ok || stat.Nlink != 1 {
		return fmt.Errorf("journal must be a regular file with exactly one hard link")
	}
	return nil
}
