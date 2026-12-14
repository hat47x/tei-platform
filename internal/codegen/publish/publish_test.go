package publish_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
)

// The digests below are typed-in text, not values the code under test
// computed.
func digest(text string) string { return record.Fingerprint([]byte(text)) }

func inputRecord(t *testing.T, rule string) record.InputRecord {
	t.Helper()
	r := record.InputRecord{
		Schema:         record.InputRecordSchema,
		Generator:      record.GeneratorPin{ID: "goemit", Version: "1.0.0", SourceDigest: digest("goemit source")},
		Workspace:      record.WorkspacePin{Path: "tei.workspace.yaml", SHA256: digest("manifest bytes")},
		SourceRevision: digest("managed source set"),
		Rule: record.SourcePin{
			Subject:      record.SubjectPin{Kind: "semantic-validation", ID: rule},
			ArtifactPath: "semantic/sales/order-line-rules.tei.md",
			Range: record.SourceRange{
				Start: record.SourcePosition{Offset: 120, Line: 6, Column: 3},
				End:   record.SourcePosition{Offset: 160, Line: 6, Column: 43},
			},
			Role:   "definition",
			Digest: digest("rule artifact bytes"),
		},
		Target: record.TargetPin{Language: "go", Package: "main"},
	}
	accepted, err := record.NewInputRecord(r)
	if err != nil {
		t.Fatal(err)
	}
	return accepted
}

func generation(t *testing.T, files map[string]string, rule string) publish.Generation {
	t.Helper()
	contents := make([]record.FileContent, 0, len(files))
	for path, text := range files {
		contents = append(contents, record.FileContent{Path: path, Content: []byte(text)})
	}
	return publish.Generation{Files: contents, Input: inputRecord(t, rule), Writer: "goemit"}
}

// A first publish writes the generated files, the input record and the
// manifest, and the manifest names the input record beside it.
func TestPublishWritesTheGenerationAndItsRecords(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	out, err := publish.Publish(dir, generation(t, map[string]string{
		"main.go":   "package main\n\nfunc main() {}\n",
		"result.go": "package main\n\ntype Result string\n",
	}, "sales.order_line.quantity_positive"))
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if !out.Diff.Empty() || out.ReplacedEdited {
		t.Fatalf("a first publish reported a change: %+v", out)
	}
	for _, name := range []string{"main.go", "result.go", publish.ManifestName, publish.InputRecordName} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s was not written: %v", name, err)
		}
	}
	// A second reader recovers the same manifest and the same input record.
	manifest, input, exists, err := publish.ReadPrevious(dir)
	if err != nil || !exists {
		t.Fatalf("ReadPrevious: %v exists=%v", err, exists)
	}
	if err := manifest.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := input.Validate(); err != nil {
		t.Fatal(err)
	}
	want, err := input.ManifestInput()
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Input != want {
		t.Fatalf("manifest input %q, want %q", manifest.Input, want)
	}
	if got := publish.MemberPaths(manifest); len(got) != 2 || got[0] != "main.go" || got[1] != "result.go" {
		t.Fatalf("members %v", got)
	}
}

// A published program keeps its execute permission. The built application is
// run from the generation directory as published, so a host that checks file
// modes must not need a chmod before starting it.
func TestPublishWritesAnExecutableFileExecutable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	gen := publish.Generation{
		Files: []record.FileContent{
			{Path: "main.go", Content: []byte("package main\n")},
			{Path: "app", Content: []byte("a built program\n"), Executable: true},
		},
		Input:  inputRecord(t, "sales.order_line.quantity_positive"),
		Writer: "goemit",
	}
	if _, err := publish.Publish(dir, gen); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	program, err := os.Stat(filepath.Join(dir, "app"))
	if err != nil {
		t.Fatalf("the executable was not written: %v", err)
	}
	plain, err := os.Stat(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatalf("the data file was not written: %v", err)
	}
	if runtime.GOOS == "windows" {
		// Windows decides executability by the file name, so the mode bits are
		// not the property to check here.
		return
	}
	if program.Mode()&0o111 == 0 {
		t.Fatalf("the published program is not executable: mode=%v", program.Mode())
	}
	if plain.Mode().Perm()&0o111 != 0 {
		t.Fatalf("a data file was published executable: mode=%v", plain.Mode())
	}
}

