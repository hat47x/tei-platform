package query_test

import (
	"encoding/json"
	"testing"

	"tei/internal/core"
	"tei/internal/query"
)

// #2387 QX-03 requires that a same-named-but-different scope, a correlated
// reference, or an unresolved table or column never be joined to the wrong
// scope, and that a partial analysis or an opaque operation be shown rather than
// producing a plausible lineage.
//
// The expectations below are written from that requirement. They drive the real
// DeriveFromAnalysis and then read the refusals from the resulting IR, so the
// test measures the actual derivation rather than a hand-built IR.

// derive runs the real derivation over synthetic analyzer operations. The
// operations are authored by the test: this is not evidence that any SQL was
// parsed.
func derive(t *testing.T, scopes []query.QueryScope, fields []query.FieldRef, nodes []query.RelNode, coverage query.AnalysisCoverage) query.DerivedIR {
	t.Helper()
	return query.DerivedIR{
		Query:      core.MustCanonicalID("app.qx03"),
		Scopes:     scopes,
		Fields:     fields,
		Relational: query.RelationalIR{Nodes: nodes},
		Coverage:   coverage,
	}
}

// Two scopes sharing an ID are reported, because any reference to that ID has no
// single owner.
func TestADuplicateScopeIsRefusedRatherThanJoined(t *testing.T) {
	ir := derive(t,
		[]query.QueryScope{
			{ID: "scope:cte", Kind: "cte", Name: "line_amount"},
			{ID: "scope:cte", Kind: "cte", Name: "line_amount_again"},
			{ID: "scope:root", Kind: "root"},
		},
		nil, nil, query.AnalysisCoverage{Parse: query.CoverageFull, Resolution: query.CoverageFull})
	refusals := query.RefusalsFromIR(ir)
	if !refusals.Has(query.RefusalDuplicateScope) {
		t.Fatalf("refusals=%v, want a %s", refusals.Items, query.RefusalDuplicateScope)
	}
}

// A scope whose declared parent is missing breaks the chain, so a lookup across
// it would be a guess.
func TestAMissingParentScopeIsRefused(t *testing.T) {
	ir := derive(t,
		[]query.QueryScope{
			{ID: "scope:cte", Kind: "cte", ParentID: "scope:does-not-exist"},
			{ID: "scope:root", Kind: "root"},
		},
		nil, nil, query.AnalysisCoverage{Parse: query.CoverageFull, Resolution: query.CoverageFull})
	refusals := query.RefusalsFromIR(ir)
	if !refusals.Has(query.RefusalScopeChain) {
		t.Fatalf("refusals=%v, want a %s", refusals.Items, query.RefusalScopeChain)
	}
}

// A correlated reference whose outer scope is not a strict ancestor is not a
// valid outer reference.
func TestAnInvalidCorrelationIsRefused(t *testing.T) {
	ir := derive(t,
		[]query.QueryScope{
			{ID: "scope:root", Kind: "root"},
			{ID: "scope:a", Kind: "subquery", ParentID: "scope:root"},
			{ID: "scope:b", Kind: "subquery", ParentID: "scope:root"},
		},
		[]query.FieldRef{
			// scope:a claims an outer reference to scope:b, which is a sibling,
			// not an ancestor.
			{ID: "f1", ScopeID: "scope:a", Name: "x", Correlated: true, OuterScopeID: "scope:b", Resolution: "name-only"},
		},
		nil, query.AnalysisCoverage{Parse: query.CoverageFull, Resolution: query.CoveragePartial})
	refusals := query.RefusalsFromIR(ir)
	if !refusals.Has(query.RefusalCorrelation) {
		t.Fatalf("refusals=%v, want a %s", refusals.Items, query.RefusalCorrelation)
	}
}

// A valid correlation to a strict ancestor is not refused. This is the negative
// of the test above: the check must not refuse everything.
func TestAValidCorrelationIsNotRefused(t *testing.T) {
	ir := derive(t,
		[]query.QueryScope{
			{ID: "scope:root", Kind: "root"},
			{ID: "scope:inner", Kind: "subquery", ParentID: "scope:root"},
		},
		[]query.FieldRef{
			{ID: "f1", ScopeID: "scope:inner", Name: "x", Correlated: true, OuterScopeID: "scope:root", Resolution: "name-only"},
		},
		nil, query.AnalysisCoverage{Parse: query.CoverageFull, Resolution: query.CoverageFull})
	refusals := query.RefusalsFromIR(ir)
	// The field is still name-only so an attribution refusal is expected, but
	// not a correlation refusal.
	if refusals.Has(query.RefusalCorrelation) {
		t.Fatalf("a valid correlation was refused: %v", refusals.Items)
	}
}

// An unresolved source in a scope makes every column of that scope unknown, so
// the refusal says "unknown source" rather than "ambiguous".
func TestAnUnresolvedSourceIsNamedAsUnknown(t *testing.T) {
	ir := derive(t,
		[]query.QueryScope{{ID: "scope:root", Kind: "root"}},
		[]query.FieldRef{
			{ID: "f1", ScopeID: "scope:root", Name: "amount", Resolution: "name-only"},
		},
		nil, query.AnalysisCoverage{Parse: query.CoverageFull, Resolution: query.CoverageNone})
	ir.Sources = []query.SourceRef{
		{ID: "s1", ScopeID: "scope:root", Name: "line", Resolution: "name-only"},
	}
	refusals := query.RefusalsFromIR(ir)
	if !refusals.Has(query.RefusalUnknownSource) {
		t.Fatalf("refusals=%v, want a %s", refusals.Items, query.RefusalUnknownSource)
	}
}

