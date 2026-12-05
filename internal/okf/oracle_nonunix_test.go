//go:build !unix

package okf

func mkfifo(string) string { return "mkfifo is unix only" }