func TestReadPreviousRequiresTheInputNamedByTheManifest(t *testing.T) {
	gen := generation(t, map[string]string{"main.go": "package main\n"}, "sales.order_line.quantity_positive")
	for _, tc := range []struct {
		name string
		edit func(string) error
	}{
		{"changed bytes", func(path string) error {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(path, append(raw, '\n'), 0o600)
		}},
		{"missing input", os.Remove},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "published")
			if _, err := publish.Publish(dir, gen); err != nil {
				t.Fatal(err)
			}
			if err := tc.edit(filepath.Join(dir, publish.InputRecordName)); err != nil {
				t.Fatal(err)
			}
			if _, _, _, err := publish.ReadPrevious(dir); err == nil {
				t.Fatal("readback accepted a directory without the exact input bytes")
			}
		})
	}
}

func TestReadPreviousAllowsALegacyManifestWithoutAnInputReference(t *testing.T) {
	dir := t.TempDir()
	m := record.NewManifest("", []record.FileContent{{Path: "main.go", Content: []byte("package main\n")}}, "goemit", "")
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, publish.ManifestName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	got, input, exists, err := publish.ReadPrevious(dir)
	if err != nil || !exists || got.Input != "" || input.Schema != "" {
		t.Fatalf("legacy readback: exists=%t manifest=%+v input=%+v err=%v", exists, got, input, err)
	}
}

// Republishing the same generation must succeed and report no change; a
// generation whose output changed must be reported as changed.
func TestPublishReportsTheDifference(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	first := map[string]string{
		"main.go":   "package main\n\nfunc main() {}\n",
		"result.go": "package main\n\ntype Result string\n",
	}
	if _, err := publish.Publish(dir, generation(t, first, "sales.order_line.quantity_positive")); err != nil {
		t.Fatal(err)
	}
	same, err := publish.Publish(dir, generation(t, first, "sales.order_line.quantity_positive"))
	if err != nil {
		t.Fatalf("republishing an identical generation failed: %v", err)
	}
	if !same.Diff.Empty() || same.ReplacedEdited {
		t.Fatalf("an identical republish reported a change: %+v", same)
	}

	revised := map[string]string{
		"main.go":   "package main\n\nfunc main() {}\n",
		"result.go": "package main\n\n// revised\ntype Result string\n",
	}
	changed, err := publish.Publish(dir, generation(t, revised, "sales.order_line.quantity_positive"))
	if err != nil {
		t.Fatalf("republishing a changed generation failed: %v", err)
	}
	if changed.Diff.Empty() {
		t.Fatal("a changed generation reported no difference")
	}
	want := record.Diff{Added: []string{}, Removed: []string{}, Changed: []string{"result.go"}, Kept: []string{"main.go"}}
	if !equalDiff(changed.Diff, want) {
		t.Fatalf("diff %+v, want %+v", changed.Diff, want)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "result.go")); err != nil || string(got) != revised["result.go"] {
		t.Fatalf("revised member on disk: %q, %v", got, err)
	}
}

// A generation whose files were edited after publication must not be replaced
// silently: the edit is a person's work, not a stale generator output.
func TestPublishRefusesToOverwriteAnEditedGeneration(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	if _, err := publish.Publish(dir, generation(t, map[string]string{
		"main.go": "package main\n\nfunc main() {}\n",
	}, "sales.order_line.quantity_positive")); err != nil {
		t.Fatal(err)
	}
	const edited = "package main\n\n// edited by hand\nfunc main() {}\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := publish.Publish(dir, generation(t, map[string]string{
		"main.go": "package main\n\nfunc main() {}\n",
	}, "sales.order_line.quantity_positive"))
	if err == nil || !errors.Is(err, publish.ErrEdited) {
		t.Fatalf("an edited generation was replaced: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "main.go")); err != nil || string(got) != edited {
		t.Fatalf("the refusal changed the file: %q, %v", got, err)
	}
	// With Replace the caller states it means to overwrite the edit.
	gen := generation(t, map[string]string{"main.go": "package main\n\nfunc main() {}\n"}, "sales.order_line.quantity_positive")
	gen.Replace = true
	out, err := publish.Publish(dir, gen)
	if err != nil {
		t.Fatalf("Replace did not overwrite: %v", err)
	}
	if !out.ReplacedEdited {
		t.Fatal("Replace did not report that it overwrote an edit")
	}
	if got, err := os.ReadFile(filepath.Join(dir, "main.go")); err != nil || strings.Contains(string(got), "edited by hand") {
		t.Fatalf("the edit survived Replace: %q, %v", got, err)
	}
}

