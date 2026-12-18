package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"tei/internal/projectindex"
	"tei/internal/workspace"
)

// projectIndexRecordedSchemaVersion is the schemaVersion a recorded map must
// carry. A bare result object is accepted too; the empty string is treated as
// "the caller recorded the result, not the envelope", which is the same choice
// source-status makes.
const projectIndexRecordedSchemaVersion = "tei.cli.project-index/v0"

// projectIndexDriftKind is the closed vocabulary of differences between a
// recorded feature map and the current projection. The workspace and source
// words are reused from source-status; feature and entry words are this
// command's own.
type projectIndexDriftKind string

const (
	projectIndexWorkspaceMoved projectIndexDriftKind = "workspace-identity-moved"
	projectIndexSourceAdded    projectIndexDriftKind = "source-added"
	projectIndexSourceRemoved  projectIndexDriftKind = "source-removed"
	projectIndexFeatureAdded   projectIndexDriftKind = "feature-added"
	projectIndexFeatureRemoved projectIndexDriftKind = "feature-removed"
	projectIndexFeatureMoved   projectIndexDriftKind = "feature-moved"
	projectIndexTitleChanged   projectIndexDriftKind = "title-changed"
	projectIndexSummaryChanged projectIndexDriftKind = "summary-changed"
	projectIndexParentChanged  projectIndexDriftKind = "parent-changed"
	projectIndexEntryAdded     projectIndexDriftKind = "entry-added"
	projectIndexEntryRemoved   projectIndexDriftKind = "entry-removed"
	projectIndexEntryModified  projectIndexDriftKind = "entry-modified"
	projectIndexRequiresChange projectIndexDriftKind = "requires-changed"
)

type projectIndexDrift struct {
	Kind                projectIndexDriftKind `json:"kind"`
	Feature             string                `json:"feature,omitempty"`
	Path                string                `json:"path,omitempty"`
	RecordedFingerprint string                `json:"recordedFingerprint,omitempty"`
	CurrentFingerprint  string                `json:"currentFingerprint,omitempty"`
	Reason              string                `json:"reason,omitempty"`
}

type projectIndexRecordedIdentity struct {
	Present        bool   `json:"present"`
	Name           string `json:"name,omitempty"`
	ManifestSHA256 string `json:"manifestSha256,omitempty"`
}

type projectIndexRecordedWorkspace struct {
	Recorded projectIndexRecordedIdentity `json:"recorded"`
	Current  projectIndexRecordedIdentity `json:"current"`
	Checked  bool                         `json:"checked"`
	Matched  bool                         `json:"matched"`
}

type projectIndexRecordedSummary struct {
	Features   int `json:"features"`
	References int `json:"references"`
	Managed    int `json:"managedFiles"`
}

type projectIndexRemediationCandidate struct {
	DriftKind projectIndexDriftKind `json:"driftKind"`
	Feature   string                `json:"feature,omitempty"`
	Path      string                `json:"path,omitempty"`
	Kind      string                `json:"kind"`
	Why       string                `json:"why"`
	Caveats   []string              `json:"caveats,omitempty"`
}

type projectIndexRemediation struct {
	Candidates []projectIndexRemediationCandidate `json:"candidates"`
	Note       string                             `json:"note"`
	Unchecked  []string                           `json:"unchecked"`
}

type projectIndexRecordedReport struct {
	Status      string                        `json:"status"`
	Workspace   projectIndexRecordedWorkspace `json:"workspace"`
	Recorded    projectIndexRecordedSummary   `json:"recorded"`
	Current     projectIndexRecordedSummary   `json:"current"`
	Drifts      []projectIndexDrift           `json:"drifts"`
	Remediation projectIndexRemediation       `json:"remediation"`
	Note        string                        `json:"note"`
	Unchecked   []string                      `json:"unchecked"`
}

// recordedProjectIndex is the part of a recorded map this comparison reads.
type recordedProjectIndex struct {
	Mode       string              `json:"mode"`
	Features   []recordedFeature   `json:"features"`
	References []recordedReference `json:"references"`
	Coverage   struct {
		ManagedFiles int `json:"managedFiles"`
	} `json:"coverage"`
	Workspace *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
}

type recordedFeature struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Summary string  `json:"summary"`
	File    string  `json:"file"`
	Dir     string  `json:"dir"`
	Parent  *string `json:"parent"`
	Depth   int     `json:"depth"`
	Entries []struct {
		Path    string `json:"path"`
		Derived bool   `json:"derived"`
	} `json:"entries"`
	Requires []struct {
		ID          string `json:"id"`
		Kind        string `json:"kind"`
		SubjectKind string `json:"subjectKind,omitempty"`
	} `json:"requires"`
	Files []string `json:"files"`
}

