package settingstatus_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"tei/core/identity"
	"tei/internal/settingsenv"
	"tei/internal/settingstartup"
	"tei/internal/settingstatus"
)

func statusSheet(name string, settings ...settingsenv.Setting) settingsenv.Sheet {
	return settingsenv.Sheet{Sheet: identity.CanonicalID(name), Settings: settings}
}

func statusSetting(name, typ string, required, secret bool) settingsenv.Setting {
	return settingsenv.Setting{Name: name, Type: identity.CanonicalID(typ), Required: required, Secret: secret}
}

// statusInput builds the declaration side of one check. The caller adds the
// observed names and delivery.
func statusInput(sheets ...settingsenv.Sheet) settingstartup.Input {
	return settingstartup.Input{
		Loaded:            true,
		DesignSheets:      1,
		OperationSheets:   1,
		EnvironmentSheets: sheets,
	}
}

func declaredNames(sheets ...settingsenv.Sheet) map[string]bool {
	names := map[string]bool{}
	for _, sheet := range sheets {
		for _, setting := range sheet.Settings {
			names[setting.Name] = true
		}
	}
	return names
}

// A complete observation resolves: every required value is stated, and the
// undeclared list is empty.
func TestACompleteObservationResolves(t *testing.T) {
	declaration := statusInput(statusSheet("order_entry.connection",
		statusSetting("url", "std.text", true, false),
		statusSetting("page_size", "std.integer", false, false),
	))
	report := settingstatus.Check(settingstatus.Input{
		Startup:       declaration,
		Values:        settingsenv.MapSource{"url": "postgres://hidden"},
		ObservedNames: []string{"url"},
		DeclaredNames: declaredNames(declaration.EnvironmentSheets...),
	})
	if report.Status != settingstatus.StatusResolved {
		t.Fatalf("status=%q, want resolved (findings=%+v)", report.Status, report.Findings)
	}
	if len(report.Findings) != 0 {
		t.Fatalf("findings=%+v, want none", report.Findings)
	}
	if report.Declared.EnvironmentSheets != 1 || report.Declared.EnvironmentSetting != 2 {
		t.Fatalf("declared=%+v, want one sheet and two settings", report.Declared)
	}
	if report.Observed.Stated != 1 || report.Observed.Declared != 1 || len(report.Observed.Undeclared) != 0 {
		t.Fatalf("observed=%+v, want one declared value", report.Observed)
	}
	remediation := settingstatus.Suggest(report.Findings)
	if len(remediation.Candidates) != 0 || len(remediation.NotDerived) != 0 {
		t.Fatalf("remediation=%+v, want none", remediation)
	}
	if !strings.Contains(remediation.Note, "no finding") {
		t.Fatalf("note=%q, want the absence of findings stated", remediation.Note)
	}
}

// A required setting with no observed value is a finding for the deployment, and
// the candidate names what the deployment must supply.
func TestAMissingRequiredValueIsAFinding(t *testing.T) {
	declaration := statusInput(statusSheet("order_entry.connection",
		statusSetting("url", "std.text", true, false),
	))
	report := settingstatus.Check(settingstatus.Input{
		Startup:       declaration,
		Values:        settingsenv.MapSource{},
		DeclaredNames: declaredNames(declaration.EnvironmentSheets...),
	})
	if report.Status != settingstatus.StatusRefused {
		t.Fatalf("status=%q, want refused", report.Status)
	}
	if len(report.Findings) != 1 || report.Findings[0].Kind != settingstatus.FindingMissingRequired {
		t.Fatalf("findings=%+v, want one missing-required", report.Findings)
	}
	if report.Findings[0].Setting != "url" || report.Findings[0].Sheet != "order_entry.connection" {
		t.Fatalf("finding=%+v, want sheet and setting named", report.Findings[0])
	}
	remediation := settingstatus.Suggest(report.Findings)
	if len(remediation.Candidates) != 1 || remediation.Candidates[0].Kind != settingstatus.RemediationProvideRequiredSetting {
		t.Fatalf("candidates=%+v, want one provide-required-setting", remediation.Candidates)
	}
}

// A secret stated through a channel the declaration forbids is a finding; the
// report never echoes the value.
func TestASecretThroughAnForbiddenChannelIsAFinding(t *testing.T) {
	declaration := statusInput(statusSheet("order_entry.connection",
		statusSetting("password", "std.text", true, true),
	))
	const secretText = "super-secret-value-must-not-appear"
	for _, delivery := range []settingsenv.SecretDelivery{"", settingsenv.SecretDeliveryEnvironment} {
		report := settingstatus.Check(settingstatus.Input{
			Startup:        declaration,
			Values:         settingsenv.MapSource{"password": secretText},
			SecretDelivery: delivery,
			ObservedNames:  []string{"password"},
			DeclaredNames:  declaredNames(declaration.EnvironmentSheets...),
		})
		if report.Status != settingstatus.StatusRefused {
			t.Fatalf("delivery=%q status=%q, want refused", delivery, report.Status)
		}
		if len(report.Findings) != 1 || report.Findings[0].Kind != settingstatus.FindingSecretStatedNonSecretly {
			t.Fatalf("delivery=%q findings=%+v, want one secret-stated-non-secretly", delivery, report.Findings)
		}
		encoded, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), secretText) {
			t.Fatalf("the report echoed the secret value: %s", encoded)
		}
		remediation := settingstatus.Suggest(report.Findings)
		if len(remediation.Candidates) != 1 || remediation.Candidates[0].Kind != settingstatus.RemediationDeliverSecretThroughAllowedChannel {
			t.Fatalf("candidates=%+v, want the delivery-channel candidate", remediation.Candidates)
		}
	}
}

