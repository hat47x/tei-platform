package standardcomponent_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/standardcomponent"
)

func TestLoadComponentsFileIsStrict(t *testing.T) {
	dir := t.TempDir()
	valid := `[{"id":"tei.std.login","version":"1.0.0","plugin":"tei.auth.standard","pluginVersion":"1.0.0","kind":"login","itemGroups":[{"name":"principal","items":[{"name":"principalId","type":"std.identifier","multiplicity":"one","required":true}]}],"functions":[]}]`
	path := filepath.Join(dir, "components.json")
	if err := os.WriteFile(path, []byte(valid), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := standardcomponent.LoadComponentsFile(path)
	if err != nil {
		t.Fatalf("valid file: %v", err)
	}
	if len(got) != 1 || got[0].ID != "tei.std.login" {
		t.Fatalf("components=%+v", got)
	}

	unknown := `[{"id":"tei.std.login","version":"1.0.0","plugin":"tei.auth.standard","pluginVersion":"1.0.0","kind":"login","itemGroups":[],"functions":[],"unexpected":true}]`
	path = filepath.Join(dir, "unknown.json")
	if err := os.WriteFile(path, []byte(unknown), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := standardcomponent.LoadComponentsFile(path); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("unknown field must be refused: %v", err)
	}

	nullPath := filepath.Join(dir, "null.json")
	if err := os.WriteFile(nullPath, []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := standardcomponent.LoadComponentsFile(nullPath); err == nil {
		t.Fatal("a null component array must be refused")
	}

	trailingPath := filepath.Join(dir, "trailing.json")
	if err := os.WriteFile(trailingPath, []byte(valid+"[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := standardcomponent.LoadComponentsFile(trailingPath); err == nil {
		t.Fatal("a second JSON value after the array must be refused")
	}
}

func TestLoadBindingsFileIsStrict(t *testing.T) {
	dir := t.TempDir()
	valid := `[{"application":"case_workbench","component":"tei.std.login","version":"1.0.0","items":[{"group":"principal","item":"principalId","attribute":"auth.principal.principal_id"}]}]`
	path := filepath.Join(dir, "bindings.json")
	if err := os.WriteFile(path, []byte(valid), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := standardcomponent.LoadBindingsFile(path)
	if err != nil {
		t.Fatalf("valid file: %v", err)
	}
	if len(got) != 1 || got[0].Application != "case_workbench" {
		t.Fatalf("bindings=%+v", got)
	}

	if _, err := standardcomponent.LoadBindingsFile(filepath.Join(dir, "absent.json")); err == nil {
		t.Fatal("a missing bindings file must be an error")
	}
}
