//go:build unix

package okf

import "syscall"

func mkfifo(p string) string {
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		return "mkfifo unavailable: " + err.Error()
	}
	return ""
}
