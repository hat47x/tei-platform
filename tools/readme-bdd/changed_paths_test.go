package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
)

func TestProvenancePath(t *testing.T) {
	for _, tt := range []struct{ link, want string }{
		{"[`input` の宣言](nested/sales.tei#L5)", "examples/index/nested/sales.tei"},
		{"[expected](../../testdata/expected.json)", "testdata/expected.json"},
		{"[outside](../../../outside.tei)", ""},
		{"[absolute](/root.tei)", ""},
		{"[host](//host/file)", ""},
		{"[external](https://example.test/a)", ""},
		{"[encoded](..%2Fprivate.tei)", ""},
		{"[one](a.tei) と [two](b.tei)", ""},
	} {
		if got := provenancePath("examples/index/README.md", tt.link); got != tt.want {
			t.Errorf("link %q: got %q want %q", tt.link, got, tt.want)
		}
	}
	for _, p := range []string{"../outside", "/absolute", `C:\\absolute`, "a/../b", "a//b", ".", ""} {
		if err := validateChangedPaths([]string{p}); err == nil {
			t.Errorf("accepted %q", p)
		}
	}
}

func TestCatalogSelectsChangedReadmeWithoutExecuting(t *testing.T) {
	root := t.TempDir()
	p := writeTestReadme(t, root, "C1", mustCase(t, map[string]any{
		"format": caseFormat, "caseId": "probe", "constraint": "C1", "kind": "normal",
		"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"not the actual version"}},
	}))
	changed := filepath.Base(p)
	var out bytes.Buffer
	if err := writeCatalog(&out, root, []string{p}, 60, nil, []string{changed, "untracked.tei", changed}); err != nil {
		t.Fatal(err)
	}
	var got struct{ Selection pathSelection }
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := pathSelection{"explicit-path-matches-only", []pathCandidate{{changed, "probe", changed, "readme"}}, []string{"untracked.tei"}}
	if !reflect.DeepEqual(got.Selection, want) {
		t.Fatalf("selection=%+v want %+v", got.Selection, want)
	}
}
