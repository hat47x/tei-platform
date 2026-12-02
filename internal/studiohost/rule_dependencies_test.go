package studiohost

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/inspectoradapter"
)

func TestRuleDependenciesRequireSelectedService(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	id := "sales.order.lines.line_number_unique"
	baseline, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	if got := baseline.InspectRuleDependencies("workspace-1", id); got.OK || got.Value != nil ||
		got.Failure == nil || got.Failure.Code != "INSPECTION_PROVIDER_UNAVAILABLE" {
		t.Fatalf("unselected path fell back: %+v", got)
	}
	factories, binds := 0, 0
	h, err := NewReadOnlyWithFactory([]string{root}, func(string) (RootServices, error) {
		factories++
		return RootServices{RuleDependencies: func() (*inspectoradapter.SelectedRuleDependencies, error) {
			binds++
			return nil, errors.New("PRIVATE")
		}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		workspace, rule, snapshot, code string
	}{
		{"workspace-2", id, "", "WORKSPACE_NOT_ALLOWED"},
		{"workspace-1", " " + id, "sha256:expected", "INVALID_SUBJECT"},
		{"workspace-1", id, "", "SNAPSHOT_REQUIRED"},
		{"workspace-1", id, " ", "SNAPSHOT_REQUIRED"},
	} {
		got := h.InspectRuleDependenciesAtSnapshot(tc.workspace, tc.rule, tc.snapshot)
		if got.OK || got.Value != nil || got.Failure == nil || got.Failure.Code != tc.code || got.Failure.EffectUnknown {
			t.Fatalf("wrong refusal: %+v", got)
		}
	}
	if factories != 0 || binds != 0 {
		t.Fatalf("refused inputs reached composition: %d/%d", factories, binds)
	}
	got := h.InspectRuleDependencies("workspace-1", id)
	if got.OK || got.Value != nil || got.Failure == nil ||
		got.Failure.Code != "INSPECTION_PROVIDER_UNAVAILABLE" ||
		strings.Contains(got.Failure.Message, "PRIVATE") || factories != 1 || binds != 1 {
		t.Fatalf("selected binding failure escaped: %+v calls=%d/%d", got, factories, binds)
	}
}
