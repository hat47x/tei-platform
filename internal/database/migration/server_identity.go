package migration

import "fmt"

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
