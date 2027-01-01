//go:build !unix && !windows

package externalcall

import (
	"fmt"
	"os"
)

func requireSingleJournalLink(file *os.File) error {
	return fmt.Errorf("journal hard link verification is unavailable on this platform")
}