type recordedReference struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

// readRecordedProjectIndex accepts the envelope `tei project-index` wrote or
// its result object. A foreign schemaVersion is refused rather than compared:
// guessing which fields another record has would report differences of shape
// as differences of the design.
func readRecordedProjectIndex(path string) (recordedProjectIndex, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return recordedProjectIndex{}, err
	}
	var envelope struct {
		SchemaVersion string          `json:"schemaVersion"`
		OK            *bool           `json:"ok"`
		Result        json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return recordedProjectIndex{}, fmt.Errorf("not one JSON document: %w", err)
	}
	if envelope.SchemaVersion != "" && envelope.SchemaVersion != projectIndexRecordedSchemaVersion {
		return recordedProjectIndex{}, fmt.Errorf("schemaVersion %q is not %s", envelope.SchemaVersion, projectIndexRecordedSchemaVersion)
	}
	body := raw
	if len(bytes.TrimSpace(envelope.Result)) > 0 {
		if envelope.OK != nil && !*envelope.OK {
			return recordedProjectIndex{}, fmt.Errorf("the recorded envelope is ok=false; a failed answer is not a map")
		}
		body = envelope.Result
	}
	var recorded recordedProjectIndex
	if err := json.Unmarshal(body, &recorded); err != nil {
		return recordedProjectIndex{}, fmt.Errorf("result is not a project-index map: %w", err)
	}
	if recorded.Mode != projectindex.ModeIndexed && recorded.Mode != projectindex.ModeUnindexed {
		return recordedProjectIndex{}, fmt.Errorf("result.mode %q is not indexed or unindexed", recorded.Mode)
	}
	return recorded, nil
}

