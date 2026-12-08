package etlbatchslice_test

// The read-back check of a published set (#4411 W7 acceptance round
// 2026-12-04, item (2)): the run record's input, rate and rule provenance is
// checked against the members actually on disk, not against the manifest's
// own arithmetic. Every expectation below is hand-stated: a member the disk
// lost, bytes that drifted, a manifest from another revision, and a partial
// set asked to sit beside a summary it did not produce are all named, and
// none of them is read as a finished result.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/runlog"
	"tei/internal/workspace"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// publishComplete runs the fixed input to a complete verdict and publishes
// into dir.
func publishComplete(t *testing.T, dir string) etlbatchslice.Response {
	t.Helper()
	return run(t, etlbatchslice.ReadOptions{}, fixedInput(t), dir)
}

// The positive: a published set read back agrees with its own record, member
// by member. The manifest's integrity, the files' bytes and the generation
// are three answers, and here all three hold without being collapsed into
// one.
func TestVerifyPublishedBindsTheRecordToTheActualMembers(t *testing.T) {
	dir := t.TempDir()
	publishComplete(t, dir)

	report, err := etlbatchslice.VerifyPublished(dir)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !report.ManifestVerified {
		t.Errorf("manifestVerified=false; problems=%v", report.Problems)
	}
	if !report.RecordVerified {
		t.Errorf("recordVerified=false; problems=%v", report.Problems)
	}
	if !report.GenerationMatched {
		t.Errorf("generationMatched=false; problems=%v", report.Problems)
	}
	if len(report.Problems) != 0 {
		t.Errorf("problems=%v, want none for a fresh published set", report.Problems)
	}
	if len(report.MemberStates) != 2 {
		t.Fatalf("memberStates=%d, want 2 (summary and run record)", len(report.MemberStates))
	}
	for _, state := range report.MemberStates {
		if !state.Present || !state.Matched {
			t.Errorf("member %s: present=%t matched=%t", state.Name, state.Present, state.Matched)
		}
	}
}

// A member the manifest lists but the disk lost is named. The answer is not
// an error and not a silent pass: the reader sees which member is gone.
func TestVerifyPublishedNamesAMemberTheDiskLost(t *testing.T) {
	dir := t.TempDir()
	publishComplete(t, dir)
	if err := os.Remove(filepath.Join(dir, etlbatchslice.RecordFileName)); err != nil {
		t.Fatal(err)
	}

	report, err := etlbatchslice.VerifyPublished(dir)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	named := false
	for _, problem := range report.Problems {
		if strings.Contains(problem, etlbatchslice.RecordFileName) && strings.Contains(problem, "missing") {
			named = true
		}
	}
	if !named {
		t.Fatalf("problems=%v do not name the missing member", report.Problems)
	}
	for _, state := range report.MemberStates {
		if state.Name == etlbatchslice.RecordFileName && (state.Present || state.Matched) {
			t.Fatalf("the missing member was reported as present=%t matched=%t", state.Present, state.Matched)
		}
	}
}

