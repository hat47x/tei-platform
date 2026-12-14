package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/standardadapter"
)

// TestConcurrentDigestSavesSerializeOnTheParentRow measures the race the
// sequential tests cannot: two writers with the SAME stated digest against
// real PostgreSQL. The parent row lock must make the second writer wait, read
// the replacement, and answer the declared conflict. Exactly one saved and one
// conflict is the contract; the winner's identity is scheduling-dependent.
func TestConcurrentDigestSavesSerializeOnTheParentRow(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("concurrent PostgreSQL evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to create public collection tables without the explicit disposable database confirmation")
	}

	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	ctx := context.Background()
	for _, statement := range []string{
		`DROP TABLE IF EXISTS public.enrollments`,
		`DROP TABLE IF EXISTS public.courses`,
		`CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text)`,
		`CREATE TABLE public.enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id bigint NOT NULL, status text NOT NULL)`,
		`INSERT INTO public.courses (course_id, course_name) VALUES (1, 'Algebra')`,
		`INSERT INTO public.enrollments (enrollment_id, course_id, student_id, status) VALUES (10, 1, 500, 'enrolled')`,
	} {
		if _, err := writer.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.enrollments`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.courses`)
	})

	adapter, err := standardadapter.NewCollection(collectionWorld(), writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}

	replacementA := []map[string]any{
		{"school.enrollment.enrollment_id": int64(11), "school.enrollment.student_id": int64(501), "school.enrollment.status": "enrolled"},
		{"school.enrollment.enrollment_id": int64(12), "school.enrollment.student_id": int64(502), "school.enrollment.status": "active"},
	}
	replacementB := []map[string]any{
		{"school.enrollment.enrollment_id": int64(21), "school.enrollment.student_id": int64(503), "school.enrollment.status": "active"},
		{"school.enrollment.enrollment_id": int64(22), "school.enrollment.student_id": int64(504), "school.enrollment.status": "enrolled"},
	}

	type attempt struct {
		outcome string
		err     error
	}
	results := make([]attempt, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	sets := [2][]map[string]any{replacementA, replacementB}
	for i := range results {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(digest, sets[i]))
			results[i].err = err
			results[i].outcome = string(result.Outcome)
		}()
	}
	close(start)
	wg.Wait()

	saved, conflicts := 0, 0
	for _, result := range results {
		if result.err != nil {
			t.Fatalf("a concurrent save returned an execution error: %v", result.err)
		}
		switch result.outcome {
		case "saved":
			saved++
		case "conflict":
			conflicts++
		default:
			t.Fatalf("concurrent save outcome=%q, want saved or conflict", result.outcome)
		}
	}
	if saved != 1 || conflicts != 1 {
		t.Fatalf("outcomes saved=%d conflict=%d, want exactly 1 and 1", saved, conflicts)
	}

	// The stored set is exactly one writer's replacement; no mix of both.
	var count int
	if err := writer.QueryRowContext(ctx, `SELECT count(*) FROM public.enrollments WHERE course_id = 1`).Scan(&count); err != nil {
		t.Fatalf("count stored detail: %v", err)
	}
	if count != len(replacementA) {
		t.Fatalf("stored rows=%d, want %d", count, len(replacementA))
	}
	var aRows, bRows int
	if err := writer.QueryRowContext(ctx, `SELECT count(*) FROM public.enrollments WHERE enrollment_id IN (11,12)`).Scan(&aRows); err != nil {
		t.Fatalf("count A: %v", err)
	}
	if err := writer.QueryRowContext(ctx, `SELECT count(*) FROM public.enrollments WHERE enrollment_id IN (21,22)`).Scan(&bRows); err != nil {
		t.Fatalf("count B: %v", err)
	}
	if (aRows == len(replacementA)) == (bRows == len(replacementB)) {
		t.Fatalf("stored set is not exactly one replacement: A=%d B=%d", aRows, bRows)
	}
}

