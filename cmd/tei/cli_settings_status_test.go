package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/settingstatus"
)

// runSettingsStatus runs the command and decodes the envelope.
func runSettingsStatus(t *testing.T, argv ...string) (cliResultEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runSettingsStatusCommand(argv, &out)
	if err != nil {
		t.Fatalf("argv=%v: %v", argv, err)
	}
	if out.Len() == 0 {
		t.Fatalf("argv=%v: no envelope on stdout", argv)
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("argv=%v: not JSON: %v (%s)", argv, err, out.String())
	}
	return envelope, code
}

func settingsStatusReportOf(t *testing.T, envelope cliResultEnvelope) settingsStatusReport {
	t.Helper()
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report settingsStatusReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	return report
}

// settingsStatusWorkspace writes a Workspace whose settings document is the
// caller's. The same document shape the workspace loader tests use keeps the
// test independent of this command's code.
func settingsStatusWorkspace(t *testing.T, document string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: settings_status\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
	}
	if document != "" {
		files["semantic/sales/settings.tei.md"] = document
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func settingsStatusValues(t *testing.T, values map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "values.json")
	raw, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// environmentSettingsDocument declares one environment-owned sheet with a
// required value, an optional value and a secret.
const environmentSettingsDocument = "# 設定の表\n\n" +
	"<!-- tei: settings sales.tax_rate -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| standard | std.decimal | yes | 0.10 |\n" +
	"\n" +
	"<!-- tei: settings app.connection owner=environment refresh=restart -->\n" +
	"| setting | type | required | initial | secret |\n" +
	"| --- | --- | --- | --- | --- |\n" +
	"| db.url | std.text | yes | | no |\n" +
	"| db.pool_size | std.integer | no | | no |\n" +
	"| db.password | std.text | no | | yes |\n"

// A deployment that states the required value resolves; the optional and the
// secret are absent.
func TestSettingsStatusOfACompleteObservationResolves(t *testing.T) {
	workspace := settingsStatusWorkspace(t, environmentSettingsDocument)
	values := settingsStatusValues(t, map[string]string{"db.url": "postgres://hidden"})
	envelope, code := runSettingsStatus(t, "-workspace", workspace, "-values", values)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	if envelope.SchemaVersion != "tei.cli.settings-status/v0" {
		t.Fatalf("schemaVersion=%q, want tei.cli.settings-status/v0", envelope.SchemaVersion)
	}
	report := settingsStatusReportOf(t, envelope)
	if report.Check.Status != settingstatus.StatusResolved {
		t.Fatalf("status=%q, want resolved (findings=%+v)", report.Check.Status, report.Check.Findings)
	}
	if len(report.Check.Findings) != 0 {
		t.Fatalf("findings=%+v, want none", report.Check.Findings)
	}
	if report.Check.Declared.EnvironmentSheets != 1 || report.Check.Declared.EnvironmentSetting != 3 {
		t.Fatalf("declared=%+v, want one sheet and three settings", report.Check.Declared)
	}
	if len(report.Remediation.Candidates) != 0 || len(report.Remediation.NotDerived) != 0 {
		t.Fatalf("remediation=%+v, want none", report.Remediation)
	}
	if envelope.Workspace == nil || envelope.Workspace.Manifest.SHA256 == "" {
		t.Fatal("the envelope did not name the workspace identity")
	}
}

// A missing required value is a finding with a candidate the deployment owner
// acts on; the command still answers with exit code 0.
func TestSettingsStatusReportsAMissingRequiredValue(t *testing.T) {
	workspace := settingsStatusWorkspace(t, environmentSettingsDocument)
	values := settingsStatusValues(t, map[string]string{})
	envelope, code := runSettingsStatus(t, "-workspace", workspace, "-values", values)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := settingsStatusReportOf(t, envelope)
	if report.Check.Status != settingstatus.StatusRefused {
		t.Fatalf("status=%q, want refused", report.Check.Status)
	}
	if len(report.Check.Findings) != 1 || report.Check.Findings[0].Kind != settingstatus.FindingMissingRequired {
		t.Fatalf("findings=%+v, want one missing-required", report.Check.Findings)
	}
	if report.Check.Findings[0].Setting != "db.url" {
		t.Fatalf("finding=%+v, want db.url named", report.Check.Findings[0])
	}
	if len(report.Remediation.Candidates) != 1 || report.Remediation.Candidates[0].Kind != settingstatus.RemediationProvideRequiredSetting {
		t.Fatalf("candidates=%+v, want provide-required-setting", report.Remediation.Candidates)
	}
}

// A secret stated while the deployment declared no permitted channel is a
// finding, and the value never appears in the response.
func TestSettingsStatusNeverEchoesASecretValue(t *testing.T) {
	workspace := settingsStatusWorkspace(t, environmentSettingsDocument)
	const secret = "secret-value-that-must-not-be-echoed"
	values := settingsStatusValues(t, map[string]string{"db.url": "postgres://hidden", "db.password": secret})
	envelope, code := runSettingsStatus(t, "-workspace", workspace, "-values", values)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	encoded, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), secret) {
		t.Fatalf("the response echoed the secret value: %s", encoded)
	}
	report := settingsStatusReportOf(t, envelope)
	if len(report.Check.Findings) != 1 || report.Check.Findings[0].Kind != settingstatus.FindingSecretStatedNonSecretly {
		t.Fatalf("findings=%+v, want one secret-stated-non-secretly", report.Check.Findings)
	}
	if len(report.Remediation.Candidates) != 1 || report.Remediation.Candidates[0].Kind != settingstatus.RemediationDeliverSecretThroughAllowedChannel {
		t.Fatalf("candidates=%+v, want the delivery-channel action", report.Remediation.Candidates)
	}
	if !strings.Contains(report.Check.Note, "does not echo a value") {
		t.Fatalf("note=%q, want the no-echo rule stated", report.Check.Note)
	}
}

