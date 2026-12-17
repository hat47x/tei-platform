package permission_test

import (
	"slices"
	"testing"

	"tei/internal/permission"
)

func TestKindsAgreeWithPermissionSpecValidation(t *testing.T) {
	wantKinds := []permission.Kind{"filesystem", "network", "secret"}
	got := permission.Kinds()
	if !slices.Equal(got, wantKinds) {
		t.Fatalf("Kinds = %v, want %v", got, wantKinds)
	}
	got[0] = "changed"
	if again := permission.Kinds(); !slices.Equal(again, wantKinds) {
		t.Fatalf("a reader changed the vocabulary: %v", again)
	}

	valid := map[permission.Kind][]permission.Access{
		"filesystem": {"read", "write", "read-write"},
		"network":    {"connect"},
		"secret":     {"read"},
	}
	for _, kind := range []permission.Kind{"filesystem", "network", "secret", "", "x"} {
		if kind.Valid() != slices.Contains(wantKinds, kind) {
			t.Errorf("kind-only validation disagrees with the vocabulary for %q", kind)
		}
		for _, access := range []permission.Access{"read", "write", "read-write", "connect", ""} {
			err := (permission.Spec{Kind: kind, Access: access, Scope: "fixture"}).Validate()
			if (err == nil) != slices.Contains(valid[kind], access) {
				t.Errorf("Spec.Validate for %s/%s = %v; outside the expected access matrix", kind, access, err)
			}
		}
	}
	if err := (permission.Spec{Kind: "secret", Access: "read", Scope: " "}).Validate(); err == nil {
		t.Fatal("a valid kind and access must still require a scope")
	}
}
