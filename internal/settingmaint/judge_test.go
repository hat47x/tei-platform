package settingmaint

import (
	"strings"
	"testing"

	"tei/internal/settingsop"
)

// maintSheet is one operation-owned sheet with a required, an optional and a
// secret setting, so the tests can name real rules.
func maintSheet() settingsop.Sheet {
	return settingsop.Sheet{
		Sheet: "sales.stock_message",
		Mode:  settingsop.ReadModeInterval,
		Settings: []settingsop.Setting{
			{Name: "short", Type: "std.text", Initial: "在庫が足りません", HasInitial: true},
			{Name: "threshold", Type: "std.decimal", Required: true, Initial: "5", HasInitial: true},
			{Name: "api_key", Type: "std.text", Required: true},
		},
	}
}

// A declared setting with a value is accepted: the ordinary save is the one
// that must keep working.
func TestJudgeAcceptsADeclaredSettingWithValue(t *testing.T) {
	decision, refusal := Judge(maintSheet(), "short", "在庫がわずかしかありません")
	if decision != DecisionAccept {
		t.Fatalf("decision=%q refusal=%+v", decision, refusal)
	}
}

// A name the sheet does not declare is refused: writing it would put a value
// in the store that no code reads.
func TestJudgeRefusesAnUndeclaredSetting(t *testing.T) {
	decision, refusal := Judge(maintSheet(), "nosuch", "任意の値")
	if decision != DecisionRefuse {
		t.Fatal("an undeclared setting was accepted")
	}
	if refusal == nil || !strings.Contains(refusal.Rule, "declared settings only") {
		t.Fatalf("refusal=%+v", refusal)
	}
	// The refusal names the rule, not the value.
	if refusal != nil && strings.Contains(refusal.Detail, "任意の値") {
		t.Fatal("the refusal echoes the proposed value")
	}
}

// A required setting cannot be emptied: an operation cannot be served without
// a value.
func TestJudgeRefusesAnEmptyRequiredSetting(t *testing.T) {
	for _, value := range []string{"", "   ", "\t"} {
		decision, refusal := Judge(maintSheet(), "threshold", value)
		if decision != DecisionRefuse {
			t.Fatalf("value=%q was accepted", value)
		}
		if refusal == nil || !strings.Contains(refusal.Rule, "cannot be emptied") {
			t.Fatalf("refusal=%+v", refusal)
		}
	}
}

// An optional setting may be emptied: the empty string is a value, and the
// design did not require one.
func TestJudgeAcceptsAnEmptyOptionalSetting(t *testing.T) {
	decision, refusal := Judge(maintSheet(), "short", "")
	if decision != DecisionAccept {
		t.Fatalf("decision=%q refusal=%+v", decision, refusal)
	}
}

// A secret setting is never written through the screen: the form body is a
// plain channel, and the design's secret rules name other channels.
func TestJudgeRefusesASecretSetting(t *testing.T) {
	sheet := maintSheet()
	for i := range sheet.Settings {
		if sheet.Settings[i].Name == "api_key" {
			sheet.Settings[i].Secret = true
		}
	}
	decision, refusal := Judge(sheet, "api_key", "hunter2")
	if decision != DecisionRefuse {
		t.Fatal("a secret setting was accepted")
	}
	if refusal == nil || !strings.Contains(refusal.Rule, "secret") {
		t.Fatalf("refusal=%+v", refusal)
	}
	// The refusal must not echo the secret.
	if refusal != nil && strings.Contains(refusal.Error(), "hunter2") {
		t.Fatal("the refusal echoes the secret value")
	}
}
