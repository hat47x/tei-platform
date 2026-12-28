//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// A live subscription is intentionally not part of any database dump.
// Tickets exist only in the browser edge. Losing the connection invalidates
// every ticket on it, including outstanding authorization code exchanges.
type writerContinuity struct {
	mu           sync.Mutex
	conn         *pgx.Conn
	origin       string
	serial, lost uint64
	revoked      map[string]uint64
	generation   int64
	seal         string
}

func (w *writerContinuity) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.disconnect()
}
func (w *writerContinuity) disconnect() {
	if w.conn != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = w.conn.Close(ctx)
		w.conn = nil
	}
	w.serial++
	w.lost = w.serial
	w.revoked = nil
}

func (w *writerContinuity) notice(payload string) bool {
	kind, value, ok := strings.Cut(payload, ":")
	if !ok {
		return false
	}
	switch kind {
	case "clock":
		raw, seal, found := strings.Cut(value, ":")
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || !found || n <= 0 || len(seal) != 64 {
			return false
		}
		if n > w.generation {
			w.generation, w.seal = n, seal
		}
	case "sid", "sub":
		if len(value) != 64 {
			return false
		}
		w.serial++
		if len(w.revoked) >= 8192 {
			w.lost = w.serial
			w.revoked = nil
		}
		if w.revoked == nil {
			w.revoked = make(map[string]uint64)
		}
		w.revoked[payload] = w.serial
	default:
		return false
	}
	return true
}

func eventKey(kind, value string) string {
	digest := sha256.Sum256([]byte(value))
	return kind + ":" + hex.EncodeToString(digest[:])
}

func (w *writerContinuity) allows(ticket uint64, subject, sid string) bool {
	return ticket > w.lost && ticket <= w.serial && ticket > w.revoked[eventKey("sid", sid)] && ticket > w.revoked[eventKey("sub", subject)]
}

// Wait for our own notification, not just a successful SELECT. Drain all
// earlier committed notifications first, even on an otherwise idle edge.
func (w *writerContinuity) barrier(ctx context.Context) bool {
	nonce := browserRandom()
	// Require a direct backend on the member that answered the session
	// query. An old deployment without the commit triggers must fail closed.
	tag, err := w.conn.Exec(ctx, `SELECT pg_notify('tei_writer_sync',$1)
 WHERE NOT pg_is_in_recovery()
 AND current_setting('cluster_name')||':'||left(pg_walfile_name(pg_current_wal_insert_lsn()),8)=$2
 AND (SELECT count(*) FROM pg_catalog.pg_trigger
 WHERE tgenabled IN ('O','A') AND (tgrelid,tgname) IN (
 ('public.writer_seal'::regclass,'writer_clock_notice'),
 ('public.offline_user_session'::regclass,'writer_end_notice'),
 ('public.user_entity'::regclass,'writer_disable_notice')))=3`, nonce, w.origin)
	if err != nil || tag.RowsAffected() != 1 {
		return false
	}
	for {
		n, err := w.conn.WaitForNotification(ctx)
		if err != nil {
			return false
		}
		if n.Channel == "tei_writer_sync" {
			if n.PID == w.conn.PgConn().PID() && n.Payload == nonce {
				return true
			}
			continue
		}
		if n.Channel != "tei_writer_cut" || !w.notice(n.Payload) {
			return false
		}
	}
}

// Only a new interactive login can establish a subscription. Notifications
// impose additional refusals; they never replace any authorization check.
func (w *writerContinuity) check(ctx context.Context, dsn string, m memberObservation, generation int64, s *browserSession) (uint64, int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if w.conn != nil && w.origin != m.origin {
		w.disconnect()
	}
	if w.conn == nil {
		if s != nil {
			return 0, 401
		}
		conn, err := pgx.Connect(ctx, dsn)
		if err != nil {
			return 0, 503
		}
		w.conn = conn
		w.origin = m.origin
		if _, err = conn.Exec(ctx, "LISTEN tei_writer_cut; LISTEN tei_writer_sync"); err != nil {
			w.disconnect()
			return 0, 503
		}
	}
	if !w.barrier(ctx) {
		w.disconnect()
		return 0, 503
	}
	seal := hex.EncodeToString(m.clockSeal)
	if generation < w.generation || (generation == w.generation && seal != w.seal) {
		return 0, 401
	}
	if generation > w.generation {
		w.generation, w.seal = generation, seal
	}
	if s == nil {
		w.serial++
		return w.serial, 200
	}
	if !w.allows(s.ticket, s.principal.Subject, s.loginID) {
		return 0, 401
	}
	return s.ticket, 200
}