// A secret delivered through a channel the declaration allows resolves.
func TestASecretThroughAnAllowedChannelResolves(t *testing.T) {
	declaration := statusInput(statusSheet("order_entry.connection",
		statusSetting("password", "std.text", true, true),
	))
	report := settingstatus.Check(settingstatus.Input{
		Startup:        declaration,
		Values:         settingsenv.MapSource{"password": "hidden"},
		SecretDelivery: settingsenv.SecretDeliveryFile,
		ObservedNames:  []string{"password"},
		DeclaredNames:  declaredNames(declaration.EnvironmentSheets...),
	})
	if report.Status != settingstatus.StatusResolved || len(report.Findings) != 0 {
		t.Fatalf("report=%+v, want resolved", report)
	}
}

// The same sheet declared twice is a declaration finding, not a deployment one.
func TestADuplicateDeclarationIsAFinding(t *testing.T) {
	duplicated := statusSheet("order_entry.connection",
		statusSetting("url", "std.text", true, false),
	)
	declaration := statusInput(duplicated, duplicated)
	report := settingstatus.Check(settingstatus.Input{
		Startup:       declaration,
		Values:        settingsenv.MapSource{"url": "x"},
		DeclaredNames: declaredNames(declaration.EnvironmentSheets...),
	})
	if report.Status != settingstatus.StatusRefused {
		t.Fatalf("status=%q, want refused", report.Status)
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Kind == settingstatus.FindingDuplicateDeclaration {
			found = true
		}
	}
	if !found {
		t.Fatalf("findings=%+v, want duplicate-setting-declaration", report.Findings)
	}
	remediation := settingstatus.Suggest(report.Findings)
	if len(remediation.Candidates) != len(report.Findings) {
		t.Fatalf("candidates=%d findings=%d, want one action per finding", len(remediation.Candidates), len(report.Findings))
	}
	for _, candidate := range remediation.Candidates {
		if candidate.Kind != settingstatus.RemediationFixDuplicateDeclaration {
			t.Fatalf("candidate=%+v, want the declaration fix", candidate)
		}
	}
}

// A value for a name no sheet declares is listed, not refused: one deployment
// may carry values for several applications.
func TestUndeclaredValuesAreListedNotRefused(t *testing.T) {
	declaration := statusInput(statusSheet("order_entry.connection",
		statusSetting("url", "std.text", true, false),
	))
	report := settingstatus.Check(settingstatus.Input{
		Startup:       declaration,
		Values:        settingsenv.MapSource{"url": "x", "other_app.token": "y"},
		ObservedNames: []string{"url", "other_app.token"},
		DeclaredNames: declaredNames(declaration.EnvironmentSheets...),
	})
	if report.Status != settingstatus.StatusResolved {
		t.Fatalf("status=%q, want resolved (undeclared values are not a refusal)", report.Status)
	}
	if len(report.Observed.Undeclared) != 1 || report.Observed.Undeclared[0] != "other_app.token" {
		t.Fatalf("observed=%+v, want the undeclared name listed", report.Observed)
	}
	if report.Observed.UndeclaredNote == "" {
		t.Fatal("the report did not explain why undeclared values are not a refusal")
	}
}

// A Workspace with no environment-owned sheet has nothing for the deployment to
// supply; that is different from a passing check.
func TestNoEnvironmentSheetIsNothingToCheck(t *testing.T) {
	report := settingstatus.Check(settingstatus.Input{
		Startup: settingstartup.Input{
			Loaded:       true,
			DesignSheets: 2,
		},
		Values: settingsenv.MapSource{},
	})
	if report.Status != settingstatus.StatusNothingToCheck {
		t.Fatalf("status=%q, want nothing-to-check", report.Status)
	}
	if len(report.Findings) != 0 {
		t.Fatalf("findings=%+v, want none", report.Findings)
	}
}

// Without a Workspace the check did not run; that is not a pass.
func TestWithoutAWorkspaceTheCheckIsUnchecked(t *testing.T) {
	report := settingstatus.Check(settingstatus.Input{Startup: settingstartup.Input{Loaded: false}})
	if report.Status != settingstatus.StatusUnchecked {
		t.Fatalf("status=%q, want unchecked", report.Status)
	}
	if !strings.Contains(report.Note, "not a pass") {
		t.Fatalf("note=%q, want the unchecked state stated", report.Note)
	}
}

