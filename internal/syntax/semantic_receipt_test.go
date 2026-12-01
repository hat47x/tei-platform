package syntax_test

import (
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// TestCapabilityReceiptDeclaration fixes the syntax and the fail-closed cases:
// `required` is accepted, an unknown value and a duplicate declaration are
// rejected, and an omitted receipt stays empty rather than defaulting to one.
func TestCapabilityReceiptDeclaration(t *testing.T) {
	ns, err := syntax.NewParser(`namespace school
capability school.course.save_all {
    input lines school.line
    outcome saved school.course
    effect update school.course
    receipt required
}
`).ParseSemanticFile()
	if err != nil {
		t.Fatalf("parse receipt: %v", err)
	}
	if got := ns.Capabilities[0].Receipt; got != semantic.ReceiptRequired {
		t.Fatalf("receipt=%q", got)
	}

	for _, source := range []string{
		`namespace school
capability school.course.save_all {
    receipt unknown
}
`,
		`namespace school
capability school.course.save_all {
    receipt required
    receipt required
}
`,
	} {
		if _, err := syntax.NewParser(source).ParseSemanticFile(); err == nil {
			t.Fatalf("invalid receipt declaration was accepted:\n%s", source)
		}
	}

	ns, err = syntax.NewParser(`namespace school
capability school.course.save_all {
    effect update school.course
}
`).ParseSemanticFile()
	if err != nil {
		t.Fatalf("parse omitted receipt: %v", err)
	}
	if got := ns.Capabilities[0].Receipt; got != "" {
		t.Fatalf("omitted receipt=%q, want empty", got)
	}
}
