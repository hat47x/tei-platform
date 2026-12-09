package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/artifact"
)

// runArtifactStatus runs the command and decodes the envelope.
func runArtifactStatus(t *testing.T, argv ...string) (cliResultEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runArtifactStatusCommand(argv, &out)
	if err != nil {
		t.Fatalf("argv=%v: %v", argv, err)
	}
	if out.Len() == 0 {
		t.Fatalf("argv=%v: no envelope on stdout", argv)
	}
	var envelope cliResultEnvelope
	if unmarshalErr := json.Unmarshal(out.Bytes(), &envelope); unmarshalErr != nil {
		t.Fatalf("argv=%v: not JSON: %v (%s)", argv, unmarshalErr, out.String())
	}
	return envelope, code
}

func artifactStatusReportOf(t *testing.T, envelope cliResultEnvelope) artifactStatusReport {
	t.Helper()
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report artifactStatusReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	return report
}

// The reference workspace's published set is compared with the same declaration
// that produced it: the read is current, names what it compared, and proposes no
// repair.
func TestArtifactStatusOfAnUnchangedPublicationIsCurrent(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "standard-crud", "workspace")
	published := t.TempDir()
	if err := runArtifactsCommand(root, "ledger", published, false, ""); err != nil {

		t.Fatalf("publish: %v", err)
	}

	envelope, code := runArtifactStatus(t,
		"-workspace", root,
		"-application", "ledger",
		"-published", published)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	if envelope.SchemaVersion != "tei.cli.artifact-status/v0" {

		t.Fatalf("schemaVersion=%q, want tei.cli.artifact-status/v0", envelope.SchemaVersion)
	}
	report := artifactStatusReportOf(t, envelope)
	if report.Comparison.Status != artifact.PublicationStatusCurrent {

		t.Fatalf("status=%q, want current (drifts=%+v)", report.Comparison.Status, report.Comparison.Drifts)
	}
	if len(report.Comparison.Drifts) != 0 {

		t.Fatalf("drifts=%+v, want none", report.Comparison.Drifts)
	}
	if len(report.Remediation.Candidates) != 0 || len(report.Remediation.NotDerived) != 0 {

		t.Fatalf("remediation=%+v, want none", report.Remediation)
	}
	if report.Comparison.Files.Matched != report.Comparison.Current.Entries {
		t.Fatalf("files=%+v, current entries=%d, want a matched file per artifact", report.Comparison.Files, report.Comparison.Current.Entries)
	}
	if envelope.Workspace == nil || envelope.Workspace.Manifest.SHA256 == "" {

		t.Fatal("the envelope did not name the workspace identity the read observed")
	}
}

// A published artifact file whose bytes no longer match the current derivation is
// reported as a file difference, and every difference receives exactly one
// remediation outcome.
func TestArtifactStatusReportsAChangedPublishedFileAndOneOutcomePerDrift(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "standard-crud", "workspace")
	published := t.TempDir()
	if err := runArtifactsCommand(root, "ledger", published, false, ""); err != nil {

		t.Fatalf("publish: %v", err)
	}
	// The test decides which file to change: the table definition the reference
	// workspace publishes.
	publishedFile := filepath.Join(published, "table-public-orders.md")
	original, err := os.ReadFile(publishedFile)
	if err != nil {

		t.Fatalf("read published table: %v", err)
	}
	if err := os.WriteFile(publishedFile, append(original, []byte("\ntampered\n")...), 0o600); err != nil {

		t.Fatal(err)
	}
	// A stray file is also a difference: the publication holds something the
	// declaration does not name.
	if err := os.WriteFile(filepath.Join(published, "stray.tmp"), []byte("x"), 0o600); err != nil {

		t.Fatal(err)
	}

	envelope, code := runArtifactStatus(t,
		"-workspace", root,
		"-application", "ledger",
		"-published", published)
	if code != 0 || !envelope.OK {

		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := artifactStatusReportOf(t, envelope)
	if report.Comparison.Status != artifact.PublicationStatusStale {

		t.Fatalf("status=%q, want stale", report.Comparison.Status)
	}
	kinds := map[artifact.PublicationDriftKind]int{}
	for _, drift := range report.Comparison.Drifts {
		kinds[drift.Kind]++
	}
	if kinds[artifact.PublicationFileMoved] != 1 {

		t.Fatalf("drifts=%+v, want one published-file-moved", report.Comparison.Drifts)
	}
	if kinds[artifact.PublicationFileUnexpected] != 1 {

		t.Fatalf("drifts=%+v, want one unexpected-published-file", report.Comparison.Drifts)
	}
	outcomes := len(report.Remediation.Candidates) + len(report.Remediation.NotDerived)
	if outcomes != len(report.Comparison.Drifts) {

		t.Fatalf("outcomes=%d drifts=%d, want one outcome per drift (remediation=%+v)", outcomes, len(report.Comparison.Drifts), report.Remediation)
	}
	if report.Remediation.Note == "" || len(report.Remediation.Unchecked) == 0 {

		t.Fatal("the remediation report did not state what it is and what it did not verify")
	}
}

