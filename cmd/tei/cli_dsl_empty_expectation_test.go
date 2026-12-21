package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A TEI Markdown file whose only example table states no expected answer is
// refused by the product table parser before any check runs. The CLI must
// report that refusal (plain and explained) instead of accepting the file,
// and the explanation must still name the refusing file and keep the parsed
// forms as refused-source context.
func TestDslCommandRefusesAnExampleTableWithNoExpectedAnswer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "item-only.tei.md")
	const source = "```tei\nnamespace demo\ndata Item\n  attribute qty std.decimal\n```\n\n<!-- tei: example of demo.item -->\n| qty |\n| --- |\n| 5 |\n"
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	code, err := runDslCommand([]string{"-file", path}, &out)
	if code != 2 || err == nil || !strings.Contains(err.Error(), "states no expected answer") {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("refusal does not name the file: %v", err)
	}

	var explained bytes.Buffer
	code, err = runDslCommand([]string{"-file", path, "-explain", "-json"}, &explained)
	if code != 1 || err != nil {
		t.Fatalf("explain code=%d err=%v out=%s", code, err, explained.String())
	}
	var packet struct {
		Digest string `json:"digest"`
		Forms  []struct {
			File string `json:"file"`
			Head string `json:"head"`
		} `json:"forms"`
		Diagnostics []struct {
			File string `json:"file"`
			Code string `json:"code"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal(explained.Bytes(), &packet); err != nil {
		t.Fatalf("decode: %v out=%s", err, explained.String())
	}
	if packet.Digest != "" || len(packet.Diagnostics) != 1 || packet.Diagnostics[0].Code != "E_EXAMPLE_TABLE" || packet.Diagnostics[0].File != path {
		t.Fatalf("refusal packet = %+v", packet)
	}
	foundForm := false
	for _, form := range packet.Forms {
		if form.File == path {
			foundForm = true
		}
	}
	if !foundForm {
		t.Fatalf("parsed forms were lost from the refusal packet: %+v", packet.Forms)
	}
}
