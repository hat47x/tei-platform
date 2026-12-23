package saveunit

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"
)

// Which row lock does an approval need besides the digest? Two kinds of writer
// change the lines of R1. A "blind" writer never looks at the header, so its
// change after an approval is allowed by its own rule. An "aware" writer locks
// the header and changes the lines only while the request is open; the business
// then relies on "an approved request keeps the lines that were approved".

type orderedLockStore struct {
	*PostgresStore
	lock  string
	after func()
}

func (s orderedLockStore) DetailDigest(ctx context.Context, ref DetailSetRef, tx Transaction) (string, error) {
	statement := map[string]string{
		"header": `SELECT 1 FROM public.hdr_request WHERE request_no='R1' FOR UPDATE`,
		"lines":  `SELECT 1 FROM public.hdr_line WHERE request_no='R1' ORDER BY line_no FOR SHARE`,
	}[s.lock]
	if statement != "" {
		if _, err := tx.(*PostgresTransaction).tx.ExecContext(ctx, statement); err != nil {
			return "", err
		}
	}
	digest, err := s.PostgresStore.DetailDigest(ctx, ref, tx)
	if s.after != nil {
		s.after()
	}
	return digest, err
}

const (
	detachLine = `UPDATE public.hdr_line SET request_no=NULL WHERE line_no=2`
	attachLine = `UPDATE public.hdr_line SET request_no='R1' WHERE line_no=3`
	detached   = "1:R1:30.00:a 2:-:70.00:b 3:-:70.00:c 4:R2:40.00:d"
	attached   = "1:R1:30.00:a 2:R1:70.00:b 3:R1:70.00:c 4:R2:40.00:d"
)

// writeLines runs the writer up to, but not including, its commit.
func writeLines(tx *sql.Tx, aware bool, change string) error {
	if aware {
		var state string
		if err := tx.QueryRow(`SELECT state FROM public.hdr_request WHERE request_no='R1' FOR UPDATE`).Scan(&state); err != nil || state != "open" {
			return err
		}
	}
	_, err := tx.Exec(change)
	return err
}

func TestApprovalLockWhenLinesChangeAfterTheComparison(t *testing.T) {
	for _, tc := range []struct {
		name, lock, change string
		aware              bool
		lines              string // stored beside an approved header
	}{
		{"blind detach/no lock", "", detachLine, false, detached},
		{"blind detach/header", "header", detachLine, false, detached},
		{"blind detach/lines", "lines", detachLine, false, shownLines},
		// Approved with lines nobody approved: the aware rule is broken.
		{"aware detach/no lock", "", detachLine, true, detached},
		{"aware attach/no lock", "", attachLine, true, attached},
		{"aware attach/lines", "lines", attachLine, true, attached},
		// The header lock keeps the rule for both.
		{"aware detach/header", "header", detachLine, true, shownLines},
		{"aware attach/header", "header", attachLine, true, shownLines},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, store, world := headerOnlyFixture(t)
			ctx := context.Background()
			digest, err := store.ReadDetailDigest(ctx, headerOnlyRef)
			if err != nil {
				t.Fatal(err)
			}
			var changeErr error
			between := func() {
				tx, err := db.Begin()
				if err != nil {
					changeErr = err
					return
				}
				defer tx.Rollback()
				if _, changeErr = tx.Exec(`SET LOCAL lock_timeout='300ms'`); changeErr != nil {
					return
				}
				if changeErr = writeLines(tx, tc.aware, tc.change); changeErr == nil {
					changeErr = tx.Commit()
				}
			}
			if err := approve(ctx, orderedLockStore{store, tc.lock, between}, store.UnitOfWork(), world, digest); err != nil {
				t.Errorf("the approval: %v", err)
			}
			if tc.lines == shownLines {
				if changeErr == nil || !strings.Contains(changeErr.Error(), "55P03") {
					t.Errorf("the writer should have waited: %v", changeErr)
				}
			} else if changeErr != nil {
				t.Errorf("the writer: %v", changeErr)
			}
			if got, want := stored(t, db), signedHeader+" | "+tc.lines; got != want {
				t.Errorf("stored\n got %s\nwant %s", got, want)
			}
		})
	}
}

func TestApprovalLockWhenAWriterIsAlreadyInProgress(t *testing.T) {
	for _, tc := range []struct {
		name, lock, change string
		aware, applied     bool
		lines              string
	}{
		{"blind detach/header", "header", detachLine, false, true, detached},
		{"aware detach/no lock", "", detachLine, true, true, detached},
		{"aware attach/lines", "lines", attachLine, true, true, attached},
		{"aware detach/header", "header", detachLine, true, false, detached},
		{"aware attach/header", "header", attachLine, true, false, attached},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, store, world := headerOnlyFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			digest, err := store.ReadDetailDigest(ctx, headerOnlyRef)
			if err != nil {
				t.Fatal(err)
			}
			writer, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer writer.Rollback()
			if err := writeLines(writer, tc.aware, tc.change); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				done <- approve(ctx, orderedLockStore{PostgresStore: store, lock: tc.lock}, store.UnitOfWork(), world, digest)
			}()
			finished, waited := false, false
			for deadline := time.Now().Add(10 * time.Second); !finished && !waited && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
				select {
				case err = <-done:
					finished = true
				default:
					if e := db.QueryRow(`select exists(select 1 from pg_stat_activity where datname=current_database() and wait_event_type='Lock')`).Scan(&waited); e != nil {
						t.Fatal(e)
					}
				}
			}
			// An aware writer holds the header, so every approval meets it there.
			if waited != tc.aware {
				t.Errorf("waited=%v, want %v", waited, tc.aware)
			}
			if e := writer.Commit(); e != nil {
				t.Fatal(e)
			}
			if !finished {
				err = <-done
			}
			header := signedHeader
			if !tc.applied {
				header = openHeader
			}
			if tc.applied && err != nil || !tc.applied && !digestConflict(err) {
				t.Errorf("applied want %v, err=%v", tc.applied, err)
			}
			if got, want := stored(t, db), header+" | "+tc.lines; got != want {
				t.Errorf("stored\n got %s\nwant %s", got, want)
			}
		})
	}
}
