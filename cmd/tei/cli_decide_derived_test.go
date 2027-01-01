package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The derivation the mark declares must be something a business reader can see
// in the answer, not a fact hidden behind `-record`.
//
// The Expected values are written here from the example's authored mark and
// record, before the CLI is run:
//
//   - `exception_granted` is derived from ten rules, in the order the mark
//     writes them (approved_on_is_stated, approved_by_is_stated,
//     requested_by_is_stated, requester_differs_from_approver,
//     approver_role_is_stated, approver_role_is_the_required_role,
//     approved_not_after_valid_from,
//     approved_not_after_evaluated_on, revocation_not_before_approval,
//     evaluated_before_revocation).
//   - `exception_in_period` is derived from two rules (valid_from_not_after_
//     evaluated_on, evaluated_on_not_after_valid_to).
//
// The record EXC-EXPIRED (approval 2026-03-15, period 2026-04-01..2026-06-30,
// revocation fetched and empty, evaluated 2026-07-01) makes exception_granted
// true and exception_in_period false: the evaluation day is past valid_to.
const (
	derivedExampleWorkspace = "../../examples/regulation-governance"
	derivedOperator         = "governance.exception_coverage"
)

var (
	derivedGrantedRules = []string{
		"governance.exception.approved_on_is_stated",
		"governance.exception.approved_by_is_stated",
		"governance.exception.requested_by_is_stated",
		"governance.exception.requester_differs_from_approver",
		"governance.exception.approver_role_is_stated",
		"governance.exception.approver_role_is_the_required_role",
		"governance.exception.approved_not_after_valid_from",
		"governance.exception.approved_not_after_evaluated_on",
		"governance.exception.revocation_not_before_approval",
		"governance.exception.evaluated_before_revocation",
	}
	derivedPeriodRules = []string{
		"governance.exception.valid_from_not_after_evaluated_on",
		"governance.exception.evaluated_on_not_after_valid_to",
	}
)

// writeDerivedRecord writes the record the rules read. revoked_on is written as
// a fetched-and-empty value, which the mark treats as satisfied.
func writeDerivedRecord(t *testing.T, withRevokedOn bool) string {
	t.Helper()
	fields := map[string]string{
		"governance.exception.valid_from":    "2026-04-01",
		"governance.exception.valid_to":      "2026-06-30",
		"governance.exception.approved_on":   "2026-03-15",
		"governance.exception.approved_by":   "tanaka",
		"governance.exception.approver_role": "sales-manager",
		"governance.exception.required_role": "sales-manager",
		"governance.exception.requested_by":  "sato",
		"governance.exception.evaluated_on":  "2026-07-01",
	}
	if withRevokedOn {
		fields["governance.exception.revoked_on"] = ""
	}
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "record.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runDerivedDecide(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	code, err := runDecideCommandLine(args, &out)
	if code != 0 || err != nil {
		t.Fatalf("decide failed: code=%d err=%v output=%s", code, err, out.String())
	}
	return out.String()
}

// TestThePageStatesTheDeclaredDerivation checks the page a business reader gets:
// the declared rules in written order, and the value the derivation reached.
func TestThePageStatesTheDeclaredDerivation(t *testing.T) {
	record := writeDerivedRecord(t, true)
	page := runDerivedDecide(t,
		"-workspace", derivedExampleWorkspace,
		"-operator", derivedOperator,
		"-record", record,
		"-values", "exception_scope_matches=true",
		"-format", "markdown",
	)
	// The section exists and stands before the rows it fed.
	section := page[strings.Index(page, "## 導出した入力"):]
	section = section[:strings.Index(section, "\n## ")+1]
	for _, want := range []string{
		"- `exception_granted` の宣言された規則: `" + strings.Join(derivedGrantedRules, "`、`") + "`",
		"- `exception_granted` の導出の値: `true`",
		"- `exception_in_period` の宣言された規則: `" + strings.Join(derivedPeriodRules, "`、`") + "`",
		"- `exception_in_period` の導出の値: `false`",
	} {
		if !strings.Contains(section, want) {
			t.Fatalf("the derivation section does not say %q:\n%s", want, section)
		}
	}
	// The rules are the declared references, not a claim about what ran: the
	// page must not call them evaluated (#8141 is the separate record).
	if strings.Contains(section, "評価した規則") {
		t.Fatalf("the page calls the declared rules evaluated:\n%s", section)
	}
}

