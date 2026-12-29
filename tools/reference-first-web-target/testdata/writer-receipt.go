// Fixed COPY sink for the disposable proof server. No arguments, no caller
// supplied paths. A slot remains consumed even on a later transaction abort.
package main

import (
	"io"
	"os"
	"regexp"
	"strconv"
)

func main() {
	if len(os.Args) != 1 || !appendReceipt("/retention", os.Stdin) {
		os.Exit(1)
	}
}

func appendReceipt(dir string, input io.Reader) bool {
	data, err := io.ReadAll(io.LimitReader(input, 160))
	if err != nil {
		return false
	}
	fields := regexp.MustCompile(`^([0-9a-f]{64})\t([1-9][0-9]{0,18})\t([0-9a-f]{64})\n$`).FindSubmatch(data)
	if fields == nil {
		return false
	}
	n, err := strconv.ParseInt(string(fields[2]), 10, 64)
	if err != nil || n < 1 {
		return false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer root.Close()
	f, err := root.OpenFile(string(fields[1])+"-"+string(fields[2]), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0400)
	if err != nil {
		return false
	}
	_, writeErr := f.Write(fields[3])
	syncErr := f.Sync()
	closeErr := f.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil {
		return false
	}
	d, err := root.Open(".")
	if err != nil {
		return false
	}
	defer d.Close()
	return d.Sync() == nil
}