// A directory that exists without a manifest is not a generation's. Publish
// must refuse it rather than adopt whatever is there.
func TestPublishRefusesAnUnownedDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "someones-files")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := publish.Publish(dir, generation(t, map[string]string{"main.go": "package main\n"}, "sales.order_line.quantity_positive"))
	if err == nil || !errors.Is(err, publish.ErrUnowned) {
		t.Fatalf("an unowned directory was written: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "notes.txt")); err != nil || string(got) != "mine\n" {
		t.Fatalf("the refusal changed the directory: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "main.go")); !os.IsNotExist(err) {
		t.Fatal("the refusal wrote a generated file")
	}
}

// The records Publish writes are the ones the generation handed it, byte for
// byte. A published input record that differs from the one the manifest names
// would make the pair unreadable later.
func TestPublishedRecordsAreTheGenerationsOwn(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	gen := generation(t, map[string]string{"main.go": "package main\n"}, "sales.order_line.quantity_positive")
	out, err := publish.Publish(dir, gen)
	if err != nil {
		t.Fatal(err)
	}
	rawInput, err := os.ReadFile(filepath.Join(dir, publish.InputRecordName))
	if err != nil {
		t.Fatal(err)
	}
	want, err := gen.Input.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if string(rawInput) != string(want) {
		t.Fatalf("published input record differs\n got %s\nwant %s", rawInput, want)
	}
	rawManifest, err := os.ReadFile(filepath.Join(dir, publish.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	var onDisk record.Manifest
	if err := json.Unmarshal(rawManifest, &onDisk); err != nil {
		t.Fatal(err)
	}
	if err := onDisk.Validate(); err != nil {
		t.Fatal(err)
	}
	if onDisk.Input != out.Manifest.Input {
		t.Fatalf("manifest input %q, outcome %q", onDisk.Input, out.Manifest.Input)
	}
}

// A generated file may not take the name of the generation's own records, and
// a path outside the output directory is not a generated file.
func TestPublishRefusesBadFileSets(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	for _, tc := range []struct {
		why   string
		files map[string]string
	}{
		{"names the manifest", map[string]string{publish.ManifestName: "x"}},
		{"names the input record", map[string]string{publish.InputRecordName: "x"}},
		{"escapes the directory", map[string]string{"../escape.go": "x"}},
		{"no files", map[string]string{}},
	} {
		t.Run(tc.why, func(t *testing.T) {
			if _, err := publish.Publish(dir, generation(t, tc.files, "sales.order_line.quantity_positive")); err == nil {
				t.Fatalf("%s was published", tc.why)
			}
		})
	}
}

// A generation that stops writing a member leaves it in place: deleting is
// destructive, so the removal is reported instead. The caller can publish into
// a new directory when it must not keep the stale member.
func TestPublishReportsARemovedMemberWithoutDeletingIt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	first := map[string]string{
		"main.go":     "package main\n",
		"old_rule.go": "package main\n",
	}
	if _, err := publish.Publish(dir, generation(t, first, "sales.order_line.quantity_positive")); err != nil {
		t.Fatal(err)
	}
	out, err := publish.Publish(dir, generation(t, map[string]string{"main.go": "package main\n"}, "sales.order_line.quantity_positive"))
	if err != nil {
		t.Fatalf("publishing without the old member failed: %v", err)
	}
	if len(out.Diff.Removed) != 1 || out.Diff.Removed[0] != "old_rule.go" {
		t.Fatalf("removed members %v", out.Diff.Removed)
	}
	if _, err := os.Stat(filepath.Join(dir, "old_rule.go")); err != nil {
		t.Fatalf("the removed member was deleted: %v", err)
	}
}

func equalDiff(got, want record.Diff) bool {
	if len(got.Added) != len(want.Added) || len(got.Removed) != len(want.Removed) ||
		len(got.Changed) != len(want.Changed) || len(got.Kept) != len(want.Kept) {
		return false
	}
	for i := range want.Added {
		if got.Added[i] != want.Added[i] {
			return false
		}
	}
	for i := range want.Removed {
		if got.Removed[i] != want.Removed[i] {
			return false
		}
	}
	for i := range want.Changed {
		if got.Changed[i] != want.Changed[i] {
			return false
		}
	}
	for i := range want.Kept {
		if got.Kept[i] != want.Kept[i] {
			return false
		}
	}
	return true
}