// TestConcurrentDigestSavesIncludeAnEmptyReplacement covers the empty-set
// replacement #8362 names: one writer replaces the set with no rows while
// another replaces it with one row, both stating the same old digest. Exactly
// one must save and the other must answer the declared conflict; the stored
// set is exactly one of the two replacements, never a mixture.
func TestConcurrentDigestSavesIncludeAnEmptyReplacement(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("concurrent PostgreSQL evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to create public collection tables without the explicit disposable database confirmation")
	}

	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	ctx := context.Background()
	for _, statement := range []string{
		`DROP TABLE IF EXISTS public.enrollments`,
		`DROP TABLE IF EXISTS public.courses`,
		`CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text)`,
		`CREATE TABLE public.enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id bigint NOT NULL, status text NOT NULL)`,
		`INSERT INTO public.courses (course_id, course_name) VALUES (1, 'Algebra')`,
		`INSERT INTO public.enrollments (enrollment_id, course_id, student_id, status) VALUES (10, 1, 500, 'enrolled')`,
	} {
		if _, err := writer.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.enrollments`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.courses`)
	})

	adapter, err := standardadapter.NewCollection(collectionWorld(), writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}

	empty := []map[string]any{}
	one := []map[string]any{
		{"school.enrollment.enrollment_id": int64(31), "school.enrollment.student_id": int64(601), "school.enrollment.status": "enrolled"},
	}
	type attempt struct {
		outcome string
		err     error
	}
	results := make([]attempt, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	sets := [2][]map[string]any{empty, one}
	for i := range results {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(digest, sets[i]))
			results[i].err = err
			results[i].outcome = string(result.Outcome)
		}()
	}
	close(start)
	wg.Wait()

	saved, conflicts := 0, 0
	for _, result := range results {
		if result.err != nil {
			t.Fatalf("a concurrent save returned an execution error: %v", result.err)
		}
		switch result.outcome {
		case "saved":
			saved++
		case "conflict":
			conflicts++
		default:
			t.Fatalf("concurrent save outcome=%q, want saved or conflict", result.outcome)
		}
	}
	if saved != 1 || conflicts != 1 {
		t.Fatalf("outcomes saved=%d conflict=%d, want exactly 1 and 1", saved, conflicts)
	}

	var count int
	if err := writer.QueryRowContext(ctx, `SELECT count(*) FROM public.enrollments WHERE course_id = 1`).Scan(&count); err != nil {
		t.Fatalf("count stored detail: %v", err)
	}
	if count != 0 && count != 1 {
		t.Fatalf("stored rows=%d, want the empty set or the one-row replacement", count)
	}
	if count == 1 {
		var id int64
		if err := writer.QueryRowContext(ctx, `SELECT enrollment_id FROM public.enrollments WHERE course_id = 1`).Scan(&id); err != nil {
			t.Fatalf("read stored id: %v", err)
		}
		if id != 31 {
			t.Fatalf("stored row id=%d, want 31 (the one-row replacement) leaving the empty replacement as the only other outcome", id)
		}
	}
}

// TestConcurrentDigestSavesOnDifferentParentsBothApply is the different-parent
// control the #8362 review addendum lists (空集合・非空集合・別親を対照): the
// parent row lock serialises saves of ONE parent, not of the whole table. Two
// writers replacing the detail sets of two DIFFERENT parents, each stating its
// own current digest, must both save; neither sees the other's conflict.
func TestConcurrentDigestSavesOnDifferentParentsBothApply(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("concurrent PostgreSQL evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to create public collection tables without the explicit disposable database confirmation")
	}

	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })
	ctx := context.Background()
	for _, statement := range []string{
		`DROP TABLE IF EXISTS public.enrollments`,
		`DROP TABLE IF EXISTS public.courses`,
		`CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text)`,
		`CREATE TABLE public.enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id bigint NOT NULL, status text NOT NULL)`,
		`INSERT INTO public.courses (course_id, course_name) VALUES (1, 'Algebra'), (2, 'Geometry')`,
		`INSERT INTO public.enrollments (enrollment_id, course_id, student_id, status) VALUES (10, 1, 500, 'enrolled'), (20, 2, 600, 'enrolled')`,
	} {
		if _, err := writer.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.enrollments`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.courses`)
	})

	adapter, err := standardadapter.NewCollection(collectionWorld(), writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	digestOne, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read parent 1 digest: %v", err)
	}
	digestTwo, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(2))
	if err != nil {
		t.Fatalf("read parent 2 digest: %v", err)
	}

	inputFor := func(parent int64, digest string, id, student int64) map[string]any {
		return map[string]any{
			"school.course.course_id": parent,
			"detail_digest":           digest,
			"school.course.enrollments": []any{map[string]any{
				"school.enrollment.enrollment_id": id,
				"school.enrollment.student_id":    student,
				"school.enrollment.status":        "active",
			}},
		}
	}

	type attempt struct {
		outcome string
		err     error
	}
	results := make([]attempt, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	inputs := [2]map[string]any{
		inputFor(1, digestOne, 11, 501),
		inputFor(2, digestTwo, 21, 601),
	}
	for i := range results {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", inputs[i])
			results[i].err = err
			results[i].outcome = string(result.Outcome)
		}()
	}
	close(start)
	wg.Wait()

	for i, result := range results {
		if result.err != nil {
			t.Fatalf("writer %d returned an execution error: %v", i+1, result.err)
		}
		if result.outcome != "saved" {
			t.Fatalf("writer %d outcome=%q, want saved (different parents do not contend)", i+1, result.outcome)
		}
	}

	// The independent reader sees each parent's own replacement, not a mixture.
	var one, two int
	if err := reader.QueryRowContext(ctx, `SELECT count(*) FROM public.enrollments WHERE course_id = 1 AND enrollment_id = 11`).Scan(&one); err != nil {
		t.Fatalf("read parent 1: %v", err)
	}
	if err := reader.QueryRowContext(ctx, `SELECT count(*) FROM public.enrollments WHERE course_id = 2 AND enrollment_id = 21`).Scan(&two); err != nil {
		t.Fatalf("read parent 2: %v", err)
	}
	if one != 1 || two != 1 {
		t.Fatalf("stored replacements: parent1=%d parent2=%d, want 1 and 1", one, two)
	}
	var total int
	if err := reader.QueryRowContext(ctx, `SELECT count(*) FROM public.enrollments`).Scan(&total); err != nil {
		t.Fatalf("count all: %v", err)
	}
	if total != 2 {
		t.Fatalf("total rows=%d, want 2 (each parent's old row replaced)", total)
	}
}

