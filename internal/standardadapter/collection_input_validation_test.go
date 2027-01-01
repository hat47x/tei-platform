package standardadapter_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"tei/internal/database/persistence"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/standardadapter"
)

// These expectations are written from the REVIEW B4 rule (#8363), not from the
// adapter's implementation: the replacement rows are the caller's words, so a
// word the declaration does not declare, a required word that is missing or
// null, a parent that contradicts the caller's own parent, and a value whose
// declared storage type has no canonical form are REFUSED WITH THEIR REASON.
// Before that rule the adapter overwrote the parent silently, ignored unknown
// attributes, and handed unchecked values to SQL.

// invokeWithRows seeds one stored enrollment, states the digest of that stored
// set, and runs the save with the given replacement set. The refusal (or the
// result) is returned together with the row count an independent read sees.
func invokeWithRows(t *testing.T, adapter *standardadapter.CollectionAdapter, reader *sql.DB, rows []any) (error, int) {
	t.Helper()
	digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}
	input := map[string]any{
		"school.course.course_id":   int64(1),
		"detail_digest":             digest,
		"school.course.enrollments": rows,
	}
	_, saveErr := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", input)
	var count int
	if err := reader.QueryRow(`SELECT count(*) FROM enrollments WHERE course_id = 1`).Scan(&count); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	return saveErr, count
}

func seedOneEnrollment(t *testing.T, writer *sql.DB) {
	t.Helper()
	if _, err := writer.Exec(`INSERT INTO enrollments VALUES (10, 1, 500, 'enrolled')`); err != nil {
		t.Fatalf("seed the stored set: %v", err)
	}
}

func codeOfCollectionInput(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var refusal *standardadapter.CollectionInputError
	if !errors.As(err, &refusal) {
		t.Fatalf("the refusal is not a CollectionInputError: %v", err)
	}
	return refusal.Code
}

