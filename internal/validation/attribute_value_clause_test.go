package validation

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// valuePtr builds the value clause tri-state: nil means no clause, a pointer to
// the empty string is an explicitly empty value.
func valuePtr(value string) *string { return &value }

// valueClauseTypes is the type table the value-clause tests declare: a
// vocabulary type, an alias that inherits it, a narrower alias with its own
// values, and a text type for the length rule.
func valueClauseTypes() []semantic.Type {
	return []semantic.Type{
		{ID: "std.status", Symbol: "status", Kind: semantic.TypeAlias, Underlying: "std.code", Values: []string{"open", "closed"}},
		{ID: "std.order_status", Symbol: "orderStatus", Kind: semantic.TypeAlias, Underlying: "std.status"},
		{ID: "std.open_status", Symbol: "openStatus", Kind: semantic.TypeAlias, Underlying: "std.status", Values: []string{"open"}},
	}
}

func valueClauseDiagnostics(w ir.World, code string) []Diagnostic {
	var out []Diagnostic
	for _, diagnostic := range Validate(w) {
		if diagnostic.Code == code {
			out = append(out, diagnostic)
		}
	}
	return out
}

func valueClauseWorld(t *testing.T, attributes ...semantic.Attribute) ir.World {
	t.Helper()
	return roleTypeWorld(t, attributes, valueClauseTypes()...)
}

// TestValidateAcceptsADeclaredValueInTheVocabulary fixes the positive case: a
// value the type declares is not reported, so the check does not fire on a
// correct declaration.
func TestValidateAcceptsADeclaredValueInTheVocabulary(t *testing.T) {
	w := valueClauseWorld(t, semantic.Attribute{
		ID: "tax.rate.value", Symbol: "value", TypeRef: "std.status", Value: valuePtr("open"),
	})
	if diagnostics := valueClauseDiagnostics(w, "ATTRIBUTE_VALUE_OUTSIDE_DECLARED_VOCABULARY"); len(diagnostics) != 0 {
		t.Fatalf("diagnostics=%+v", diagnostics)
	}
}

// TestValidateRejectsAValueOutsideTheVocabulary fixes the negative case: the
// diagnostic names the attribute, the value and the declared vocabulary, so an
// author can act without reading the type file.
func TestValidateRejectsAValueOutsideTheVocabulary(t *testing.T) {
	w := valueClauseWorld(t, semantic.Attribute{
		ID: "tax.rate.value", Symbol: "value", TypeRef: "std.status", Value: valuePtr("hold"),
	})
	diagnostics := valueClauseDiagnostics(w, "ATTRIBUTE_VALUE_OUTSIDE_DECLARED_VOCABULARY")
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics=%+v", diagnostics)
	}
	diagnostic := diagnostics[0]
	if diagnostic.Severity != Error {
		t.Fatalf("severity=%q; the repo's own Workspaces declare no value outside a vocabulary, so this is an error", diagnostic.Severity)
	}
	if diagnostic.Subject == nil || diagnostic.Subject.ID != "tax.rate.value" {
		t.Fatalf("diagnostic subject=%+v", diagnostic.Subject)
	}
	for _, part := range []string{`"hold"`, `"open"`, `"closed"`, "std.status"} {
		if !strings.Contains(diagnostic.Message, part) {
			t.Fatalf("message does not contain %q: %s", part, diagnostic.Message)
		}
	}
}

// TestValidateReadsAnInheritedVocabulary fixes the alias case: a declared type
// that states no values of its own uses the vocabulary of the type it refines,
// so the same value is accepted through the alias and the wider one is not
// invented by merging.
func TestValidateReadsAnInheritedVocabulary(t *testing.T) {
	accepted := valueClauseWorld(t, semantic.Attribute{
		ID: "tax.rate.value", Symbol: "value", TypeRef: "std.order_status", Value: valuePtr("closed"),
	})
	if diagnostics := valueClauseDiagnostics(accepted, "ATTRIBUTE_VALUE_OUTSIDE_DECLARED_VOCABULARY"); len(diagnostics) != 0 {
		t.Fatalf("an inherited value was refused: %+v", diagnostics)
	}

	narrowed := valueClauseWorld(t, semantic.Attribute{
		ID: "tax.rate.value", Symbol: "value", TypeRef: "std.open_status", Value: valuePtr("closed"),
	})
	diagnostics := valueClauseDiagnostics(narrowed, "ATTRIBUTE_VALUE_OUTSIDE_DECLARED_VOCABULARY")
	if len(diagnostics) != 1 || !strings.Contains(diagnostics[0].Message, "std.open_status") {
		t.Fatalf("a narrowing alias was not read as its own vocabulary: %+v", diagnostics)
	}
}

