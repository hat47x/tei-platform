package targetgen

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"tei/internal/plugin/transform"
)

// VerificationCasesSchema identifies the file a caller names with `-verify`.
// The file holds one record per case and the answers the caller expects; it is
// not a Rule declaration and it is not part of the World.
const VerificationCasesSchema = "tei.cli.target-verification/v0"

// The words a generated application prints. They are the same three words
// goemit's generated Result carries, and the comparison refuses anything else
// rather than reading an unknown word as agreement.
const (
	AnswerSatisfied    = "satisfied"
	AnswerNotSatisfied = "not-satisfied"
	AnswerUndecided    = "undecided"
)

// AnswerWords are the answers a verification case may expect.
var AnswerWords = []string{AnswerSatisfied, AnswerNotSatisfied, AnswerUndecided}

// VerificationCase is one record and the answers the caller expects for it.
//
// The record is what the generated application reads: one entry per Attribute
// the application evaluates, the value as the text the type parses, and null
// for an Attribute the record holds without a value. An Attribute the map does
// not hold was not fetched, which the application answers as undecided rather
// than as an empty value.
type VerificationCase struct {
	// Name identifies the case in the result. It is the caller's label and
	// names no Rule, Data or Attribute.
	Name string `json:"name"`
	// Record is the row the application evaluates.
	Record map[string]*string `json:"record"`
	// Expect is the answer each Rule must print for this record. At least one
	// Rule is expected; the application answers every Rule it was built with.
	Expect map[string]string `json:"expect"`
}

// VerificationCases is the file `-verify` names.
type VerificationCases struct {
	SchemaVersion string             `json:"schemaVersion"`
	Cases         []VerificationCase `json:"cases"`
}

// DecodeVerificationCases reads the caller's verification cases.
//
// The decode is strict: a field the file cannot use is refused rather than
// dropped, because a misspelled expectation would otherwise disappear and the
// remaining cases would read as agreement. Each expected answer must be one of
// the three words an application prints. Whether the named Rules are the Rules
// this run lowered is decided by VerifyCases, which knows them.
func DecodeVerificationCases(r io.Reader) (VerificationCases, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return VerificationCases{}, fmt.Errorf("read verification cases: %w", err)
	}
	// One leading UTF-8 BOM is a byte-order mark, not part of the document:
	// editors on Windows write it, and the JSON decoder refuses it because the
	// JSON grammar has no token for it. It is stripped rather than reported so
	// a caller's editor setting is not a document error.
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var cases VerificationCases
	if err := decoder.Decode(&cases); err != nil {
		return VerificationCases{}, fmt.Errorf("read verification cases: %w", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return VerificationCases{}, fmt.Errorf("verification cases carry data after the document")
	}
	// The typed decoder rejects unknown fields, but encoding/json accepts
	// repeated object members and silently keeps the last value. Use the
	// shared JSON member validator on the original bytes before accepting
	// any record or expectation. The transform Value domain's nonempty field
	// constraint is not part of the record input contract.
	if err := transform.ValidateJSONMembers(raw); err != nil {
		return VerificationCases{}, fmt.Errorf("read verification cases: %w", err)
	}
	if err := rejectVerificationFieldAliases(raw); err != nil {
		return VerificationCases{}, fmt.Errorf("read verification cases: %w", err)
	}
	if cases.SchemaVersion != VerificationCasesSchema {
		return VerificationCases{}, fmt.Errorf("verification cases schemaVersion %q, want %q", cases.SchemaVersion, VerificationCasesSchema)
	}
	if len(cases.Cases) == 0 {
		return VerificationCases{}, fmt.Errorf("verification cases name no case")
	}
	names := map[string]bool{}
	for i, one := range cases.Cases {
		if strings.TrimSpace(one.Name) == "" {
			return VerificationCases{}, fmt.Errorf("verification case %d names no name", i+1)
		}
		if names[one.Name] {
			return VerificationCases{}, fmt.Errorf("verification case name %q is repeated", one.Name)
		}
		names[one.Name] = true
		if len(one.Expect) == 0 {
			return VerificationCases{}, fmt.Errorf("verification case %q expects no answer; name at least one Rule", one.Name)
		}
		for rule, want := range one.Expect {
			if strings.TrimSpace(rule) == "" {
				return VerificationCases{}, fmt.Errorf("verification case %q expects an answer for an unnamed Rule", one.Name)
			}
			if !isAnswerWord(want) {
				return VerificationCases{}, fmt.Errorf(
					"verification case %q expects %q for %s; write %s",
					one.Name, want, rule, strings.Join(AnswerWords, ", "))
			}
		}
	}
	return cases, nil
}

