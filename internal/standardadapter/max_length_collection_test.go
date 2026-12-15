package standardadapter_test

import (
	"strings"
	"testing"

	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/standardadapter"
)

// #6939: the detail rows of a collection save are the caller's words too, so a
// detail attribute over its declared semantic max-length is refused as an input
// error before the DELETE, and the stored set stays as the caller read it.
func TestDetailRowOverTheSemanticMaxLengthIsRefusedAndWritesNothing(t *testing.T) {
	cases := []struct {
		name   string
		status string
		accept bool
	}{
		{"3 ASCII", "abc", true},
		{"4 ASCII", "abcd", false},
		{"3 kana", strings.Repeat("あ", 3), true},
		{"4 kana", strings.Repeat("あ", 4), false},
		{"3 astral", strings.Repeat("😀", 3), true},
		{"4 astral", strings.Repeat("😀", 4), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			writer, reader := openCollectionDatabase(t)
			adapter, err := standardadapter.NewCollection(withMaxLength(collectionWorld(), "school.enrollment.status", 3), writer, sqlitedialect.NewDialect(), "school_core")
			if err != nil {
				t.Fatalf("compose collection adapter: %v", err)
			}
			adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
			seedOneEnrollment(t, writer)

			saveErr, count := invokeWithRows(t, adapter, reader, []any{map[string]any{
				"school.enrollment.enrollment_id": int64(11),
				"school.enrollment.student_id":    int64(501),
				"school.enrollment.status":        c.status,
			}})
			if c.accept {
				var stored string
				if saveErr != nil || count != 1 {
					t.Fatalf("within the max-length: err=%v rows=%d, want accepted and the 1 replacement row", saveErr, count)
				}
				if err := reader.QueryRow(`SELECT status FROM enrollments WHERE enrollment_id = 11`).Scan(&stored); err != nil || stored != c.status {
					t.Fatalf("stored=%q err=%v, want %q", stored, err, c.status)
				}
				return
			}
			if code := codeOfCollectionInput(t, saveErr); code != "INPUT_VALUE_EXCEEDS_MAX_LENGTH" {
				t.Fatalf("refusal code=%q (err=%v), want INPUT_VALUE_EXCEEDS_MAX_LENGTH", code, saveErr)
			}
			var status string
			if err := reader.QueryRow(`SELECT status FROM enrollments WHERE enrollment_id = 10`).Scan(&status); err != nil || status != "enrolled" || count != 1 {
				t.Fatalf("a refused save changed the stored set: status=%q rows=%d err=%v", status, count, err)
			}
		})
	}
}