// compareProjectIndexes compares the recorded map with the current projection.
// It does not compare byte fingerprints: the feature map carries paths, not
// file bytes, and that limit is named in Unchecked rather than guessed away.
func compareProjectIndexes(recorded recordedProjectIndex, current projectindex.Index, currentIdentity workspace.WorkspaceIdentity) projectIndexRecordedReport {
	report := projectIndexRecordedReport{
		Status: "current",
		Workspace: projectIndexRecordedWorkspace{
			Current: projectIndexRecordedIdentity{
				Present: true, Name: currentIdentity.Name, ManifestSHA256: currentIdentity.Manifest.SHA256,
			},
		},
		Drifts:    []projectIndexDrift{},
		Unchecked: []string{},
	}
	report.Recorded = projectIndexRecordedSummary{
		Features: len(recorded.Features), Managed: recorded.Coverage.ManagedFiles,
	}
	report.Current = projectIndexRecordedSummary{
		Features: len(current.Features), Managed: current.Coverage.ManagedFiles,
	}
	if recorded.Workspace != nil {
		report.Workspace.Recorded = projectIndexRecordedIdentity{
			Present: true, Name: recorded.Workspace.Name, ManifestSHA256: recorded.Workspace.Manifest.SHA256,
		}
		report.Workspace.Checked = true
		report.Workspace.Matched = recorded.Workspace.Manifest.SHA256 != "" &&
			recorded.Workspace.Manifest.SHA256 == currentIdentity.Manifest.SHA256
		if !report.Workspace.Matched {
			report.Status = "stale"
			report.Drifts = append(report.Drifts, projectIndexDrift{
				Kind:   projectIndexWorkspaceMoved,
				Reason: "the recorded map names another Workspace; comparing features across Workspaces would call every difference a change of one",
			})
			report.Note = "no feature comparison is made when the recorded Workspace identity differs; record a map from this Workspace and compare again"
			report.Remediation = projectIndexRemediation{
				Candidates: []projectIndexRemediationCandidate{},
				Note:       "a refresh candidate is not derived across Workspaces",
				Unchecked:  []string{"feature-comparison-across-workspaces"},
			}
			return report
		}
	} else {
		report.Unchecked = append(report.Unchecked, "the recorded map names no Workspace; belonging was not established")
	}

	type sideFeature struct {
		id                  string
		title               string
		summary             string
		file                string
		dir                 string
		parent              string
		entries             []string
		requires            []string
		requireKinds        map[string]string
		requireSubjectKinds map[string]string
		files               []string
	}
	fromCurrent := map[string]sideFeature{}
	for _, feature := range current.Features {
		entries := make([]string, 0, len(feature.Entries))
		for _, entry := range feature.Entries {
			// A derived entry is not an authored row; the ownership comparison
			// (files) is what reports a derived reading order changing.
			if entry.Derived {
				continue
			}
			entries = append(entries, entry.Path)
		}
		requires := make([]string, 0, len(feature.Requires))
		requireKinds := make(map[string]string, len(feature.Requires))
		requireSubjectKinds := make(map[string]string, len(feature.Requires))
		for _, require := range feature.Requires {
			requires = append(requires, string(require.ID))
			requireKinds[string(require.ID)] = require.Kind
			requireSubjectKinds[string(require.ID)] = require.SubjectKind
		}
		var parent string
		if feature.Parent != nil {
			parent = string(*feature.Parent)
		}
		fromCurrent[string(feature.ID)] = sideFeature{
			id: string(feature.ID), title: feature.Title, summary: feature.Summary,
			file: feature.File, dir: feature.Dir, parent: parent,
			entries: entries, requires: requires, requireKinds: requireKinds, requireSubjectKinds: requireSubjectKinds, files: feature.Files,
		}
	}
	fromRecorded := map[string]sideFeature{}
	order := []string{}
	for _, feature := range recorded.Features {
		entries := make([]string, 0, len(feature.Entries))
		for _, entry := range feature.Entries {
			// A derived entry is not an authored row; the ownership comparison
			// (files) is what reports a derived reading order changing.
			if entry.Derived {
				continue
			}
			entries = append(entries, entry.Path)
		}
		requires := make([]string, 0, len(feature.Requires))
		requireKinds := make(map[string]string, len(feature.Requires))
		requireSubjectKinds := make(map[string]string, len(feature.Requires))
		for _, require := range feature.Requires {
			requires = append(requires, require.ID)
			requireKinds[require.ID] = require.Kind
			requireSubjectKinds[require.ID] = require.SubjectKind
		}
		var parent string
		if feature.Parent != nil {
			parent = *feature.Parent
		}
		fromRecorded[feature.ID] = sideFeature{
			id: feature.ID, title: feature.Title, summary: feature.Summary,
			file: feature.File, dir: feature.Dir, parent: parent,
			entries: entries, requires: requires, requireKinds: requireKinds, requireSubjectKinds: requireSubjectKinds, files: feature.Files,
		}
		order = append(order, feature.ID)
	}

	unqualifiedRequirementSubjects := []string{}
	for _, id := range order {
		before := fromRecorded[id]
		after, ok := fromCurrent[id]
		if !ok {
			report.Drifts = append(report.Drifts, projectIndexDrift{
				Kind: projectIndexFeatureRemoved, Feature: id, Path: before.file,
				Reason: "the recorded feature is no longer declared",
			})
			continue
		}
		for requireID, kind := range before.requireKinds {
			if kind == "subject" && before.requireSubjectKinds[requireID] == "" && after.requireKinds[requireID] == "subject" {
				unqualifiedRequirementSubjects = append(unqualifiedRequirementSubjects, id+":"+requireID)
			}
		}
		if before.file != after.file || before.dir != after.dir {
			report.Drifts = append(report.Drifts, projectIndexDrift{
				Kind: projectIndexFeatureMoved, Feature: id,
				Path: after.file, RecordedFingerprint: before.file, CurrentFingerprint: after.file,
				Reason: "the index file moved",
			})
		}
		if before.title != after.title {
			report.Drifts = append(report.Drifts, projectIndexDrift{
				Kind: projectIndexTitleChanged, Feature: id, Path: after.file,
				RecordedFingerprint: before.title, CurrentFingerprint: after.title,
				Reason: "the navigation title changed",
			})
		}
		if before.summary != after.summary {
			report.Drifts = append(report.Drifts, projectIndexDrift{
				Kind: projectIndexSummaryChanged, Feature: id, Path: after.file,
				RecordedFingerprint: before.summary, CurrentFingerprint: after.summary,
				Reason: "the navigation summary changed",
			})
		}
		if before.parent != after.parent {
			report.Drifts = append(report.Drifts, projectIndexDrift{
				Kind: projectIndexParentChanged, Feature: id, Path: after.file,
				Reason: fmt.Sprintf("the effective parent changed from %q to %q", before.parent, after.parent),
			})
		}
		report.Drifts = compareEntryLists(report.Drifts, id, before.entries, after.entries)
		compareStringSets(&report, id, before.requires, after.requires, projectIndexRequiresChange, "requires")
		for _, changed := range changedRequirementKinds(before.requireKinds, after.requireKinds,
			before.requireSubjectKinds, after.requireSubjectKinds) {
			reason := fmt.Sprintf("requires edge kind changed for %s: recorded %q, current %q",
				changed.ID, changed.RecordedKind, changed.CurrentKind)
			if changed.RecordedKind == changed.CurrentKind {
				reason = fmt.Sprintf("requires target subject kind changed for %s: recorded %q, current %q",
					changed.ID, changed.RecordedSubjectKind, changed.CurrentSubjectKind)
			}
			report.Drifts = append(report.Drifts, projectIndexDrift{
				Kind: projectIndexRequiresChange, Feature: id, Path: after.file, Reason: reason,
			})
		}
		compareStringSets(&report, id, before.files, after.files, projectIndexSourceRemoved, "files")
	}
	for id, after := range fromCurrent {
		if _, ok := fromRecorded[id]; !ok {
			report.Drifts = append(report.Drifts, projectIndexDrift{
				Kind: projectIndexFeatureAdded, Feature: id, Path: after.file,
				Reason: "a feature is declared that the recorded map does not have",
			})
		}
	}
	sort.SliceStable(report.Drifts, func(i, j int) bool {
		if report.Drifts[i].Feature != report.Drifts[j].Feature {
			return report.Drifts[i].Feature < report.Drifts[j].Feature
		}
		if report.Drifts[i].Kind != report.Drifts[j].Kind {
			return report.Drifts[i].Kind < report.Drifts[j].Kind
		}
		return report.Drifts[i].Path < report.Drifts[j].Path
	})
	if len(report.Drifts) > 0 {
		report.Status = "stale"
	}
	report.Unchecked = append(report.Unchecked,
		"source-content-moved: the feature map carries paths, not byte fingerprints; a content change at the same path is not observed",
		"references: only unit-level edges are compared from the feature list; declared subject edges are not compared byte for byte",
	)
	if len(unqualifiedRequirementSubjects) > 0 {
		sort.Strings(unqualifiedRequirementSubjects)
		report.Unchecked = append(report.Unchecked, fmt.Sprintf(
			"require-subject-kinds-unavailable: legacy recorded subject requirements omit subjectKind for %v; target-kind changes cannot be compared",
			unqualifiedRequirementSubjects))
	}
	report.Remediation = suggestProjectIndexRemediation(report.Drifts)
	report.Note = "status current means no difference was found in the map fields compared; it does not establish semantic equivalence, merge safety or design acceptance"
	return report
}