// TestTheReplacementRowsAreCheckedAgainstTheDeclaration fixes each refusal and
// the fact that a refusal writes nothing: the stored set is the one the caller
// read.
func TestTheReplacementRowsAreCheckedAgainstTheDeclaration(t *testing.T) {
	validRow := func(id, student int64) map[string]any {
		return map[string]any{
			"school.enrollment.enrollment_id": id,
			"school.enrollment.student_id":    student,
			"school.enrollment.status":        "enrolled",
		}
	}
	cases := []struct {
		name string
		rows []any
		code string
	}{
		{
			name: "an attribute the detail Data does not declare",
			rows: []any{map[string]any{
				"school.enrollment.enrollment_id": int64(11),
				"school.enrollment.student_id":    int64(501),
				"school.enrollment.status":        "enrolled",
				"school.enrollment.observer_note": "x",
			}},
			code: "COLLECTION_INPUT_UNKNOWN_ATTRIBUTE",
		},
		{
			name: "a row that does not state its key",
			rows: []any{map[string]any{
				"school.enrollment.student_id": int64(501),
				"school.enrollment.status":     "enrolled",
			}},
			code: "COLLECTION_INPUT_KEY_MISSING",
		},
		{
			name: "a key stated as null",
			rows: []any{map[string]any{
				"school.enrollment.enrollment_id": nil,
				"school.enrollment.student_id":    int64(501),
				"school.enrollment.status":        "enrolled",
			}},
			code: "COLLECTION_INPUT_KEY_NULL",
		},
		{
			name: "a non-key required attribute stated as null",
			rows: []any{map[string]any{
				"school.enrollment.enrollment_id": int64(11),
				"school.enrollment.student_id":    nil,
				"school.enrollment.status":        "enrolled",
			}},
			code: "COLLECTION_INPUT_NULL_REQUIRED",
		},
		{
			name: "two rows that repeat the same key",
			rows: []any{validRow(11, 501), validRow(11, 502)},
			code: "COLLECTION_INPUT_KEY_DUPLICATE",
		},
		{
			name: "a parent key that contradicts the caller's own parent",
			rows: []any{map[string]any{
				"school.enrollment.enrollment_id": int64(11),
				"school.enrollment.course_id":     int64(2),
				"school.enrollment.student_id":    int64(501),
				"school.enrollment.status":        "enrolled",
			}},
			code: "COLLECTION_INPUT_FK_MISMATCH",
		},
		{
			name: "a value whose declared storage type has no canonical form",
			rows: []any{map[string]any{
				"school.enrollment.enrollment_id": int64(11),
				"school.enrollment.student_id":    501.5,
				"school.enrollment.status":        "enrolled",
			}},
			code: "COLLECTION_INPUT_VALUE_TYPE",
		},
		{
			name: "a text attribute given a number",
			rows: []any{map[string]any{
				"school.enrollment.enrollment_id": int64(11),
				"school.enrollment.student_id":    int64(501),
				"school.enrollment.status":        123,
			}},
			code: "COLLECTION_INPUT_VALUE_TYPE",
		},
		{
			name: "a row that is not an object",
			rows: []any{"not-an-object"},
			code: "COLLECTION_INPUT_ROW_SHAPE",
		},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			writer, reader := openCollectionDatabase(t)
			adapter := newCollection(t, writer)
			seedOneEnrollment(t, writer)

			saveErr, count := invokeWithRows(t, adapter, reader, c.rows)
			if code := codeOfCollectionInput(t, saveErr); code != c.code {
				t.Fatalf("refusal code = %q (err=%v), want %q", code, saveErr, c.code)
			}
			if count != 1 {
				t.Fatalf("a refused save changed the stored set: %d rows, want the seeded 1", count)
			}
		})
	}

	t.Run("the declaration's own values apply", func(t *testing.T) {
		writer, reader := openCollectionDatabase(t)
		adapter := newCollection(t, writer)
		seedOneEnrollment(t, writer)

		// The parent key may be STATED as the same value (it is checked, not
		// overwritten); an integer stated as text is one canonical value.
		rows := []any{
			map[string]any{
				"school.enrollment.enrollment_id": int64(11),
				"school.enrollment.course_id":     int64(1),
				"school.enrollment.student_id":    "501",
				"school.enrollment.status":        "enrolled",
			},
			validRow(12, 502),
		}
		saveErr, count := invokeWithRows(t, adapter, reader, rows)
		if saveErr != nil {
			t.Fatalf("a declaration-conforming save was refused: %v", saveErr)
		}
		if count != 2 {
			t.Fatalf("stored rows=%d, want the 2 the caller stated", count)
		}
		var student int64
		if err := reader.QueryRow(`SELECT student_id FROM enrollments WHERE enrollment_id = 11`).Scan(&student); err != nil {
			t.Fatalf("independent read of the canonicalized value: %v", err)
		}
		if student != 501 {
			t.Fatalf("student_id = %d, want 501 (the canonical value of the stated text)", student)
		}
	})
}

// TestAnUpdateThatOmitsAnOptionalColumnIsRefused fixes #8095 decision 3: an
// UPDATE cannot prove that an omitted optional column would end with the same
// value as an INSERT, so it is refused with its own code instead of silently
// writing NULL or the stored value. The stored row is unchanged.
func TestAnUpdateThatOmitsAnOptionalColumnIsRefused(t *testing.T) {
	world := collectionWorld()
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData != "school.enrollment" {
			continue
		}
		for j := range world.Persistence[i].Columns {
			if world.Persistence[i].Columns[j].Attribute == "school.enrollment.status" {
				world.Persistence[i].Columns[j].Nullability = persistence.Optional
			}
		}
	}
	writer, reader := openCollectionDatabase(t)
	adapter, err := standardadapter.NewCollection(world, writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose the collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	seedOneEnrollment(t, writer)

	saveErr, count := invokeWithRows(t, adapter, reader, []any{map[string]any{
		"school.enrollment.enrollment_id": int64(10),
		"school.enrollment.student_id":    int64(500),
	}})
	if code := codeOfCollectionInput(t, saveErr); code != "COLLECTION_INPUT_UPDATE_OMITS_COLUMN" {
		t.Fatalf("refusal code=%q err=%v, want COLLECTION_INPUT_UPDATE_OMITS_COLUMN", code, saveErr)
	}
	if count != 1 {
		t.Fatalf("a refused update changed the stored set: %d rows", count)
	}
}

// TestAnUpdateThatOmitsAnOptionalColumnIsRefused fixes #8095 decision 3: an
// UPDATE cannot prove that an omitted optional column would end with the same
// value as an INSERT, so it is refused with its own code instead of silently
// writing NULL or the stored value. The stored row is unchanged.
