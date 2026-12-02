package studiohost

import (
	"errors"
	"os"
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

// The same allowlisted ID must not authorize a replacement directory. Both
// rule dependency entry points reject before invoking the service factory.
func TestRuleDependenciesRejectReplacedWorkspaceRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "workspace")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	calls := 0
	host, err := NewReadOnlyWithFactory([]string{root}, func(string) (RootServices, error) {
		calls++
		return RootServices{}, errors.New("PRIVATE_SENTINEL")
	})
	if err != nil {
		t.Fatal(err)
	}
	// Keep the original directory alive so its identity cannot be recycled.
	if err := os.Rename(root, root+"-original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	const rule = "sales.order.lines.line_number_unique"
	for _, got := range []RuleDependencyResponse{
		host.InspectRuleDependencies("workspace-1", rule),
		host.InspectRuleDependenciesAtSnapshot("workspace-1", rule, "sha256:previous"),
	} {
		if got.OK || got.Value != nil || got.Failure == nil ||
			got.Failure.Code != "WORKSPACE_ROOT_CHANGED" ||
			got.Failure.Message != "workspace root identity changed after host startup" ||
			got.Failure.Kind != "business_rejection" || got.Failure.Retryable != "not_retryable" ||
			got.Failure.EffectUnknown {
			t.Fatalf("replacement root was not refused: %+v", got)
		}
	}
	if calls != 0 {
		t.Fatalf("replacement root reached composition: %d calls", calls)
	}
}