// Bytes that drifted after the publish are named by digest. The manifest's
// own arithmetic still holds — the drift is on disk, and the two checks are
// separate answers.
func TestVerifyPublishedNamesDriftedBytes(t *testing.T) {
	dir := t.TempDir()
	publishComplete(t, dir)
	summaryPath := filepath.Join(dir, "order-summary.tsv")
	drifted, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	drifted = append(drifted, []byte("EXTRA\t1\t1.000\n")...)
	if err := os.WriteFile(summaryPath, drifted, 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := etlbatchslice.VerifyPublished(dir)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !report.ManifestVerified {
		t.Errorf("manifestVerified=false: the manifest's own arithmetic is intact; problems=%v", report.Problems)
	}
	named := false
	for _, problem := range report.Problems {
		if strings.Contains(problem, "order-summary.tsv") && strings.Contains(problem, "hashes to") {
			named = true
		}
	}
	if !named {
		t.Fatalf("problems=%v do not name the drifted member", report.Problems)
	}
	for _, state := range report.MemberStates {
		if state.Name == "order-summary.tsv" && state.Matched {
			t.Fatal("the drifted member was reported as matched")
		}
	}
}

// A manifest from another revision over this run's record is generation
// mixing: the two describe different output sets, and the answer names the
// disagreement instead of reading either side as the set.
func TestVerifyPublishedNamesGenerationMixing(t *testing.T) {
	dirA := t.TempDir()
	publishComplete(t, dirA)

	// A second set from a different revision: the same input under a changed
	// rate table, published into its own directory.
	changed := strings.Replace(string(fixedRates(t)), "USD\t2026\t4\t150.000000", "USD\t2026\t4\t151.000000", 1)
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	dirB := t.TempDir()
	other, runErr := etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:   workspaceRoot,
		Input:       fixedInput(t),
		Rates:       []byte(changed),
		RateOptions: etlbatchslice.DefaultRateOptions(),
		OutDir:      dirB,
	}, sampleIdentity())
	if runErr != nil {
		t.Fatal(runErr)
	}
	if other.Record.InputRevision == "" || !other.Complete() {
		t.Fatalf("the second set did not publish: verdict=%s", other.Record.Verdict)
	}

	if err := copyFile(filepath.Join(dirB, etlbatchslice.ManifestFileName), filepath.Join(dirA, etlbatchslice.ManifestFileName)); err != nil {
		t.Fatal(err)
	}

	report, err := etlbatchslice.VerifyPublished(dirA)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.GenerationMatched {
		t.Fatal("generationMatched=true: the manifest and the record are from different revisions")
	}
	named := false
	for _, problem := range report.Problems {
		if strings.Contains(problem, "generation") {
			named = true
		}
	}
	if !named {
		t.Fatalf("problems=%v do not name the generation mixing", report.Problems)
	}
}

// A partial set is consistent in the absence of a summary: the record says
// "no summary" and the manifest lists only the record. The read-back answers
// verified on all three checks, because "both sides say none" is an agreement
// and not a failure — the set is still not a finished result.
func TestVerifyPublishedReadsAPartialSetAsConsistentInItsAbsence(t *testing.T) {
	dir := t.TempDir()
	partial := run(t, etlbatchslice.ReadOptions{TruncateAtRow: 3}, fixedInput(t), dir)
	if partial.Record.Verdict != etlbatchslice.VPartial {
		t.Fatalf("verdict=%s, want partial", partial.Record.Verdict)
	}

	report, err := etlbatchslice.VerifyPublished(dir)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !report.ManifestVerified || !report.RecordVerified || !report.GenerationMatched {
		t.Fatalf("verified flags: manifest=%t record=%t generation=%t; problems=%v",
			report.ManifestVerified, report.RecordVerified, report.GenerationMatched, report.Problems)
	}
	if len(report.Problems) != 0 {
		t.Fatalf("problems=%v, want none for a fresh partial set", report.Problems)
	}
	if len(report.MemberStates) != 1 {
		t.Fatalf("memberStates=%d, want 1 (only the run record; no summary is published)", len(report.MemberStates))
	}
}

// A manifest that lists a summary beside a record that says "no summary"
// describes a different set. The same generation (the input revision does not
// include the read options) makes the disagreement sharper, not milder: the
// record and the manifest of one directory must still agree about what the
// set contains, and neither file stands alone.
func TestVerifyPublishedNamesARecordThatDisagreesAboutTheSummary(t *testing.T) {
	dir := t.TempDir()
	publishComplete(t, dir)

	// A partial run over the same input, rates and meaning publishes the same
	// input revision but a record without a summary entry. Its run.json is
	// placed over this set's: the manifest keeps claiming a summary member.
	partialDir := t.TempDir()
	run(t, etlbatchslice.ReadOptions{TruncateAtRow: 3}, fixedInput(t), partialDir)
	if err := copyFile(filepath.Join(partialDir, etlbatchslice.RecordFileName),
		filepath.Join(dir, etlbatchslice.RecordFileName)); err != nil {
		t.Fatal(err)
	}

	report, err := etlbatchslice.VerifyPublished(dir)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.RecordVerified {
		t.Fatal("recordVerified=true: the record says no summary while the manifest lists one")
	}
	if !report.GenerationMatched {
		t.Fatalf("generationMatched=false; the disagreement is not about the generation: %v", report.Problems)
	}
	named := false
	for _, problem := range report.Problems {
		if strings.Contains(problem, "carries no summary entry") {
			named = true
		}
	}
	if !named {
		t.Fatalf("problems=%v do not name the summary disagreement", report.Problems)
	}
}

