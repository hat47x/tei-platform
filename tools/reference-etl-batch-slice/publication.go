package etlbatchslice

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"tei/internal/runlog"
	"tei/internal/sourceindex"
)

// The member names this check reads back — RecordFileName and
// ManifestFileName — are the ones Publish writes (output.go); the package
// declares them once.

// PublicationReport is the answer to "do the published files still match what
// the run recorded". It keeps three different checks apart, because collapsing
// them into one PASS is how a drifted set is read as a finished one:
//
//   - the manifest's own integrity (its digest over its member list),
//   - the members' bytes on disk (what the files actually are),
//   - the generation the record and the manifest name (whether run.json and
//     manifest.json describe the same output set).
//
// The report never says that a Consumer read the set, and never promotes a
// partial set to a finished one (design §11, #2604's boundary).
type PublicationReport struct {
	// ManifestVerified is whether manifest.json's digest matches its member
	// list. It is the manifest's own integrity, not the files'.
	ManifestVerified bool `json:"manifestVerified"`
	// RecordVerified is true when run.json was read and it agrees with the
	// manifest about the summary: the same digest, byte count and member name,
	// or both sides agreeing that no summary exists (a partial set). When it
	// is false, the reason is named in Problems.
	RecordVerified bool `json:"recordVerified"`
	// GenerationMatched is whether run.json's InputRevision and the
	// manifest's InputRevision are the same non-empty value. A mismatch is
	// generation mixing: the two files describe different output sets, and
	// neither stands in for the other.
	GenerationMatched bool `json:"generationMatched"`
	// MemberStates is one answer per manifest member: what the manifest says
	// and what the file on disk actually is.
	MemberStates []PublicationMemberState `json:"memberStates,omitempty"`
	// Problems names every disagreement the checks found. An empty list means
	// "the checks that ran found nothing", not "the set is correct in every
	// way a reader could care about".
	Problems []string `json:"problems,omitempty"`
}

// PublicationMemberState is one manifest member's recorded digest against the
// file that is actually on disk.
type PublicationMemberState struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
	// ActualDigest is what the file on disk hashes to. Empty when the file is
	// missing or unreadable; the distinction is named in Problems.
	ActualDigest string `json:"actualDigest,omitempty"`
	Bytes        int    `json:"bytes"`
	Present      bool   `json:"present"`
	Matched      bool   `json:"matched"`
}

