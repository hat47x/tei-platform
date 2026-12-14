package main

import (
	"strings"
	"testing"
	"unicode"
)

// TestNamespaceHelpSummaryLineIsReadable pins the human-readable line that
// introduces a namespace listing. `tei help <namespace>` is the diagnosis a
// caller reads when it does not know which command belongs to a namespace, so
// the identifier and the ledger summary must be separated by a visible
// delimiter and must not carry mojibake or replacement characters.
func TestNamespaceHelpSummaryLineIsReadable(t *testing.T) {
	for _, namespace := range commandSystemCatalog().Namespaces {
		text := namespaceHelpText(namespace)
		want := "namespace: " + namespace.ID + " — " + namespace.Summary
		if !strings.Contains(text, want) {
			t.Errorf("namespace %s summary line is not %q:\n%s", namespace.ID, want, text)
		}
		for _, r := range text {
			if r == '\u2001' || r == '\uFFFD' {
				t.Errorf("namespace %s help contains unreadable character U+%04X:\n%s", namespace.ID, r, text)
				break
			}
			if unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' {
				t.Errorf("namespace %s help contains control character U+%04X", namespace.ID, r)
				break
			}
		}
	}
}
