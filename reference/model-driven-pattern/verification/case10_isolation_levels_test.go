package mdpverify

import (
	"context"
	"database/sql"
	"sync"
	"testing"
	"time"
)

// TestExpectedStateUpdateUnderOtherIsolationLevels measures the same operation
// contract at more than the provider default. The operation is an UPDATE with the
// expected-state comparison in its WHERE clause: the database, not the adapter,
// decides whether a concurrent writer's change is visible to that comparison.
//
// What this measures is narrow and worth stating: the expected-state guard is
// responsive at every level measured here, and at higher levels a lost update
// surfaces as a serialization failure instead of a silently applied write.
func TestExpectedStateUpdateUnderOtherIsolationLevels(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)

	world, _ := loadWorld(t)
	ensureTables(t, writer, world)
	seedFixture(t, writer)

	// The fixture row for this measurement: one row, known status.
	if _, err := writer.Exec(
		`INSERT INTO public.school_students (student_id, class_id, full_name, score, status)
		 VALUES (106, 2, 'Isolation', 40.0, 'enrolled')`); err != nil {
		t.Fatalf("seed the isolation row: %v", err)
	}

	levels := []struct {
		name      string
		isolation sql.IsolationLevel
	}{
		{"default", 0},
		{"read-committed", sql.LevelReadCommitted},
		{"repeatable-read", sql.LevelRepeatableRead},
		{"serializable", sql.LevelSerializable},
	}
	for _, level := range levels {
		level := level
		t.Run(level.name, func(t *testing.T) {
			// Reset the row to the same expected state before each level.
			if _, err := writer.Exec(
				`UPDATE public.school_students SET status='enrolled' WHERE student_id=106`); err != nil {
				t.Fatalf("reset the row: %v", err)
			}
			var expected string
			if err := reader.QueryRow(`SELECT status FROM public.school_students WHERE student_id=106`).Scan(&expected); err != nil {
				t.Fatalf("read the expected state: %v", err)
			}
			request := saveRequest{StudentID: 106, ExpectedStatus: expected, NewStatus: "suspended"}

			// Two connections, the same request, released together.
			firstConn, err := sql.Open("pgx", dsn)
			if err != nil {
				t.Fatalf("open the first writer: %v", err)
			}
			defer firstConn.Close()
			secondConn, err := sql.Open("pgx", dsn)
			if err != nil {
				t.Fatalf("open the second writer: %v", err)
			}
			defer secondConn.Close()
			secondConn.SetMaxOpenConns(1)

			first := newStandardAdapter(world, firstConn)
			first.Isolation = level.isolation
			second := newStandardAdapter(world, secondConn)
			second.Isolation = level.isolation

			type outcome struct {
				kind string
				err  error
			}
			results := make(chan outcome, 2)
			var gate sync.WaitGroup
			gate.Add(2)
			run := func(adapter *standardAdapter) {
				gate.Done()
				gate.Wait()
				result, err := adapter.updateStudentStatus(context.Background(), "school.student.save", request)
				if err != nil {
					results <- outcome{err: err}
					return
				}
				results <- outcome{kind: string(result.Outcome)}
			}
			go run(first)
			go run(second)

			saved, conflicted, failed := 0, 0, 0
			for i := 0; i < 2; i++ {
				got := <-results
				switch {
				case got.err != nil:
					// A serialization failure at a higher level is a refusal the
					// caller must retry, not a business outcome. Record it as its
					// own class instead of folding it into "conflict".
					failed++
					t.Logf("level %s: a writer was refused by the database: %v", level.name, got.err)
				case got.kind == "saved":
					saved++
				case got.kind == "conflict":
					conflicted++
				default:
					t.Fatalf("level %s: unexpected outcome %q", level.name, got.kind)
				}
			}

			// The row must hold exactly one of the two states; a lost update would
			// mean both writers believed they applied.
			var status string
			if err := reader.QueryRow(`SELECT status FROM public.school_students WHERE student_id=106`).Scan(&status); err != nil {
				t.Fatalf("level %s: read the row after the race: %v", level.name, err)
			}
			t.Logf("level %s: saved=%d conflict=%d execution-failure=%d final status=%q",
				level.name, saved, conflicted, failed, status)
			if status != "suspended" && status != "enrolled" {
				t.Fatalf("level %s: final status %q is neither state", level.name, status)
			}
			if saved+conflicted+failed != 2 {
				t.Fatalf("level %s: outcomes did not account for both writers", level.name)
			}
			if saved == 2 {
				t.Fatalf("level %s: both writers applied the same expected-state update", level.name)
			}
		})
	}
}

