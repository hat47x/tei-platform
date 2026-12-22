package dslsurface

import (
	"path/filepath"
	"testing"
)

// The presence and truth families are also checked from checked-in fixtures with
// a hand-written expected file. The row set carries all three cell states:
// a value, an absent cell (null) and an unread cell, so the answer per family
// is fixed in data rather than only in the inline test bodies.
func TestValuesFromFixtures(t *testing.T) {
	checkExpectedFile(t,
		filepath.Join("fixtures", "values.demo.dsl"),
		"rows.values.json",
		filepath.Join("fixtures", "expected.values.json"))
}
