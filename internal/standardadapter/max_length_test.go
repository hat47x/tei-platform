package standardadapter_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

// #6939: the declared semantic max-length is counted in Unicode code points and
// an input over it is an input error BEFORE the database. SQLite does not
// enforce a text length, so a refusal here can only come from the adapter, and
// the independent read proves nothing was written.

func withMaxLength(world ir.World, attribute string, width int) ir.World {
	namespaces := make([]semantic.Namespace, len(world.Semantics))
	copy(namespaces, world.Semantics)
	for i := range namespaces {
		data := make([]semantic.Data, len(namespaces[i].Data))
		copy(data, namespaces[i].Data)
		for j := range data {
			attributes := make([]semantic.Attribute, len(data[j].Attributes))
			copy(attributes, data[j].Attributes)
			for k := range attributes {
				if string(attributes[k].ID) == attribute {
					attributes[k].MaxLength = &width
				}
			}
			data[j].Attributes = attributes
		}
		namespaces[i].Data = data
	}
	world.Semantics = namespaces
	return world
}

func TestInputOverTheSemanticMaxLengthIsRefusedBeforeTheDatabase(t *testing.T) {
	// "あ" is 3 bytes and "😀" is 4 bytes and 2 UTF-16 units: only a code point
	// count gives 20 for twenty of each.
	cases := []struct {
		name   string
		value  string
		accept bool
	}{
		{"20 ASCII", strings.Repeat("a", 20), true},
		{"21 ASCII", strings.Repeat("a", 21), false},
		{"20 kana", strings.Repeat("あ", 20), true},
		{"21 kana", strings.Repeat("あ", 21), false},
		{"20 astral", strings.Repeat("😀", 20), true},
		{"21 astral", strings.Repeat("😀", 21), false},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			writer, reader, _ := openTestDatabase(t)
			adapter, err := standardadapter.New(withMaxLength(testWorld(), "school.student.full_name", 20), writer, sqlitedialect.NewDialect(), "school_core")
			if err != nil {
				t.Fatalf("compose adapter: %v", err)
			}
			_, err = adapter.Invoke(context.Background(), "school.student.register", map[string]any{
				"school.student.student_id": int64(i + 1),
				"school.student.full_name":  c.value,
			})
			var count int
			if qErr := reader.QueryRow(`SELECT count(*) FROM students`).Scan(&count); qErr != nil {
				t.Fatalf("independent read: %v", qErr)
			}
			if c.accept {
				if err != nil || count != 1 {
					t.Fatalf("a value within the max-length: err=%v rows=%d, want accepted and 1 row", err, count)
				}
				return
			}
			var refusal *standardadapter.CollectionInputError
			if !errors.As(err, &refusal) || refusal.Code != "INPUT_VALUE_EXCEEDS_MAX_LENGTH" {
				t.Fatalf("err=%v, want an INPUT_VALUE_EXCEEDS_MAX_LENGTH input error", err)
			}
			if count != 0 {
				t.Fatalf("a refused input wrote %d rows", count)
			}
		})
	}
}

func TestUpdateOverTheSemanticMaxLengthIsRefusedAndTheRowIsUnchanged(t *testing.T) {
	writer, reader, _ := openTestDatabase(t)
	if _, err := writer.Exec(`INSERT INTO students (student_id, full_name, status) VALUES (1, 'Ada', 'new')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	adapter, err := standardadapter.New(withMaxLength(testWorld(), "school.student.status", 3), writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	_, err = adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.status":     "いちにさん",
	})
	var refusal *standardadapter.CollectionInputError
	if !errors.As(err, &refusal) || refusal.Code != "INPUT_VALUE_EXCEEDS_MAX_LENGTH" {
		t.Fatalf("err=%v, want an INPUT_VALUE_EXCEEDS_MAX_LENGTH input error", err)
	}
	var status string
	if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = 1`).Scan(&status); err != nil || status != "new" {
		t.Fatalf("status=%q err=%v, want the unchanged 'new'", status, err)
	}
}

