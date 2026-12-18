package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/projectindex"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func recordedFeatureForTest(id, file, dir string, entries, requires, files []string) recordedFeature {
	feature := recordedFeature{ID: id, File: file, Dir: dir, Files: files}
	for _, entry := range entries {
		feature.Entries = append(feature.Entries, struct {
			Path    string `json:"path"`
			Derived bool   `json:"derived"`
		}{Path: entry})
	}
	for _, require := range requires {
		feature.Requires = append(feature.Requires, struct {
			ID          string `json:"id"`
			Kind        string `json:"kind"`
			SubjectKind string `json:"subjectKind,omitempty"`
		}{ID: require, Kind: "feature"})
	}
	return feature
}

func currentFeatureForTestWithRequirements(id, file, dir string, entries []string, requires []projectindex.Requirement, files []string) projectindex.Feature {
	feature := currentFeatureForTest(id, file, dir, entries, nil, files)
	feature.Requires = requires
	return feature
}

func currentFeatureForTest(id, file, dir string, entries, requires, files []string) projectindex.Feature {
	feature := projectindex.Feature{ID: core.CanonicalID(id), File: file, Dir: dir, Files: files}
	for _, entry := range entries {
		feature.Entries = append(feature.Entries, projectindex.Entry{Path: entry})
	}
	for _, require := range requires {
		feature.Requires = append(feature.Requires, projectindex.Requirement{ID: core.CanonicalID(require), Kind: "feature"})
	}
	return feature
}

func identityForTest(name, sha string) workspace.WorkspaceIdentity {
	return workspace.WorkspaceIdentity{Name: name, Manifest: workspace.ManifestIdentity{Path: "tei.workspace.yaml", SHA256: sha}}
}

