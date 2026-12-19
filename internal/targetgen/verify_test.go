package targetgen

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// decodeCases is the caller's file in the shape DecodeVerificationCases reads.
func decodeCases(t *testing.T, raw string) VerificationCases {
	t.Helper()
	cases, err := DecodeVerificationCases(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("decode verification cases: %v", err)
	}
	return cases
}

func TestDecodeVerificationCasesReadsRecordsAndExpectations(t *testing.T) {
	cases := decodeCases(t, `{
	  "schemaVersion": "tei.cli.target-verification/v0",
	  "cases": [
	    {"name": "both present",
	     "record": {"sales.order_line.quantity": "5", "sales.order_line.line_number": "3"},
	     "expect": {"sales.order_line.quantity_positive": "satisfied"}},
	    {"name": "no fetched value",
	     "record": {},
	     "expect": {"sales.order_line.quantity_positive": "undecided"}}
	  ]
	}`)
	if len(cases.Cases) != 2 {
		t.Fatalf("decoded %d cases, want 2", len(cases.Cases))
	}
	if cases.Cases[0].Record["sales.order_line.quantity"] == nil {
		t.Fatal("a present value was not decoded")
	}
	if *cases.Cases[0].Record["sales.order_line.quantity"] != "5" {
		t.Fatalf("value=%q", *cases.Cases[0].Record["sales.order_line.quantity"])
	}
	// A null cell is held as "the record holds no value", not as a missing
	// entry: the map has the key and the pointer is nil.
	null := map[string]*string{}
	if err := json.Unmarshal([]byte(`{"a":null}`), &null); err != nil {
		t.Fatal(err)
	}
	if cell, held := null["a"]; !held || cell != nil {
		t.Fatalf("a null cell was not decoded as held-with-no-value: %v %v", held, cell)
	}
}

func TestDecodeVerificationCasesToleratesOneLeadingBOM(t *testing.T) {
	cases := decodeCases(t, "\xef\xbb\xbf"+`{"schemaVersion":"tei.cli.target-verification/v0","cases":[{"name":"a","expect":{"r":"satisfied"}}]}`)
	if len(cases.Cases) != 1 || cases.Cases[0].Name != "a" {
		t.Fatalf("decoded %+v", cases)
	}
}

func TestDecodeVerificationCasesRefusesAFileItCannotUse(t *testing.T) {
	for _, one := range []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "unknown field",
			raw:  `{"schemaVersion":"tei.cli.target-verification/v0","cases":[{"name":"a","record":{},"expect":{},"expected":{}}]}`,
			want: "unknown field",
		},
		{
			name: "wrong schema",
			raw:  `{"schemaVersion":"tei.cli.target-verification/v1","cases":[{"name":"a","expect":{"r":"satisfied"}}]}`,
			want: "schemaVersion",
		},
		{
			name: "no cases",
			raw:  `{"schemaVersion":"tei.cli.target-verification/v0","cases":[]}`,
			want: "no case",
		},
		{
			name: "missing name",
			raw:  `{"schemaVersion":"tei.cli.target-verification/v0","cases":[{"name":" ","expect":{"r":"satisfied"}}]}`,
			want: "names no name",
		},
		{
			name: "repeated name",
			raw:  `{"schemaVersion":"tei.cli.target-verification/v0","cases":[{"name":"a","expect":{"r":"satisfied"}},{"name":"a","expect":{"r":"undecided"}}]}`,
			want: "repeated",
		},
		{
			name: "no expectation",
			raw:  `{"schemaVersion":"tei.cli.target-verification/v0","cases":[{"name":"a","record":{},"expect":{}}]}`,
			want: "expects no answer",
		},
		{
			name: "unknown answer word",
			raw:  `{"schemaVersion":"tei.cli.target-verification/v0","cases":[{"name":"a","expect":{"r":"pass"}}]}`,
			want: "satisfied, not-satisfied, undecided",
		},
		{
			name: "data after the document",
			raw:  `{"schemaVersion":"tei.cli.target-verification/v0","cases":[{"name":"a","expect":{"r":"satisfied"}}]}{}`,
			want: "after the document",
		},
	} {
		t.Run(one.name, func(t *testing.T) {
			_, err := DecodeVerificationCases(strings.NewReader(one.raw))
			if err == nil || !strings.Contains(err.Error(), one.want) {
				t.Fatalf("error=%v, want %q", err, one.want)
			}
		})
	}
}