// VerifyPublished reads a published set back from dir and answers, member by
// member, whether the files on disk still match what the run record and the
// manifest describe, and whether the record and the manifest name the same
// input revision (acceptance (2) of #4411's W7 round of 2026-12-04: the
// run record's input, rate and rule provenance is checked against the actual
// published members, not against the manifest's own arithmetic).
//
// A directory without a manifest.json is not a published set: reading it back
// would invent a set, so it is an error and not a report with problems.
// Everything else — a member the manifest lists but the disk lost, bytes that
// drifted, a record and a manifest from two revisions — is named in Problems,
// because the report is the place a reader looks to see what stopped matching.
func VerifyPublished(dir string) (PublicationReport, error) {
	if dir == "" {
		return PublicationReport{}, fmt.Errorf("output directory is required")
	}
	rawManifest, err := os.ReadFile(filepath.Join(dir, ManifestFileName))
	if err != nil {
		return PublicationReport{}, fmt.Errorf("read the manifest: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		return PublicationReport{}, fmt.Errorf("decode the manifest: %w", err)
	}
	report := PublicationReport{}
	if manifest.Verify() == nil {
		report.ManifestVerified = true
	} else {
		report.Problems = append(report.Problems, "manifest: the digest does not match its member list")
	}

	// The record's provenance is the other half of the comparison. A missing
	// or undecodable record is a problem the report names, not a read error:
	// the manifest members are still checkable, and the answer must say which
	// half did not run.
	rawRecord, recordErr := os.ReadFile(filepath.Join(dir, RecordFileName))
	var record RunRecord
	switch {
	case recordErr == nil:
		if decodeErr := json.Unmarshal(rawRecord, &record); decodeErr != nil {
			report.Problems = append(report.Problems, RecordFileName+": the run record could not be decoded; its provenance was not checked")
		}
	case os.IsNotExist(recordErr):
		report.Problems = append(report.Problems, RecordFileName+": the run record is missing; its provenance was not checked")
	default:
		return report, fmt.Errorf("read the run record: %w", recordErr)
	}

	// The generation check: one input revision on both sides, or named mixing.
	switch {
	case manifest.InputRevision == "" || record.InputRevision == "":
		report.Problems = append(report.Problems, fmt.Sprintf(
			"generation: manifest inputRevision %q and record inputRevision %q do not both name a revision; the set's generation was not established",
			manifest.InputRevision, record.InputRevision))
	case manifest.InputRevision == record.InputRevision:
		report.GenerationMatched = true
	default:
		report.Problems = append(report.Problems, fmt.Sprintf(
			"generation: the manifest names input revision %s but the run record names %s; the two describe different output sets",
			manifest.InputRevision, record.InputRevision))
	}

	// The record's own provenance must derive its revision: the input revision
	// is the compound hash over the input digest, the meaning revision, the
	// rates version and the rules version the record carries. A record whose
	// revision disagrees with its own fields was edited or rebuilt beside a
	// manifest that was rebuilt with it — the manifest digest over the record's
	// bytes does not catch that, so the derivation is checked here (W6's
	// input-origin row: the provenance and the InputRevision correspond).
	if record.InputRevision != "" {
		derived := InputRevision(record.InputDigest, record.MeaningRevision, record.RatesVersion, record.RulesVersion)
		if derived != record.InputRevision {
			report.Problems = append(report.Problems, fmt.Sprintf(
				"record: the input revision %s is not the compound of the provenance the record carries (input digest %s, meaning revision %s, rates version %s, rules version %s derives %s)",
				record.InputRevision, record.InputDigest, record.MeaningRevision, record.RatesVersion, record.RulesVersion, derived))
		}
	}

	// The members: what the manifest says against what is on disk.
	for _, member := range manifest.Members {
		state := PublicationMemberState{Name: member.Name, Digest: member.Digest, Bytes: member.Bytes}
		fileBytes, readErr := os.ReadFile(filepath.Join(dir, member.Name))
		switch {
		case readErr == nil:
			state.Present = true
			state.ActualDigest = sourceindex.Fingerprint(fileBytes)
			state.Matched = state.ActualDigest == member.Digest
			if !state.Matched {
				report.Problems = append(report.Problems, fmt.Sprintf(
					"member %s: the file on disk hashes to %s but the manifest says %s",
					member.Name, state.ActualDigest, member.Digest))
			}
			if len(fileBytes) != member.Bytes {
				report.Problems = append(report.Problems, fmt.Sprintf(
					"member %s: the file on disk is %d bytes but the manifest says %d",
					member.Name, len(fileBytes), member.Bytes))
			}
		case os.IsNotExist(readErr):
			report.Problems = append(report.Problems, fmt.Sprintf(
				"member %s: the manifest lists it but the file is missing", member.Name))
		default:
			return report, fmt.Errorf("read member %s: %w", member.Name, readErr)
		}
		report.MemberStates = append(report.MemberStates, state)
	}

	// The record's summary entry and the manifest's member of the same name
	// must be the same bytes claim, and both sides must say the same thing
	// about whether a summary exists at all. The four combinations are named,
	// because a partial set (both sides say "no summary") is a consistent
	// answer, while one side saying "summary" and the other saying "none"
	// means the two files describe different sets and neither stands alone.
	// RecordVerified is true only when the record was read and the two sides
	// agree; when it is false, the reason is in Problems.
	recordWasRead := record.InputRevision != "" || record.RunKey != ""
	switch {
	case record.Summary != nil:
		member, found := manifestMemberNamed(manifest, record.Summary.Name)
		switch {
		case !found:
			report.Problems = append(report.Problems, fmt.Sprintf(
				"record: the run record's summary %s is not a member of the manifest", record.Summary.Name))
		case member.Digest != record.Summary.Digest:
			report.Problems = append(report.Problems, fmt.Sprintf(
				"record: the run record's summary digest %s differs from the manifest member's %s",
				record.Summary.Digest, member.Digest))
		case member.Bytes != record.Summary.Bytes:
			report.Problems = append(report.Problems, fmt.Sprintf(
				"record: the run record's summary is %d bytes but the manifest member says %d",
				record.Summary.Bytes, member.Bytes))
		default:
			report.RecordVerified = true
		}
	case manifestNamesASummary(manifest):
		report.Problems = append(report.Problems, fmt.Sprintf(
			"record: the manifest lists the summary member %s but the run record carries no summary entry; the two describe different sets",
			manifestSummaryName(manifest)))
	case recordWasRead:
		// Both sides say "no summary": a partial set whose manifest lists only
		// the record. The binding agrees in its absence.
		report.RecordVerified = true
	}
	return report, nil
}

// manifestNamesASummary reports whether the manifest lists a member besides
// the run record: in this package's sets, the non-record member is the summary.
func manifestNamesASummary(manifest Manifest) bool {
	return manifestSummaryName(manifest) != ""
}

func manifestSummaryName(manifest Manifest) string {
	for _, member := range manifest.Members {
		if member.Name != RecordFileName {
			return member.Name
		}
	}
	return ""
}

// manifestMemberNamed finds one member by name in the manifest's list.
func manifestMemberNamed(manifest Manifest, name string) (ManifestMember, bool) {
	for _, member := range manifest.Members {
		if member.Name == name {
			return member, true
		}
	}
	return ManifestMember{}, false
}

// PublicationJournalReport is the answer to "does the journal's history agree
// with the published set" — the execution-origin row of the W6 acceptance
// table (#4411 round of 2026-12-04): the run key, the plan and source
// revisions, the attempt and fence, and the status the journal carries for
// the set's own attempt.
//
// The journal does not carry the build identity (that column shape belongs to
// #1130), so the execution version is not cross-checked here; the published
// record's own Identity field is what names it.
type PublicationJournalReport struct {
	// Found is whether the journal holds any record for the set's run key.
	// A set published without a journal has no history, and the resume
	// decision over it would start, not resume.
	Found bool `json:"found"`
	// AttemptMatched is true when a journal record for the set's own attempt
	// agrees with the published record on status, fence, plan and source
	// revisions — the same mapping AppendJournal wrote with. When it is
	// false, the disagreement is named in Problems.
	AttemptMatched bool `json:"attemptMatched"`
	// LastAttempt is the attempt number of the journal's last record for the
	// run key. A number past the set's own attempt means the history
	// continued after this set was published: the set is an older snapshot
	// of the run, not its latest state, and the answer names that instead of
	// reading freshness from optimism.
	LastAttempt int `json:"lastAttempt,omitempty"`
	// Problems names every disagreement the checks found. An empty list means
	// "the checks that ran found nothing".
	Problems []string `json:"problems,omitempty"`
}

// VerifyPublishedJournal cross-checks the published set's run record against
// the journal the runs append to. The journal is the history the resume
// decision reads; a published set whose record disagrees with what the
// journal recorded — or whose history continued past the set's attempt — is
// named, not rounded away.
//
// The published record and the journal record are compared through the same
// mapping AppendJournal uses (JournalRecord), so a drift is a change in one
// of the two writers, not a difference between two vocabularies.
func VerifyPublishedJournal(dir string, journal runlog.File) (PublicationJournalReport, error) {
	if dir == "" {
		return PublicationJournalReport{}, fmt.Errorf("output directory is required")
	}
	rawRecord, err := os.ReadFile(filepath.Join(dir, RecordFileName))
	if err != nil {
		return PublicationJournalReport{}, fmt.Errorf("read the run record: %w", err)
	}
	var record RunRecord
	if err := json.Unmarshal(rawRecord, &record); err != nil {
		return PublicationJournalReport{}, fmt.Errorf("decode the run record: %w", err)
	}
	if record.RunKey == "" {
		return PublicationJournalReport{}, fmt.Errorf("the run record carries no run key; the journal lookup cannot name what to look for")
	}
	records, err := journal.Records()
	if err != nil {
		return PublicationJournalReport{}, fmt.Errorf("read the run log: %w", err)
	}

	expected := JournalRecord(record)
	report := PublicationJournalReport{}
	sawOwnAttempt := false
	var attemptProblems []string
	for _, entry := range records {
		if entry.RunKey != record.RunKey {
			continue
		}
		report.Found = true
		if entry.Attempt > report.LastAttempt {
			report.LastAttempt = entry.Attempt
		}
		if entry.Attempt != record.Attempt {
			continue
		}
		sawOwnAttempt = true
		// The set's own attempt: the columns the journal carries must be the
		// ones the published record maps to.
		if entry.Status != expected.Status {
			attemptProblems = append(attemptProblems, fmt.Sprintf(
				"status: the journal says %q, the published record's verdict maps to %q", entry.Status, expected.Status))
		}
		if entry.FenceEpoch != expected.FenceEpoch {
			attemptProblems = append(attemptProblems, fmt.Sprintf(
				"fence: the journal says %d, the published record says %d", entry.FenceEpoch, expected.FenceEpoch))
		}
		if entry.PlanRevision != expected.PlanRevision {
			attemptProblems = append(attemptProblems, fmt.Sprintf(
				"plan revision: the journal says %q, the published record says %q", entry.PlanRevision, expected.PlanRevision))
		}
		if entry.SourceRevision != expected.SourceRevision {
			attemptProblems = append(attemptProblems, fmt.Sprintf(
				"source revision: the journal says %q, the published record says %q", entry.SourceRevision, expected.SourceRevision))
		}
	}
	if sawOwnAttempt && len(attemptProblems) == 0 {
		report.AttemptMatched = true
	}
	if len(attemptProblems) > 0 {
		report.Problems = append(report.Problems, attemptProblems...)
	}
	if !report.Found {
		report.Problems = append(report.Problems,
			"the journal has no record for this run key; the published set has no history the resume decision could consult")
	}
	if report.Found && report.LastAttempt != record.Attempt {
		report.Problems = append(report.Problems, fmt.Sprintf(
			"freshness: the journal's last record for this run key is attempt %d, the set is attempt %d; the set is an older snapshot of the run",
			report.LastAttempt, record.Attempt))
	}
	return report, nil
}
