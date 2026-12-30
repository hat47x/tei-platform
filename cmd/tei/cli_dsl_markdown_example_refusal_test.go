package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Markdown Reader failures that occur after the definition regions have parsed
// must still identify their file and keep those parsed forms as refused-source
// context. They must not lower those forms into an accepted digest.
func TestDslExplainMarkdownExampleRefusalKeepsItsFileAndParsedForms(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mixed.tei.md")
	src := "```tei\nnamespace demo\ndata Item\n  attribute qty std.decimal\n```\n\n<!-- tei: example of demo.item -->\n| qty |\n| --- |\n| 5 |\n"
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := runDslCommand([]string{"-file", path, "-explain", "-json"}, &out)
	if err != nil || code != 1 {
		t.Fatalf("code=%d err=%v output=%s", code, err, out.String())
	}
	var packet struct {
		Digest string `json:"digest"`
		Forms  []struct {
			File string `json:"file"`
			Head string `json:"head"`
		} `json:"forms"`
		Rules       []any `json:"rules"`
		Diagnostics []struct {
			File string `json:"file"`
			Code string `json:"code"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal(out.Bytes(), &packet); err != nil {
		t.Fatalf("decode: %v output=%s", err, out.String())
	}
	if packet.Digest != "" || len(packet.Rules) != 0 || len(packet.Diagnostics) != 1 {
		t.Fatalf("refusal packet unexpectedly accepted meaning or is incomplete: %+v", packet)
	}
	if packet.Diagnostics[0].File != path || packet.Diagnostics[0].Code != "E_EXAMPLE_TABLE" {
		t.Fatalf("diagnostic=%+v", packet.Diagnostics[0])
	}
	foundData := false
	for _, form := range packet.Forms {
		if form.Head == "data" {
			foundData = true
			if form.File != path {
				t.Errorf("parsed form file=%q want %q", form.File, path)
			}
		}
	}
	if !foundData {
		t.Fatalf("parsed form context was lost: %+v", packet.Forms)
	}
}