func TestCompareProjectIndexesNamesEachStructuralDifference(t *testing.T) {
	base := func() (recordedProjectIndex, projectindex.Index) {
		rec := recordedProjectIndex{
			Mode: "indexed",
			Features: []recordedFeature{
				recordedFeatureForTest("sales", "semantic/sales/index.tei.md", "semantic/sales", []string{"semantic/sales/order.tei.md"}, []string{"customer"}, []string{"semantic/sales/index.tei.md", "semantic/sales/order.tei.md"}),
			},
		}
		rec.Coverage.ManagedFiles = 2
		cur := projectindex.Index{
			Mode: "indexed",
			Features: []projectindex.Feature{
				currentFeatureForTest("sales", "semantic/sales/index.tei.md", "semantic/sales", []string{"semantic/sales/order.tei.md"}, []string{"customer"}, []string{"semantic/sales/index.tei.md", "semantic/sales/order.tei.md"}),
			},
		}
		cur.Coverage.ManagedFiles = 2
		return rec, cur
	}

	t.Run("current", func(t *testing.T) {
		rec, cur := base()
		report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
		if report.Status != "current" || len(report.Drifts) != 0 {
			t.Fatalf("report=%+v", report)
		}
	})
	t.Run("feature removed from the record", func(t *testing.T) {
		rec, cur := base()
		rec.Features = nil
		report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
		if len(report.Drifts) != 1 || report.Drifts[0].Kind != projectIndexFeatureAdded {
			t.Fatalf("drifts=%+v", report.Drifts)
		}
	})
	t.Run("extra feature in the record", func(t *testing.T) {
		rec, cur := base()
		rec.Features = append(rec.Features, recordedFeatureForTest("old", "semantic/old/index.tei.md", "semantic/old", nil, nil, nil))
		report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
		if len(report.Drifts) != 1 || report.Drifts[0].Kind != projectIndexFeatureRemoved {
			t.Fatalf("drifts=%+v", report.Drifts)
		}
	})
	t.Run("feature moved", func(t *testing.T) {
		rec, cur := base()
		cur.Features[0].File = "semantic/sales/new-index.tei.md"
		report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
		found := false
		for _, drift := range report.Drifts {
			if drift.Kind == projectIndexFeatureMoved {
				found = true
			}
		}
		if !found {
			t.Fatalf("drifts=%+v", report.Drifts)
		}
	})
	t.Run("entry modified", func(t *testing.T) {
		rec, cur := base()
		rec.Features[0].Entries[0].Path = "semantic/sales/old-order.tei.md"
		report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
		if len(report.Drifts) != 1 || report.Drifts[0].Kind != projectIndexEntryModified {
			t.Fatalf("drifts=%+v", report.Drifts)
		}
	})
	t.Run("entry added", func(t *testing.T) {
		rec, cur := base()
		cur.Features[0].Entries = append(cur.Features[0].Entries, projectindex.Entry{Path: "semantic/sales/rules.tei.md"})
		report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
		if len(report.Drifts) != 1 || report.Drifts[0].Kind != projectIndexEntryAdded {
			t.Fatalf("drifts=%+v", report.Drifts)
		}
	})
	t.Run("requires changed", func(t *testing.T) {
		rec, cur := base()
		rec.Features[0].Requires = nil
		report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
		found := false
		for _, drift := range report.Drifts {
			if drift.Kind == projectIndexRequiresChange {
				found = true
			}
		}
		if !found {
			t.Fatalf("drifts=%+v", report.Drifts)
		}
	})
	t.Run("owned file added", func(t *testing.T) {
		rec, cur := base()
		cur.Features[0].Files = append(cur.Features[0].Files, "semantic/sales/new.tei")
		report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
		if len(report.Drifts) != 1 || report.Drifts[0].Kind != projectIndexSourceAdded {
			t.Fatalf("drifts=%+v", report.Drifts)
		}
	})
	t.Run("workspace mismatch stops feature comparison", func(t *testing.T) {
		rec, cur := base()
		rec.Workspace = &workspace.WorkspaceIdentity{Name: "other", Manifest: workspace.ManifestIdentity{Path: "tei.workspace.yaml", SHA256: "sha256:other"}}
		rec.Features = nil
		report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
		if report.Status != "stale" || len(report.Drifts) != 1 || report.Drifts[0].Kind != projectIndexWorkspaceMoved {
			t.Fatalf("report=%+v", report)
		}
		if !report.Workspace.Checked || report.Workspace.Matched {
			t.Fatalf("workspace=%+v", report.Workspace)
		}
	})
}

func TestDerivedEntriesDoNotCountAsAuthoredReadingOrderChanges(t *testing.T) {
	managed := []workspace.ManagedFile{
		{Path: "semantic/sales/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/sales/order.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/sales/rules.tei.md", SourceRoot: "semantic"},
	}
	indexes := []workspace.FeatureIndex{
		{ID: "sales", Title: "販売", Summary: "販売。", File: "semantic/sales/index.tei.md", Dir: "semantic/sales"},
	}
	current := projectindex.Build(managed, indexes, sourceindex.Index{})
	recorded := projectIndexRecordedFromBuild(t, current)
	// Ownership grew: the recorded map had no rules document, so the derived
	// reading order grows with it. The comparison must name the ownership change
	// (source-added) once, not that plus an entry-added for the same file.
	recorded.Features[0].Files = []string{"semantic/sales/index.tei.md"}
	report := compareProjectIndexes(recorded, current, identityForTest("w", "sha256:manifest"))
	var codes []projectIndexDriftKind
	for _, drift := range report.Drifts {
		codes = append(codes, drift.Kind)
	}
	if len(codes) != 2 || codes[0] != projectIndexSourceAdded || codes[1] != projectIndexSourceAdded {
		t.Fatalf("drifts=%+v, want two ownership additions and no entry drift", report.Drifts)
	}
	for _, drift := range report.Drifts {
		if drift.Kind == projectIndexEntryAdded || drift.Kind == projectIndexEntryModified {
			t.Fatalf("a derived entry was compared as an authored row: %+v", drift)
		}
	}
}

