package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// The input's missing endpoint has a different cause when its key is absent
// and when it was read but has no value. Both are normal answers, not errors.
func TestDecideRecordProjectsObservedDerivationReasons(t *testing.T) {
	for _, tc := range []struct {
		name    string
		fetched bool
		reason  string
	}{
		{name: "unread", reason: "value-not-fetched"},
		{name: "null", fetched: true, reason: "value-null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := map[string]string{
				"governance.exception.valid_from":   "2026-04-01",
				"governance.exception.revoked_on":   "",
				"governance.exception.approved_on":  "2026-03-15",
				"governance.exception.approved_by":  "tanaka",
				"governance.exception.requested_by": "sato",
				"governance.exception.evaluated_on": "2026-05-01",
			}
			if tc.fetched {
				fields["governance.exception.valid_to"] = ""
			}
			raw, err := json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "record.json")
			if err := os.WriteFile(path, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			args := []string{"-workspace", derivedExampleWorkspace, "-operator", derivedOperator, "-record", path, "-values", "exception_scope_matches=true"}
			run := func(format string) string {
				t.Helper()
				return runDerivedDecide(t, append(args, "-format", format)...)
			}
			var response struct {
				OK     bool `json:"ok"`
				Result struct {
					Outcome string `json:"outcome"`
					Derived []struct {
						Input          string   `json:"input"`
						Value          string   `json:"value"`
						EvaluatedRules []string `json:"evaluatedRules"`
						Reasons        []struct {
							Rule      string `json:"rule"`
							Reason    string `json:"reason"`
							Attribute string `json:"attribute"`
						} `json:"undecidedReasons"`
					} `json:"derived"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(run("json")), &response); err != nil {
				t.Fatal(err)
			}
			if !response.OK || response.Result.Outcome != "undecided" {
				t.Fatalf("want normal undecided response: %+v", response)
			}
			found := false
			for _, input := range response.Result.Derived {
				if input.Input != "exception_in_period" {
					continue
				}
				found = true
				if input.Value != "" || !reflect.DeepEqual(input.EvaluatedRules, []string{
					"governance.exception.valid_from_not_after_evaluated_on",
					"governance.exception.evaluated_on_not_after_valid_to",
				}) || len(input.Reasons) != 1 {
					t.Fatalf("unexpected period evidence: %+v", input)
				}
				got := input.Reasons[0]
				if got.Rule != "governance.exception.evaluated_on_not_after_valid_to" || got.Attribute != "governance.exception.valid_to" || got.Reason != tc.reason {
					t.Fatalf("wrong reason: %+v", got)
				}
			}
			if !found {
				t.Fatal("period derivation missing")
			}
			for _, format := range []string{"text", "markdown"} {
				out := run(format)
				for _, want := range []string{tc.reason, "governance.exception.valid_to", "governance.exception.evaluated_on_not_after_valid_to"} {
					if !strings.Contains(out, want) {
						t.Fatalf("%s missing %q: %s", format, want, out)
					}
				}
			}
		})
	}
}

// The final input belongs to the bound predecessor even when it has no answer.
// The original record derivation remains local evidence, not a final cause.
func TestDecisionDerivedEvidenceDoesNotMisattributeBoundInput(t *testing.T) {
	derived := []workspace.DerivedInput{{
		Input:          "period",
		Rules:          []core.CanonicalID{"example.first", "example.second"},
		EvaluatedRules: []core.CanonicalID{"example.first", "example.second"},
		Undecided:      "rule example.first is undecided",
		UndecidedReasons: []workspace.DerivedUndecidedReason{{
			Rule:  "example.first",
			Cause: validationeval.Undecided{Reason: "value-null", Attribute: "example.day"},
		}},
	}}
	for _, tc := range []struct {
		name       string
		inference  workspace.DecisionInference
		before     []workspace.DecisionPredecessorAnswer
		wantSource string
		wantText   bool
	}{
		{name: "record remains source", inference: workspace.DecisionInference{Outcome: workspace.DecisionUndecided, Unread: []string{"period"}}, wantText: true},
		{name: "direct input also unread", inference: workspace.DecisionInference{Outcome: workspace.DecisionUndecided, Unread: []string{"period", "scope"}}, wantText: true},
		{name: "predecessor did not answer", inference: workspace.DecisionInference{Outcome: workspace.DecisionUndecided, Unread: []string{"period"}}, before: []workspace.DecisionPredecessorAnswer{{Operator: "example.before", Input: "period", Inference: workspace.DecisionInference{Outcome: workspace.DecisionUndecided}}}, wantSource: "example.before"},
		{name: "predecessor answered", inference: workspace.DecisionInference{Outcome: workspace.DecisionMatched}, before: []workspace.DecisionPredecessorAnswer{{Operator: "example.before", Input: "period", Offered: true}}, wantSource: "example.before"},
		{name: "another input remains unread", inference: workspace.DecisionInference{Outcome: workspace.DecisionUndecided, Unread: []string{"scope"}}, before: []workspace.DecisionPredecessorAnswer{{Operator: "example.before", Input: "period", Offered: true}}, wantSource: "example.before"},
		{name: "unbound predecessor", inference: workspace.DecisionInference{Outcome: workspace.DecisionUndecided, Unread: []string{"period"}}, before: []workspace.DecisionPredecessorAnswer{{Operator: "example.before"}}, wantText: true},
		{name: "other input bound", inference: workspace.DecisionInference{Outcome: workspace.DecisionUndecided, Unread: []string{"period", "scope"}}, before: []workspace.DecisionPredecessorAnswer{{Operator: "example.before", Input: "scope"}}, wantText: true},
		{name: "only direct input unread", inference: workspace.DecisionInference{Outcome: workspace.DecisionUndecided, Unread: []string{"scope"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := makeDecisionReport(workspace.DecisionTable{}, tc.inference, tc.before, derived)
			got := report.Derived[0]
			if got.ReplacedByPredecessor != tc.wantSource || !reflect.DeepEqual(got.Rules, []string{"example.first", "example.second"}) || !reflect.DeepEqual(got.EvaluatedRules, []string{"example.first", "example.second"}) || len(got.UndecidedReasons) != 1 {
				t.Fatalf("wrong local derivation/source: %+v", got)
			}
			var out bytes.Buffer
			if err := writeDecisionDerivedCausesText(&out, report); err != nil {
				t.Fatal(err)
			}
			want := ""
			if tc.wantText {
				want = "derived period: rule example.first: value-null (attribute example.day)\n"
			}
			if out.String() != want {
				t.Fatalf("final explanation = %q, want %q", out.String(), want)
			}
		})
	}
}

func TestDecideRecordProjectsShortCircuitWithoutInventingReasons(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record.json")
	raw := []byte(`{
		"governance.exception.valid_from":"2026-04-01",
		"governance.exception.valid_to":"2026-06-30",
		"governance.exception.revoked_on":"",
		"governance.exception.approved_on":"",
		"governance.exception.approved_by":"tanaka",
		"governance.exception.requested_by":"sato",
		"governance.exception.evaluated_on":"2026-05-01"
	}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-workspace", derivedExampleWorkspace, "-operator", derivedOperator, "-record", path, "-values", "exception_scope_matches=true"}
	response := decodeV1Response(t, []byte(runDerivedDecide(t, append(args, "-format", "json")...)))
	var report decisionReport
	if err := json.Unmarshal(response.Result, &report); err != nil {
		t.Fatal(err)
	}
	if report.Outcome != "matched" || unquoteDecisionText(report.Answer) != "control-required" {
		t.Fatalf("wrong decision: %+v", report)
	}
	if len(report.Derived) != 2 || report.Derived[0].Input != "exception_granted" {
		t.Fatalf("missing approval derivation: %+v", report.Derived)
	}
	got := report.Derived[0]
	if got.Value != "false" || !reflect.DeepEqual(got.Rules, derivedGrantedRules) || !reflect.DeepEqual(got.EvaluatedRules, []string{"governance.exception.approved_on_is_stated"}) || got.Undecided != "" || len(got.UndecidedReasons) != 0 {
		t.Fatalf("short-circuit evidence is not the observed prefix: %+v", got)
	}
	page := runDerivedDecide(t, append(args, "-format", "markdown")...)
	want := "- `exception_granted` の実際の評価範囲: `governance.exception.approved_on_is_stated`\n"
	if !strings.Contains(page, want) || strings.Contains(page, "- `exception_granted` の導出時の理由:") {
		t.Fatalf("wrong short-circuit explanation: %s", page)
	}
}