// The published set's record agrees with the journal the run appended to:
// the run key is found, the set's own attempt matches on every column the
// journal carries, and the history has not continued past it.
func TestVerifyPublishedJournalAgreesWithTheSet(t *testing.T) {
	dir := t.TempDir()
	journal := etlbatchslice.JournalPath(dir)
	published := runWithJournal(t, true, journal, dir, fixedInput(t), etlbatchslice.ReadOptions{})
	if !published.Complete() {
		t.Fatalf("verdict=%s, want complete", published.Record.Verdict)
	}

	report, err := etlbatchslice.VerifyPublishedJournal(dir, runlog.File{Path: journal})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !report.Found || !report.AttemptMatched {
		t.Fatalf("found=%t attemptMatched=%t; problems=%v", report.Found, report.AttemptMatched, report.Problems)
	}
	if report.LastAttempt != 1 {
		t.Fatalf("lastAttempt=%d, want 1", report.LastAttempt)
	}
	if len(report.Problems) != 0 {
		t.Fatalf("problems=%v, want none", report.Problems)
	}
}

// A set published without a journal has no history, and the answer names it
// instead of reading the absence as "nothing happened".
func TestVerifyPublishedJournalNamesAMissingHistory(t *testing.T) {
	dir := t.TempDir()
	run(t, etlbatchslice.ReadOptions{}, fixedInput(t), dir)

	report, err := etlbatchslice.VerifyPublishedJournal(dir, runlog.File{Path: filepath.Join(dir, "absent.jsonl")})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.Found {
		t.Fatal("found=true: the journal was never written")
	}
	named := false
	for _, problem := range report.Problems {
		if strings.Contains(problem, "no record for this run key") {
			named = true
		}
	}
	if !named {
		t.Fatalf("problems=%v do not name the missing history", report.Problems)
	}
}

// A history that continued after the set was published is named: the set is
// an older snapshot of the run, and its own attempt still matches.
func TestVerifyPublishedJournalNamesAContinuedHistory(t *testing.T) {
	dir := t.TempDir()
	journal := etlbatchslice.JournalPath(dir)
	published := runWithJournal(t, true, journal, dir, fixedInput(t), etlbatchslice.ReadOptions{})
	if !published.Complete() {
		t.Fatalf("verdict=%s, want complete", published.Record.Verdict)
	}
	// A later attempt of the same run recorded in the journal: the run's
	// history continued (whatever became of that attempt is the journal's
	// own record to say).
	if err := (runlog.File{Path: journal}).Append(runlog.Record{
		RunKey:     published.Record.RunKey,
		PlanID:     published.Record.PlanID,
		Attempt:    2,
		FenceEpoch: 2,
		Status:     runlog.Running,
	}); err != nil {
		t.Fatal(err)
	}

	report, err := etlbatchslice.VerifyPublishedJournal(dir, runlog.File{Path: journal})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.LastAttempt != 2 {
		t.Fatalf("lastAttempt=%d, want 2", report.LastAttempt)
	}
	if !report.AttemptMatched {
		t.Fatalf("attemptMatched=%t; the set's own attempt must still match: %v", report.AttemptMatched, report.Problems)
	}
	named := false
	for _, problem := range report.Problems {
		if strings.Contains(problem, "freshness") && strings.Contains(problem, "attempt 2") {
			named = true
		}
	}
	if !named {
		t.Fatalf("problems=%v do not name the continued history", report.Problems)
	}
}

