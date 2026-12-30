// Fixed COPY sink for the disposable proof server. No caller
// supplied paths. A slot remains consumed even on a later transaction abort.
package main

import (
	"crypto/sha256"
	"io"
	"net"
	"os"
	"regexp"
	"strconv"
	"time"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--record" {
		if !submit(liveEndpoint, "") {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--verify" {
		if !submit(liveEndpoint, "!") {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--check" {
		if !submit(liveEndpoint, "?") {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && (os.Args[1] == "--serve" || os.Args[1] == "--watch") {
		serve(os.Args[1] == "--watch")
		os.Exit(1)
	}
	if len(os.Args) != 1 {
		os.Exit(1)
	}
	if os.Getenv("TEI_REMOTE_RECEIPT") == "1" {
		addr := endpoint
		if os.Getenv("TEI_LIVE_RECEIPT") == "1" {
			addr = liveEndpoint
		}
		if !submit(addr, "") {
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

const liveEndpoint = "/channel/live.sock"

type mark struct {
	number  int64
	digest  string
	history [sha256.Size]byte
}
type frontier map[string]mark

func serve(watch bool) {
	// Pin the writer's original mount before exposing the socket.
	dir := "/retention"
	if watch && os.Getenv("TEI_GUEST_CHANNEL") == "1" {
		dir = "/guard"
	}
	if os.Chdir(dir) != nil {
		return
	}
	addr := endpoint
	var latest frontier
	if watch {
		// Only a new, empty installation can bootstrap. Never reconstruct
		// the latest generation from files supplied by a restore.
		entries, err := os.ReadDir(".")
		if err != nil || len(entries) != 0 {
			return
		}
		latest = make(frontier)
		addr = liveEndpoint
	}
	l, err := net.Listen("unix", addr)
	if err != nil {
		return
	}
	defer l.Close()
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		if c.SetDeadline(time.Now().Add(3*time.Second)) == nil && latest.process(".", c) {
			_, _ = c.Write([]byte{1})
		}
		c.Close()
	}
}

func submit(addr string, prefix string) bool {
	c, err := net.DialTimeout("unix", addr, 3*time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	u, ok := c.(*net.UnixConn)
	if !ok || u.SetDeadline(time.Now().Add(3*time.Second)) != nil {
		return false
	}
	if prefix != "" {
		if _, err = u.Write([]byte(prefix)); err != nil {
			return false
		}
	}
	if _, err = io.Copy(u, io.LimitReader(os.Stdin, 160)); err != nil || u.CloseWrite() != nil {
		return false
	}
	var ack [1]byte
	_, err = io.ReadFull(u, ack[:])
	return err == nil && ack[0] == 1
}

func appendReceipt(dir string, input io.Reader) bool { return frontier(nil).process(dir, input) }

// One serialized handler for append and observation. Only the exact acknowledged
// generation and digest can satisfy a check. A check never consumes a slot.
func (latest frontier) process(dir string, input io.Reader) bool {
	data, err := io.ReadAll(io.LimitReader(input, 160))
	if err != nil {
		return false
	}
	verify := len(data) > 0 && data[0] == '!'
	check := verify || len(data) > 0 && data[0] == '?'
	if check {
		data = data[1:]
	}
	fields := regexp.MustCompile(`^([0-9a-f]{64})\t([1-9][0-9]{0,18})\t([0-9a-f]{64})\n$`).FindSubmatch(data)
	if fields == nil {
		return false
	}
	n, err := strconv.ParseInt(string(fields[2]), 10, 64)
	if err != nil || n < 1 {
		return false
	}
	scope := string(fields[1])
	prev := latest[scope]
	candidate := mark{number: n, digest: string(fields[3])}
	if check {
		// A direct probe observes live memory. Publication also requires intact files.
		return latest != nil && prev.number == n && prev.digest == candidate.digest && (!verify || prev.intact(dir, scope))
	}
	if latest != nil && (n-1 != prev.number || !prev.intact(dir, scope)) {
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
	if d.Sync() != nil {
		return false
	}
	if latest != nil {
		candidate.history = extend(prev.history, candidate.digest)
		latest[scope] = candidate
	}
	return true
}

// Fixed-size digests in generation order. Only the running writer advances this
// value, after both syncs. Do not reconstruct it from a restored directory.
func extend(previous [sha256.Size]byte, digest string) [sha256.Size]byte {
	return sha256.Sum256(append(previous[:], digest...))
}
func (m mark) intact(dir, scope string) bool {
	if m.number == 0 {
		return true
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer root.Close()
	var sum [sha256.Size]byte
	for i := int64(0); i < m.number; i++ {
		name := scope + "-" + strconv.FormatInt(i+1, 10)
		info, err := root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() != 64 {
			return false
		}
		data, err := root.ReadFile(name)
		if err != nil || len(data) != 64 {
			return false
		}
		sum = extend(sum, string(data))
	}
	return sum == m.history
}