// An unqualified requirement ID can resolve to different semantic kinds in
// two Workspace projections. Report every changed target rather than only the
// first one encountered.
func TestCompareProjectIndexesDetectsTypedRequirementSubjectKindChanges(t *testing.T) {
	recordedRow := recordedFeatureForTest("design", "semantic/index.tei.md", "semantic", nil,
		[]string{"billing", "shipping"}, []string{"semantic/index.tei.md"})
	for i, kind := range []string{"semantic-data", "semantic-relation"} {
		recordedRow.Requires[i].Kind = "subject"
		recordedRow.Requires[i].SubjectKind = kind
	}
	rec := recordedProjectIndex{
		Workspace: &workspace.WorkspaceIdentity{
			Name: "w", Manifest: workspace.ManifestIdentity{Path: "tei.workspace.yaml", SHA256: "sha256:manifest"},
		},
		Features: []recordedFeature{recordedRow},
	}
	rec.Coverage.ManagedFiles = 1
	cur := projectindex.Index{
		Mode: "indexed",
		Features: []projectindex.Feature{
			currentFeatureForTestWithRequirements("design", "semantic/index.tei.md", "semantic", nil,
				[]projectindex.Requirement{
					{ID: core.CanonicalID("billing"), Kind: "subject", SubjectKind: "semantic-relation"},
					{ID: core.CanonicalID("shipping"), Kind: "subject", SubjectKind: "semantic-data"},
				}, []string{"semantic/index.tei.md"}),
		},
	}
	cur.Coverage.ManagedFiles = 1
	report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
	if report.Status != "stale" {
		t.Fatalf("report=%+v, want stale for typed requirement subject kind change", report)
	}
	if len(report.Drifts) != 2 || report.Drifts[0].Kind != projectIndexRequiresChange || report.Drifts[1].Kind != projectIndexRequiresChange {
		t.Fatalf("drifts=%+v, want one requires-changed drift per changed target", report.Drifts)
	}
	for _, id := range []string{"billing", "shipping"} {
		matches := 0
		for _, drift := range report.Drifts {
			if strings.Contains(drift.Reason, "for "+id+":") {
				matches++
			}
		}
		if matches != 1 {
			t.Fatalf("drifts=%+v: target %q appears %d times, want exactly once", report.Drifts, id, matches)
		}
	}
	if !strings.Contains(report.Drifts[1].Reason, `recorded "semantic-relation"`) || !strings.Contains(report.Drifts[1].Reason, `current "semantic-data"`) {
		t.Fatalf("drift reason=%q, want typed before/after kinds for shipping", report.Drifts[1].Reason)
	}
	if len(report.Remediation.Candidates) != len(report.Drifts) || report.Remediation.Note == "" {
		t.Fatalf("remediation=%+v, want one non-writing refresh candidate per drift", report.Remediation)
	}
	for _, candidate := range report.Remediation.Candidates {
		if candidate.Kind != "refresh-recorded-project-index" {
			t.Errorf("candidate kind=%q, want refresh-recorded-project-index", candidate.Kind)
		}
	}
}

