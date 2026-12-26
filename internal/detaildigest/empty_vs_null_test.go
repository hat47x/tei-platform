package detaildigest

import (
	"testing"

	"tei/internal/database/persistence"
)

// TestAGenuineEmptyDetailSetIsNotAReadThatFailedAndNotANullValue pins two
// distinctions the four-state question (#6346, #2622) turns on:
//
//   - a detail set that genuinely has ZERO rows digests to a stable value (the
//     digest answers "the set is empty", it does not refuse);
//   - a row whose value is SQL NULL digests to a DIFFERENT value, so "no rows"
//     and "one row holding NULL" are not the same answer;
//   - the digest never takes a coverage verdict, so "could not be established"
//     cannot be smuggled into the digest: that distinction belongs to the
//     coverage statement, not to the hash.
func TestAGenuineEmptyDetailSetIsNotAReadThatFailedAndNotANullValue(t *testing.T) {
	columns := []Column{
		{Attribute: "school.enrollment.status", Storage: persistence.StorageVarchar},
		{Attribute: "school.enrollment.counted_on", Storage: persistence.StorageDate},
	}

	// 正常0件: no rows at all. This is an answer, not a failure.
	empty, err := Of(columns, nil)
	if err != nil {
		t.Fatalf("a genuinely empty detail set was refused: %v", err)
	}
	if empty == "" {
		t.Fatalf("a genuinely empty detail set digested to nothing")
	}
	emptyAgain, err := Of(columns, nil)
	if err != nil {
		t.Fatalf("re-reading the empty set failed: %v", err)
	}
	if empty != emptyAgain {
		t.Fatalf("the empty set is not stable: %s then %s", empty, emptyAgain)
	}

	// NULL: one row whose values are SQL NULL. It must not be the empty set.
	nullRow, err := Of(columns, []Row{{nil, nil}})
	if err != nil {
		t.Fatalf("a NULL value was refused: %v", err)
	}
	if nullRow == empty {
		t.Fatalf("a row of NULLs hashed the same as zero rows (%s); NULL and no-rows are different answers", empty)
	}

	// A row with a value must not be the NULL row either.
	valued, err := Of(columns, []Row{{pointerOf("active"), nil}})
	if err != nil {
		t.Fatalf("a valued row was refused: %v", err)
	}
	if valued == nullRow {
		t.Fatalf("a valued row hashed the same as a NULL row (%s)", nullRow)
	}
	t.Logf("empty=%s nullRow=%s valued=%s", empty, nullRow, valued)
}
