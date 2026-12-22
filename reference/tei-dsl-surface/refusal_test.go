package dslsurface

import (
	"strings"
	"testing"
)

func expectCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected refusal %s, got nil", code)
	}
	ds, ok := err.(*Diagnostics)
	if !ok {
		t.Fatalf("expected *Diagnostics, got %T: %v", err, err)
	}
	for _, d := range ds.Items {
		if d.Code == code {
			if d.Line <= 0 || d.Col <= 0 {
				t.Fatalf("%s carries no source position: %+v", code, d)
			}
			return
		}
	}
	t.Fatalf("diagnostics = %v, want code %s", ds.Items, code)
}

func TestRefusesUnmappedReference(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
rule sales.r
  attribute OrderLine.quantity
  is positive
`)
	expectCode(t, err, "E_UNMAPPED")
}

// An alias that no map line declared is not guessed from the attribute's
// symbol or suffix.
func TestUndeclaredAliasIsRefused(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity Qty
`)
	expectCode(t, err, "E_UNMAPPED")
}

func TestAliasMappingLowersToTheSameCanonicalAttribute(t *testing.T) {
	canonicalSrc := `namespace sales
data OrderLine
  attribute quantity std.decimal
rule sales.r
  attribute sales.order_line.quantity
  is positive
`
	aliasSrc := `namespace sales
data OrderLine
  attribute quantity std.decimal
map qty as sales.order_line.quantity
rule sales.r
  attribute qty
  is positive
`
	wa, err := lowerSource(t, canonicalSrc)
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	wb, err := lowerSource(t, aliasSrc)
	if err != nil {
		t.Fatalf("alias: %v", err)
	}
	if canonical(t, wa) != canonical(t, wb) {
		t.Fatalf("alias mapping changed the candidate:\n%s\n%s", canonical(t, wa), canonical(t, wb))
	}
	if len(wb.Roles) != len(wa.Roles)+1 {
		t.Fatalf("mapping role not recorded: %d vs %d", len(wb.Roles), len(wa.Roles))
	}
}

// An alias is a reference to a canonical id, not a way to chain aliases. A
// second alias whose target is another alias is refused rather than resolved
// through it.
// A map target is a canonical id, not an alias: a non-canonical alias name is
// refused rather than resolved through the earlier map.
func TestAliasCannotTargetANonCanonicalName(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
map qty as sales.order_line.quantity
map qty2 as Qty
`)
	expectCode(t, err, "E_MAP_TARGET")
}

func TestTypeValuesMustBeQuoted(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
type Code from std.text values A
`)
	expectCode(t, err, "E_TYPE_VALUE")
}

func TestCandidateKeyFieldMustBeDeclared(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  candidate-key BusinessKey
    field missing_id
`)
	expectCode(t, err, "E_CANDIDATE_KEY_FIELD")
}

func TestCandidateKeyFieldMustBeUnique(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  candidate-key BusinessKey
    field order_id
    field order_id
`)
	expectCode(t, err, "E_CANDIDATE_KEY_FIELD")
}

func TestFunctionalDependencyDeterminantsPrecedeDependents(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  attribute customer_id std.identifier
  functional-dependency CustomerOfOrder
    dependent customer_id
    determinant order_id
`)
	expectCode(t, err, "E_FUNCTIONAL_DEPENDENCY_SHAPE")
}

func TestFunctionalDependencyAttributeMustBeDeclared(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  functional-dependency CustomerOfOrder
    determinant missing_id
    dependent order_id
`)
	expectCode(t, err, "E_FUNCTIONAL_DEPENDENCY_SHAPE")
}

func TestFunctionalDependencyDeterminantMustBeUnique(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  attribute customer_id std.identifier
  functional-dependency CustomerOfOrder
    determinant order_id
    determinant order_id
    dependent customer_id
`)
	expectCode(t, err, "E_FUNCTIONAL_DEPENDENCY_SHAPE")
}

func TestFunctionalDependencyDependentMustBeUnique(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  attribute customer_id std.identifier
  functional-dependency CustomerOfOrder
    determinant order_id
    dependent customer_id
    dependent customer_id
`)
	expectCode(t, err, "E_FUNCTIONAL_DEPENDENCY_SHAPE")
}

func TestFunctionalDependencyNeedsDeterminantAndDependent(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  functional-dependency CustomerOfOrder
    determinant order_id
`)
	expectCode(t, err, "E_FUNCTIONAL_DEPENDENCY_SHAPE")
}

func TestCandidateKeySymbolMustBeUnique(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  candidate-key BusinessKey
    field order_id
  candidate-key BusinessKey
    field order_id
`)
	expectCode(t, err, "E_DUPLICATE_ID")
}

func TestBusinessRuleIDsShareOneNamespace(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data Order
  attribute order_id std.identifier
  attribute customer_id std.identifier
  candidate-key BusinessKey
    field order_id
  functional-dependency BusinessKey
    determinant order_id
    dependent customer_id
`)
	expectCode(t, err, "E_DUPLICATE_ID")
}

func TestDuplicateAliasIsRefused(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
map qty as sales.order_line.quantity
map qty as sales.order_line.quantity
`)
	expectCode(t, err, "E_DUPLICATE_ALIAS")
}

func TestAliasMustBeLowerLocalName(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
map Qty as sales.order_line.quantity
`)
	expectCode(t, err, "E_MAP_ALIAS")
}

func TestRefusesDuplicateDeclaration(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
data OrderLine
  attribute quantity std.decimal
`)
	expectCode(t, err, "E_DUPLICATE_ID")
}

func TestRefusesUnknownDeclarationHead(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
evidence sales.something
`)
	expectCode(t, err, "E_UNKNOWN_HEAD")
}

func TestRefusesDataWithoutAttributes(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data OrderLine
`)
	expectCode(t, err, "E_DATA_SHAPE")
}

func TestRefusesOperatorWithoutInputs(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
operator sales.non_negative
`)
	expectCode(t, err, "E_OPERATOR_SHAPE")
}

func TestRefusesUnknownOperatorInputKind(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
operator sales.non_negative
  takes value money
`)
	expectCode(t, err, "E_OPERATOR_INPUT_TYPE")
}

func TestRefusesRuleWithoutIs(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
rule sales.r
  attribute sales.order_line.quantity
`)
	expectCode(t, err, "E_RULE_SHAPE")
}

func TestRefusesRuleOnUndeclaredOperator(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
rule sales.r
  attribute sales.order_line.quantity
  is sales.not_declared
`)
	expectCode(t, err, "E_OPERATOR_UNKNOWN")
}

func TestRefusesRelationUniqueAttributeOutsideTarget(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many
data OrderLine
  attribute quantity std.decimal
rule sales.r
  relation sales.order.lines
  attribute sales.customer.quantity
  is relation-unique
`)
	expectCode(t, err, "E_RULE_SUBJECT")
}

func TestRefusesContradictingNamespaceInMergedSources(t *testing.T) {
	a := `namespace sales
data OrderLine
  attribute quantity std.decimal
`
	b := `namespace customer
data Customer
  attribute customerId std.identifier
`
	wa, err := lowerSource(t, a)
	if err != nil {
		t.Fatalf("a: %v", err)
	}
	wb, err := lowerSource(t, b)
	if err != nil {
		t.Fatalf("b: %v", err)
	}
	_ = wa
	_ = wb
	formsA, _ := Read([]byte(a))
	formsB, _ := Read([]byte(b))
	_, err = Lower(append(formsA, formsB...))
	if err == nil || !strings.Contains(err.Error(), "E_NAMESPACE") {
		t.Fatalf("err = %v", err)
	}
}