func TestDecodeVerificationCasesRefusesRepeatedObjectMembers(t *testing.T) {
	const prefix = `{"schemaVersion":"tei.cli.target-verification/v0","cases":[`
	for _, one := range []struct {
		name string
		raw  string
	}{
		{"schema", `{"schemaVersion":"tei.cli.target-verification/v0","schemaVersion":"tei.cli.target-verification/v0","cases":[{"name":"a","expect":{"r":"satisfied"}}]}`},
		{"case field", prefix + `{"name":"a","name":"b","expect":{"r":"satisfied"}}]}`},
		{"record different values", prefix + `{"name":"a","record":{"q":"1","q":"0"},"expect":{"r":"satisfied"}}]}`},
		{"record same value", prefix + `{"name":"a","record":{"q":null,"q":null},"expect":{"r":"undecided"}}]}`},
		{"expect different answers", prefix + `{"name":"a","expect":{"r":"not-satisfied","r":"satisfied"}}]}`},
		{"expect same answer", prefix + `{"name":"a","expect":{"r":"satisfied","r":"satisfied"}}]}`},
		{"escaped member", prefix + `{"name":"a","record":{"q":"1","\u0071":"0"},"expect":{"r":"satisfied"}}]}`},
	} {
		t.Run(one.name, func(t *testing.T) {
			_, err := DecodeVerificationCases(strings.NewReader(one.raw))
			if err == nil || !strings.Contains(err.Error(), "declared more than once") {
				t.Fatalf("error=%v, want a repeated JSON object member refusal", err)
			}
		})
	}
}

// Malformed Unicode must not turn distinct record or expectation keys into
// one replacement character before the verifier can detect the collision.
func TestDecodeVerificationCasesRefusesMalformedUnicode(t *testing.T) {
	const prefix = `{"schemaVersion":"tei.cli.target-verification/v0","cases":[{"name":"a",`
	for _, tc := range []struct {
		name string
		raw  string
		want string
	}{
		{"high surrogate record key", prefix + `"record":{"\uD800":"old","\uFFFD":"new"},"expect":{"r":"satisfied"}}]}`, "unpaired Unicode surrogate"},
		{"low surrogate expectation key", prefix + `"expect":{"\uFFFD":"not-satisfied","\uDC00":"satisfied"}}]}`, "unpaired Unicode surrogate"},
		{"high surrogate literal replacement", prefix + `"record":{"\uD800":"old","�":"new"},"expect":{"r":"satisfied"}}]}`, "unpaired Unicode surrogate"},
		{"invalid UTF-8 record key", prefix + `"record":{"` + string([]byte{0xff}) + `":"old","�":"new"},"expect":{"r":"satisfied"}}]}`, "not valid UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeVerificationCases(strings.NewReader(tc.raw))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%v, want %q", err, tc.want)
			}
		})
	}
}

func TestDecodeVerificationCasesKeepsValidUnicodeScalars(t *testing.T) {
	cases := decodeCases(t, `{"schemaVersion":"tei.cli.target-verification/v0","cases":[
		{"name":"pair and replacement","record":{"\uD83D\uDE00":"pair","\uFFFD":"replacement"},"expect":{"r":"satisfied"}},
		{"name":"replacement alone","expect":{"�":"undecided"}}
	]}`)
	if len(cases.Cases) != 2 {
		t.Fatalf("decoded unexpected cases: %+v", cases)
	}
	record := cases.Cases[0].Record
	if len(record) != 2 || record["😀"] == nil || *record["😀"] != "pair" ||
		record["�"] == nil || *record["�"] != "replacement" ||
		len(cases.Cases[1].Expect) != 1 || cases.Cases[1].Expect["�"] != "undecided" {
		t.Fatalf("decoded unexpected cases: %+v", cases)
	}
}