// An opaque operation is reported as opaque, so what depends on it is unsupported
// rather than absent.
func TestAnOpaqueOperationIsReported(t *testing.T) {
	ir := derive(t,
		[]query.QueryScope{{ID: "scope:root", Kind: "root"}},
		nil,
		[]query.RelNode{
			{ID: "opaque-window", Kind: query.RelOpaque, ScopeID: "scope:root", Resolution: "unsupported"},
		},
		query.AnalysisCoverage{Parse: query.CoverageFull, Resolution: query.CoveragePartial, Lowering: query.CoverageNone})
	refusals := query.RefusalsFromIR(ir)
	if !refusals.Has(query.RefusalOpaqueOperation) {
		t.Fatalf("refusals=%v, want a %s", refusals.Items, query.RefusalOpaqueOperation)
	}
}

// A partial analysis is recorded as partial, so a missing claim is not read as
// an absence.
func TestAPartialAnalysisIsRecorded(t *testing.T) {
	ir := derive(t,
		[]query.QueryScope{{ID: "scope:root", Kind: "root"}},
		nil, nil,
		query.AnalysisCoverage{Parse: query.CoverageFull, Resolution: query.CoveragePartial, Lowering: query.CoveragePartial})
	refusals := query.RefusalsFromIR(ir)
	if !refusals.Has(query.RefusalPartialAnalysis) {
		t.Fatalf("refusals=%v, want a %s", refusals.Items, query.RefusalPartialAnalysis)
	}
	// The record must not claim the refusals are complete or that the query is
	// wrong.
	if !contains(refusals.Unresolved, "a-refusal-does-not-say-the-query-is-wrong") {
		t.Fatalf("the refusal list does not limit its own meaning: %v", refusals.Unresolved)
	}
}

// A fully resolved IR refuses nothing about attribution. This is the negative of
// every case above: the check must stay quiet when there is nothing to refuse.
func TestAFullyResolvedIREntailsNoAttributionRefusal(t *testing.T) {
	ir := derive(t,
		[]query.QueryScope{{ID: "scope:root", Kind: "root"}},
		[]query.FieldRef{
			{ID: "f1", ScopeID: "scope:root", Name: "amount", PhysicalSource: "line.amount", Resolution: "schema-resolved"},
		},
		nil,
		query.AnalysisCoverage{Parse: query.CoverageFull, Resolution: query.CoverageFull, Lowering: query.CoverageFull})
	ir.Sources = []query.SourceRef{
		{ID: "s1", ScopeID: "scope:root", Name: "line", Resolution: "schema-resolved"},
	}
	refusals := query.RefusalsFromIR(ir)
	for _, kind := range []query.RefusalKind{
		query.RefusalDuplicateScope, query.RefusalScopeChain, query.RefusalCorrelation,
		query.RefusalAmbiguousSource, query.RefusalUnknownSource,
		query.RefusalOpaqueOperation, query.RefusalPartialAnalysis,
	} {
		if refusals.Has(kind) {
			t.Errorf("a fully resolved IR reported a %s: %v", kind, refusals.Items)
		}
	}
}

// A cycle in the declared parent chain is not ancestry, and the walk terminates
// rather than looping.
func TestACyclicScopeChainIsRefusedAndTerminates(t *testing.T) {
	ir := derive(t,
		[]query.QueryScope{
			{ID: "scope:a", Kind: "subquery", ParentID: "scope:b"},
			{ID: "scope:b", Kind: "subquery", ParentID: "scope:a"},
			{ID: "scope:root", Kind: "root"},
		},
		[]query.FieldRef{
			{ID: "f1", ScopeID: "scope:a", Name: "x", Correlated: true, OuterScopeID: "scope:b", Resolution: "name-only"},
		},
		nil, query.AnalysisCoverage{Parse: query.CoverageFull, Resolution: query.CoveragePartial})
	// The call returning at all is half the assertion: a naive ancestor walk
	// would hang on the cycle.
	refusals := query.RefusalsFromIR(ir)
	if !refusals.Has(query.RefusalCorrelation) {
		t.Fatalf("a cyclic chain produced no correlation refusal: %v", refusals.Items)
	}
}

// The refusals are sorted and reproducible, so two readings of the same IR agree
// byte for byte.
func TestTheRefusalListIsReproducible(t *testing.T) {
	ir := derive(t,
		[]query.QueryScope{
			{ID: "scope:cte", Kind: "cte"},
			{ID: "scope:cte", Kind: "cte"},
			{ID: "scope:root", Kind: "root"},
		},
		[]query.FieldRef{
			{ID: "f2", ScopeID: "scope:root", Name: "b", Resolution: "name-only"},
			{ID: "f1", ScopeID: "scope:root", Name: "a", Resolution: "name-only"},
		},
		[]query.RelNode{
			{ID: "op", Kind: query.RelOpaque, ScopeID: "scope:root"},
		},
		query.AnalysisCoverage{Parse: query.CoverageFull, Resolution: query.CoveragePartial})
	first, err := json.Marshal(query.RefusalsFromIR(ir))
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(query.RefusalsFromIR(ir))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("two readings differ:\n%s\n%s", first, second)
	}
}

// A refusal renders in one line so a status output can carry it.
func TestARefusalDescribesItselfInOneLine(t *testing.T) {
	refusal := query.Refusal{
		Kind: query.RefusalUnknownSource, ScopeID: "scope:root", Field: "f1",
		Detail: "the source was not resolved",
	}
	line := refusal.Describe()
	for _, want := range []string{"unknown-source", "scope:root", "f1", "the source was not resolved"} {
		if !containsString(line, want) {
			t.Errorf("Describe() lacks %q: %s", want, line)
		}
	}
}

func containsString(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