// TestTheJSONCarriesTheSameDerivationAsThePage checks that the machine-readable
// form and the page describe one derivation, not two.
func TestTheJSONCarriesTheSameDerivationAsThePage(t *testing.T) {
	record := writeDerivedRecord(t, true)
	raw := runDerivedDecide(t,
		"-workspace", derivedExampleWorkspace,
		"-operator", derivedOperator,
		"-record", record,
		"-values", "exception_scope_matches=true",
		"-format", "json",
	)
	var envelope struct {
		Result struct {
			Derived []struct {
				Input     string   `json:"input"`
				Rules     []string `json:"rules"`
				Value     string   `json:"value"`
				Undecided string   `json:"undecided"`
			} `json:"derived"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("cannot read the JSON answer: %v %s", err, raw)
	}
	got := envelope.Result.Derived
	if len(got) != 2 {
		t.Fatalf("derived inputs = %d, want 2: %s", len(got), raw)
	}
	if got[0].Input != "exception_granted" || got[1].Input != "exception_in_period" {
		t.Fatalf("derived inputs are not in the mark's written order: %+v", got)
	}
	if strings.Join(got[0].Rules, "\x00") != strings.Join(derivedGrantedRules, "\x00") {
		t.Fatalf("exception_granted rules = %v, want %v", got[0].Rules, derivedGrantedRules)
	}
	if strings.Join(got[1].Rules, "\x00") != strings.Join(derivedPeriodRules, "\x00") {
		t.Fatalf("exception_in_period rules = %v, want %v", got[1].Rules, derivedPeriodRules)
	}
	if got[0].Value != "true" || got[1].Value != "false" || got[0].Undecided != "" || got[1].Undecided != "" {
		t.Fatalf("derived values = %+v, want true and false without undecided causes", got)
	}
}

// TestThePageStatesAnUndecidedDerivation checks the case a reader most needs:
// the derivation could not decide, and the page names the reason instead of
// leaving the value unexplained.
//
// The record omits revoked_on, so the rule that reads it cannot be decided; the
// conjunction stays undecided and names that rule.
func TestThePageStatesAnUndecidedDerivation(t *testing.T) {
	record := writeDerivedRecord(t, false)
	page := runDerivedDecide(t,
		"-workspace", derivedExampleWorkspace,
		"-operator", derivedOperator,
		"-record", record,
		"-values", "exception_scope_matches=true",
		"-format", "markdown",
	)
	for _, want := range []string{
		"- 結果: この記録では判定できません（`undecided`）。",
		"- `exception_granted` の導出: 判定できない（rule governance.exception.evaluated\\_before\\_revocation is undecided）",
		"- `exception_in_period` の導出の値: `false`",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page does not say %q:\n%s", want, page)
		}
	}
	if strings.Contains(page, "- `exception_granted` の導出の値:") {
		t.Fatalf("the page states a value for an undecided derivation:\n%s", page)
	}
}

// A decision without a supplied record has no derivation to state, and the page
// must not invent an empty section: -values does not derive anything.
func TestThePageHasNoDerivationSectionWithoutARecord(t *testing.T) {
	page := runDerivedDecide(t,
		"-workspace", derivedExampleWorkspace,
		"-operator", derivedOperator,
		"-values", "exception_granted=true,exception_in_period=false,exception_scope_matches=true",
		"-format", "markdown",
	)
	if strings.Contains(page, "## 導出した入力") {
		t.Fatalf("the page states a derivation although no record was supplied:\n%s", page)
	}
}