type requirementKindChange struct {
	ID                  string
	RecordedKind        string
	CurrentKind         string
	RecordedSubjectKind string
	CurrentSubjectKind  string
}

// changedRequirementKinds compares both the edge category (feature/subject)
// and, for subject edges, the resolved semantic target kind. Empty subject
// kinds mean the recorded projection predates typed target identity; do not
// infer a change that the older record cannot establish. IDs absent on either
// side are left to the requires membership comparison.
func changedRequirementKinds(recordedKinds, currentKinds, recordedSubjectKinds, currentSubjectKinds map[string]string) []requirementKindChange {
	ids := make([]string, 0, len(recordedKinds))
	for id := range recordedKinds {
		if _, ok := currentKinds[id]; ok {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	var changes []requirementKindChange
	for _, id := range ids {
		recordedKind, currentKind := recordedKinds[id], currentKinds[id]
		if recordedKind != currentKind {
			changes = append(changes, requirementKindChange{ID: id, RecordedKind: recordedKind, CurrentKind: currentKind})
			continue
		}
		if recordedKind != "subject" {
			continue
		}
		recordedSubjectKind, currentSubjectKind := recordedSubjectKinds[id], currentSubjectKinds[id]
		if recordedSubjectKind != "" && currentSubjectKind != "" && recordedSubjectKind != currentSubjectKind {
			changes = append(changes, requirementKindChange{
				ID: id, RecordedKind: recordedKind, CurrentKind: currentKind,
				RecordedSubjectKind: recordedSubjectKind, CurrentSubjectKind: currentSubjectKind,
			})
		}
	}
	return changes
}

func compareEntryLists(drifts []projectIndexDrift, id string, recorded, current []string) []projectIndexDrift {
	// Compare by position: an entry row that changed path at the same position
	// is entry-modified, so a reorder is visible as modification rather than
	// as a silent add and remove pair.
	n := len(recorded)
	if len(current) > n {
		n = len(current)
	}
	for i := 0; i < n; i++ {
		switch {
		case i >= len(recorded):
			drifts = append(drifts, projectIndexDrift{
				Kind: projectIndexEntryAdded, Feature: id, Path: current[i],
				Reason: "an entry row was added",
			})
		case i >= len(current):
			drifts = append(drifts, projectIndexDrift{
				Kind: projectIndexEntryRemoved, Feature: id, Path: recorded[i],
				Reason: "an entry row was removed",
			})
		case recorded[i] != current[i]:
			drifts = append(drifts, projectIndexDrift{
				Kind: projectIndexEntryModified, Feature: id, Path: current[i],
				RecordedFingerprint: recorded[i], CurrentFingerprint: current[i],
				Reason: "the entry path at this position changed",
			})
		}
	}
	return drifts
}

func compareStringSets(report *projectIndexRecordedReport, id string, recorded, current []string, kind projectIndexDriftKind, name string) {
	added, removed := diffProjectIndexSets(recorded, current)
	if name == "files" {
		for _, value := range added {
			report.Drifts = append(report.Drifts, projectIndexDrift{
				Kind: projectIndexSourceAdded, Feature: id, Path: value,
				Reason: "a file is now owned by this feature",
			})
		}
		for _, value := range removed {
			report.Drifts = append(report.Drifts, projectIndexDrift{
				Kind: projectIndexSourceRemoved, Feature: id, Path: value,
				Reason: "a file is no longer owned by this feature",
			})
		}
		return
	}
	if len(added) == 0 && len(removed) == 0 {
		return
	}
	report.Drifts = append(report.Drifts, projectIndexDrift{
		Kind: kind, Feature: id,
		Reason: fmt.Sprintf("%s changed: added %v, removed %v", name, added, removed),
	})
}

func diffProjectIndexSets(recorded, current []string) (added, removed []string) {
	before := map[string]bool{}
	for _, value := range recorded {
		before[value] = true
	}
	after := map[string]bool{}
	for _, value := range current {
		after[value] = true
	}
	for _, value := range current {
		if !before[value] {
			added = append(added, value)
		}
	}
	for _, value := range recorded {
		if !after[value] {
			removed = append(removed, value)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

func suggestProjectIndexRemediation(drifts []projectIndexDrift) projectIndexRemediation {
	remediation := projectIndexRemediation{Candidates: []projectIndexRemediationCandidate{}, Unchecked: []string{}}
	for _, drift := range drifts {
		if drift.Kind == projectIndexWorkspaceMoved {
			continue
		}
		remediation.Candidates = append(remediation.Candidates, projectIndexRemediationCandidate{
			DriftKind: drift.Kind, Feature: drift.Feature, Path: drift.Path,
			Kind: "refresh-recorded-project-index",
			Why:  "record a map from the current Workspace so the next comparison starts from this projection",
			Caveats: []string{
				"a refreshed record is not evidence that a reader used the map",
				"the map carries paths, not Source byte fingerprints; a content-only change needs source-status",
			},
		})
	}
	remediation.Note = "a candidate is a proposal: this command writes no record and changes no Source"
	return remediation
}

func writeProjectIndexRecordedText(out io.Writer, report projectIndexRecordedReport) {
	var b strings.Builder
	fmt.Fprintf(&b, "フィーチャ地図の照合: %s\n", report.Status)
	if report.Workspace.Checked {
		fmt.Fprintf(&b, "Workspace: 一致=%t\n", report.Workspace.Matched)
	} else {
		fmt.Fprintf(&b, "Workspace: 記録に同一性が無いため未確認\n")
	}
	fmt.Fprintf(&b, "記録: %d フィーチャ / %d 管理対象ファイル\n", report.Recorded.Features, report.Recorded.Managed)
	fmt.Fprintf(&b, "現在: %d フィーチャ / %d 管理対象ファイル\n", report.Current.Features, report.Current.Managed)
	if len(report.Drifts) == 0 {
		fmt.Fprintf(&b, "差分: なし\n")
	} else {
		fmt.Fprintf(&b, "差分:\n")
		for _, drift := range report.Drifts {
			fmt.Fprintf(&b, "- %s %s\n", drift.Kind, strings.Join([]string{drift.Feature, drift.Path}, " "))
			if drift.Reason != "" {
				fmt.Fprintf(&b, "  %s\n", drift.Reason)
			}
		}
	}
	if len(report.Unchecked) > 0 {
		fmt.Fprintf(&b, "確かめていないこと:\n")
		for _, unchecked := range report.Unchecked {
			fmt.Fprintf(&b, "- %s\n", unchecked)
		}
	}
	io.WriteString(out, b.String())
}