// A publication directory that does not exist is an input failure, not an
// "nothing to compare" success.
func TestArtifactStatusRejectsAMissingPublication(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "standard-crud", "workspace")
	envelope, code := runArtifactStatus(t,
		"-workspace", root,
		"-application", "ledger",
		"-published", filepath.Join(t.TempDir(), "not-published"))
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {

		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "-published") {

		t.Fatalf("message=%q does not name the published directory", envelope.Error.Message)
	}
}

// A required input that is not named is an argument failure: neither the
// declaration nor the publication is inferred.
func TestArtifactStatusRequiresItsThreeInputs(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "standard-crud", "workspace")
	envelope, code := runArtifactStatus(t, "-workspace", root, "-application", "ledger")
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {

		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "-published") {

		t.Fatalf("message=%q does not name the missing flag", envelope.Error.Message)
	}
}

// A manifest that does not verify is refused: the comparison does not report
// differences against a set it cannot establish.
func TestArtifactStatusRejectsAnUnverifiablePublishedManifest(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "standard-crud", "workspace")
	published := t.TempDir()
	if err := runArtifactsCommand(root, "ledger", published, false, ""); err != nil {

		t.Fatalf("publish: %v", err)
	}
	path := filepath.Join(published, "manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {

		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(raw, &envelope); err != nil {

		t.Fatal(err)
	}
	tampered, err := json.Marshal(map[string]any{"manifest": map[string]any{"digest": "sha256:0000"}, "findings": []any{}})
	if err != nil {

		t.Fatal(err)
	}
	if err := os.WriteFile(path, tampered, 0o600); err != nil {

		t.Fatal(err)
	}
	result, code := runArtifactStatus(t,
		"-workspace", root,
		"-application", "ledger",
		"-published", published)
	if code != 2 || result.Error == nil || result.Error.Code != "INVALID_ARGUMENT" {

		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, result)
	}
	if !strings.Contains(result.Error.Message, "manifest") {

		t.Fatalf("message=%q does not name the manifest", result.Error.Message)
	}
}

// The help lists the command's own flags and states what the read cannot
// establish.
func TestArtifactStatusHelpNamesItsFlagsAndLimits(t *testing.T) {
	var out bytes.Buffer
	code, err := runArtifactStatusCommand([]string{"-h"}, &out)
	if err != nil {

		t.Fatalf("help: %v", err)
	}
	if code != 0 {

		t.Fatalf("code=%d, want 0", code)
	}
	help := out.String()
	for _, want := range []string{"-workspace", "-application", "-published", "publishes", "consumer", "republishing"} {
		if !strings.Contains(help, want) {

			t.Fatalf("help=%q does not mention %q", help, want)
		}
	}
}

// The discovery catalogue advertises the same schema version and required flags
// the command answers with.
func TestArtifactStatusIsAdvertisedWithItsSignature(t *testing.T) {
	record := catalogRecord(t, "artifact-status")
	if record.SchemaVersion != "tei.cli.artifact-status/v0" {

		t.Fatalf("schemaVersion=%q, want tei.cli.artifact-status/v0", record.SchemaVersion)
	}
	if !sameStrings(sortedFlagNames(record.RequiredFlags), []string{"application", "published", "workspace"}) {

		t.Fatalf("requiredFlags=%v, want application, published, workspace", record.RequiredFlags)
	}
	if len(record.OptionalFlags) != 0 {

		t.Fatalf("optionalFlags=%v, want none", record.OptionalFlags)
	}
}
