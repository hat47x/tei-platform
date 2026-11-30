package syntax_test

import (
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// TestCapabilityDetailGuardDeclaration fixes the syntax and the fail-closed
// cases: digest is accepted, an unknown guard and a duplicate declaration are
// rejected, and an omitted guard stays empty rather than defaulting to a guard.
func TestCapabilityDetailGuardDeclaration(t *testing.T) {
	ns, err := syntax.NewParser(`namespace school
capability school.course.save_all {
    input lines school.line
    outcome saved school.course
    effect update school.course
    detailGuard digest
}
`).ParseSemanticFile()
	if err != nil {
		t.Fatalf("parse detailGuard: %v", err)
	}
	if got := ns.Capabilities[0].DetailGuard; got != semantic.DetailGuardDigest {
		t.Fatalf("detailGuard=%q", got)
	}

	for _, source := range []string{
		`namespace school
capability school.course.save_all {
    detailGuard unknown
}
`,
		`namespace school
capability school.course.save_all {
    detailGuard digest
    detailGuard digest
}
`,
	} {
		if _, err := syntax.NewParser(source).ParseSemanticFile(); err == nil {
			t.Fatalf("invalid detailGuard declaration was accepted:\n%s", source)
		}
	}

	ns, err = syntax.NewParser(`namespace school
capability school.course.save_all {
    effect update school.course
}
`).ParseSemanticFile()
	if err != nil {
		t.Fatalf("parse omitted guard: %v", err)
	}
	if got := ns.Capabilities[0].DetailGuard; got != "" {
		t.Fatalf("omitted detailGuard=%q, want empty", got)
	}
}
