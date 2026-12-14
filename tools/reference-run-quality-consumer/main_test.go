package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/artifact"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// buildConsumer compiles this command so the tests run the real binary: the
// consumer's qualification is what a caller can actually reach, not an
// in-process function.
func buildConsumer(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "tei-run-quality-consumer.exe")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("build the consumer: %v\n%s", err, out)
	}
	return bin
}

// publish runs the slice over the fixed example and returns the published
// directory. The published artifacts are what the consumer reads — produced
// by the real run path, not fixtures written by the test.
func publish(t *testing.T, opts etlbatchslice.ReadOptions) (consumerBin, publishedDir string) {
	t.Helper()
	bin := buildConsumer(t)
	producer, err := exec.Command("go", "build", "-o", filepath.Join(bin+".producer", "producer.exe"), "../reference-etl-batch-slice/cmd/tei-etl-batch-slice").CombinedOutput()
	_ = producer
	// The consumer test publishes through the slice's exported function: the
	// producer's entry binary is tested elsewhere, and what matters here is a
	// real published directory.
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(root, "examples", "etl-first-slice", "workspace")
	input := filepath.Join(root, "examples", "etl-first-slice", "input", "orders.tsv")
	rates := filepath.Join(root, "examples", "etl-first-slice", "input", "rates.tsv")
	published := t.TempDir()
	_, err = etlbatchslice.RunFromWorkspace(etlbatchslice.Request{
		Workspace:   workspace,
		Input:       mustRead(t, input),
		InputPath:   input,
		Rates:       mustRead(t, rates),
		RateOptions: etlbatchslice.DefaultRateOptions(),
		OutDir:      published,
		ReadOptions: opts,
	}, artifact.CLIBuildIdentity{
		SchemaVersion: "tei.cli.version/v0",
		GoVersion:     "test",
		GOOS:          "test",
		GOARCH:        "test",
		Source:        "unavailable",
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	return bin, published
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func runConsumer(t *testing.T, bin string, args ...string) (int, ConsumerReport, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	raw, _ := cmd.CombinedOutput()
	code := 0
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	var report ConsumerReport
	_ = json.Unmarshal(raw, &report)
	return code, report, string(raw)
}

// TestTheConsumerReadsThePublishedQualityColumns fixes the positive readback:
// a consumer, given a real published directory, verifies the manifest and the
// run record's digest and reports the quality columns it read — the same
// values the run recorded, as the consumer's own qualification.
func TestTheConsumerReadsThePublishedQualityColumns(t *testing.T) {
	bin, published := publish(t, etlbatchslice.ReadOptions{})
	code, report, _ := runConsumer(t, bin, "-dir", published)
	if code != 0 {
		t.Fatalf("the consumer did not succeed: exit=%d", code)
	}
	if !report.OK || !report.ManifestVerified || !report.RunRecordDigestMatches {
		t.Fatalf("the consumer's verification columns are wrong: %+v", report)
	}
	if report.Verdict != "complete" {
		t.Fatalf("the consumer read verdict=%q, want complete", report.Verdict)
	}
	if !report.InputClosed {
		t.Fatal("the consumer read InputClosed=false from a complete run")
	}
	// The example declares one quality rule; the consumer read it.
	if len(report.Quality.Rules) != 1 {
		t.Fatalf("the consumer read %d quality rules, want 1: %+v", len(report.Quality.Rules), report.Quality.Rules)
	}
	if report.Quality.Rules[0].ID != "etl.order_row.quantity_positive" {
		t.Fatalf("the consumer read rule %q, want etl.order_row.quantity_positive", report.Quality.Rules[0].ID)
	}
}

// TestTheConsumerReadsTheClosureColumnsOfAPartialRun fixes the readback of the
// closure assertion from a partial run: a truncated publish is read by the
// consumer as inputClosed=false with the same reason the run recorded.
func TestTheConsumerReadsTheClosureColumnsOfAPartialRun(t *testing.T) {
	bin, published := publish(t, etlbatchslice.ReadOptions{TruncateAtRow: 3})
	code, report, raw := runConsumer(t, bin, "-dir", published)
	if code != 0 {
		t.Fatalf("the consumer did not succeed over a partial publish: exit=%d\n%s", code, raw)
	}
	if report.Verdict != "partial" {
		t.Fatalf("the consumer read verdict=%q, want partial", report.Verdict)
	}
	if report.InputClosed {
		t.Fatal("the consumer read InputClosed=true from a truncated run")
	}
	if report.InputClosureReason != "read-cut-after-row:4" {
		t.Fatalf("the consumer read reason=%q, want read-cut-after-row:4", report.InputClosureReason)
	}
}

// TestTheConsumerRejectsATamperedRunRecord fixes the negative: a run.json that
// does not match the manifest's claimed digest is not read as a valid
// publication — the consumer stops at the member check, exit 1.
func TestTheConsumerRejectsATamperedRunRecord(t *testing.T) {
	bin, published := publish(t, etlbatchslice.ReadOptions{})
	recordPath := filepath.Join(published, "run.json")
	raw, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	record["verdict"] = "complete-by-tampering"
	tampered, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recordPath, tampered, 0o644); err != nil {
		t.Fatal(err)
	}
	code, report, out := runConsumer(t, bin, "-dir", published)
	if code != 1 {
		t.Fatalf("the tampered run.json was accepted: exit=%d\n%s", code, out)
	}
	if report.OK || report.RunRecordDigestMatches {
		t.Fatalf("the consumer reported success over a tampered record: %+v", report)
	}
	// The wording now comes from the publisher's shared check
	// (VerifyPublished), so the assertion names what the rejection must carry
	// rather than the exact sentence: the member and the manifest's claim.
	if !strings.Contains(out, "run.json") || !strings.Contains(out, "manifest") {
		t.Fatalf("the rejection does not name the member and the manifest's claim:\n%s", out)
	}
}

// TestTheConsumerRejectsATamperedManifest fixes the manifest check: a manifest
// whose digest does not recompute from its members is not a verified
// publication, whatever its members say.
func TestTheConsumerRejectsATamperedManifest(t *testing.T) {
	bin, published := publish(t, etlbatchslice.ReadOptions{})
	manifestPath := filepath.Join(published, "manifest.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["complete"] = true
	manifest["inputRevision"] = "sha256:tampered"
	tampered, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, tampered, 0o644); err != nil {
		t.Fatal(err)
	}
	code, report, out := runConsumer(t, bin, "-dir", published)
	if code != 1 {
		t.Fatalf("the tampered manifest was accepted: exit=%d\n%s", code, out)
	}
	if report.OK || report.ManifestVerified {
		t.Fatalf("the consumer reported a verified manifest over a tampered one: %+v", report)
	}
}

// TestTheConsumerRequiresTheDirectoryFlag fixes the argument rejection.
func TestTheConsumerRequiresTheDirectoryFlag(t *testing.T) {
	bin := buildConsumer(t)
	code, _, out := runConsumer(t, bin)
	if code != 2 {
		t.Fatalf("missing -dir exited %d, want 2\n%s", code, out)
	}
	if !strings.Contains(out, "-dir") {
		t.Fatalf("the rejection does not name -dir:\n%s", out)
	}
}

// TestTheConsumerRejectsAMissingMember fixes that the consumer's qualification
// covers the members on disk, not only the manifest's arithmetic: a set whose
// manifest lists a member the directory lost is not a qualified publication.
func TestTheConsumerRejectsAMissingMember(t *testing.T) {
	bin, published := publish(t, etlbatchslice.ReadOptions{})
	if err := os.Remove(filepath.Join(published, "order-summary.tsv")); err != nil {
		t.Fatal(err)
	}
	code, report, out := runConsumer(t, bin, "-dir", published)
	if code != 1 {
		t.Fatalf("a set with a missing member was accepted: exit=%d\n%s", code, out)
	}
	if report.OK {
		t.Fatalf("the consumer reported success over a missing member: %+v", report)
	}
	if !strings.Contains(out, "order-summary.tsv") {
		t.Fatalf("the rejection does not name the missing member:\n%s", out)
	}
}

// TestTheConsumerRejectsAGenerationMismatch fixes that the consumer checks the
// generation the record and the manifest name: a manifest from another revision
// describes a different output set, even when its own arithmetic holds.
func TestTheConsumerRejectsAGenerationMismatch(t *testing.T) {
	bin, published := publish(t, etlbatchslice.ReadOptions{})

	// A second set from a different revision: the same input under a changed
	// rate table.
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	rates := mustRead(t, filepath.Join(root, "examples", "etl-first-slice", "input", "rates.tsv"))
	changed := strings.Replace(string(rates), "USD\t2026\t4\t150.000000", "USD\t2026\t4\t151.000000", 1)
	if changed == string(rates) {
		t.Fatal("the rate fixture did not contain the USD 2026/4 row to change")
	}
	otherDir := t.TempDir()
	if _, err := etlbatchslice.RunFromWorkspace(etlbatchslice.Request{
		Workspace:   filepath.Join(root, "examples", "etl-first-slice", "workspace"),
		Input:       mustRead(t, filepath.Join(root, "examples", "etl-first-slice", "input", "orders.tsv")),
		Rates:       []byte(changed),
		RateOptions: etlbatchslice.DefaultRateOptions(),
		OutDir:      otherDir,
	}, artifact.CLIBuildIdentity{
		SchemaVersion: "tei.cli.version/v0",
		GoVersion:     "test",
		GOOS:          "test",
		GOARCH:        "test",
		Source:        "unavailable",
	}); err != nil {
		t.Fatalf("publish the second set: %v", err)
	}

	// Put the other revision's manifest over this set's members.
	otherManifest := mustRead(t, filepath.Join(otherDir, "manifest.json"))
	if err := os.WriteFile(filepath.Join(published, "manifest.json"), otherManifest, 0o644); err != nil {
		t.Fatal(err)
	}

	code, report, out := runConsumer(t, bin, "-dir", published)
	if code != 1 {
		t.Fatalf("a generation mismatch was accepted: exit=%d\n%s", code, out)
	}
	if report.OK || report.GenerationMatched {
		t.Fatalf("the consumer reported a matched generation over a mismatch: %+v", report)
	}
	if !strings.Contains(out, "generation") {
		t.Fatalf("the rejection does not name the generation:\n%s", out)
	}
}

// TestTheConsumerRejectsATamperedMember fixes that the consumer's
// qualification covers every member the manifest lists, not only run.json: a
// summary whose bytes changed after publication is not a qualified set.
func TestTheConsumerRejectsATamperedMember(t *testing.T) {
	bin, published := publish(t, etlbatchslice.ReadOptions{})
	summaryPath := filepath.Join(published, "order-summary.tsv")
	raw, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(summaryPath, append(raw, []byte("EXTRA\t1\t1.000\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	code, report, out := runConsumer(t, bin, "-dir", published)
	if code != 1 {
		t.Fatalf("a tampered member was accepted: exit=%d\n%s", code, out)
	}
	if report.OK {
		t.Fatalf("the consumer reported success over a tampered member: %+v", report)
	}
	if !strings.Contains(out, "order-summary.tsv") {
		t.Fatalf("the rejection does not name the tampered member:\n%s", out)
	}
}

// TestTheConsumerRejectsARecordThatDisagreesAboutTheSummary fixes the
// record/manifest binding: a run.json whose Summary entry names bytes the
// manifest does not list describes a different set, even when both files are
// internally consistent.
func TestTheConsumerRejectsARecordThatDisagreesAboutTheSummary(t *testing.T) {
	bin, published := publish(t, etlbatchslice.ReadOptions{})

	// Point the record's Summary digest at bytes the manifest does not claim.
	recordPath := filepath.Join(published, "run.json")
	raw, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	summary, ok := record["summary"].(map[string]any)
	if !ok {
		t.Fatalf("the published record carries no summary entry: %v", record["summary"])
	}
	summary["digest"] = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	edited, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	edited = append(edited, '\n')
	if err := os.WriteFile(recordPath, edited, 0o644); err != nil {
		t.Fatal(err)
	}
	// Rebuild the manifest over the edited record so the byte-level member
	// check passes and only the record/manifest binding is left to catch it.
	var manifest map[string]any
	manifestRaw, err := os.ReadFile(filepath.Join(published, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	members, ok := manifest["members"].([]any)
	if !ok {
		t.Fatalf("the manifest carries no member list: %v", manifest["members"])
	}
	for _, entry := range members {
		member, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if member["name"] != "run.json" {
			continue
		}
		member["digest"] = etlbatchslice.DigestOf(edited)
		member["bytes"] = float64(len(edited))
	}
	rebuilt, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	rebuilt = append(rebuilt, '\n')
	if err := os.WriteFile(filepath.Join(published, "manifest.json"), rebuilt, 0o644); err != nil {
		t.Fatal(err)
	}
	// The manifest's own digest must be recomputed over the edited members,
	// otherwise the manifest check fails first and the binding is not reached.
	rebuiltManifest, err := etlbatchslice.NewManifest(
		mustString(t, manifest["inputRevision"]),
		membersOf(t, manifest),
	)
	if err != nil {
		t.Fatalf("rebuild the manifest: %v", err)
	}
	encoded, err := json.MarshalIndent(rebuiltManifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	encoded = append(encoded, '\n')
	if err := os.WriteFile(filepath.Join(published, "manifest.json"), encoded, 0o644); err != nil {
		t.Fatal(err)
	}

	code, report, out := runConsumer(t, bin, "-dir", published)
	if code != 1 {
		t.Fatalf("a record that disagrees about the summary was accepted: exit=%d\n%s", code, out)
	}
	if report.OK {
		t.Fatalf("the consumer reported success over a disagreeing record: %+v", report)
	}
	if !strings.Contains(out, "summary") && !strings.Contains(out, "record") {
		t.Fatalf("the rejection does not name the record/summary disagreement:\n%s", out)
	}
}

// mustString reads one string field the test needs from a decoded object.
func mustString(t *testing.T, value any) string {
	t.Helper()
	text, ok := value.(string)
	if !ok {
		t.Fatalf("the field is not a string: %v", value)
	}
	return text
}

// membersOf rebuilds the manifest's member list from the decoded object.
func membersOf(t *testing.T, manifest map[string]any) []etlbatchslice.ManifestMember {
	t.Helper()
	entries, ok := manifest["members"].([]any)
	if !ok {
		t.Fatalf("the manifest carries no member list: %v", manifest["members"])
	}
	var out []etlbatchslice.ManifestMember
	for _, entry := range entries {
		member, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		bytes, _ := member["bytes"].(float64)
		out = append(out, etlbatchslice.ManifestMember{
			Name:   mustString(t, member["name"]),
			Digest: mustString(t, member["digest"]),
			Bytes:  int(bytes),
		})
	}
	return out
}
