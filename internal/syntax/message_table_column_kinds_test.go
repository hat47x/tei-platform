package syntax

import "testing"

// A message table column is named by a declared word, and the reader branches
// on it; the repository's constant coverage ratchet needs a test that names
// each one. The expectation is the literal, so a rename fails here.
func TestMessageTableColumnKindsAreTheDeclaredWords(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind MessageTableColumnKind
		want string
	}{
		{"id", MessageColumnID, "id"},
		{"kind", MessageColumnKind, "kind"},
		{"text", MessageColumnText, "text"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if string(tc.kind) != tc.want {
				t.Fatalf("kind = %q, want %q", string(tc.kind), tc.want)
			}
		})
	}
}
