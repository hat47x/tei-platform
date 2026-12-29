// Fixed COPY sink for the disposable proof server. No caller
// supplied paths. A slot remains consumed even on a later transaction abort.
package main

import (
	"io"
	"net"
	"os"
	"regexp"
	"strconv"
	"time"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--serve" {
		serve()
		os.Exit(1)
	}
	if len(os.Args) != 1 {
		os.Exit(1)
	}
	if os.Getenv("TEI_REMOTE_RECEIPT") == "1" {
		if !submit() {
			os.Exit(1)
		}
		return
	}
	if !appendReceipt("/retention", os.Stdin) {
		os.Exit(1)
	}
}

// The only writable mount belongs to this process. The database can
// submit a single fixed-format record but cannot replace or delete files.
const endpoint = "/retention/append.sock"

func serve() {
	// Pin the writer's original mount before exposing the socket.
	if os.Chdir("/retention") != nil {
		return
	}
	l, err := net.Listen("unix", endpoint)
	if err != nil {
		return
	}
	defer l.Close()
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		if c.SetDeadline(time.Now().Add(3*time.Second)) == nil && appendReceipt(".", c) {
			_, _ = c.Write([]byte{1})
		}
		c.Close()
	}
}

func submit() bool {
	c, err := net.DialTimeout("unix", endpoint, 3*time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	u, ok := c.(*net.UnixConn)
	if !ok || u.SetDeadline(time.Now().Add(3*time.Second)) != nil {
		return false
	}
	if _, err = io.Copy(u, io.LimitReader(os.Stdin, 160)); err != nil || u.CloseWrite() != nil {
		return false
	}
	var ack [1]byte
	_, err = io.ReadFull(u, ack[:])
	return err == nil && ack[0] == 1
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