func TestDecodeVerificationCasesKeepsObjectMemberScopeAndCase(t *testing.T) {
	cases := decodeCases(t, `{"schemaVersion":"tei.cli.target-verification/v0","cases":[
		{"name":"a","record":{"q":"1","Q":"2","r":null},"expect":{"r":"satisfied"}},
		{"name":"b","record":{"q":"3"},"expect":{"r":"undecided"}}
	]}`)
	if len(cases.Cases) != 2 || len(cases.Cases[0].Record) != 3 ||
		cases.Cases[0].Record["q"] == nil || *cases.Cases[0].Record["q"] != "1" ||
		cases.Cases[0].Record["Q"] == nil || *cases.Cases[0].Record["Q"] != "2" ||
		cases.Cases[1].Record["q"] == nil || *cases.Cases[1].Record["q"] != "3" {
		t.Fatalf("decoded unexpected cases: %+v", cases)
	}
}

func TestDecodeVerificationCasesRefusesRepeatedStructFieldAliases(t *testing.T) {
	const prefix = `{"schemaVersion":"tei.cli.target-verification/v0","cases":[`
	for _, one := range []struct {
		name string
		raw  string
	}{
		{"schema", `{"schemaVersion":"tei.cli.target-verification/v0","SCHEMAVERSION":"tei.cli.target-verification/v0","cases":[{"name":"a","expect":{"r":"satisfied"}}]}`},
		{"cases", `{"schemaVersion":"tei.cli.target-verification/v0","cases":[],"Cases":[{"name":"a","expect":{"r":"satisfied"}}]}`},
		{"case name", prefix + `{"name":"a","Name":"b","expect":{"r":"satisfied"}}]}`},
		{"record overwrite", prefix + `{"name":"a","record":{"q":null},"Record":{"q":"5"},"expect":{"r":"satisfied"}}]}`},
		{"expect overwrite", prefix + `{"name":"a","expect":{"r":"not-satisfied"},"EXPECT":{"r":"satisfied"}}]}`},
		{"expect merge", prefix + `{"name":"a","expect":{"r":"satisfied"},"Expect":{"s":"undecided"}}]}`},
		{"Unicode alias", prefix + `{"name":"a","expect":{"r":"satisfied"},"\u0045XPECT":{"r":"satisfied"}}]}`},
		{"Unicode long s in schema", `{"schemaVersion":"old","\u017fchemaVersion":"tei.cli.target-verification/v0","cases":[{"name":"a","expect":{"r":"satisfied"}}]}`},
		{"Unicode long s in cases", `{"schemaVersion":"tei.cli.target-verification/v0","cases":[],"ca\u017fes":[{"name":"a","expect":{"r":"satisfied"}}]}`},
	} {
		t.Run(one.name, func(t *testing.T) {
			_, err := DecodeVerificationCases(strings.NewReader(one.raw))
			if err == nil || !strings.Contains(err.Error(), "case-folded alias") {
				t.Fatalf("error=%v, want a struct field alias refusal", err)
			}
		})
	}
}

func TestDecodeVerificationCasesKeepsSingleStructAliases(t *testing.T) {
	cases := decodeCases(t, `{"SCHEMAVERSION":"tei.cli.target-verification/v0","Cases":[
		{"Name":"a","Record":{"q":"1","Q":"2"},"EXPECT":{"r":"satisfied","R":"undecided"}}
	]}`)
	one := cases.Cases[0]
	if len(cases.Cases) != 1 || one.Name != "a" || len(one.Record) != 2 ||
		one.Record["q"] == nil || *one.Record["q"] != "1" ||
		one.Record["Q"] == nil || *one.Record["Q"] != "2" ||
		len(one.Expect) != 2 || one.Expect["r"] != "satisfied" || one.Expect["R"] != "undecided" {
		t.Fatalf("decoded unexpected cases: %+v", cases)
	}
}