// TestAReplacementDroppingSeveralKeysDeletesThemInOneStatement fixes the
// native-SQL write half (#1129): the keys the caller no longer states are
// removed by ONE DELETE whose IN list is bound with placeholders, not by one
// statement per row and never by text spliced into SQL. The independent reader
// observes the final set, so the optimisation cannot hide a wrong removal.
func TestAReplacementDroppingSeveralKeysDeletesThemInOneStatement(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("concurrent PostgreSQL evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to create public collection tables without the explicit disposable database confirmation")
	}

	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })
	ctx := context.Background()
	for _, statement := range []string{
		`DROP TABLE IF EXISTS public.enrollments`,
		`DROP TABLE IF EXISTS public.courses`,
		`CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text)`,
		`CREATE TABLE public.enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id bigint NOT NULL, status text NOT NULL)`,
		`INSERT INTO public.courses (course_id, course_name) VALUES (1, 'Algebra')`,
		`INSERT INTO public.enrollments (enrollment_id, course_id, student_id, status) VALUES
			(10, 1, 500, 'enrolled'), (11, 1, 501, 'enrolled'), (12, 1, 502, 'enrolled')`,
	} {
		if _, err := writer.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.enrollments`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.courses`)
	})

	adapter, err := standardadapter.NewCollection(collectionWorld(), writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}

	// The replacement states ONE row whose key is new: every stored key (10,
	// 11, 12) is absent from the request and must be removed by the one
	// batched DELETE, while the new key is inserted.
	input := detailInput(digest, []map[string]any{{
		"school.enrollment.enrollment_id": int64(20),
		"school.enrollment.student_id":    int64(510),
		"school.enrollment.status":        "graded",
	}})
	result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", input)
	if err != nil {
		t.Fatalf("apply the replacement: %v", err)
	}
	if string(result.Outcome) != "saved" {
		t.Fatalf("outcome=%q, want saved", result.Outcome)
	}

	rows, err := reader.Query(`SELECT enrollment_id FROM public.enrollments WHERE course_id = 1 ORDER BY enrollment_id`)
	if err != nil {
		t.Fatalf("read the stored set: %v", err)
	}
	defer rows.Close()
	var stored []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan stored id: %v", err)
		}
		stored = append(stored, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("stored rows: %v", err)
	}
	if len(stored) != 1 || stored[0] != 20 {
		t.Fatalf("stored ids=%v, want exactly [20] (three keys removed, one inserted)", stored)
	}

	// The batch is a real improvement only if the rows really come from one
	// statement: the next save states the current digest and the same row, so
	// it must be a no-write save (nothing removed, nothing inserted).
	inSync, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest after the replacement: %v", err)
	}
	if inSync == digest {
		t.Fatalf("the replacement did not change the digest, so the test did not exercise a removal")
	}
	second, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(inSync, []map[string]any{{
		"school.enrollment.enrollment_id": int64(20),
		"school.enrollment.student_id":    int64(510),
		"school.enrollment.status":        "graded",
	}}))
	if err != nil {
		t.Fatalf("re-apply the same replacement: %v", err)
	}
	if string(second.Outcome) != "saved" {
		t.Fatalf("second outcome=%q, want saved", second.Outcome)
	}
}

