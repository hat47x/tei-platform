package publish_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/publish"
)

// writeHostFile writes one file of a Host directory that the generation does
// not manage.
func writeHostFile(t *testing.T, root, path, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Placement writes its members beside the Host's own files and leaves those
// files alone. The manifest claims only what the generation wrote.
func TestPlaceWritesMembersBesideHostFiles(t *testing.T) {
	host := t.TempDir()
	writeHostFile(t, host, "README.md", "the Host's own readme\n")
	writeHostFile(t, host, "internal/handwritten/handler.go", "package handwritten\n")
	gen := generation(t, map[string]string{
		"generated/app.go":    "package generated\n",
		"generated/result.go": "package generated\n\ntype Result string\n",
	}, "sales.order_line.quantity_positive")

	outcome, err := publish.Place(host, gen)
	if err != nil {
		t.Fatalf("place: %v", err)
	}
	if !outcome.HostAware {
		t.Fatal("the placement does not report the Host directory")
	}
	if _, err := os.Stat(filepath.Join(host, "generated", "app.go")); err != nil {
		t.Fatalf("the placement wrote no member: %v", err)
	}
	// The Host's own files are exactly as the Host wrote them.
	readme, err := os.ReadFile(filepath.Join(host, "README.md"))
	if err != nil || string(readme) != "the Host's own readme\n" {
		t.Fatalf("the placement changed the Host's readme: %q %v", readme, err)
	}
	handler, err := os.ReadFile(filepath.Join(host, "internal", "handwritten", "handler.go"))
	if err != nil || string(handler) != "package handwritten\n" {
		t.Fatalf("the placement changed a handwritten file: %q %v", handler, err)
	}
	// The manifest claims only the members this generation wrote.
	previous, _, exists, err := publish.ReadPrevious(host)
	if err != nil || !exists {
		t.Fatalf("the placement wrote no manifest: %v %v", exists, err)
	}
	for _, member := range previous.Files {
		switch member.Path {
		case "generated/app.go", "generated/result.go":
		default:
			t.Fatalf("the manifest claims a file the generation did not write: %s", member.Path)
		}
	}
}

// A member path the Host already holds outside a generation is refused before
// anything is written: no generated file and no record appears.
func TestPlaceRefusesAMemberPathTheHostOwns(t *testing.T) {
	host := t.TempDir()
	writeHostFile(t, host, "generated/app.go", "package handwritten\n")
	gen := generation(t, map[string]string{
		"generated/app.go":    "package generated\n",
		"generated/result.go": "package generated\n",
	}, "sales.order_line.quantity_positive")

	_, err := publish.Place(host, gen)
	if !errors.Is(err, publish.ErrConflict) {
		t.Fatalf("place error=%v, want ErrConflict", err)
	}
	if body, readErr := os.ReadFile(filepath.Join(host, "generated", "app.go")); readErr != nil || string(body) != "package handwritten\n" {
		t.Fatalf("the refused placement changed the Host's file: %q %v", body, readErr)
	}
	for _, name := range []string{publish.ManifestName, publish.InputRecordName, "generated/result.go"} {
		if _, statErr := os.Stat(filepath.Join(host, filepath.FromSlash(name))); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("the refused placement wrote %s", name)
		}
	}
}

// A previous placement's members are replaceable; the Host's other files are
// still left alone, and the diff names the change.
func TestPlaceReplacesItsOwnMembersOnASecondPlacement(t *testing.T) {
	host := t.TempDir()
	writeHostFile(t, host, "README.md", "host\n")
	first := generation(t, map[string]string{
		"generated/app.go": "package generated\n",
	}, "sales.order_line.quantity_positive")
	if _, err := publish.Place(host, first); err != nil {
		t.Fatalf("first place: %v", err)
	}
	second := generation(t, map[string]string{
		"generated/app.go":    "package generated\n// v2\n",
		"generated/result.go": "package generated\n",
	}, "sales.order_line.quantity_positive")
	outcome, err := publish.Place(host, second)
	if err != nil {
		t.Fatalf("second place: %v", err)
	}
	if !outcome.Previous {
		t.Fatal("the second placement does not report the previous generation")
	}
	if !hasMember(outcome.Diff.Added, "generated/result.go") || !hasMember(outcome.Diff.Changed, "generated/app.go") {
		t.Fatalf("diff=%+v", outcome.Diff)
	}
	if body, _ := os.ReadFile(filepath.Join(host, "README.md")); string(body) != "host\n" {
		t.Fatalf("the second placement changed the Host's readme: %q", body)
	}
}