func TestDecodeVerificationCasesKeepsUnicodeStructAliasesAndIDs(t *testing.T) {
	cases := decodeCases(t, `{"\u017fchemaVersion":"tei.cli.target-verification/v0","ca\u017fes":[
		{"name":"a","record":{"s":"1","\u017f":"2"},"expect":{"s":"satisfied","\u017f":"undecided"}}
	]}`)
	if len(cases.Cases) != 1 {
		t.Fatalf("decoded unexpected cases: %+v", cases)
	}
	one := cases.Cases[0]
	if len(one.Record) != 2 || one.Record["s"] == nil || *one.Record["s"] != "1" ||
		one.Record["ſ"] == nil || *one.Record["ſ"] != "2" ||
		len(one.Expect) != 2 || one.Expect["s"] != "satisfied" || one.Expect["ſ"] != "undecided" {
		t.Fatalf("decoded unexpected case: %+v", one)
	}
}

// The three words a generated application prints are stated once: a caller's
// case file, the answer parser and the comparison all read the same three.
func TestAnswerWordsAreTheThreeWordsTheApplicationPrints(t *testing.T) {
	if len(AnswerWords) != 3 {
		t.Fatalf("AnswerWords=%v, want three words", AnswerWords)
	}
	for _, word := range []string{AnswerSatisfied, AnswerNotSatisfied, AnswerUndecided} {
		if !isAnswerWord(word) {
			t.Fatalf("%q is not an answer word", word)
		}
	}
}
func TestParseAnswersReadsWhatTheApplicationPrints(t *testing.T) {
	answers, err := ParseAnswers(strings.NewReader(
		"sales.order_line.line_number_positive:satisfied\n" +
			"sales.order_line.quantity_positive:not-satisfied\r\n" +
			"\n"))
	if err != nil {
		t.Fatalf("parse answers: %v", err)
	}
	if answers["sales.order_line.quantity_positive"] != AnswerNotSatisfied {
		t.Fatalf("quantity answer=%q", answers["sales.order_line.quantity_positive"])
	}
	if len(answers) != 2 {
		t.Fatalf("read %d answers, want 2", len(answers))
	}
}

func TestParseAnswersRefusesOutputItCannotRead(t *testing.T) {
	for _, one := range []struct {
		name   string
		stdout string
		want   string
	}{
		{"no answer word", "rule\n", "not `rule:answer`"},
		{"empty answer", "rule:\n", "not `rule:answer`"},
		{"no rule", ":satisfied\n", "not `rule:answer`"},
		{"unknown word", "rule:pass\n", "printed \"pass\""},
		{"twice", "rule:satisfied\nrule:undecided\n", "twice"},
		{"nothing", "\n\n", "printed no answer"},
	} {
		t.Run(one.name, func(t *testing.T) {
			_, err := ParseAnswers(strings.NewReader(one.stdout))
			if err == nil || !strings.Contains(err.Error(), one.want) {
				t.Fatalf("error=%v, want %q", err, one.want)
			}
		})
	}
}

// answersFor returns a run function that answers every expected Rule with the
// given words, so the comparison is exercised without a process.
func answersFor(t *testing.T, rules map[string]string) func([]byte) (map[string]string, error) {
	t.Helper()
	return func(record []byte) (map[string]string, error) {
		var row map[string]*string
		if err := json.Unmarshal(record, &row); err != nil {
			return nil, err
		}
		return rules, nil
	}
}

func TestVerifyCasesAgreesWhenEveryExpectedAnswerIsPrinted(t *testing.T) {
	rules := []Rule{{ID: "a"}, {ID: "b"}}
	cases := decodeCases(t, `{"schemaVersion":"tei.cli.target-verification/v0","cases":[
	  {"name":"one","record":{"x":"1"},"expect":{"a":"satisfied","b":"undecided"}}]}`)
	result, err := VerifyCases(rules, answersFor(t, map[string]string{"a": "satisfied", "b": "undecided"}), cases)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !result.Passed() || result.Agreeing != 1 || result.NotAgreeing != 0 {
		t.Fatalf("verification=%+v", result)
	}
	if len(result.Cases[0].Answers) != 2 || !result.Cases[0].Answers[0].Agrees {
		t.Fatalf("answers=%+v", result.Cases[0].Answers)
	}
}