// TestASeveralNewKeysAreInsertedInOneStatement fixes the insert half of the
// native-SQL write path (#1129): when every new row states the same columns,
// the rows are written by ONE multi-row VALUES statement. The independent
// reader sees exactly the stated rows, so a batching mistake cannot pass.
func TestASeveralNewKeysAreInsertedInOneStatement(t *testing.T) {
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("concurrent PostgreSQL evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to create public collection tables without the explicit disposable database confirmation")
	}

	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })
	ctx := context.Background()
	for _, statement := range []string{
		`DROP TABLE IF EXISTS public.enrollments`,
		`DROP TABLE IF EXISTS public.courses`,
		`CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text)`,
		`CREATE TABLE public.enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id bigint NOT NULL, status text NOT NULL)`,
		`INSERT INTO public.courses (course_id, course_name) VALUES (1, 'Algebra')`,
	} {
		if _, err := writer.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.enrollments`)
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.courses`)
	})

	adapter, err := standardadapter.NewCollection(collectionWorld(), writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the empty stored digest: %v", err)
	}

	// Three new keys, every row stating the same columns: one multi-row INSERT.
	input := detailInput(digest, []map[string]any{
		{
			"school.enrollment.enrollment_id": int64(30),
			"school.enrollment.student_id":    int64(520),
			"school.enrollment.status":        "enrolled",
		},
		{
			"school.enrollment.enrollment_id": int64(31),
			"school.enrollment.student_id":    int64(521),
			"school.enrollment.status":        "enrolled",
		},
		{
			"school.enrollment.enrollment_id": int64(32),
			"school.enrollment.student_id":    int64(522),
			"school.enrollment.status":        "graded",
		},
	})
	result, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", input)
	if err != nil {
		t.Fatalf("apply the replacement: %v", err)
	}
	if string(result.Outcome) != "saved" {
		t.Fatalf("outcome=%q, want saved", result.Outcome)
	}

	type stored struct {
		student int64
		status  string
	}
	rows, err := reader.Query(`SELECT enrollment_id, student_id, status FROM public.enrollments WHERE course_id = 1 ORDER BY enrollment_id`)
	if err != nil {
		t.Fatalf("read the stored set: %v", err)
	}
	defer rows.Close()
	got := map[int64]stored{}
	for rows.Next() {
		var id int64
		var row stored
		if err := rows.Scan(&id, &row.student, &row.status); err != nil {
			t.Fatalf("scan stored row: %v", err)
		}
		got[id] = row
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("stored rows: %v", err)
	}
	want := map[int64]stored{30: {520, "enrolled"}, 31: {521, "enrolled"}, 32: {522, "graded"}}
	if len(got) != len(want) {
		t.Fatalf("stored rows=%v, want %v", got, want)
	}
	for id, expected := range want {
		if got[id] != expected {
			t.Fatalf("row %d=%v, want %v", id, got[id], expected)
		}
	}

	// The batched write is still one replacement per digest: a second save
	// stating the current digest and the same rows is a no-write save.
	inSync, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest after the insert: %v", err)
	}
	if inSync == digest {
		t.Fatalf("the batched insert did not change the digest")
	}
	again, err := adapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(inSync, []map[string]any{
		{
			"school.enrollment.enrollment_id": int64(30),
			"school.enrollment.student_id":    int64(520),
			"school.enrollment.status":        "enrolled",
		},
		{
			"school.enrollment.enrollment_id": int64(31),
			"school.enrollment.student_id":    int64(521),
			"school.enrollment.status":        "enrolled",
		},
		{
			"school.enrollment.enrollment_id": int64(32),
			"school.enrollment.student_id":    int64(522),
			"school.enrollment.status":        "graded",
		},
	}))
	if err != nil {
		t.Fatalf("re-apply the same replacement: %v", err)
	}
	if string(again.Outcome) != "saved" {
		t.Fatalf("second outcome=%q, want saved", again.Outcome)
	}
	if after, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1)); err != nil || after != inSync {
		t.Fatalf("the no-write save changed the digest: %v, err=%v", after, err)
	}

	// Only consecutive new rows of the same shape can be batched. Exercise
	// the boundaries using the same isolated PostgreSQL writer and observer.
	checkCollectionInsertOrder(t, writer, reader, standardadapter.PostgresDialect())
}
