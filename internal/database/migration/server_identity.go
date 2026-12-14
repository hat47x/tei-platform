package migration

import (
	"context"
	"fmt"
)

// ConnectionServerIdentity names the server a connection actually reached, as
// the address the client connected to. It answers a question the Workspace's
// declarations cannot: a database-instance names a definition and a provider,
// not a host, so nothing in the Workspace says which server a credential
// should reach. Recording what a connection reached lets a later apply notice
// that the same logical database is now served from somewhere else, which is
// what a swapped credential value looks like from the client's side.
//
// The address is read from the session rather than from the DSN: a DSN can be
// redirected, and the recorded value must describe the server that answered.
//
// A connection over a Unix socket has no address to report; the returned
// identity is then empty, and callers record nothing. That is a stated limit,
// not a silent pass: the check only refuses when both sides name a server.
func ConnectionServerIdentity(ctx context.Context, db historyQueryer) (string, error) {
	var address, port string
	if err := db.QueryRowContext(ctx,
		`SELECT coalesce(inet_server_addr()::text, ''), coalesce(inet_server_port()::text, '')`).
		Scan(&address, &port); err != nil {
		return "", fmt.Errorf("read the connected server's address: %w", err)
	}
	if address == "" || port == "" {
		return "", nil
	}
	return address + ":" + port, nil
}

// checkServerIdentity refuses an apply whose server differs from the one the
// history was recorded on. Rows recorded before the identity existed carry
// nothing, so they are skipped rather than guessed at.
func checkServerIdentity(history HistorySnapshot, observed string) error {
	if observed == "" {
		return nil
	}
	for _, entry := range history.Entries {
		if entry.ServerIdentity == "" || entry.ServerIdentity == observed {
			continue
		}
		return fmt.Errorf("migration history for %s was recorded on server %s, but this connection reached %s: the migration credential now points at a different server than the one it recorded, so the apply is refused instead of writing a version against the wrong database",
			history.Database, entry.ServerIdentity, observed)
	}
	return nil
}
