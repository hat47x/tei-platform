package migration_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
)

// The expectations below are written from the declaration contract: an absent
// declaration is never read as a yes, a declared property is reported in the
// outcome, and a declaration the Definition contradicts is refused.

func dataDefinitionWithDeclarations(steps ...migration.Step) migration.Definition {
	return migration.Definition{
		ID:       "20261207_001",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryForwardFix,
		Steps:    steps,
	}
}

func TestParseDataStepDeclarationsReadsEachProperty(t *testing.T) {
	cases := []struct {
		name   string
		tokens []string
		want   migration.DataStepDeclarations
	}{
		{
			name:   "empty",
			tokens: nil,
			want:   migration.DataStepDeclarations{},
		},
		{
			name:   "idempotent only",
			tokens: []string{"idempotent"},
			want:   migration.DataStepDeclarations{Idempotent: true},
		},
		{
			name:   "batch with count",
			tokens: []string{"batch", "500"},
			want:   migration.DataStepDeclarations{BatchLimit: 500},
		},
		{
			name:   "reversible only",
			tokens: []string{"reversible"},
			want:   migration.DataStepDeclarations{Reversible: true},
		},
		{
			name:   "all three in canonical order",
			tokens: []string{"idempotent", "batch", "250", "reversible"},
			want:   migration.DataStepDeclarations{Idempotent: true, BatchLimit: 250, Reversible: true},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := migration.ParseDataStepDeclarations(tc.tokens)
			if err != nil {
				t.Fatalf("parse %v: %v", tc.tokens, err)
			}
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseDataStepDeclarationsRefusesBadTokens(t *testing.T) {
	cases := []struct {
		name    string
		tokens  []string
		problem string
	}{
		{name: "unknown word", tokens: []string{"eventually"}, problem: "eventually"},
		{name: "duplicate property", tokens: []string{"idempotent", "idempotent"}, problem: "more than once"},
		{name: "batch without count", tokens: []string{"batch"}, problem: "no row count"},
		{name: "batch with a word", tokens: []string{"batch", "many"}, problem: "not a whole number"},
		{name: "batch with zero", tokens: []string{"batch", "0"}, problem: "at least 1"},
		{name: "batch with a negative", tokens: []string{"batch", "-5"}, problem: "at least 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := migration.ParseDataStepDeclarations(tc.tokens)
			if err == nil {
				t.Fatalf("%v was accepted", tc.tokens)
			}
			if !strings.Contains(err.Error(), tc.problem) {
				t.Fatalf("err=%v, want it to name %q", err, tc.problem)
			}
		})
	}
}

func TestFormatDataStepDeclarationsRoundTrips(t *testing.T) {
	declarations := migration.DataStepDeclarations{Idempotent: true, BatchLimit: 120, Reversible: true}
	formatted := migration.FormatDataStepDeclarations(declarations)
	if formatted != "idempotent batch 120 reversible" {
		t.Fatalf("formatted=%q", formatted)
	}
	parsed, _, err := migration.ParseDataStepDeclarations(strings.Fields(formatted))
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if parsed != declarations {
		t.Fatalf("round trip changed the declaration: %+v vs %+v", parsed, declarations)
	}
	if got := migration.FormatDataStepDeclarations(migration.DataStepDeclarations{}); got != "" {
		t.Fatalf("empty declaration rendered as %q", got)
	}
}

func TestOutcomeCarriesTheDeclaredProperties(t *testing.T) {
	var statements []executedStatement
	definition := dataDefinitionWithDeclarations(
		migration.Step{
			Kind:         migration.StepData,
			SQL:          &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "UPDATE public.orders SET note = '' WHERE note IS NULL"},
			Declarations: migration.DataStepDeclarations{Idempotent: true, BatchLimit: 100},
		},
	)

	report, err := migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(&statements, []int64{3}), nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	outcome := report.Outcomes[0]
	if !outcome.Declarations.Idempotent || outcome.Declarations.BatchLimit != 100 {
		t.Fatalf("outcome lost the declarations: %+v", outcome.Declarations)
	}
	// A step with no declaration reports an empty struct, which is not the
	// same claim as "safe to repeat".
	definition.Steps[0].Declarations = migration.DataStepDeclarations{}
	report, err = migration.ApplyDataSteps(context.Background(), definition, environment.ProviderPostgres,
		recordingExecutor(&statements, []int64{3}), nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if !report.Outcomes[0].Declarations.Empty() {
		t.Fatalf("an undeclared step reported declarations: %+v", report.Outcomes[0].Declarations)
	}
}

func TestReversibleStepInsideNotReversibleDefinitionIsRefused(t *testing.T) {
	definition := migration.Definition{
		ID:       "20261207_002",
		Database: core.MustCanonicalID("sales_core"),
		Recovery: migration.RecoveryNotReversible,
		Steps: []migration.Step{{
			Kind:         migration.StepData,
			SQL:          &migration.SQLStep{Provider: environment.ProviderPostgres, Source: "DELETE FROM public.orders"},
			Declarations: migration.DataStepDeclarations{Reversible: true},
		}},
	}
	err := migration.ValidateDataStepDeclarations(definition)
	if err == nil {
		t.Fatal("a reversible claim inside a not-reversible migration validated")
	}
	if !strings.Contains(err.Error(), "not-reversible") || !strings.Contains(err.Error(), "step 1") {
		t.Fatalf("the refusal does not name both facts: %v", err)
	}

	// The same step under a recovery strategy that can undo is fine.
	definition.Recovery = migration.RecoveryForwardFix
	if err := migration.ValidateDataStepDeclarations(definition); err != nil {
		t.Fatalf("a reversible step under forward-fix was refused: %v", err)
	}
}

func TestDeclarationVocabularyListsEveryAcceptedValue(t *testing.T) {
	properties := []migration.DataStepProperty{
		migration.PropertyIdempotent, migration.PropertyBatch, migration.PropertyReversible,
	}
	if len(properties) != len(migration.DataStepProperties) {
		t.Fatalf("DataStepProperties has %d entries but %d are declared", len(migration.DataStepProperties), len(properties))
	}
	for _, value := range migration.DataStepProperties {
		if !value.Valid() {
			t.Errorf("DataStepProperties lists %q but Valid() rejects it", value)
		}
	}
	for _, bad := range []migration.DataStepProperty{"", "Idempotent", "once"} {
		if bad.Valid() {
			t.Errorf("Valid() accepted property %q", bad)
		}
	}
}