// TestValidateRejectsAnExplicitEmptyValueOutsideTheVocabulary fixes what an
// explicit empty value means next to a closed vocabulary: the empty string is a
// value, and it is not one the type declares.
func TestValidateRejectsAnExplicitEmptyValueOutsideTheVocabulary(t *testing.T) {
	w := valueClauseWorld(t, semantic.Attribute{
		ID: "tax.rate.value", Symbol: "value", TypeRef: "std.status", Value: valuePtr(""),
	})
	if diagnostics := valueClauseDiagnostics(w, "ATTRIBUTE_VALUE_OUTSIDE_DECLARED_VOCABULARY"); len(diagnostics) != 1 {
		t.Fatalf("diagnostics=%+v", diagnostics)
	}
}

// TestValidateCountsTheValueInCodePoints fixes the length rule: the declared
// max-length is about characters, so a value of three Japanese characters fits
// a max-length of three and a value of four does not.
func TestValidateCountsTheValueInCodePoints(t *testing.T) {
	maxLength := 3
	accepted := valueClauseWorld(t, semantic.Attribute{
		ID: "tax.rate.value", Symbol: "value", TypeRef: "std.text", Value: valuePtr("あいう"), MaxLength: &maxLength,
	})
	if diagnostics := valueClauseDiagnostics(accepted, "ATTRIBUTE_VALUE_EXCEEDS_DECLARED_MAX_LENGTH"); len(diagnostics) != 0 {
		t.Fatalf("three code points were refused at max-length 3: %+v", diagnostics)
	}

	exceeded := valueClauseWorld(t, semantic.Attribute{
		ID: "tax.rate.value", Symbol: "value", TypeRef: "std.text", Value: valuePtr("あいうえ"), MaxLength: &maxLength,
	})
	diagnostics := valueClauseDiagnostics(exceeded, "ATTRIBUTE_VALUE_EXCEEDS_DECLARED_MAX_LENGTH")
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics=%+v", diagnostics)
	}
	for _, part := range []string{"4 characters", "max-length is 3"} {
		if !strings.Contains(diagnostics[0].Message, part) {
			t.Fatalf("message does not contain %q: %s", part, diagnostics[0].Message)
		}
	}
}

// TestValidateReportsNothingWithoutAValueClause fixes the absent case: no value
// clause is not an empty value and must not be reported.
func TestValidateReportsNothingWithoutAValueClause(t *testing.T) {
	w := valueClauseWorld(t, semantic.Attribute{
		ID: "tax.rate.value", Symbol: "value", TypeRef: "std.status",
	})
	for _, code := range []string{"ATTRIBUTE_VALUE_OUTSIDE_DECLARED_VOCABULARY", "ATTRIBUTE_VALUE_EXCEEDS_DECLARED_MAX_LENGTH"} {
		if diagnostics := valueClauseDiagnostics(w, code); len(diagnostics) != 0 {
			t.Fatalf("%s=%+v", code, diagnostics)
		}
	}
}

// TestValidateReportsOneDiagnosticPerViolatedClause fixes the "once" part of the
// judgment: one attribute with one violating value gets one diagnostic, not one
// per consumer.
func TestValidateReportsOneDiagnosticPerViolatedClause(t *testing.T) {
	w := valueClauseWorld(t,
		semantic.Attribute{ID: "tax.rate.value", Symbol: "value", TypeRef: "std.status", Value: valuePtr("hold")},
		semantic.Attribute{ID: "tax.rate.other", Symbol: "other", TypeRef: "std.status", Value: valuePtr("also-hold")},
	)
	if diagnostics := valueClauseDiagnostics(w, "ATTRIBUTE_VALUE_OUTSIDE_DECLARED_VOCABULARY"); len(diagnostics) != 2 {
		t.Fatalf("diagnostics=%+v", diagnostics)
	}
}

func TestValidateReportsBothViolationsOnce(t *testing.T) {
	maxLength := 3
	w := valueClauseWorld(t, semantic.Attribute{
		ID: "tax.rate.value", Symbol: "value", TypeRef: "std.status", Value: valuePtr("hold"), MaxLength: &maxLength,
	})
	for _, code := range []string{"ATTRIBUTE_VALUE_OUTSIDE_DECLARED_VOCABULARY", "ATTRIBUTE_VALUE_EXCEEDS_DECLARED_MAX_LENGTH"} {
		diagnostics := valueClauseDiagnostics(w, code)
		if len(diagnostics) != 1 || diagnostics[0].Subject == nil || diagnostics[0].Subject.ID != "tax.rate.value" {
			t.Fatalf("%s: diagnostics=%+v", code, diagnostics)
		}
	}
}