// Real PostgreSQL: the column is varchar(20), so 20 code points are stored and
// read back, and 21 is refused by the adapter (the database is never asked).
func TestMaxLengthAgainstRealPostgresCountsCodePoints(t *testing.T) {
	dsn := os.Getenv("TEI_ADAPTER_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ADAPTER_PG_DSN unset")
	}
	if os.Getenv("TEI_ADAPTER_PG_CONFIRM_ISOLATED") != "tei_adapter_e2e" {
		t.Fatal("refusing to create public.adapter_students without the explicit disposable database confirmation")
	}
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	ctx := context.Background()
	if _, err := writer.ExecContext(ctx, `DROP TABLE IF EXISTS public.adapter_students`); err != nil {
		t.Fatalf("drop leftover table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.adapter_students`)
	})
	if _, err := writer.ExecContext(ctx, `CREATE TABLE public.adapter_students (
		student_id bigint PRIMARY KEY, full_name varchar(20) NOT NULL, score bigint)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	adapter, err := standardadapter.New(withMaxLength(pgTestWorld(), "school.student.full_name", 20), writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	if _, err := adapter.Invoke(ctx, "school.student.register", map[string]any{
		"school.student.student_id": int64(1), "school.student.full_name": strings.Repeat("あ", 20)}); err != nil {
		t.Fatalf("20 code points must be stored by varchar(20): %v", err)
	}
	var stored string
	if err := writer.QueryRowContext(ctx, `SELECT full_name FROM public.adapter_students WHERE student_id = 1`).Scan(&stored); err != nil || stored != strings.Repeat("あ", 20) {
		t.Fatalf("stored=%q err=%v, want 20 kana", stored, err)
	}
	_, err = adapter.Invoke(ctx, "school.student.register", map[string]any{
		"school.student.student_id": int64(2), "school.student.full_name": strings.Repeat("あ", 21)})
	var refusal *standardadapter.CollectionInputError
	if !errors.As(err, &refusal) || refusal.Code != "INPUT_VALUE_EXCEEDS_MAX_LENGTH" {
		t.Fatalf("err=%v, want an input error, not the database's own length error", err)
	}
}

// Combining sequences and astral characters on real PostgreSQL: varchar(20)
// counts code points, so 10 "e + U+0301" pairs (20 code points, 10 graphemes)
// fit and 11 pairs (22) do not; 20 astral characters fit and 21 do not. The
// expectations are computed from the database itself (char_length), not from
// the adapter's counter, and a refusal must come from the adapter.
func TestMaxLengthAgainstRealPostgresCombiningAndAstral(t *testing.T) {
	dsn := os.Getenv("TEI_ADAPTER_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ADAPTER_PG_DSN unset")
	}
	if os.Getenv("TEI_ADAPTER_PG_CONFIRM_ISOLATED") != "tei_adapter_e2e" {
		t.Fatal("refusing to create public.adapter_students without the explicit disposable database confirmation")
	}
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	ctx := context.Background()
	if _, err := writer.ExecContext(ctx, `DROP TABLE IF EXISTS public.adapter_students`); err != nil {
		t.Fatalf("drop leftover table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.adapter_students`)
	})
	if _, err := writer.ExecContext(ctx, `CREATE TABLE public.adapter_students (
		student_id bigint PRIMARY KEY, full_name varchar(20) NOT NULL, score bigint)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	adapter, err := standardadapter.New(withMaxLength(pgTestWorld(), "school.student.full_name", 20), writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	cases := []struct {
		name       string
		value      string
		dbCount    int
		wantAccept bool
	}{
		{"10 combining pairs", strings.Repeat("e\u0301", 10), 20, true},
		{"11 combining pairs", strings.Repeat("e\u0301", 11), 22, false},
		{"20 astral", strings.Repeat("😀", 20), 20, true},
		{"21 astral", strings.Repeat("😀", 21), 21, false},
	}
	for i, c := range cases {
		var counted int
		if err := writer.QueryRowContext(ctx, `SELECT char_length($1::text)`, c.value).Scan(&counted); err != nil || counted != c.dbCount {
			t.Fatalf("%s: the database counts %d (err=%v), want %d", c.name, counted, err, c.dbCount)
		}
		_, err := adapter.Invoke(ctx, "school.student.register", map[string]any{
			"school.student.student_id": int64(i + 1), "school.student.full_name": c.value})
		var stored string
		readErr := writer.QueryRowContext(ctx, `SELECT full_name FROM public.adapter_students WHERE student_id = $1`, i+1).Scan(&stored)
		if c.wantAccept {
			if err != nil || readErr != nil || stored != c.value {
				t.Fatalf("%s: err=%v readErr=%v stored=%q, want stored unchanged", c.name, err, readErr, stored)
			}
			continue
		}
		var refusal *standardadapter.CollectionInputError
		if !errors.As(err, &refusal) || refusal.Code != "INPUT_VALUE_EXCEEDS_MAX_LENGTH" {
			t.Fatalf("%s: err=%v, want an input error, not the database's own length error", c.name, err)
		}
		if !errors.Is(readErr, sql.ErrNoRows) {
			t.Fatalf("%s: a refused input left a row: %v", c.name, readErr)
		}
	}
}