// The edge category remains comparable even for legacy records that lack
// SubjectKind: a same-ID subject edge becoming a feature edge is still stale.
func TestCompareProjectIndexesDetectsRequirementEdgeKindChangesForLegacyAndTypedRecords(t *testing.T) {
	for _, tc := range []struct {
		name        string
		subjectKind string
	}{
		{name: "legacy record", subjectKind: ""},
		{name: "typed record", subjectKind: "semantic-data"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recordedRow := recordedFeatureForTest("design", "semantic/index.tei.md", "semantic", nil,
				[]string{"shipping"}, []string{"semantic/index.tei.md"})
			recordedRow.Requires[0].Kind = "subject"
			recordedRow.Requires[0].SubjectKind = tc.subjectKind
			rec := recordedProjectIndex{
				Workspace: &workspace.WorkspaceIdentity{
					Name: "w", Manifest: workspace.ManifestIdentity{Path: "tei.workspace.yaml", SHA256: "sha256:manifest"},
				},
				Features: []recordedFeature{recordedRow},
			}
			rec.Coverage.ManagedFiles = 1
			cur := projectindex.Index{
				Mode: "indexed",
				Features: []projectindex.Feature{
					currentFeatureForTestWithRequirements("design", "semantic/index.tei.md", "semantic", nil,
						[]projectindex.Requirement{{ID: core.CanonicalID("shipping"), Kind: "feature", SubjectKind: "feature"}},
						[]string{"semantic/index.tei.md"}),
				},
			}
			cur.Coverage.ManagedFiles = 1
			report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
			if report.Status != "stale" || len(report.Drifts) != 1 || report.Drifts[0].Kind != projectIndexRequiresChange {
				t.Fatalf("report=%+v, want exactly one requires-changed drift", report)
			}
			if !strings.Contains(report.Drifts[0].Reason, `recorded "subject"`) || !strings.Contains(report.Drifts[0].Reason, `current "feature"`) {
				t.Fatalf("drift reason=%q, want edge-category before/after", report.Drifts[0].Reason)
			}
		})
	}
}

// A legacy record's missing SubjectKind is not evidence of semantic identity.
// Keep the comparison usable, but name the unqualified target in Unchecked.
func TestCompareProjectIndexesDoesNotInferSubjectKindInLegacyRecords(t *testing.T) {
	const legacyRecord = `{"schemaVersion":"tei.cli.project-index/v0","ok":true,"result":{"mode":"indexed","workspace":{"name":"w","manifest":{"path":"tei.workspace.yaml","sha256":"sha256:manifest"}},"features":[{"id":"design","title":"Design","summary":"Summary","file":"semantic/index.tei.md","dir":"semantic","entries":[],"requires":[{"id":"shipping","kind":"subject"}],"files":["semantic/index.tei.md"]}],"references":[],"coverage":{"managedFiles":1,"ownedFiles":1,"indexedRoots":["semantic"],"unowned":[]},"roots":["design"],"startHere":[],"findings":[]}}`
	path := filepath.Join(t.TempDir(), "legacy-project-index.json")
	if err := os.WriteFile(path, []byte(legacyRecord), 0o644); err != nil {
		t.Fatal(err)
	}
	rec, err := readRecordedProjectIndex(path)
	if err != nil {
		t.Fatalf("read legacy project-index JSON: %v", err)
	}
	if got := rec.Features[0].Requires[0].SubjectKind; got != "" {
		t.Fatalf("legacy subjectKind=%q, want missing/unknown", got)
	}
	cur := projectindex.Index{
		Mode: "indexed",
		Features: []projectindex.Feature{
			currentFeatureForTestWithRequirements("design", "semantic/index.tei.md", "semantic", nil,
				[]projectindex.Requirement{{ID: core.CanonicalID("shipping"), Kind: "subject", SubjectKind: "semantic-relation"}}, []string{"semantic/index.tei.md"}),
		},
	}
	cur.Features[0].Title = "Design"
	cur.Features[0].Summary = "Summary"
	cur.Coverage.ManagedFiles = 1
	report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
	if report.Status != "current" || len(report.Drifts) != 0 {
		t.Fatalf("legacy record should remain unqualified rather than infer subject kind: %+v", report)
	}
	foundUnchecked := false
	for _, note := range report.Unchecked {
		if strings.Contains(note, "require-subject-kinds-unavailable") && strings.Contains(note, "design:shipping") {
			foundUnchecked = true
		}
	}
	if !foundUnchecked {
		t.Fatalf("unchecked=%+v, want a note that the recorded target kind could not be compared", report.Unchecked)
	}
}

