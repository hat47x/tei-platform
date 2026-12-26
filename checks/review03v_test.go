//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). What the Host logs when the embedding Host's
// check of a non-order target fails with a database error holding a stored value.

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

type review03vLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *review03vLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func review03vSend(t *testing.T, hook *func() error, send func(string) shelfAnswer) {
	t.Helper()
	*hook = func() error {
		return fmt.Errorf("read limit: %w", &pgconn.PgError{Code: "22P02", Message: `invalid input syntax for type numeric: "STORED-VALUE-9911"`})
	}
	seen := &review03vLog{}
	log.SetOutput(seen)
	got := send("SL-1")
	log.SetOutput(os.Stderr)
	seen.mu.Lock()
	defer seen.mu.Unlock()
	t.Logf("RESULT answer: %d %s", got.status, strings.TrimSpace(got.raw))
	t.Logf("RESULT log: %s", strings.TrimSpace(seen.buf.String()))
	t.Logf("RESULT stored value in the answer %t, in the log %t", strings.Contains(got.raw, "9911"), strings.Contains(seen.buf.String(), "9911"))
}