// A journal record that disagrees with the published record on a column the
// journal carries is named: the two writers must not drift apart.
func TestVerifyPublishedJournalNamesADisagreeingColumn(t *testing.T) {
	dir := t.TempDir()
	journal := etlbatchslice.JournalPath(dir)
	published := runWithJournal(t, true, journal, dir, fixedInput(t), etlbatchslice.ReadOptions{})
	if !published.Complete() {
		t.Fatalf("verdict=%s, want complete", published.Record.Verdict)
	}

	// Rewrite the journal so the set's own attempt carries a different source
	// revision than the published record says.
	records, err := (runlog.File{Path: journal}).Records()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(journal, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, entry := range records {
		if entry.Attempt == published.Record.Attempt {
			entry.SourceRevision = "tampered-revision"
		}
		if err := (runlog.File{Path: journal}).Append(entry); err != nil {
			t.Fatal(err)
		}
	}

	report, err := etlbatchslice.VerifyPublishedJournal(dir, runlog.File{Path: journal})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.AttemptMatched {
		t.Fatal("attemptMatched=true: the journal disagrees on the source revision")
	}
	named := false
	for _, problem := range report.Problems {
		if strings.Contains(problem, "source revision") {
			named = true
		}
	}
	if !named {
		t.Fatalf("problems=%v do not name the disagreeing column", report.Problems)
	}
}

// A record whose revision disagrees with the provenance it carries is named,
// even when the manifest was rebuilt to cover the edited record's bytes: the
// manifest digest over run.json does not catch a record edited beside a
// rebuilt manifest, so the derivation (input digest × meaning revision ×
// rates version × rules version → input revision) is checked on its own.
func TestVerifyPublishedNamesARecordWhoseRevisionDisagreesWithItsProvenance(t *testing.T) {
	dir := t.TempDir()
	publishComplete(t, dir)

	// Edit one provenance field in run.json, then rebuild the manifest over
	// the edited bytes, so every existing check alone would pass.
	recordPath := filepath.Join(dir, etlbatchslice.RecordFileName)
	rawRecord, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(rawRecord, &record); err != nil {
		t.Fatal(err)
	}
	record["ratesVersion"] = "tampered-rates-v9"
	edited, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	edited = append(edited, '\n')
	if err := os.WriteFile(recordPath, edited, 0o644); err != nil {
		t.Fatal(err)
	}

	manifestPath := filepath.Join(dir, etlbatchslice.ManifestFileName)
	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest etlbatchslice.Manifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatal(err)
	}
	for i := range manifest.Members {
		if manifest.Members[i].Name == etlbatchslice.RecordFileName {
			manifest.Members[i].Digest = etlbatchslice.DigestOf(edited)
			manifest.Members[i].Bytes = len(edited)
		}
	}
	rebuilt, err := etlbatchslice.NewManifest(manifest.InputRevision, manifest.Members)
	if err != nil {
		t.Fatal(err)
	}
	rebuiltBytes, err := json.MarshalIndent(rebuilt, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, append(rebuiltBytes, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := etlbatchslice.VerifyPublished(dir)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	// The rebuilt manifest and the edited record agree on every byte check;
	// only the derivation names the tamper.
	if !report.ManifestVerified || !report.GenerationMatched {
		t.Fatalf("the byte-level checks should pass on a rebuilt pair: manifest=%t generation=%t problems=%v",
			report.ManifestVerified, report.GenerationMatched, report.Problems)
	}
	named := false
	for _, problem := range report.Problems {
		if strings.Contains(problem, "is not the compound of the provenance") {
			named = true
		}
	}
	if !named {
		t.Fatalf("problems=%v do not name the derivation disagreement", report.Problems)
	}
}

// copyFile copies one file's bytes to another path in the test's temporary
// directories. It is fixture wiring, not part of the verification.
func copyFile(src, dst string) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, raw, 0o644)
}