// An edited member of a previous placement is refused without Replace, and
// replaced with it.
func TestPlaceRefusesAnEditedMemberUnlessReplaced(t *testing.T) {
	host := t.TempDir()
	gen := generation(t, map[string]string{"generated/app.go": "package generated\n"}, "sales.order_line.quantity_positive")
	if _, err := publish.Place(host, gen); err != nil {
		t.Fatalf("place: %v", err)
	}
	const edited = "package generated\n// a person edited this\n"
	if err := os.WriteFile(filepath.Join(host, "generated", "app.go"), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := publish.Place(host, gen); !errors.Is(err, publish.ErrEdited) {
		t.Fatalf("place error=%v, want ErrEdited", err)
	}
	gen.Replace = true
	if _, err := publish.Place(host, gen); err != nil {
		t.Fatalf("place with replace: %v", err)
	}
}

// A plan of a placement writes nothing and reports the same refusal a Place
// would make.
func TestPlanPlaceWritesNothingAndReportsAConflict(t *testing.T) {
	host := t.TempDir()
	writeHostFile(t, host, "generated/app.go", "package handwritten\n")
	gen := generation(t, map[string]string{"generated/app.go": "package generated\n"}, "sales.order_line.quantity_positive")
	_, err := publish.PlanPlace(host, gen)
	if !errors.Is(err, publish.ErrConflict) {
		t.Fatalf("plan place error=%v, want ErrConflict", err)
	}
	if _, statErr := os.Stat(filepath.Join(host, publish.ManifestName)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the plan placed a manifest: %v", statErr)
	}

	// The same Host with the conflicting file out of the way plans clean.
	clean := t.TempDir()
	writeHostFile(t, clean, "README.md", "host\n")
	planned, err := publish.PlanPlace(clean, gen)
	if err != nil {
		t.Fatalf("plan place: %v", err)
	}
	if !planned.HostAware {
		t.Fatal("the placement plan does not report the Host directory")
	}
	if _, statErr := os.Stat(filepath.Join(clean, "generated", "app.go")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the plan wrote a member: %v", statErr)
	}
}

// The members a placement would write are the members the manifest names, so a
// caller can read the plan and the placement as the same set.
func TestPlanPlaceNamesTheMembersPlaceWrites(t *testing.T) {
	host := t.TempDir()
	writeHostFile(t, host, "README.md", "host\n")
	gen := generation(t, map[string]string{
		"generated/app.go":    "package generated\n",
		"generated/result.go": "package generated\n",
	}, "sales.order_line.quantity_positive")
	planned, err := publish.PlanPlace(host, gen)
	if err != nil {
		t.Fatalf("plan place: %v", err)
	}
	placed, err := publish.Place(host, gen)
	if err != nil {
		t.Fatalf("place: %v", err)
	}
	if planned.ManifestDigest != placed.ManifestDigest {
		t.Fatalf("plan digest %q, place digest %q", planned.ManifestDigest, placed.ManifestDigest)
	}
	for i, member := range planned.Manifest.Files {
		if placed.Manifest.Files[i].Path != member.Path || placed.Manifest.Files[i].SHA256 != member.SHA256 {
			t.Fatalf("plan member %+v, place member %+v", member, placed.Manifest.Files[i])
		}
	}

}

// A Host directory that already holds one of the two records a placement writes
// beside its members is not a directory the placement adopts: the record paths
// are checked like the members, and nothing is written.
func TestPlaceRefusesAHostRecordPath(t *testing.T) {
	host := t.TempDir()
	writeHostFile(t, host, publish.InputRecordName, "the Host's own record\n")
	gen := generation(t, map[string]string{"generated/app.go": "package generated\n"}, "sales.order_line.quantity_positive")

	_, err := publish.Place(host, gen)
	if !errors.Is(err, publish.ErrConflict) {
		t.Fatalf("place error=%v, want ErrConflict", err)
	}
	if !strings.Contains(err.Error(), publish.InputRecordName) {
		t.Fatalf("the refusal does not name the Host record: %v", err)
	}
	if body, readErr := os.ReadFile(filepath.Join(host, publish.InputRecordName)); readErr != nil || string(body) != "the Host's own record\n" {
		t.Fatalf("the refused placement changed the Host's record: %q %v", body, readErr)
	}
	if _, statErr := os.Stat(filepath.Join(host, "generated", "app.go")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the refused placement wrote a member: %v", statErr)
	}
	// A plan of the same placement reports the same refusal and writes nothing.
	planned, planErr := publish.PlanPlace(host, gen)
	if !errors.Is(planErr, publish.ErrConflict) {
		t.Fatalf("plan place error=%v, want ErrConflict", planErr)
	}
	if planned.ManifestDigest != "" {
		t.Fatalf("a refused plan reported a publication: %+v", planned)
	}
	if body, _ := os.ReadFile(filepath.Join(host, publish.InputRecordName)); string(body) != "the Host's own record\n" {
		t.Fatalf("the refused plan changed the Host's record: %q", body)
	}
}

// makeSymlink creates a symbolic link, or skips the test where the platform
// does not allow one.
func makeSymlink(t *testing.T, link, target string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("this platform cannot create a symbolic link: %v", err)
	}
}

