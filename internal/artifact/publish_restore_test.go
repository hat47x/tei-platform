package artifact

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tei/internal/sourceindex"
)

func dirBytes(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() {
			files[entry.Name()+"/"] = ""
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name()] = string(raw)
	}
	return files
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// publishedSet is what one publication leaves: the files, a manifest that
// verifies, and evidence listing the files with their digests.
func publishedSet(t *testing.T, revision string, files map[string]string) map[string]string {
	t.Helper()
	item, err := New(KindTableDefinition, Rule{ID: "r", Version: "1", Fingerprint: "f"}, "g", revision, "table t\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := NewManifest(revision, []Artifact{item})
	if err != nil {
		t.Fatal(err)
	}
	output := OutputEvidence{}
	set := map[string]string{}
	for name, body := range files {
		set[name] = body
		output.Files = append(output.Files, OutputFile{Path: name, Digest: sourceindex.Fingerprint([]byte(body))})
	}
	encode := func(v any) string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	set["manifest.json"] = encode(map[string]any{"manifest": manifest})
	set["evidence.json"] = encode(EvidenceBundle{SchemaVersion: EvidenceSchemaVersion, Output: &output})
	return set
}

func with(files map[string]string, extra ...string) map[string]string {
	out := map[string]string{}
	for k, v := range files {
		out[k] = v
	}
	for i := 0; i < len(extra); i += 2 {
		out[extra[i]] = extra[i+1]
	}
	return out
}

// #2604: whichever move of the switch fails, the previous set and a file the
// publisher did not write stay byte for byte, and no temporary directory stays.
func TestPublishStageRestoresThePreviousSetWhenAMoveFails(t *testing.T) {
	defer func() { renameFile = os.Rename }()
	previous := with(publishedSet(t, "R1", map[string]string{"a.md": "R1", "b.md": "R1"}), "notes.txt", "mine")
	next := publishedSet(t, "R2", map[string]string{"a.md": "R2"})

	// 4 files move aside (notes.txt is not the publisher's), then 3 move in.
	for failAt := 1; failAt <= 7; failAt++ {
		outDir, stage := t.TempDir(), t.TempDir()
		writeFiles(t, outDir, previous)
		writeFiles(t, stage, next)

		calls := 0
		injected := errors.New("injected")
		renameFile = func(from, to string) error {
			if calls++; calls == failAt {
				return injected
			}
			return os.Rename(from, to)
		}
		if err := PublishStage(stage, outDir); !errors.Is(err, injected) {
			t.Fatalf("move %d: expected the injected failure, got %v", failAt, err)
		}
		if got := dirBytes(t, outDir); !reflect.DeepEqual(got, previous) {
			t.Fatalf("move %d: the previous set changed: %v", failAt, got)
		}
	}
}

// #2604: only what a publication wrote and nobody changed is replaced or removed.
func TestPublishStageKeepsFilesItDoesNotOwn(t *testing.T) {
	r1 := publishedSet(t, "R1", map[string]string{"a.md": "R1", "b.md": "R1"})
	r2 := publishedSet(t, "R2", map[string]string{"a.md": "R2"})
	legacy := with(r1, "evidence.json", `{"schemaVersion":"`+EvidenceSchemaVersion+`","output":{"files":null}}`)
	for _, c := range []struct {
		name    string
		outDir  map[string]string
		refused bool
		want    map[string]string // after success
	}{
		{"own set is updated, stale own file removed, other file kept", with(r1, "notes.txt", "mine"), false, with(r2, "notes.txt", "mine")},
		{"edited stale file is kept", with(r1, "b.md", "edited"), false, with(r2, "b.md", "edited")},
		{"same name, no previous publication", map[string]string{"a.md": "mine"}, true, nil},
		{"same name, not listed", with(publishedSet(t, "R1", map[string]string{"b.md": "R1"}), "a.md", "mine"), true, nil},
		{"same name, listed but edited", with(r1, "a.md", "edited"), true, nil},
		{"same name, publication without a file list", legacy, true, nil},
		{"same bytes, publication without a file list", with(legacy, "a.md", "R2"), true, nil},
		{"same bytes, no previous publication", map[string]string{"a.md": "R2"}, true, nil},
		{"manifest of someone else", map[string]string{"manifest.json": `{"name":"app"}`}, true, nil},
		{"evidence of someone else", map[string]string{"evidence.json": `{}`}, true, nil},
	} {
		outDir, stage := t.TempDir(), t.TempDir()
		writeFiles(t, outDir, c.outDir)
		writeFiles(t, stage, r2)
		err := PublishStage(stage, outDir)
		want := c.want
		if c.refused {
			want = c.outDir
		}
		if (err != nil) != c.refused {
			t.Errorf("%s: refused=%t, got %v", c.name, c.refused, err)
		}
		if got := dirBytes(t, outDir); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v", c.name, got)
		}
	}

	// A directory where a file is to go is not the publisher's to delete.
	outDir, stage := t.TempDir(), t.TempDir()
	writeFiles(t, stage, r2)
	if err := os.Mkdir(filepath.Join(outDir, "a.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := PublishStage(stage, outDir); err == nil {
		t.Fatal("expected the directory to refuse the publication")
	}
	if got := dirBytes(t, outDir); !reflect.DeepEqual(got, map[string]string{"a.md/": ""}) {
		t.Fatalf("after refusal: %v", got)
	}
}