// A removed or reclassified edge must not also be described as an unchecked
// target-kind comparison: those transitions are already compared directly.
func TestCompareProjectIndexesDoesNotReportUnavailableSubjectKindAfterEdgeRemovalOrReclassification(t *testing.T) {
	recordedRow := recordedFeatureForTest("design", "semantic/index.tei.md", "semantic", nil,
		[]string{"shipping"}, []string{"semantic/index.tei.md"})
	recordedRow.Requires[0].Kind = "subject"
	rec := recordedProjectIndex{
		Workspace: &workspace.WorkspaceIdentity{
			Name: "w", Manifest: workspace.ManifestIdentity{Path: "tei.workspace.yaml", SHA256: "sha256:manifest"},
		},
		Features: []recordedFeature{recordedRow},
	}
	rec.Coverage.ManagedFiles = 1
	for _, tc := range []struct {
		name               string
		requires           []projectindex.Requirement
		wantRequiresDrifts int
	}{
		{name: "subject edge removed", requires: []projectindex.Requirement{}, wantRequiresDrifts: 1},
		{name: "edge reclassified", requires: []projectindex.Requirement{{ID: core.CanonicalID("shipping"), Kind: "feature", SubjectKind: "feature"}}, wantRequiresDrifts: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cur := projectindex.Index{
				Mode: "indexed",
				Features: []projectindex.Feature{
					currentFeatureForTestWithRequirements("design", "semantic/index.tei.md", "semantic", nil,
						tc.requires, []string{"semantic/index.tei.md"}),
				},
			}
			cur.Coverage.ManagedFiles = 1
			report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
			if report.Status != "stale" {
				t.Fatalf("report=%+v, want a membership or edge-kind drift", report)
			}
			requiresDrifts := 0
			for _, drift := range report.Drifts {
				if drift.Kind == projectIndexRequiresChange {
					requiresDrifts++
				}
			}
			if requiresDrifts != tc.wantRequiresDrifts {
				t.Fatalf("drifts=%+v, want %d requires-changed drift(s)", report.Drifts, tc.wantRequiresDrifts)
			}
			if len(report.Remediation.Candidates) != len(report.Drifts) || report.Remediation.Note == "" {
				t.Fatalf("remediation=%+v, want one non-writing refresh candidate per drift", report.Remediation)
			}
			for _, note := range report.Unchecked {
				if strings.Contains(note, "require-subject-kinds-unavailable") {
					t.Fatalf("unchecked=%+v: removed/reclassified subject edge cannot have an unobserved target-kind comparison", report.Unchecked)
				}
			}
		})
	}
}

func projectIndexRecordedFromBuild(t *testing.T, index projectindex.Index) recordedProjectIndex {
	t.Helper()
	recorded := recordedProjectIndex{Mode: index.Mode, Coverage: struct {
		ManagedFiles int `json:"managedFiles"`
	}{ManagedFiles: index.Coverage.ManagedFiles}}
	for _, feature := range index.Features {
		row := recordedFeature{
			ID: string(feature.ID), Title: feature.Title, Summary: feature.Summary,
			File: feature.File, Dir: feature.Dir, Depth: feature.Depth, Files: feature.Files,
		}
		if feature.Parent != nil {
			parent := string(*feature.Parent)
			row.Parent = &parent
		}
		for _, entry := range feature.Entries {
			row.Entries = append(row.Entries, struct {
				Path    string `json:"path"`
				Derived bool   `json:"derived"`
			}{Path: entry.Path, Derived: entry.Derived})
		}
		recorded.Features = append(recorded.Features, row)
	}
	return recorded
}

func TestCompareProjectIndexesWithoutIdentityDoesNotClaimBelonging(t *testing.T) {
	cur := projectindex.Index{Mode: "indexed", Features: []projectindex.Feature{}}
	report := compareProjectIndexes(recordedProjectIndex{Mode: "indexed"}, cur, identityForTest("w", "sha256:manifest"))
	if report.Workspace.Checked {
		t.Fatalf("a record without identity was reported as checked: %+v", report.Workspace)
	}
	found := false
	for _, unchecked := range report.Unchecked {
		if unchecked == "the recorded map names no Workspace; belonging was not established" {
			found = true
		}
	}
	if !found {
		t.Fatalf("unchecked=%+v", report.Unchecked)
	}
}