// TestUpdateWithoutTheExpectedStateGuardDependsOnIsolation measures the negative
// control: the same two writers, but the update does NOT compare the expected
// state. Then the isolation level decides what happens, and the difference is the
// point of U4.
//
// This is not a recommended path. It exists so the guarantee boundary can say
// what the expected-state comparison is actually buying: at a level that allows a
// lost update the write is silently overwritten; at a level that serializes
// conflicts the same write becomes a failure the caller must retry.
func TestUpdateWithoutTheExpectedStateGuardDependsOnIsolation(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)

	world, _ := loadWorld(t)
	ensureTables(t, writer, world)
	seedFixture(t, writer)
	if _, err := writer.Exec(
		`INSERT INTO public.school_students (student_id, class_id, full_name, score, status)
		 VALUES (107, 2, 'NoGuard', 40.0, 'enrolled')`); err != nil {
		t.Fatalf("seed the unguarded row: %v", err)
	}

	cases := []struct {
		name      string
		isolation sql.IsolationLevel
	}{
		{"read-committed", sql.LevelReadCommitted},
		{"repeatable-read", sql.LevelRepeatableRead},
		{"serializable", sql.LevelSerializable},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			if _, err := writer.Exec(
				`UPDATE public.school_students SET status='enrolled' WHERE student_id=107`); err != nil {
				t.Fatalf("reset: %v", err)
			}
			// Two writers, no expected-state comparison in the WHERE clause. Each
			// reads the row inside its transaction and then writes it.
			type result struct {
				read, wrote string
				err         error
			}
			outcomeOf := make(chan result, 2)
			var gate sync.WaitGroup
			gate.Add(2)
			play := func(id int) {
				gate.Done()
				gate.Wait()
				ctx := context.Background()
				conn, err := sql.Open("pgx", dsn)
				if err != nil {
					outcomeOf <- result{err: err}
					return
				}
				defer conn.Close()
				conn.SetMaxOpenConns(1)
				tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: c.isolation})
				if err != nil {
					outcomeOf <- result{err: err}
					return
				}
				defer tx.Rollback()
				var read string
				if err := tx.QueryRowContext(ctx,
					`SELECT status FROM public.school_students WHERE student_id=107`).Scan(&read); err != nil {
					outcomeOf <- result{err: err}
					return
				}
				time.Sleep(40 * time.Millisecond) // make both transactions overlap
				if _, err := tx.ExecContext(ctx,
					`UPDATE public.school_students SET status=$1 WHERE student_id=107`, "suspended"); err != nil {
					outcomeOf <- result{read: read, err: err}
					return
				}
				if err := tx.Commit(); err != nil {
					outcomeOf <- result{read: read, err: err}
					return
				}
				outcomeOf <- result{read: read, wrote: "suspended"}
			}
			go play(1)
			go play(2)

			committed, refused := 0, 0
			for i := 0; i < 2; i++ {
				got := <-outcomeOf
				if got.err != nil {
					refused++
					t.Logf("level %s: a writer failed: %v", c.name, got.err)
					continue
				}
				committed++
				_ = got
			}
			var status string
			if err := reader.QueryRow(`SELECT status FROM public.school_students WHERE student_id=107`).Scan(&status); err != nil {
				t.Fatalf("read after race: %v", err)
			}
			t.Logf("level %s: committed=%d refused=%d final=%q (no expected-state guard)",
				c.name, committed, refused, status)
			// The split between "both committed" and "one was refused" depends on
			// scheduling, so no particular split is asserted. What holds is that
			// the row is always one of the two written values, and that a refusal
			// is a disabled writer rather than a business outcome.
			if status != "suspended" && status != "enrolled" {
				t.Fatalf("level %s: final status %q is neither state", c.name, status)
			}
			if refused > 0 && committed == 0 {
				t.Fatalf("level %s: every writer was refused, so nothing measured a write", c.name)
			}
			if refused > 0 {
				t.Logf("level %s: the database refused a writer (%d); the caller must retry. "+
					"The split varies with scheduling, so isolation alone does not give a stable business outcome", c.name, refused)
			}
		})
	}
}
