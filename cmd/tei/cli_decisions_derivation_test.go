package main

import (
	"bytes"
	"strings"
	"testing"
)

// The table's page must say which inputs the mark derives and from which rules,
// so a reader knows an input is filled from the record's rules rather than
// supplied by the caller.
//
// The Expected rules below are written from the example's authored mark, before
// the command is run: `exception_granted` is derived from eight rules in the
// order the mark writes them, and `exception_in_period` from two.
func TestTheTablePageStatesTheDeclaredDerivation(t *testing.T) {
	var out bytes.Buffer
	code, err := runDecisionsCommandLine([]string{
		"-workspace", derivedExampleWorkspace,
		"-operator", derivedOperator,
		"-format", "markdown",
	}, &out)
	if code != 0 || err != nil {
		t.Fatalf("decisions failed: code=%d err=%v output=%s", code, err, out.String())
	}
	page := out.String()
	// The section follows the values it explains and precedes the table.
	derivationAt := strings.Index(page, "## 導出する入力")
	tableAt := strings.Index(page, "## 判定表")
	if derivationAt < 0 || tableAt < 0 || derivationAt > tableAt {
		t.Fatalf("the derivation section is not between 読む値 and 判定表:\n%s", page)
	}
	section := page[derivationAt:tableAt]
	for _, want := range []string{
		"この表の mark が規則から導出すると宣言した入力です。規則は mark に書いた順です。",
		"- `exception_granted` の宣言された規則: `" + strings.Join(derivedGrantedRules, "`、`") + "`",
		"- `exception_in_period` の宣言された規則: `" + strings.Join(derivedPeriodRules, "`、`") + "`",
	} {
		if !strings.Contains(section, want) {
			t.Fatalf("the table page does not say %q:\n%s", want, section)
		}
	}
	// The table page holds no record, so it states no derived value. A value
	// here would claim one record's answer for the whole table.
	for _, deny := range []string{"の導出の値:", "判定できない（"} {
		if strings.Contains(section, deny) {
			t.Fatalf("the table page states a value it cannot know (%q):\n%s", deny, section)
		}
	}
}

// A table whose mark declares no derivation must not grow an empty section: the
// page states what the table is, not what it might have been.
func TestTheTablePageHasNoDerivationSectionWithoutADeclaration(t *testing.T) {
	var out bytes.Buffer
	code, err := runDecisionsCommandLine([]string{
		"-workspace", "../../examples/decision-table",
		"-operator", "sales.shipping_band",
		"-format", "markdown",
	}, &out)
	if code != 0 || err != nil {
		t.Fatalf("decisions failed: code=%d err=%v output=%s", code, err, out.String())
	}
	if strings.Contains(out.String(), "## 導出する入力") {
		t.Fatalf("the page of a table without a derivation states one:\n%s", out.String())
	}
}