// A parent directory that is a symbolic link would send the write outside the
// Host. The placement refuses it before anything is written.
func TestPlaceRefusesASymlinkedParent(t *testing.T) {
	host := t.TempDir()
	outside := t.TempDir()
	makeSymlink(t, filepath.Join(host, "generated"), outside)
	gen := generation(t, map[string]string{"generated/app.go": "package generated\n"}, "sales.order_line.quantity_positive")
	_, err := publish.Place(host, gen)
	if !errors.Is(err, publish.ErrConflict) {
		t.Fatalf("place error=%v, want ErrConflict", err)
	}
	if _, statErr := os.Stat(filepath.Join(outside, "app.go")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the placement wrote through a parent link: %v", statErr)
	}
}

// A member path that is a symbolic link to a file the Host owns is refused:
// writing it would replace the link and change a file the generation does not
// own.
func TestPlaceRefusesASymlinkedMember(t *testing.T) {
	host := t.TempDir()
	outside := t.TempDir()
	writeHostFile(t, outside, "owned.go", "package handwritten\n")
	if err := os.MkdirAll(filepath.Join(host, "generated"), 0o755); err != nil {
		t.Fatal(err)
	}
	makeSymlink(t, filepath.Join(host, "generated", "app.go"), filepath.Join(outside, "owned.go"))
	gen := generation(t, map[string]string{"generated/app.go": "package generated\n"}, "sales.order_line.quantity_positive")
	_, err := publish.Place(host, gen)
	if !errors.Is(err, publish.ErrConflict) {
		t.Fatalf("place error=%v, want ErrConflict", err)
	}
	if body, readErr := os.ReadFile(filepath.Join(outside, "owned.go")); readErr != nil || string(body) != "package handwritten\n" {
		t.Fatalf("the refused placement changed the linked file: %q %v", body, readErr)
	}
}

// The destination itself being a symbolic link is refused: the caller names a
// Host directory, not a link to one.
func TestPlaceRefusesASymlinkedHostDirectory(t *testing.T) {
	parent := t.TempDir()
	realHost := filepath.Join(parent, "real")
	if err := os.MkdirAll(realHost, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(parent, "linked")
	makeSymlink(t, link, realHost)
	gen := generation(t, map[string]string{"app.go": "package generated\n"}, "sales.order_line.quantity_positive")
	_, err := publish.Place(link, gen)
	if !errors.Is(err, publish.ErrConflict) {
		t.Fatalf("place error=%v, want ErrConflict", err)
	}
	if _, statErr := os.Stat(filepath.Join(realHost, "app.go")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the placement wrote through a destination link: %v", statErr)
	}
}

// Publish keeps its existing behaviour: a caller may name an output directory
// through a symbolic link. The physical checks belong to a placement, which
// writes into a Host's own directory.
func TestPublishStillAcceptsASymlinkedOutputDirectory(t *testing.T) {
	parent := t.TempDir()
	real := filepath.Join(parent, "real")
	link := filepath.Join(parent, "linked")
	gen := generation(t, map[string]string{"app.go": "package generated\n"}, "sales.order_line.quantity_positive")
	// A first publish through the real path creates the generation; a
	// directory without a manifest is refused whether or not its path is a
	// link, so the linked form is exercised on a generation this publish may
	// replace.
	if _, err := publish.Publish(real, gen); err != nil {
		t.Fatalf("first publish: %v", err)
	}
	makeSymlink(t, link, real)
	outcome, err := publish.Publish(link, gen)
	if err != nil {
		t.Fatalf("publish through a symbolic output directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(real, "app.go")); err != nil {
		t.Fatalf("the publish wrote no member through the link: %v", err)
	}
	if _, err := os.Stat(filepath.Join(real, publish.ManifestName)); err != nil {
		t.Fatalf("the publish wrote no manifest through the link: %v", err)
	}
	if outcome.ManifestDigest == "" {
		t.Fatal("the publish reported no manifest digest")
	}
}
