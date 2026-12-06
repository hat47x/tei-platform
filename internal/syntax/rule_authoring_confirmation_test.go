package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// `confirms on some rows` is the dual of `refutes on some rows` (decision
// section 16). It states that a witnessed row satisfying the rule among the
// rows read is enough to say the rule holds, which is what makes a rule about
// `some row holds` answerable from a partly read relation.
//
// The expectations below are written from that definition, not from the
// parser's branches: the statement is read, it is carried into the meaning, and
// the two statements are refused together because no rule is settled by both a
// refutation and a witness.
func TestRuleAuthoringReadsTheConfirmationStatement(t *testing.T) {
	src := `namespace sales

operator sales.some_price_stated:
  takes value: presence of each row
  confirms on some rows
`
	file, err := syntax.ParseRuleAuthoringFile(src)
	if err != nil {
		t.Fatalf("the confirmation statement did not parse: %v", err)
	}
	if len(file.Operators) != 1 {
		t.Fatalf("operators=%+v", file.Operators)
	}
	operator := file.Operators[0]
	if !operator.ConfirmsOnSomeRows {
		t.Fatal("confirms on some rows was not recorded")
	}
	if operator.RefutesOnSomeRows {
		t.Fatal("confirms on some rows was recorded as the refutation statement")
	}
	if operator.ConfirmsOnSomeRowsSpan == (syntax.Anchor{}) {
		t.Fatal("the statement carries no span to report an edit at")
	}
}

// The statement is carried into the meaning as its own field, so the evaluator
// can tell the two duals apart rather than seeing one flag.
func TestConfirmationIsCarriedIntoTheMeaningAndPartialWriteIsItsDual(t *testing.T) {
	src := "namespace sales\noperator sales.some_price_stated:\n  takes value: presence of each row\n  confirms on some rows\n"
	namespace, issues := syntax.RuleNamespace(mustParseRangeFile(t, src))
	if len(issues) != 0 {
		t.Fatalf("a valid declaration was refused: %+v", issues)
	}
	if len(namespace.Operators) != 1 {
		t.Fatalf("operators=%+v, want the converted one", namespace.Operators)
	}
	contract := namespace.Operators[0]
	if !contract.ConfirmsOnSomeRows {
		t.Fatalf("the meaning lost the confirmation statement: %+v", contract)
	}
	if contract.RefutesOnSomeRows {
		t.Fatalf("the meaning read the confirmation as a refutation: %+v", contract)
	}
	if got := contract.PartialWrite(); got != semantic.PartialWriteWitness {
		t.Fatalf("PartialWrite()=%q, want %q", got, semantic.PartialWriteWitness)
	}

	refuting := "namespace sales\noperator sales.every_price_stated:\n  takes value: presence of each row\n  refutes on some rows\n"
	refutingNamespace, issues := syntax.RuleNamespace(mustParseRangeFile(t, refuting))
	if len(issues) != 0 {
		t.Fatalf("a valid refutation was refused: %+v", issues)
	}
	if got := refutingNamespace.Operators[0].PartialWrite(); got != semantic.PartialWriteRefutation {
		t.Fatalf("PartialWrite()=%q, want %q", got, semantic.PartialWriteRefutation)
	}

	neither := "namespace sales\noperator sales.op:\n  takes value: presence of each row\n"
	neitherNamespace, issues := syntax.RuleNamespace(mustParseRangeFile(t, neither))
	if len(issues) != 0 {
		t.Fatalf("a declaration stating neither statement was refused: %+v", issues)
	}
	if got := neitherNamespace.Operators[0].PartialWrite(); got != semantic.PartialWriteNone {
		t.Fatalf("PartialWrite()=%q, want %q", got, semantic.PartialWriteNone)
	}
}

// The two statements are duals. A declaration that states both would say a rule
// is settled by a refutation and by a witness at once, so it is refused where
// it is read rather than one statement being silently dropped.
func TestRuleAuthoringRefusesBothPartialReadStatements(t *testing.T) {
	for _, body := range []string{
		"operator sales.op:\n  takes value: presence of each row\n  refutes on some rows\n  confirms on some rows\n",
		"operator sales.op:\n  takes value: presence of each row\n  confirms on some rows\n  refutes on some rows\n",
	} {
		t.Run(strings.ReplaceAll(strings.TrimSpace(body), "\n", " "), func(t *testing.T) {
			namespace, issues := syntax.RuleNamespace(mustParseRangeFile(t, "namespace sales\n"+body))
			if len(issues) != 1 {
				t.Fatalf("issues=%+v, want one for stating both statements", issues)
			}
			if !strings.Contains(issues[0].Msg, "duals") {
				t.Fatalf("message=%q, want it to say the statements are duals", issues[0].Msg)
			}
			if len(namespace.Operators) != 0 {
				t.Fatalf("a contradictory declaration reached the meaning: %+v", namespace.Operators)
			}
		})
	}
}

// The confirmation statement is about the rows a rule reads, exactly like the
// refutation statement, so a rule that reads one record cannot state it.
func TestConfirmationWithoutARowRangeInputIsRefused(t *testing.T) {
	namespace, issues := syntax.RuleNamespace(mustParseRangeFile(t,
		"namespace sales\noperator sales.op:\n  takes value: presence\n  confirms on some rows\n"))
	if len(issues) != 1 {
		t.Fatalf("issues=%+v, want one for the unsupported statement", issues)
	}
	if !strings.Contains(issues[0].Msg, "declares no input read over all rows") {
		t.Fatalf("message=%q", issues[0].Msg)
	}
	if len(namespace.Operators) != 0 {
		t.Fatalf("an unsupported statement reached the meaning: %+v", namespace.Operators)
	}
}

// The clause is spelled exactly, and a misspelling is reported at the word that
// is wrong rather than accepted as a declaration with no statement.
func TestRuleAuthoringRefusesMisspelledConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name, tail, want string
	}{
		{"confirms without on", "takes value: presence of each row\n confirms rows\n", `expected "on" after "confirms"`},
		{"confirms on without some", "takes value: presence of each row\n confirms on rows\n", `expected "some" after "confirms on"`},
		{"confirms on some without rows", "takes value: presence of each row\n confirms on some\n", `expected "rows" after "confirms on some"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := syntax.ParseRuleAuthoringFile("namespace sales\noperator sales.op:\n " + tc.tail)
			if err == nil {
				t.Fatalf("%s was accepted", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("message=%q, want it to mention %q", err, tc.want)
			}
		})
	}
}
