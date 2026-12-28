//go:build !tei_order_only && !tei_repair_only

package main

import (
	"os"
	"syscall"
)

func init() {
	if os.Getpid() == 1 && os.Getenv("TEI_GUEST") == "1" {
		syncGuestClock = func(ns int64) error {
			tv := syscall.NsecToTimeval(ns)
			return syscall.Settimeofday(&tv)
		}
	}
}
