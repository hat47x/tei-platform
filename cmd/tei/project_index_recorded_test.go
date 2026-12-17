package main

import (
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
			ID   string `json:"id"`
			Kind string `json:"kind"`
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

// A feature ID and a semantic subject may share the same string; the recorded
// map comparison must distinguish the requirement's resolved kind so that a
// `requires semantic X` that became `requires feature X` is not invisible.
func TestCompareProjectIndexesDetectsRequirementKindChange(t *testing.T) {
	recordedRow := recordedFeatureForTest("design", "semantic/index.tei.md", "semantic", nil,
		[]string{"design"}, []string{"semantic/index.tei.md"})
	recordedRow.Requires[0].Kind = "subject"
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
				[]projectindex.Requirement{{ID: core.CanonicalID("design"), Kind: "feature"}}, []string{"semantic/index.tei.md"}),
		},
	}
	cur.Coverage.ManagedFiles = 1
	// The recorded map resolved "design" as a semantic subject; the current
	// projection resolves the same ID as a feature. The ID set is unchanged, so
	// only the kind comparison can report this drift.
	report := compareProjectIndexes(rec, cur, identityForTest("w", "sha256:manifest"))
	if report.Status != "stale" {
		t.Fatalf("report=%+v, want stale for requirement kind change", report)
	}
	if len(report.Drifts) != 1 || report.Drifts[0].Kind != projectIndexRequiresChange {
		t.Fatalf("drifts=%+v, want one requires-changed drift", report.Drifts)
	}
	if !strings.Contains(report.Drifts[0].Reason, `recorded "subject"`) || !strings.Contains(report.Drifts[0].Reason, `current "feature"`) {
		t.Fatalf("drift reason=%q, want the before/after kind", report.Drifts[0].Reason)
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
