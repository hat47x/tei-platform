package saveunit

import (
	"os"
	"strings"
	"testing"
)

// TestPostgresDiagnosticCodesAreDeclared pins every diagnostic the PostgreSQL
// saver can emit to the source that declares it. The codes are refusals a caller
// has to tell apart, so a rename or a removal in postgres.go has to fail here
// instead of surfacing as an unexplained code at run time. Each expectation is
// the code literal, not a count, because a count would accept a swap.
func TestPostgresDiagnosticCodesAreDeclared(t *testing.T) {
	source, err := os.ReadFile("postgres.go")
	if err != nil {
		t.Fatal(err)
	}
	declared := string(source)
	for _, code := range []string{
		"SAVE_PG_DECIMAL_WIDTH",
		"SAVE_PG_DELETE_ON_CREATE",
		"SAVE_PG_DELETE_UNSUPPORTED",
		"SAVE_PG_DUPLICATE_MAPPING",
		"SAVE_PG_EMPTY_INSERT",
		"SAVE_PG_EMPTY_UPDATE",
		"SAVE_PG_FIELD_AMBIGUOUS",
		"SAVE_PG_KEY_ATTRIBUTE_UNMAPPED",
		"SAVE_PG_KEY_CONFLICT",
		"SAVE_PG_KEY_EMPTY",
		"SAVE_PG_KEY_LABEL_DUPLICATE",
		"SAVE_PG_KEY_LABEL_EMPTY",
		"SAVE_PG_KEY_MALFORMED",
		"SAVE_PG_KEY_UPDATE_UNSUPPORTED",
		"SAVE_PG_MISSING_REQUIRED",
		"SAVE_PG_NO_COLUMNS",
		"SAVE_PG_NO_DATA",
		"SAVE_PG_NO_DATABASE",
		"SAVE_PG_NO_MAPPING",
		"SAVE_PG_NO_MAPPING_FOR_DATA",
		"SAVE_PG_NO_WORLD",
		"SAVE_PG_READ_FAILED",
		"SAVE_PG_ROWS_AFFECTED",
		"SAVE_PG_TRANSACTION",
		"SAVE_PG_UNKNOWN_FIELD",
		"SAVE_PG_UNSAFE_IDENTIFIER",
		"SAVE_PG_VALUE_TYPE",
		"SAVE_PG_WRITE_FAILED",
	} {
		if !strings.Contains(declared, ""+
			`"`+code+`"`) {
			t.Errorf("postgres.go no longer declares %s", code)
		}
	}
}
