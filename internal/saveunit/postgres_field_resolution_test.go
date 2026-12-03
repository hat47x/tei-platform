package saveunit

// The two diagnostics resolveFieldColumn can raise, reached without a database.
//
// plan/main health: TestEveryDiagnosticCodeIsMentionedByATest reports every
// SAVE_PG_* code it cannot find in a test. resolveFieldColumn decides, from the
// persistence mapping alone, whether a field name names exactly one stored
// column. It never opens a connection, so its two answers are reachable with a
// hand-built mapping and are the two codes that a database-gated test cannot
// reach: SAVE_PG_UNKNOWN_FIELD and SAVE_PG_FIELD_AMBIGUOUS.
//
// The fingerprint of the field name is what makes the second answer possible: a
// mapping may store two columns whose attribute names share a local name, and
// only a canonical name then picks one. This test builds that mapping by hand,
// so the expected answer comes from the rule the mapping states, not from a run.

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

func mappingWithColumns(attributes ...string) persistence.Mapping {
	columns := make([]persistence.ColumnMapping, 0, len(attributes))
	for _, attribute := range attributes {
		columns = append(columns, persistence.ColumnMapping{
			Attribute: core.CanonicalID(attribute),
			Column:    localOf(attribute),
			Storage:   persistence.StorageVarchar,
		})
	}
	return persistence.Mapping{
		ID:           "test_core.thing",
		Database:     "test_core",
		SemanticData: "test.thing",
		Table:        "things",
		Columns:      columns,
	}
}

func localOf(canonical string) string {
	for i := len(canonical) - 1; i >= 0; i-- {
		if canonical[i] == '.' {
			return canonical[i+1:]
		}
	}
	return canonical
}

// A field name that no column stores is refused with its own code, and the code
// names the mapping that would have had to store it. The name is reported so a
// reader can see which field was wrong.
func TestAnUnstoredFieldIsRefusedByItsOwnCode(t *testing.T) {
	mapping := mappingWithColumns("test.thing.thingId", "test.thing.name")

	_, _, err := resolveFieldColumn(mapping, "missing")
	if err == nil {
		t.Fatal("a field the mapping does not store was accepted")
	}
	saveErr, ok := err.(*SaveError)
	if !ok {
		t.Fatalf("the refusal is %T, not a SaveError", err)
	}
	if saveErr.Code != "SAVE_PG_UNKNOWN_FIELD" {
		t.Fatalf("code=%q, want SAVE_PG_UNKNOWN_FIELD", saveErr.Code)
	}
	// The message has to name the field and the mapping, otherwise a reader
	// cannot tell which of the two to fix.
	if !contains(saveErr.Message, `"missing"`) {
		t.Errorf("the message does not name the field: %s", saveErr.Message)
	}
	if !contains(saveErr.Message, "test.thing") {
		t.Errorf("the message does not name the semantic data: %s", saveErr.Message)
	}
}

// A bare name that matches more than one stored column is refused rather than
// resolved to the first one. Resolving it silently would store a value under a
// column the author did not name. This is the answer SAVE_PG_FIELD_AMBIGUOUS is
// declared for: the code is unreachable through a canonical name, because a
// canonical name matches exactly one column.
func TestABareFieldNameMatchingTwoStoredColumnsIsRefused(t *testing.T) {
	// Two columns whose canonical attributes differ but whose local names are
	// the same: only a canonical name picks one of them.
	mapping := mappingWithColumns("test.a.value", "test.b.value")

	_, _, err := resolveFieldColumn(mapping, "value")
	if err == nil {
		t.Fatal("a bare name two columns share was resolved instead of refused")
	}
	saveErr, ok := err.(*SaveError)
	if !ok {
		t.Fatalf("the refusal is %T, not a SaveError", err)
	}
	if saveErr.Code != "SAVE_PG_FIELD_AMBIGUOUS" {
		t.Fatalf("code=%q, want SAVE_PG_FIELD_AMBIGUOUS", saveErr.Code)
	}
	if !contains(saveErr.Message, "2") {
		t.Errorf("the message does not say how many columns matched: %s", saveErr.Message)
	}
}

// The canonical name wins over the local name: a mapping that stores both
// test.a.value and test.b.value still resolves the canonical name to one column,
// and the bare local name is the one that is ambiguous.
func TestACanonicalNamePicksTheStoredColumnItNames(t *testing.T) {
	mapping := mappingWithColumns("test.a.value", "test.b.value")

	column, attribute, err := resolveFieldColumn(mapping, "test.a.value")
	if err != nil {
		t.Fatalf("the canonical name was refused: %v", err)
	}
	if string(attribute) != "test.a.value" {
		t.Fatalf("attribute=%q, want test.a.value", attribute)
	}
	if column.Column != "value" {
		t.Fatalf("column=%q, want value", column.Column)
	}

	// The bare local name is the ambiguous one.
	_, _, err = resolveFieldColumn(mapping, "value")
	if err == nil {
		t.Fatal("the bare local name was resolved although two columns share it")
	}
	if saveErr, ok := err.(*SaveError); ok && saveErr.Code != "SAVE_PG_FIELD_AMBIGUOUS" {
		t.Fatalf("code=%q, want SAVE_PG_FIELD_AMBIGUOUS", saveErr.Code)
	}
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}

// RQ-011 (#6091): a qualified attribute is an identity, not a suffix hint.
// Keep bare-name compatibility but reject another Data's qualified attribute
// even when the local name would uniquely identify a stored column.
func TestWrongQualifiedFieldDoesNotFallBackToLocalName(t *testing.T) {
	mapping := mappingWithColumns("school.roster_line.status")
	mapping.SemanticData = "school.roster_line"

	for _, name := range []string{"school.roster_line.status", "status"} {
		t.Run("accept "+name, func(t *testing.T) {
			_, attribute, err := resolveFieldColumn(mapping, name)
			if err != nil || attribute != "school.roster_line.status" {
				t.Fatalf("name %q: attribute=%q, err=%v", name, attribute, err)
			}
		})
	}

	for _, name := range []string{"school.student.status", "other.roster_line.status", ".status", "school.roster_line.missing"} {
		t.Run("reject "+name, func(t *testing.T) {
			column, attribute, err := resolveFieldColumn(mapping, name)
			saveErr, ok := err.(*SaveError)
			if !ok || saveErr.Code != "SAVE_PG_UNKNOWN_FIELD" {
				t.Fatalf("name %q: expected unknown field, got attribute=%q, err=%v", name, attribute, err)
			}
			if attribute != "" || column.Column != "" {
				t.Fatalf("rejected name %q still resolved a column: %+v", name, column)
			}
			if !contains(saveErr.Message, name) || !contains(saveErr.Message, "school.roster_line") {
				t.Fatalf("refusal lacks field or mapping identity: %s", saveErr.Message)
			}
		})
	}
}