// A partial run refuses to publish beside a summary it did not produce: the
// leftover bytes must not be promotable to "this run's finished result" by
// being the only summary in the directory. The refusal leaves the first
// attempt's set untouched.
func TestAPartialRunRefusesToPublishBesideASummaryItDidNotProduce(t *testing.T) {
	dir := t.TempDir()
	publishComplete(t, dir)
	recordBefore, err := os.ReadFile(filepath.Join(dir, etlbatchslice.RecordFileName))
	if err != nil {
		t.Fatal(err)
	}
	manifestBefore, err := os.ReadFile(filepath.Join(dir, etlbatchslice.ManifestFileName))
	if err != nil {
		t.Fatal(err)
	}

	// A partial run over the same directory: the read is cut mid-input, so
	// the verdict is partial and PublishPartial is the publisher it reaches.
	_, err = etlbatchslice.RunFromWorkspace(etlbatchslice.Request{
		Workspace:   workspaceRoot,
		Input:       fixedInput(t),
		Rates:       fixedRates(t),
		RateOptions: etlbatchslice.DefaultRateOptions(),
		OutDir:      dir,
		ReadOptions: etlbatchslice.ReadOptions{TruncateAtRow: 3},
	}, sampleIdentity())
	if err == nil {
		t.Fatal("the partial run was published beside a summary it did not produce")
	}
	if !strings.Contains(err.Error(), "order-summary.tsv") {
		t.Fatalf("the refusal does not name the leftover summary: %v", err)
	}
	recordAfter, err := os.ReadFile(filepath.Join(dir, etlbatchslice.RecordFileName))
	if err != nil {
		t.Fatal(err)
	}
	manifestAfter, err := os.ReadFile(filepath.Join(dir, etlbatchslice.ManifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(recordBefore) != string(recordAfter) || string(manifestBefore) != string(manifestAfter) {
		t.Fatal("the refused partial run changed the published set")
	}
}

// A member that collides mid-way writes nothing: the refusal of a later
// member leaves the earlier attempt's set byte-for-byte in place, so the
// directory never holds a half of a new set (the "first member in, second
// member collides" negative).
func TestAMemberCollisionMidwayWritesNothing(t *testing.T) {
	dir := t.TempDir()
	first := publishComplete(t, dir)
	names := []string{"order-summary.tsv", etlbatchslice.RecordFileName, etlbatchslice.ManifestFileName}
	before := map[string]string{}
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		before[name] = string(raw)
	}

	// A second publish over the same directory with the same summary bytes
	// but a different attempt's record: the summary matches the existing one
	// and passes, the record collides, and the publish must refuse without
	// writing any member of "the new set".
	contract := etlbatchslice.DefaultContract(mustRates(t))
	record := first.Record
	record.Attempt = 2
	record.FenceEpoch = 2
	_, _, err := etlbatchslice.Publish(dir, first.Summary, contract.Output, first.Record.InputRevision, record)
	if err == nil {
		t.Fatal("the colliding publish was accepted")
	}
	if !strings.Contains(err.Error(), etlbatchslice.RecordFileName) {
		t.Fatalf("the refusal does not name the colliding member: %v", err)
	}
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if before[name] != string(raw) {
			t.Fatalf("the refused publish changed %s", name)
		}
	}
}

// A directory without a manifest is not a published set: reading it back as
// one would invent a set, so the answer is an error and not a report.
func TestAHiddenDirectoryIsNotAReadBackSet(t *testing.T) {
	if _, err := etlbatchslice.VerifyPublished(t.TempDir()); err == nil {
		t.Fatal("a directory without a manifest was read back as a published set")
	}
	if _, err := etlbatchslice.VerifyPublished(""); err == nil {
		t.Fatal("an empty directory name was accepted")
	}
}
