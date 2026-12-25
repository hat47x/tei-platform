//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
)

// review03hWire forwards PostgreSQL traffic, records each statement with its
// connection, and cuts the connection once at an armed statement: before the
// server sees it, or after the server has answered it.
type review03hWire struct {
	mu         sync.Mutex
	log        []string
	prefix     string
	before     bool
	cuts       int
	hold       chan struct{} // not nil: hold the connection instead of closing it
	refuse     bool          // close every new connection
	stall      chan struct{} // not nil: accept a new connection and stay silent
	conns      []net.Conn
	stallAtCut chan struct{} // not nil: from the cut on, new connections stay silent
}

func (w *review03hWire) arm(prefix string, before bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.log, w.prefix, w.before, w.cuts = nil, prefix, before, 0
}

func (w *review03hWire) seen() ([]string, int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.log...), w.cuts
}

// statement records sql and says whether the connection is to be cut at it.
func (w *review03hWire) statement(id int, sql string) (cut, before bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	text := strings.ToLower(strings.Join(strings.Fields(sql), " "))
	w.log = append(w.log, fmt.Sprintf("%d %s", id, text))
	if w.prefix == "" || !strings.HasPrefix(text, w.prefix) {
		return false, false
	}
	w.prefix = ""
	w.cuts++
	if w.stallAtCut != nil {
		w.stall, w.stallAtCut = w.stallAtCut, nil
	}
	return true, w.before
}

func (w *review03hWire) serve(t *testing.T, upstream string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for id := 1; ; id++ {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go w.forward(id, client, upstream)
		}
	}()
	return listener.Addr().String()
}

func (w *review03hWire) forward(id int, client net.Conn, upstream string) {
	defer client.Close()
	w.mu.Lock()
	refuse, stall := w.refuse, w.stall
	w.conns = append(w.conns, client)
	w.mu.Unlock()
	if refuse {
		return
	}
	if stall != nil {
		<-stall
		return
	}
	server, err := net.Dial("tcp", upstream)
	if err != nil {
		return
	}
	defer server.Close()
	var mu sync.Mutex
	dropping := false
	go func() {
		defer client.Close()
		defer server.Close()
		buffer := make([]byte, 1<<16)
		for {
			n, err := server.Read(buffer)
			mu.Lock()
			drop := dropping
			mu.Unlock()
			if drop && w.held() != nil {
				<-w.held()
				return
			}
			if drop || err != nil {
				return // the server has answered; the client never hears it
			}
			if _, err := client.Write(buffer[:n]); err != nil {
				return
			}
		}
	}()
	read := func(size int) ([]byte, error) {
		out := make([]byte, size)
		_, err := io.ReadFull(client, out)
		return out, err
	}
	head, err := read(4)
	if err != nil {
		return
	}
	rest, err := read(int(binary.BigEndian.Uint32(head)) - 4)
	if err != nil {
		return
	}
	if _, err := server.Write(append(head, rest...)); err != nil {
		return
	}
	text := func(b []byte) (string, []byte) {
		at := bytes.IndexByte(b, 0)
		if at < 0 {
			return "", nil
		}
		return string(b[:at]), b[at+1:]
	}
	prepared := map[string]string{}
	for {
		head, err := read(5)
		if err != nil {
			return
		}
		body, err := read(int(binary.BigEndian.Uint32(head[1:])) - 4)
		if err != nil {
			return
		}
		sql, runs := "", false
		switch head[0] {
		case 'Q':
			sql, _ = text(body)
			runs = true
		case 'P':
			name, after := text(body)
			prepared[name], _ = text(after)
		case 'B':
			_, after := text(body)
			name, _ := text(after)
			sql, runs = prepared[name], true
		}
		if runs {
			if cut, before := w.statement(id, sql); cut {
				if before {
					if hold := w.held(); hold != nil {
						<-hold
					}
					return
				}
				mu.Lock()
				dropping = true
				mu.Unlock()
			}
		}
		if _, err := server.Write(append(head, body...)); err != nil {
			return
		}
		mu.Lock()
		held := dropping
		mu.Unlock()
		if hold := w.held(); held && hold != nil {
			<-hold
			return
		}
	}
}

func (w *review03hWire) held() chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hold
}

// silence breaks every open connection; new ones get no answer until gate closes.
func (w *review03hWire) silence(gate chan struct{}) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stall = gate
	for _, conn := range w.conns {
		_ = conn.Close()
	}
	w.conns = nil
}
