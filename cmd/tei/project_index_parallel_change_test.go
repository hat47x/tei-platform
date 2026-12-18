package main

import (
	"bytes"
	"strings"
	"testing"
)

// Compare two proposed edits and their manually composed result against the
// same recorded base. Neither read-only comparison decides whether to merge.
func TestProjectIndexRecordedSeparatesParallelStructureAndSourceChanges(t *testing.T) {
	const child = "semantic/orders/index.tei.md"
	const settings = "semantic/pricing/settings.tei.md"
	newWorkspace := func(parent, rate string) string {
		t.Helper()
		root := t.TempDir()
		writeProjectIndexGrowthFile(t, root, "tei.workspace.yaml", projectIndexGrowthManifest)
		writeProjectIndexGrowthIndex(t, root, "semantic/a/index.tei.md", "a", "A", "First parent.", "", nil)
		writeProjectIndexGrowthIndex(t, root, "semantic/b/index.tei.md", "b", "B", "Second parent.", "", nil)
		writeProjectIndexGrowthIndex(t, root, child, "orders", "Orders", "Order definitions.", parent, nil)
		writeProjectIndexGrowthFile(t, root, "semantic/orders/order.tei.md", projectIndexGrowthOrder)
		writeProjectIndexGrowthIndex(t, root, "semantic/pricing/index.tei.md", "pricing", "Pricing", "Pricing settings.", "", nil)
		writeProjectIndexGrowthFile(t, root, settings, strings.Replace(sourceStatusSettingsDocument, "0.10", rate, 1))
		return root
	}
	base := newWorkspace("a", "0.10")
	mapRecord := recordProjectIndexMap(t, base)
	sourceRecord := recordSourceIndex(t, base)

	competingSettings := make(map[string][2]string)
	for _, tc := range []struct {
		name, parent, rate, mapStatus string
		paths                         []string
	}{
		{"structure only", "b", "0.10", "stale", []string{child}},
		{"source only", "a", "0.11", "current", []string{settings}},
		{"competing source edit", "a", "0.12", "current", []string{settings}},
		{"manual composition", "b", "0.11", "stale", []string{child, settings}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newWorkspace(tc.parent, tc.rate)
			var out bytes.Buffer
			code, err := projectIndexCommand(&out, root, "", "json", mapRecord, 0)
			if err != nil || code != 0 {
				t.Fatalf("map code=%d err=%v body=%s", code, err, out.String())
			}
			m := decodeRecordedReport(t, &out)
			if m.Status != tc.mapStatus || !m.Workspace.Checked || !m.Workspace.Matched {
				t.Fatalf("map report=%+v, want %s against the same manifest", m, tc.mapStatus)
			}
			if tc.mapStatus == "stale" {
				if len(m.Drifts) != 1 || m.Drifts[0].Kind != "parent-changed" || m.Drifts[0].Feature != "orders" || m.Drifts[0].Path != child {
					t.Fatalf("map drifts=%+v, want only the effective parent change", m.Drifts)
				}
			} else if len(m.Drifts) != 0 {
				t.Fatalf("map drifts=%+v, want none for the same-path setting edit", m.Drifts)
			}
			envelope, code := runSourceStatus(t, "-workspace", root, "-recorded", sourceRecord)
			if code != 0 || !envelope.OK {
				t.Fatalf("source-status code=%d envelope=%+v", code, envelope)
			}
			s := sourceStatusReportOf(t, envelope)
			if s.Status != "stale" || len(s.Drifts) != len(tc.paths) {
				t.Fatalf("source report=%+v, want changed bytes at %v", s, tc.paths)
			}
			for i, path := range tc.paths {
				d := s.Drifts[i]
				if d.Kind != "source-content-moved" || d.Path != path || d.RecordedFingerprint == "" || d.CurrentFingerprint == "" || d.RecordedFingerprint == d.CurrentFingerprint {
					t.Fatalf("source drift=%+v, want changed bytes at %s", d, path)
				}
				if path == settings && tc.mapStatus == "current" {
					competingSettings[tc.rate] = [2]string{d.RecordedFingerprint, d.CurrentFingerprint}
				}
			}
		})
	}
	ours, theirs := competingSettings["0.11"], competingSettings["0.12"]
	if ours[0] == "" || ours[0] != theirs[0] || ours[1] == theirs[1] {
		t.Fatalf("setting edits must have the same base and distinct candidate fingerprints: %v", competingSettings)
	}
}
