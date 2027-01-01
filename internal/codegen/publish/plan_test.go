package publish_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/codegen/publish"
)

// hasMember reports whether one of the diff groups names the path.
func hasMember(list []string, path string) bool {
	for _, one := range list {
		if one == path {
			return true
		}
	}
	return false
}

// Plan answers what Publish would write, and writes nothing: the output
// directory does not exist afterwards.
func TestPlanReportsAPublicationWithoutWritingIt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generation")
	gen := generation(t, map[string]string{"a.go": "package main\n"}, "sales.order_line.quantity_positive")
	planned, err := publish.Plan(dir, gen)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("a plan wrote the output directory: %v", err)
	}
	if listed := publish.MemberPaths(planned.Manifest); len(listed) != 1 || listed[0] != "a.go" {
		t.Fatalf("planned members=%v", listed)
	}
	if planned.ManifestDigest == "" || planned.Manifest.Input == "" {
		t.Fatalf("the plan does not name its records: %+v", planned)
	}

	// The plan describes the same publication the write produces: the manifest
	// digest of the plan is the digest Publish reports.
	written, err := publish.Publish(dir, gen)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if written.ManifestDigest != planned.ManifestDigest {
		t.Fatalf("plan digest %q, publish digest %q", planned.ManifestDigest, written.ManifestDigest)
	}
}

// A plan against a published generation reports the same difference Publish
// would: a member this generation adds.
func TestPlanReportsTheDifferenceFromThePreviousGeneration(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generation")
	first := generation(t, map[string]string{"a.go": "package main\n"}, "sales.order_line.quantity_positive")
	if _, err := publish.Publish(dir, first); err != nil {
		t.Fatalf("first publish: %v", err)
	}
	second := generation(t, map[string]string{"a.go": "package main\n", "b.go": "package main\n"}, "sales.order_line.quantity_positive")
	planned, err := publish.Plan(dir, second)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if !hasMember(planned.Diff.Added, "b.go") {
		t.Fatalf("added=%v", planned.Diff.Added)
	}
	if len(planned.Diff.Changed) != 0 || len(planned.Diff.Removed) != 0 {
		t.Fatalf("diff=%+v", planned.Diff)
	}
}

// A plan refuses what Publish refuses: an edited published generation is not
// replaced without the caller saying so.
func TestPlanRefusesAnEditedGeneration(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generation")
	first := generation(t, map[string]string{"a.go": "package main\n"}, "sales.order_line.quantity_positive")
	if _, err := publish.Publish(dir, first); err != nil {
		t.Fatalf("publish: %v", err)
	}
	const edited = "package main\n// edited\n"
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	second := generation(t, map[string]string{"a.go": "package main\n"}, "sales.order_line.quantity_positive")
	_, err := publish.Plan(dir, second)
	if !errors.Is(err, publish.ErrEdited) {
		t.Fatalf("plan error=%v, want ErrEdited", err)
	}
	// A refusal leaves the edited file exactly as the person wrote it.
	raw, readErr := os.ReadFile(filepath.Join(dir, "a.go"))
	if readErr != nil || string(raw) != edited {
		t.Fatalf("the refused plan changed the file: %q %v", raw, readErr)
	}
	// With the caller's consent the plan reports that it would replace the
	// edited file, without doing it.
	consented := second
	consented.Replace = true
	planned, err := publish.Plan(dir, consented)
	if err != nil {
		t.Fatalf("plan with replace: %v", err)
	}
	if !planned.ReplacedEdited {
		t.Fatal("the plan did not report the edit it would replace")
	}
}

// A directory that holds no manifest is not adopted by a plan either.
func TestPlanRefusesAnUnownedDirectory(t *testing.T) {
	dir := t.TempDir()
	gen := generation(t, map[string]string{"a.go": "package main\n"}, "sales.order_line.quantity_positive")
	_, err := publish.Plan(dir, gen)
	if !errors.Is(err, publish.ErrUnowned) {
		t.Fatalf("plan error=%v, want ErrUnowned", err)
	}
}