func TestVerifyCasesCountsAMismatchAndAMissingAnswer(t *testing.T) {
	rules := []Rule{{ID: "a"}}
	cases := decodeCases(t, `{"schemaVersion":"tei.cli.target-verification/v0","cases":[
	  {"name":"mismatch","record":{"case":"mismatch"},"expect":{"a":"satisfied"}},
	  {"name":"missing","record":{"case":"missing"},"expect":{"a":"undecided"}},
	  {"name":"error","record":{"case":"error"},"expect":{"a":"undecided"}}]}`)
	// The first case prints another word; the second prints no line for the
	// Rule it expects; the third cannot be asked at all.
	run := func(record []byte) (map[string]string, error) {
		var row map[string]*string
		if err := json.Unmarshal(record, &row); err != nil {
			return nil, err
		}
		switch {
		case row["case"] != nil && *row["case"] == "mismatch":
			return map[string]string{"a": "not-satisfied"}, nil
		case row["case"] != nil && *row["case"] == "missing":
			return map[string]string{"other-rule": "satisfied"}, nil
		}
		return nil, errors.New("the application exited with code 1")
	}
	result, err := VerifyCases(rules, run, cases)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if result.Agreeing != 0 || result.NotAgreeing != 3 {
		t.Fatalf("verification=%+v", result)
	}
	if result.Cases[0].Answers[0].Actual != "not-satisfied" || result.Cases[0].Answers[0].Agrees {
		t.Fatalf("mismatch=%+v", result.Cases[0].Answers[0])
	}
	if result.Cases[1].Answers[0].Actual != "" || result.Cases[1].Answers[0].Agrees {
		t.Fatalf("missing answer=%+v", result.Cases[1].Answers[0])
	}
	if result.Cases[2].Failure == "" || result.Cases[2].Agrees {
		t.Fatalf("failed case=%+v", result.Cases[2])
	}
	if result.Passed() {
		t.Fatal("a run with disagreeing cases passed")
	}
}

func TestVerifyCasesRefusesAnExpectationThisRunDidNotLower(t *testing.T) {
	cases := decodeCases(t, `{"schemaVersion":"tei.cli.target-verification/v0","cases":[
	  {"name":"other","expect":{"sales.order_line.unit_price_positive":"satisfied"}}]}`)
	_, err := VerifyCases([]Rule{{ID: "sales.order_line.quantity_positive"}}, answersFor(t, nil), cases)
	if err == nil || !strings.Contains(err.Error(), "did not lower") {
		t.Fatalf("error=%v", err)
	}
}

func TestDecodeVerificationCasesKeepsEmptyRecordMember(t *testing.T) {
	cases := decodeCases(t, `{"schemaVersion":"tei.cli.target-verification/v0","cases":[
		{"name":"a","record":{"":"extra","q":"5","literal":"\\uD800"},"expect":{"r":"satisfied"}}
	]}`)
	record := cases.Cases[0].Record
	if len(record) != 3 || record[""] == nil || *record[""] != "extra" ||
		record["q"] == nil || *record["q"] != "5" ||
		record["literal"] == nil || *record["literal"] != `\uD800` {
		t.Fatalf("record changed: %+v", record)
	}
	raw, err := cases.Cases[0].RecordJSON()
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]*string
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded[""] == nil || *decoded[""] != "extra" {
		t.Fatalf("record JSON lost the extra key: %s, %v", raw, err)
	}
}

func TestDecodeVerificationCasesRefusesEmptyMemberCollisionsAndExpectations(t *testing.T) {
	const prefix = `{"schemaVersion":"tei.cli.target-verification/v0","cases":[{"name":"a",`
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{prefix + `"record":{"":"old","":"new"},"expect":{"r":"satisfied"}}]}`, "declared more than once"},
		{prefix + `"expect":{"":"satisfied"}}]}`, "unnamed Rule"},
	} {
		if _, err := DecodeVerificationCases(strings.NewReader(tc.raw)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("error=%v, want %q", err, tc.want)
		}
	}
}