// Only the root and case objects decode into structs. Their field names
// match case-insensitively in encoding/json; the keys inside record and
// expect are business IDs and must retain exact string identity.
func rejectVerificationFieldAliases(raw []byte) error {
	// Exact duplicates and malformed Unicode have already been rejected.
	// RawMessage maps retain the spelling of the remaining member names.
	check := func(object map[string]json.RawMessage, names ...string) error {
		seen := map[string]bool{}
		for field := range object {
			for _, name := range names {
				if !strings.EqualFold(field, name) {
					continue
				}
				if seen[name] {
					return fmt.Errorf("JSON struct field %q is declared more than once (case-folded alias)", name)
				}
				seen[name] = true
			}
		}
		return nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return err
	}
	if err := check(root, "schemaVersion", "cases"); err != nil {
		return err
	}
	for field, value := range root {
		if strings.EqualFold(field, "cases") {
			var cases []map[string]json.RawMessage
			if err := json.Unmarshal(value, &cases); err != nil {
				return err
			}
			for _, one := range cases {
				if err := check(one, "name", "record", "expect"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func isAnswerWord(word string) bool {
	for _, candidate := range AnswerWords {
		if word == candidate {
			return true
		}
	}
	return false
}

// RecordJSON is the record as the generated application reads it.
func (c VerificationCase) RecordJSON() ([]byte, error) {
	record := c.Record
	if record == nil {
		record = map[string]*string{}
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return nil, fmt.Errorf("write the record of verification case %q: %w", c.Name, err)
	}
	return raw, nil
}

// RuleAnswer is one expected answer and the answer the application printed.
type RuleAnswer struct {
	Rule     string `json:"rule"`
	Expected string `json:"expected"`
	// Actual is the answer the executable printed, or the empty string when
	// it printed none for this Rule.
	Actual string `json:"actual"`
	Agrees bool   `json:"agrees"`
}

// VerificationCaseResult is what one case did.
type VerificationCaseResult struct {
	Name    string       `json:"name"`
	Answers []RuleAnswer `json:"answers"`
	// Agrees is true when every expected answer was printed as expected. A
	// case the executable could not answer is not agreement.
	Agrees bool `json:"agrees"`
	// Failure names why the case could not be asked, if it could not: the
	// application did not run, or its output could not be read.
	Failure string `json:"failure,omitempty"`
}

// VerificationResult is the whole verification of one run.
type VerificationResult struct {
	// Cases holds each case in the order the file named them.
	Cases []VerificationCaseResult `json:"cases"`
	// Agreeing counts the cases whose every expected answer was printed as
	// expected; NotAgreeing counts the rest, including a case that could not
	// be asked. The two counts add up to len(Cases).
	Agreeing    int `json:"agreeing"`
	NotAgreeing int `json:"notAgreeing"`
}

// Passed reports whether every case agreed. It is false when any case could
// not be asked: a case that did not run is not a passing case.
func (v VerificationResult) Passed() bool {
	return v.NotAgreeing == 0 && len(v.Cases) != 0
}

// VerifyCases asks the caller's records through the built application and
// compares its answers with the expected ones.
//
// run is the caller's way of executing the application on one record: it
// returns the answers the executable printed. It is injected so the comparison
// is tested without starting a process.
//
// The Rules named by the cases must be among the Rules this run lowered: an
// expectation about a Rule the application was not built with would otherwise
// read as a mismatch the caller cannot fix, when the caller's case file is what
// names the wrong subject.
func VerifyCases(rules []Rule, run func(record []byte) (map[string]string, error), cases VerificationCases) (VerificationResult, error) {
	if len(cases.Cases) != 0 && run == nil {
		return VerificationResult{}, fmt.Errorf("verification needs a way to run the application")
	}
	lowered := make(map[string]bool, len(rules))
	for _, rule := range rules {
		lowered[rule.ID] = true
	}
	result := VerificationResult{Cases: make([]VerificationCaseResult, 0, len(cases.Cases))}
	for _, one := range cases.Cases {
		for rule := range one.Expect {
			if !lowered[rule] {
				return VerificationResult{}, fmt.Errorf(
					"verification case %q expects an answer of Rule %s, which this run did not lower",
					one.Name, rule)
			}
		}
		recordJSON, err := one.RecordJSON()
		if err != nil {
			return VerificationResult{}, err
		}
		answers, err := run(recordJSON)
		caseResult := VerificationCaseResult{Name: one.Name, Agrees: true}
		if err != nil {
			caseResult.Agrees = false
			caseResult.Failure = err.Error()
		}
		if err == nil {
			ids := make([]string, 0, len(one.Expect))
			for rule := range one.Expect {
				ids = append(ids, rule)
			}
			sort.Strings(ids)
			for _, rule := range ids {
				actual, printed := answers[rule]
				answer := RuleAnswer{
					Rule:     rule,
					Expected: one.Expect[rule],
					Agrees:   printed && actual == one.Expect[rule],
				}
				if printed {
					answer.Actual = actual
				}
				if !answer.Agrees {
					caseResult.Agrees = false
				}
				caseResult.Answers = append(caseResult.Answers, answer)
			}
		}
		if caseResult.Agrees {
			result.Agreeing++
		} else {
			result.NotAgreeing++
		}
		result.Cases = append(result.Cases, caseResult)
	}
	return result, nil
}

// ParseAnswers reads the answers a generated application printed.
//
// The application prints one line per Rule as `rule:answer`, sorted by Rule,
// and nothing else on stdout. A line that is not that shape, a Rule printed
// twice, or an answer that is not one of the three words is refused rather than
// skipped: a caller that cannot read the output must not be told the answers
// agreed.
func ParseAnswers(r io.Reader) (map[string]string, error) {
	answers := map[string]string{}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		colon := strings.LastIndex(line, ":")
		if colon <= 0 || colon == len(line)-1 {
			return nil, fmt.Errorf("the application printed %q, which is not `rule:answer`", line)
		}
		rule := line[:colon]
		answer := line[colon+1:]
		if !isAnswerWord(answer) {
			return nil, fmt.Errorf("the application printed %q as the answer of %s; write %s", answer, rule, strings.Join(AnswerWords, ", "))
		}
		if _, repeated := answers[rule]; repeated {
			return nil, fmt.Errorf("the application printed %s twice", rule)
		}
		answers[rule] = answer
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read the application's answers: %w", err)
	}
	if len(answers) == 0 {
		return nil, fmt.Errorf("the application printed no answer")
	}
	return answers, nil
}