// A declaration the check cannot read is a finding with no deployment action:
// the declaration must be fixed first.
func TestAnUnreadableDeclarationYieldsNoAction(t *testing.T) {
	report := settingstatus.Check(settingstatus.Input{
		Startup: settingstartup.Input{
			Loaded:            true,
			EnvironmentSheets: []settingsenv.Sheet{statusSheet("order_entry.connection", statusSetting("url", "std.text", true, false))},
			OperationError:    errors.New("operation sheet refresh cannot be read"),
		},
		Values: settingsenv.MapSource{"url": "x"},
	})
	if report.Status != settingstatus.StatusRefused {
		t.Fatalf("status=%q, want refused", report.Status)
	}
	if len(report.Findings) != 1 || report.Findings[0].Kind != settingstatus.FindingCheckUnreadable {
		t.Fatalf("findings=%+v, want one settings-check-unreadable", report.Findings)
	}
	remediation := settingstatus.Suggest(report.Findings)
	if len(remediation.Candidates) != 0 || len(remediation.NotDerived) != 1 {
		t.Fatalf("remediation=%+v, want one underived finding and no candidate", remediation)
	}
}

// Every finding receives exactly one remediation outcome. The startup check
// reports a missing-required refusal before other failures, so a configuration
// that carries both yields the missing findings only; that limit is in
// Report.Unchecked. This fixture uses non-missing failures on both sides.
func TestEveryFindingHasOneRemediationOutcome(t *testing.T) {
	secretSetting := statusSetting("password", "std.text", false, true)
	duplicated := statusSheet("order_entry.connection", secretSetting)
	declaration := statusInput(duplicated, duplicated)
	report := settingstatus.Check(settingstatus.Input{
		Startup:        declaration,
		Values:         settingsenv.MapSource{"password": "p"},
		SecretDelivery: "",
		ObservedNames:  []string{"password"},
		DeclaredNames:  declaredNames(declaration.EnvironmentSheets...),
	})
	if len(report.Findings) < 2 {
		t.Fatalf("findings=%+v, want a duplicate and a secret finding", report.Findings)
	}
	remediation := settingstatus.Suggest(report.Findings)
	if len(remediation.Candidates) != len(report.Findings) {
		t.Fatalf("candidates=%d findings=%d, want one action per finding", len(remediation.Candidates), len(report.Findings))
	}
	outcomes := map[string]int{}
	for _, candidate := range remediation.Candidates {
		outcomes[string(candidate.FindingKind)+"|"+candidate.Sheet+"|"+candidate.Setting]++
	}
	for _, underived := range remediation.NotDerived {
		outcomes[string(underived.FindingKind)+"|"+underived.Sheet+"|"+underived.Setting]++
	}
	for _, finding := range report.Findings {
		key := string(finding.Kind) + "|" + finding.Sheet + "|" + finding.Setting
		if outcomes[key] != 1 {
			t.Fatalf("finding %q has %d outcomes, want exactly one", key, outcomes[key])
		}
	}
}

// The finding, remediation and status vocabularies are closed.
func TestTheSettingsStatusVocabularyIsClosed(t *testing.T) {
	findings := []settingstatus.FindingKind{
		settingstatus.FindingMissingRequired,
		settingstatus.FindingSecretStatedNonSecretly,
		settingstatus.FindingDuplicateDeclaration,
		settingstatus.FindingCheckUnreadable,
		settingstatus.FindingUndeclaredValue,
	}
	seen := map[settingstatus.FindingKind]bool{}
	for _, kind := range findings {
		if kind == "" || seen[kind] {
			t.Fatalf("invalid or duplicate finding kind %q", kind)
		}
		seen[kind] = true
	}
	remediations := []settingstatus.RemediationKind{
		settingstatus.RemediationProvideRequiredSetting,
		settingstatus.RemediationDeliverSecretThroughAllowedChannel,
		settingstatus.RemediationFixDuplicateDeclaration,
		settingstatus.RemediationRemoveOrDeclareValue,
	}
	seenRemediation := map[settingstatus.RemediationKind]bool{}
	for _, kind := range remediations {
		if kind == "" || seenRemediation[kind] {
			t.Fatalf("invalid or duplicate remediation kind %q", kind)
		}
		seenRemediation[kind] = true
	}
	statuses := []string{
		settingstatus.StatusResolved,
		settingstatus.StatusRefused,
		settingstatus.StatusNothingToCheck,
		settingstatus.StatusUnchecked,
	}
	seenStatus := map[string]bool{}
	for _, status := range statuses {
		if status == "" || seenStatus[status] {
			t.Fatalf("invalid or duplicate status %q", status)
		}
		seenStatus[status] = true
	}
}
