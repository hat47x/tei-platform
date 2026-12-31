package artifact

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/sourceindex"
)

// PublicationDriftKind classifies one difference between the artifact set that
// was published and the set the current declaration derives.
type PublicationDriftKind string

const (
	// PublicationInputRevisionMoved means the current derivation was made from
	// another input revision than the published set. The two sets describe
	// different source states, so their artifacts are not interchangeable even
	// when the bodies happen to look alike.
	PublicationInputRevisionMoved PublicationDriftKind = "input-revision-moved"
	// PublicationEntryNotPublished means the current set produces an artifact
	// the published set does not list.
	PublicationEntryNotPublished PublicationDriftKind = "artifact-not-published"
	// PublicationEntryNotProduced means the published set lists an artifact the
	// current declaration no longer produces.
	PublicationEntryNotProduced PublicationDriftKind = "published-artifact-not-produced"
	// PublicationEntryDigestMoved means both sets list an entry under the same
	// kind, rule, version and rule fingerprint, but the artifact digests differ:
	// the same derivation rule now produces different content.
	PublicationEntryDigestMoved PublicationDriftKind = "artifact-digest-moved"
	// PublicationManifestIncomplete means the published manifest recorded
	// unresolved artifacts, so the published set was never complete.
	PublicationManifestIncomplete PublicationDriftKind = "published-set-incomplete"
	// PublicationManifestInconsistent means the published directory recorded
	// consistency findings, so it was published as an inconsistent set.
	PublicationManifestInconsistent PublicationDriftKind = "published-set-inconsistent"
	// PublicationFileNameCollision means two artifacts the current declaration
	// produces want the same output file name. Publishing such a set is
	// refused, so the difference cannot be repaired by republishing.
	PublicationFileNameCollision PublicationDriftKind = "current-file-name-collision"
	// PublicationFileMissing means the file the current derivation maps to is
	// not present in the published directory.
	PublicationFileMissing PublicationDriftKind = "published-file-missing"
	// PublicationFileMoved means the file the current derivation maps to is
	// present but its bytes differ from the current artifact content.
	PublicationFileMoved PublicationDriftKind = "published-file-moved"
	// PublicationFileUnexpected means the published directory contains a file
	// the current derivation does not name. Republishing removes it only if the last
	// publication wrote it and it has not changed since; either way it is a
	// difference in the published directory, not a declaration defect.
	PublicationFileUnexpected PublicationDriftKind = "unexpected-published-file"
)

