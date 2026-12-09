package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

// A bundle entry lists plugins the bundle always contains, so it has no
// `optional` flag. Writing the flag where the plugin id belongs is a mistake,
// and the parser has to name the flag rather than the token after it.
//
// Measured on 2026-12-09 before the fix: `plugin optional tei.x ^1` inside a
// bundle was refused at the caret position ("unexpected token
// \"tei.runtime.absent\""), which is a token the author never placed there.
func TestABundleEntryRefusesOptionalAndNamesTheFlag(t *testing.T) {
	_, err := syntax.NewParser(`bundle tei.bundle.probe v1.0.0 {
        plugin optional tei.runtime.absent ^1
    }`).ParseBundle()
	if err == nil {
		t.Fatal("a bundle entry accepted `optional`; the flag would be dropped silently")
	}
	message := err.Error()
	if !strings.Contains(message, "optional") {
		t.Fatalf("the refusal does not name the flag the author wrote: %v", err)
	}
	if !strings.Contains(message, "requires capability optional") {
		t.Fatalf("the refusal does not name the form that accepts the flag: %v", err)
	}
}

// A bundle without the flag still parses, so the refusal above cannot be bought
// by rejecting the entry shape.
func TestABundleEntryWithoutOptionalStillParses(t *testing.T) {
	b, err := syntax.NewParser(`bundle tei.bundle.probe v1.0.0 {
        plugin tei.runtime.reference ^1
    }`).ParseBundle()
	if err != nil {
		t.Fatalf("a plain bundle entry was refused: %v", err)
	}
	if len(b.Plugins) != 1 || b.Plugins[0].CompatibleMajor != 1 {
		t.Fatalf("bundle: %#v", b)
	}
}