// A value for a name no sheet declares is listed, not refused.
func TestSettingsStatusListsUndeclaredValues(t *testing.T) {
	workspace := settingsStatusWorkspace(t, environmentSettingsDocument)
	values := settingsStatusValues(t, map[string]string{
		"db.url":      "postgres://hidden",
		"other.token": "x",
	})
	envelope, code := runSettingsStatus(t, "-workspace", workspace, "-values", values)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := settingsStatusReportOf(t, envelope)
	if len(report.Check.Observed.Undeclared) != 1 || report.Check.Observed.Undeclared[0] != "other.token" {
		t.Fatalf("observed=%+v, want other.token listed", report.Check.Observed)
	}
	if report.Check.Status != settingstatus.StatusResolved {
		t.Fatalf("status=%q, want resolved", report.Check.Status)
	}
}

// A Workspace with no environment-owned sheet has nothing for the deployment to
// supply; that is not the same as a passing check.
func TestSettingsStatusOfAWorkspaceWithoutEnvironmentSettings(t *testing.T) {
	document := "# 設定の表\n\n" +
		"<!-- tei: settings sales.tax_rate -->\n" +
		"| setting | type | required | initial |\n" +
		"| --- | --- | --- | --- |\n" +
		"| standard | std.decimal | yes | 0.10 |\n"
	workspace := settingsStatusWorkspace(t, document)
	values := settingsStatusValues(t, map[string]string{})
	envelope, code := runSettingsStatus(t, "-workspace", workspace, "-values", values)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := settingsStatusReportOf(t, envelope)
	if report.Check.Status != settingstatus.StatusNothingToCheck {
		t.Fatalf("status=%q, want nothing-to-check", report.Check.Status)
	}
	if len(report.Check.Findings) != 0 {
		t.Fatalf("findings=%+v, want none", report.Check.Findings)
	}
}

// The observation file must be one JSON object of names to texts; an array,
// null or a second document is an input failure.
func TestSettingsStatusRejectsAMalformedObservation(t *testing.T) {
	workspace := settingsStatusWorkspace(t, environmentSettingsDocument)
	cases := map[string]string{
		"array":    `["db.url"]`,
		"null":     `null`,
		"two-docs": `{"db.url":"a"} {"db.url":"b"}`,
		"non-text": `{"db.url": 1}`,
	}
	for name, body := range cases {
		path := filepath.Join(t.TempDir(), "values.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		envelope, code := runSettingsStatus(t, "-workspace", workspace, "-values", path)
		if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("%s: code=%d envelope=%+v, want INVALID_ARGUMENT", name, code, envelope)
		}
	}
}

// The secret delivery word is a closed set, and an unknown word is an input
// failure rather than a declaration the check would guess at.
func TestSettingsStatusRejectsAnUnknownSecretDelivery(t *testing.T) {
	workspace := settingsStatusWorkspace(t, environmentSettingsDocument)
	values := settingsStatusValues(t, map[string]string{"db.url": "postgres://hidden"})
	envelope, code := runSettingsStatus(t,
		"-workspace", workspace,
		"-values", values,
		"-secret-delivery", "vault")
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "-secret-delivery") {
		t.Fatalf("message=%q does not name the flag", envelope.Error.Message)
	}
}

// A missing required flag is an argument failure: the deployment configuration
// is not inferred from the CLI process's environment.
func TestSettingsStatusRequiresTheObservation(t *testing.T) {
	workspace := settingsStatusWorkspace(t, environmentSettingsDocument)
	envelope, code := runSettingsStatus(t, "-workspace", workspace)
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "-values") {
		t.Fatalf("message=%q does not name the missing flag", envelope.Error.Message)
	}
}

// The help lists the command's own flags and what the read cannot establish.
func TestSettingsStatusHelpNamesItsFlagsAndLimits(t *testing.T) {
	var out bytes.Buffer
	code, err := runSettingsStatusCommand([]string{"-h"}, &out)
	if err != nil {
		t.Fatalf("help: %v", err)
	}
	if code != 0 {
		t.Fatalf("code=%d, want 0", code)
	}
	help := out.String()
	for _, want := range []string{"-workspace", "-values", "-secret-delivery", "never echoed", "deployment owner"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help=%q does not mention %q", help, want)
		}
	}
}

// The discovery catalogue advertises the same schema version and flags the
// command answers with.
func TestSettingsStatusIsAdvertisedWithItsSignature(t *testing.T) {
	record := catalogRecord(t, "settings-status")
	if record.SchemaVersion != "tei.cli.settings-status/v0" {
		t.Fatalf("schemaVersion=%q, want tei.cli.settings-status/v0", record.SchemaVersion)
	}
	if !sameStrings(sortedFlagNames(record.RequiredFlags), []string{"values", "workspace"}) {
		t.Fatalf("requiredFlags=%v, want values, workspace", record.RequiredFlags)
	}
	if !sameStrings(sortedFlagNames(record.OptionalFlags), []string{"secret-delivery"}) {
		t.Fatalf("optionalFlags=%v, want secret-delivery", record.OptionalFlags)
	}
}