// PublicationDrift is one difference between a published artifact set and the
// set the current declaration derives, with both values named.
type PublicationDrift struct {
	Kind PublicationDriftKind `json:"kind"`
	// Subject names the artifact (kind and rule) or the file the difference is
	// about. It is a label for a reader, never a canonical identity.
	Subject   string `json:"subject"`
	Published string `json:"published,omitempty"`
	Current   string `json:"current,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// PublicationSummary is the manifest-level description of one side. Artifact
// bodies are not copied: the summary answers what the set was and whether it
// was complete.
type PublicationSummary struct {
	ManifestDigest string `json:"manifestDigest"`
	InputRevision  string `json:"inputRevision,omitempty"`
	Entries        int    `json:"entries"`
	Complete       bool   `json:"complete"`
	// Findings is the number of consistency findings recorded beside the
	// manifest. A published set with findings was published as an
	// inconsistent set.
	Findings int `json:"findings"`
}

// PublicationFileSummary counts the file-level comparison. It is separate from
// the manifest comparison because a published directory can disagree with its
// own manifest.
type PublicationFileSummary struct {
	Compared   int `json:"compared"`
	Matched    int `json:"matched"`
	Missing    int `json:"missing"`
	Moved      int `json:"moved"`
	Unexpected int `json:"unexpected"`
	// Skipped names why the file comparison did not run: an empty directory
	// name means the caller compared manifests only.
	Skipped string `json:"skipped,omitempty"`
}

// PublicationComparison is the whole read-only comparison. Status is
// "current" only when no difference was reported; it is not a health check.
type PublicationComparison struct {
	Application string `json:"application"`
	// Status values: current, stale.
	Status    string             `json:"status"`
	Published PublicationSummary `json:"published"`
	Current   PublicationSummary `json:"current"`
	Drifts    []PublicationDrift `json:"drifts"`
	Files     PublicationFileSummary
	// Note says what the comparison establishes and what it does not.
	Note string `json:"note"`
}

// Status values for PublicationComparison.
const (
	PublicationStatusCurrent = "current"
	PublicationStatusStale   = "stale"
)

// ComparePublication compares a published artifact directory with the set the
// current declaration derives.
//
// The published side is the manifest (and findings) the publication recorded;
// the current side is the set RenderWorkspace just derived for applicationID.
// Both manifests must verify, or the comparison refuses instead of reporting
// differences against an unverifiable set.
//
// When publishedDir is not empty, the directory is also read: each file the
// current derivation names is compared by bytes, and a file the derivation does
// not name is reported. The directory's manifest.json and evidence.json are
// infrastructure, not artifacts, and are not counted as unexpected files.
//
// It reads files, writes nothing and publishes nothing.
func ComparePublication(publishedDir string, published Manifest, publishedFindings []Finding, applicationID string, current WorkspaceSet) (PublicationComparison, error) {
	if applicationID == "" {
		return PublicationComparison{}, fmt.Errorf("the application is required: the published set is not self-identifying")
	}
	if len(current.Artifacts) == 0 {
		return PublicationComparison{}, fmt.Errorf("the current derivation produced no artifacts: there is nothing to compare")
	}
	if err := published.Verify(); err != nil {
		return PublicationComparison{}, fmt.Errorf("published manifest does not verify: %w", err)
	}
	if current.Manifest.Digest == "" {
		return PublicationComparison{}, fmt.Errorf("the current set carries no manifest: there is nothing to compare")
	}
	if err := current.Manifest.Verify(); err != nil {
		return PublicationComparison{}, fmt.Errorf("current manifest does not verify: %w", err)
	}

	comparison := PublicationComparison{
		Application: applicationID,
		Status:      PublicationStatusCurrent,
		Published: PublicationSummary{
			ManifestDigest: published.Digest,
			InputRevision:  published.InputRevision,
			Entries:        len(published.Entries),
			Complete:       published.Complete,
			Findings:       len(publishedFindings),
		},
		Current: PublicationSummary{
			ManifestDigest: current.Manifest.Digest,
			InputRevision:  current.Manifest.InputRevision,
			Entries:        len(current.Manifest.Entries),
			Complete:       current.Manifest.Complete,
			Findings:       len(current.Findings),
		},
		Drifts: []PublicationDrift{},
		Note:   "this comparison states differences between a published artifact set and the set the current declaration derives; it does not publish, does not decide that a difference is an incident, and does not observe what a consumer serves. The summaries carry each side's completeness and consistency finding count, so a quality fact present on both sides is visible there without being reported as a difference",
	}

	if published.InputRevision != current.Manifest.InputRevision {
		comparison.Drifts = append(comparison.Drifts, PublicationDrift{
			Kind: PublicationInputRevisionMoved, Subject: "inputRevision",
			Published: published.InputRevision, Current: current.Manifest.InputRevision,
			Reason: "the published set was derived from another input revision than the current declaration",
		})
	}
	// Completeness and consistency are compared as facts, not as quality. An
	// incomplete set on both sides is the same fact and not a difference; making
	// it a drift would report an agreeing publication as stale and propose a
	// republish that could not change it.
	if published.Complete != current.Manifest.Complete {
		reason := "the published set recorded unresolved artifacts while the current derivation is complete, so republishing can publish a complete set"
		if !current.Manifest.Complete {
			reason = "the published set is complete while the current derivation has unresolved artifacts, so republishing would publish gaps"
		}
		comparison.Drifts = append(comparison.Drifts, PublicationDrift{
			Kind: PublicationManifestIncomplete, Subject: "publishedManifest",
			Published: fmt.Sprintf("complete=%t", published.Complete),
			Current:   fmt.Sprintf("complete=%t", current.Manifest.Complete),
			Reason:    reason,
		})
	}
	if publishedCodes, currentCodes := findingCodes(publishedFindings), findingCodes(current.Findings); publishedCodes != currentCodes {
		comparison.Drifts = append(comparison.Drifts, PublicationDrift{
			Kind: PublicationManifestInconsistent, Subject: "publishedManifest",
			Published: publishedCodes,
			Current:   currentCodes,
			Reason:    "the consistency findings recorded beside the two manifests differ",
		})
	}

	comparison.Drifts = append(comparison.Drifts, comparePublicationEntries(published.Entries, current.Manifest.Entries)...)

	if publishedDir != "" {
		fileDrifts, files, err := comparePublicationFiles(publishedDir, current.Artifacts)
		if err != nil {
			return PublicationComparison{}, err
		}
		comparison.Drifts = append(comparison.Drifts, fileDrifts...)
		comparison.Files = files
	} else {
		comparison.Files = PublicationFileSummary{Skipped: "no published directory was named, so no file was compared"}
	}

	if len(comparison.Drifts) > 0 {
		comparison.Status = PublicationStatusStale
	}
	return comparison, nil
}

// publicationEntryIdentity is the derivation identity an entry can be paired
// on: kind, rule, version and rule fingerprint. The artifact digest is not part
// of it, because a digest difference under one identity is what the comparison
// reports as a content movement.
func publicationEntryIdentity(entry ManifestEntry) string {
	return strings.Join([]string{entry.Kind, entry.Rule, entry.Version, entry.Fingerprint}, "\x00")
}

// comparePublicationEntries compares the manifest entries as multisets. Entries
// under the same derivation identity are paired; a pair with different digests
// names one content movement, and unpaired entries are named as not published or
// not produced. Pairing by identity rather than by position keeps a reordered
// manifest from being read as a difference.
func comparePublicationEntries(published, current []ManifestEntry) []PublicationDrift {
	type identityDigest struct {
		identity string
		digest   string
	}
	publishedCounts := map[identityDigest]int{}
	currentCounts := map[identityDigest]int{}
	var identities []string
	seenIdentity := map[string]bool{}
	noteIdentity := func(entry ManifestEntry) {
		identity := publicationEntryIdentity(entry)
		if !seenIdentity[identity] {
			seenIdentity[identity] = true
			identities = append(identities, identity)
		}
	}
	for _, entry := range published {
		noteIdentity(entry)
		publishedCounts[identityDigest{publicationEntryIdentity(entry), entry.Digest}]++
	}
	for _, entry := range current {
		noteIdentity(entry)
		currentCounts[identityDigest{publicationEntryIdentity(entry), entry.Digest}]++
	}
	sort.Strings(identities)

	// paired is how many entries of each identity-digest occur on both sides. A
	// pair is consumed once by the published pass and once by the current pass,
	// so the same artifact is not left over on either side.
	paired := map[identityDigest]int{}
	for pair, publishedCount := range publishedCounts {
		matched := publishedCount
		if currentCount := currentCounts[pair]; currentCount < matched {
			matched = currentCount
		}
		paired[pair] = matched
	}
	// Each pass consumes its own copy, so the published pass cannot hide an
	// extra current entry with the same digest.
	pairedCurrent := map[identityDigest]int{}
	for pair, count := range paired {
		pairedCurrent[pair] = count
	}

	var drifts []PublicationDrift
	for _, identity := range identities {
		// Equal digests under one identity are the same artifact, whatever the
		// manifest order.
		remainingPublished := []ManifestEntry{}
		for _, entry := range published {
			if publicationEntryIdentity(entry) != identity {
				continue
			}
			pair := identityDigest{identity, entry.Digest}
			if paired[pair] > 0 {
				paired[pair]--
				continue
			}
			remainingPublished = append(remainingPublished, entry)
		}
		remainingCurrent := []ManifestEntry{}
		for _, entry := range current {
			if publicationEntryIdentity(entry) != identity {
				continue
			}
			pair := identityDigest{identity, entry.Digest}
			if pairedCurrent[pair] > 0 {
				pairedCurrent[pair]--
				continue
			}
			remainingCurrent = append(remainingCurrent, entry)
		}
		// The entries left under one identity moved content: pair them by
		// index so one moved artifact is not reported as an unrelated
		// appearance and disappearance.
		for len(remainingPublished) > 0 && len(remainingCurrent) > 0 {
			drifts = append(drifts, PublicationDrift{
				Kind:      PublicationEntryDigestMoved,
				Subject:   entrySubject(remainingPublished[0]),
				Published: remainingPublished[0].Digest,
				Current:   remainingCurrent[0].Digest,
				Reason:    "the same derivation identity produced a different artifact digest",
			})
			remainingPublished = remainingPublished[1:]
			remainingCurrent = remainingCurrent[1:]
		}
		for _, entry := range remainingCurrent {
			drifts = append(drifts, PublicationDrift{
				Kind: PublicationEntryNotPublished, Subject: entrySubject(entry),
				Current: entry.Digest,
				Reason:  "the current declaration produces this artifact and the published set does not list it",
			})
		}
		for _, entry := range remainingPublished {
			drifts = append(drifts, PublicationDrift{
				Kind: PublicationEntryNotProduced, Subject: entrySubject(entry),
				Published: entry.Digest,
				Reason:    "the published set lists this artifact and the current declaration no longer produces it",
			})
		}
	}
	return drifts
}

// comparePublicationFiles compares the files the current derivation names with
// the bytes in the published directory, and reports files the derivation does
// not name.
func comparePublicationFiles(publishedDir string, artifacts []Artifact) ([]PublicationDrift, PublicationFileSummary, error) {
	entries, err := os.ReadDir(publishedDir)
	if err != nil {
		return nil, PublicationFileSummary{}, fmt.Errorf("read published directory: %w", err)
	}
	files := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		files[entry.Name()] = true
	}
	summary := PublicationFileSummary{}
	named := map[string]bool{}
	var drifts []PublicationDrift
	names := map[string]string{}
	for _, item := range artifacts {
		name, body := ArtifactFileName(item)
		if previous, duplicated := names[name]; duplicated && previous != item.Digest {
			drifts = append(drifts, PublicationDrift{
				Kind: PublicationFileNameCollision, Subject: name,
				Published: previous, Current: item.Digest,
				Reason: "two artifacts the current declaration produces want the same output file name, so publishing them is refused",
			})
			continue
		}
		names[name] = item.Digest
		named[name] = true
		summary.Compared++
		if !files[name] {
			summary.Missing++
			drifts = append(drifts, PublicationDrift{
				Kind: PublicationFileMissing, Subject: name,
				Current: item.Digest,
				Reason:  "the current declaration names this file and the published directory does not contain it",
			})
			continue
		}
		published, err := os.ReadFile(filepath.Join(publishedDir, name))
		if err != nil {
			return nil, PublicationFileSummary{}, fmt.Errorf("read published artifact %s: %w", name, err)
		}
		if string(published) != body {
			summary.Moved++
			drifts = append(drifts, PublicationDrift{
				Kind: PublicationFileMoved, Subject: name,
				Published: sourceindex.Fingerprint(published), Current: item.Digest,
				Reason: "the published file contents differ from the current artifact contents",
			})
			continue
		}
		summary.Matched++
	}
	// manifest.json and evidence.json are written beside the artifacts by the
	// publisher; they are infrastructure, not artifact outputs.
	for _, infrastructure := range []string{"manifest.json", "evidence.json"} {
		named[infrastructure] = true
	}
	for name := range files {
		if named[name] {
			continue
		}
		summary.Unexpected++
		drifts = append(drifts, PublicationDrift{
			Kind: PublicationFileUnexpected, Subject: name,
			Reason: "the published directory contains this file and the current declaration does not name it; republishing removes it only if the last publication wrote it and it has not changed since",
		})
	}
	return drifts, summary, nil
}

func entrySubject(entry ManifestEntry) string {
	// The digest is part of the label: many artifacts share one kind and rule,
	// so kind/rule alone would make two differences look like one.
	return entry.Kind + "/" + entry.Rule + "@" + entry.Digest
}

func findingCodes(findings []Finding) string {
	codes := make([]string, 0, len(findings))
	for _, finding := range findings {
		codes = append(codes, finding.Code)
	}
	sort.Strings(codes)
	return strings.Join(codes, ",")
}
