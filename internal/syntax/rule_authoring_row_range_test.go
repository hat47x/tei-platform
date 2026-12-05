package syntax_test

import (
	"errors"
	"strings"
	"testing"

	"tei/internal/syntax"
)

// §12 of the rule normal form decision writes an input that reads every row as
// `takes start: date of each row`, and a declaration whose witnessed
// counterexample is decisive as `refutes on some rows`. Both are read here.
func TestRuleAuthoringReadsTheRowRangeAndTheRefutationStatement(t *testing.T) {
	src := `namespace sales

operator sales.op:
  takes start: number of each row
  refutes on some rows
`
	file, err := syntax.ParseRuleAuthoringFile(src)
	if err != nil {
		t.Fatalf("the range and refutation did not parse: %v", err)
	}
	if len(file.Operators) != 1 {
		t.Fatalf("operators=%+v", file.Operators)
	}
	operator := file.Operators[0]
	if !operator.OfEachRow {
		t.Fatal("of each row was not recorded")
	}
	if !operator.RefutesOnSomeRows {
		t.Fatal("refutes on some rows was not recorded")
	}

	// The parse tree is not the product surface: conversion is what a reader of
	// the meaning sees. Both statements are refused there today, so the refusal
	// must name the operator and carry a span -- a conversion that silently
	// dropped the statement, or kept the operator in the output, would otherwise
	// pass this file.
	// The conversion is what a reader of the meaning sees; dropping either
	// clause there would leave a declaration that says less than its source.
	namespace, issues := syntax.RuleNamespace(file)
	if len(issues) != 0 {
		t.Fatalf("conversion refused a supported declaration: %+v", issues)
	}
	if len(namespace.Operators) != 1 {
		t.Fatalf("converted operators=%+v", namespace.Operators)
	}
	if !namespace.Operators[0].RefutesOnSomeRows {
		t.Fatal("conversion dropped the refutation statement")
	}
	if !namespace.Operators[0].Inputs[0].OfEachRow {
		t.Fatal("conversion dropped the row range")
	}
}

// Both statements are carried into the meaning (decision section 15.5). A
// refutation statement is carried only when some input reads every row: without
// one there are no rows to witness, and the statement would claim something the
// rule cannot support.
func TestRowRangeAndRefutationAreCarriedIntoTheMeaning(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
	}{
		{
			name: "a row-range input converts",
			body: "operator sales.op:\n  takes start: number of each row\n",
		},
		{
			name: "a row-range input with a refutation converts",
			body: "operator sales.op:\n  takes start: number of each row\n  refutes on some rows\n",
		},
		{
			name: "a refutation without a row-range input is refused",
			body: "operator sales.op:\n  takes start: number\n  refutes on some rows\n",
			want: "declares no input read over all rows",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "namespace sales\n" + tc.body
			namespace, issues := syntax.RuleNamespace(mustParseRangeFile(t, src))
			if tc.want == "" {
				if len(issues) != 0 {
					t.Fatalf("a valid declaration was refused: %+v", issues)
				}
				if len(namespace.Operators) != 1 {
					t.Fatalf("operators=%+v, want the converted one", namespace.Operators)
				}
				return
			}
			if len(issues) != 1 {
				t.Fatalf("issues=%+v, want one for the unsupported statement", issues)
			}
			if !strings.Contains(issues[0].Msg, tc.want) {
				t.Fatalf("message=%q, want it to mention %q", issues[0].Msg, tc.want)
			}
			if issues[0].Span == (syntax.Anchor{}) {
				t.Fatal("the issue carries no span")
			}
		})
	}
}

// The clauses are spelled exactly. A misspelling is refused at the word that is
// wrong, not accepted as a declaration with no range.
func TestRuleAuthoringRefusesMisspelledRangeAndRefutation(t *testing.T) {
	for _, tc := range []struct {
		name, tail, want string
		// at is the word the refusal must point at, taken from the source the
		// test builds, so "refused at the word that is wrong" is checked rather
		// than only claimed.
		at string
	}{
		{"of without each", "takes start: number of row\n", `expected "each" after "of"`, "of row"},
		{"of each without row", "takes start: number of each\n", `expected "row" after "of each"`, "of each"},
		{"refutes without on", "takes start: number\n refutes rows\n", `expected "on" after "refutes"`, "refutes rows"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "namespace sales\noperator sales.op:\n " + tc.tail
			_, err := syntax.ParseRuleAuthoringFile(src)
			if err == nil {
				t.Fatalf("%s was accepted", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("message=%q, want it to mention %q", err, tc.want)
			}
			var parseErr *syntax.ParseError
			if !errors.As(err, &parseErr) {
				t.Fatalf("the refusal is not a located parse error: %v", err)
			}
			// The refusal must point inside the misspelled word, not at the
			// start of the file.
			offset, found := offsetOf(src, tc.at)
			if !found {
				t.Fatalf("the fixture does not contain %q", tc.at)
			}
			if parseErr.Pos.Offset < offset || parseErr.Pos.Offset > offset+len(tc.at) {
				t.Fatalf("the refusal points at offset %d, want it inside %q at %d",
					parseErr.Pos.Offset, tc.at, offset)
			}
		})
	}
}

func mustParseRangeFile(t *testing.T, src string) syntax.RuleAuthoringFile {
	t.Helper()
	file, err := syntax.ParseRuleAuthoringFile(src)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// offsetOf returns the byte offset of the first occurrence of want in src.
func offsetOf(src, want string) (int, bool) {
	at := strings.Index(src, want)
	return at, at >= 0
}
