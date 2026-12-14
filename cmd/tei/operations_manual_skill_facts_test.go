package main

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"tei/internal/opsmanual"
)

// The ops-manual-review Skill states the measured facts of the change-handbook
// pair so a generative assistant can answer from them. Measured numbers in prose
// go stale silently: a fixture step is added, the command's behaviour changes,
// and the Skill keeps telling an assistant something the envelope no longer
// says. This test counts the same facts from the envelope and compares them with
// the numbers the Skill states, so a change to either side has to state both.
//
// Nothing here decides what the numbers mean; it only keeps the asset honest.
const skillPath = "../../skills/ops-manual-review/SKILL.md"

var (
	skillPairManuals        = regexp.MustCompile(`手順書\*\*(\d+)冊\*\*`)
	skillFirstChangeSteps   = regexp.MustCompile("`destination-order-change-first-change` (\\d+) step")
	skillSecondChangeSteps  = regexp.MustCompile("`destination-order-change-second-change` (\\d+) step")
	skillUnresolvedRules    = regexp.MustCompile("`unresolved-rule` \\*\\*(\\d+)件\\*\\*")
	skillUnresolvedProse    = regexp.MustCompile("`unresolved-prose-reference` \\*\\*(\\d+)件\\*\\*")
	skillGeneratedScenarios = regexp.MustCompile(`生成シナリオ\*\*(\d+)件\*\*`)
	skillNotGenerated       = regexp.MustCompile("`notGenerated` \\*\\*(\\d+)件\\*\\*")
	skillDiagnostics        = regexp.MustCompile("`diagnostics` (\\d+)")
	skillRuleID             = regexp.MustCompile("`(sales\\.order_line\\.unit_price_[a-z_]+)`")
)

func skillPairLine(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatalf("read %s: %v", skillPath, err)
	}
	return string(data)
}

func skillNumber(t *testing.T, text, name string, pattern *regexp.Regexp) int {
	t.Helper()
	match := pattern.FindStringSubmatch(text)
	if match == nil {
		t.Fatalf("the Skill's change-handbook facts do not state %s; add it to the bullet so this test can keep it true", name)
	}
	value, err := strconv.Atoi(match[1])
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	return value
}

// The bullet is the one that starts with the pair's heading and no other line.
func skillPairBullet(t *testing.T, document string) string {
	t.Helper()
	for _, line := range strings.Split(document, "\n") {
		if strings.HasPrefix(line, "- 変更手順書の対") {
			return line
		}
	}
	t.Fatal("the Skill has no bullet stating the change-handbook pair's measured facts")
	return ""
}

func TestSkillStatesTheEnvelopeFactsOfTheChangePair(t *testing.T) {
	var out bytes.Buffer
	code, err := opsManualJSON(&out, changePairFixture, changePairWorkspace, "", 0)
	if err != nil {
		t.Fatalf("opsManualJSON: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, stdout = %s", code, out.String())
	}
	var envelope struct {
		OK     bool           `json:"ok"`
		Result opsManualValue `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v\n%s", err, out.String())
	}
	if !envelope.OK {
		t.Fatalf("the pair did not read ok: %s", out.String())
	}

	bullet := skillPairBullet(t, skillPairLine(t))

	// Actual counts, from the envelope the product returns.
	stepCounts := map[string]int{}
	for _, manual := range envelope.Result.Reading.Manuals {
		stepCounts[manual.ID] = len(manual.Steps)
	}
	unresolvedRules := 0
	var ruleSubjects []string
	proseReferences := 0
	for _, check := range envelope.Result.Consistency.Checks {
		switch {
		case check.Direction == opsmanual.DirectionManualToDesign && check.Code == opsmanual.CheckUnresolvedRule:
			unresolvedRules++
			ruleSubjects = append(ruleSubjects, check.Subject)
		case check.Direction == opsmanual.DirectionManualToDesign && check.Code == opsmanual.CheckUnresolvedProseReference:
			proseReferences++
		}
	}
	actual := map[string]int{
		"manuals":             len(envelope.Result.Reading.Manuals),
		"first change steps":  stepCounts[firstChangeManualID],
		"second change steps": stepCounts[secondChangeManualID],
		"unresolved-rule":     unresolvedRules,
		"unresolved-prose":    proseReferences,
		"generated scenarios": len(envelope.Result.Consistency.GeneratedScenarios),
		"notGenerated":        len(envelope.Result.Consistency.NotGenerated),
		"diagnostics":         len(envelope.Result.Reading.Diagnostics),
	}
	stated := map[string]int{
		"manuals":             skillNumber(t, bullet, "the manual count", skillPairManuals),
		"first change steps":  skillNumber(t, bullet, "the first change's step count", skillFirstChangeSteps),
		"second change steps": skillNumber(t, bullet, "the second change's step count", skillSecondChangeSteps),
		"unresolved-rule":     skillNumber(t, bullet, "the unresolved-rule count", skillUnresolvedRules),
		"unresolved-prose":    skillNumber(t, bullet, "the unresolved-prose-reference count", skillUnresolvedProse),
		"generated scenarios": skillNumber(t, bullet, "the generated-scenario count", skillGeneratedScenarios),
		"notGenerated":        skillNumber(t, bullet, "the notGenerated count", skillNotGenerated),
		"diagnostics":         skillNumber(t, bullet, "the diagnostics count", skillDiagnostics),
	}
	var names []string
	for name := range actual {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if actual[name] != stated[name] {
			t.Fatalf("the Skill states %d for %s, the envelope says %d; state the measured value in the same change",
				stated[name], name, actual[name])
		}
	}

	// The subjects the Skill names are the unresolved ones, and both rules
	// appear (the one the first change adds and the one the second rewrites).
	skillIDs := map[string]bool{}
	for _, match := range skillRuleID.FindAllStringSubmatch(bullet, -1) {
		skillIDs[match[1]] = true
	}
	actualIDs := map[string]bool{}
	for _, subject := range ruleSubjects {
		actualIDs[subject] = true
	}
	if len(skillIDs) != len(actualIDs) {
		t.Fatalf("the Skill names %d rule(s), the envelope reports %d unresolved: %v vs %v",
			len(skillIDs), len(actualIDs), skillIDs, actualIDs)
	}
	for id := range actualIDs {
		if !skillIDs[id] {
			t.Fatalf("the Skill does not name %q, which the envelope reports as unresolved", id)
		}
	}
}
