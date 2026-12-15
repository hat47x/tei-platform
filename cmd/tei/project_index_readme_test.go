package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const indexBlockStart = "<!-- project-index:start -->"
const indexBlockEnd = "<!-- project-index:end -->"

// readIndexBlock returns the text between the two markers, markers included.
// It reports false when the document has no block, which is a legitimate
// choice: a README that does not want a reading order does not get one.
func readIndexBlock(document string) (string, bool) {
	start := strings.Index(document, indexBlockStart)
	if start < 0 {
		return "", false
	}
	end := strings.Index(document[start:], indexBlockEnd)
	if end < 0 {
		return "", false
	}
	return document[start : start+end+len(indexBlockEnd)], true
}

// TestEveryIndexBlockInTheExamplesIsTheCurrentProjection binds the reading
// order a README shows to the projection that produced it. Without this the
// block is a hand-maintained copy of the index and drifts as soon as a file
// moves: the reader would trust a stale order that the projection contradicts.
// The block is opt-in per README, so an example without one is not a failure.
func TestEveryIndexBlockInTheExamplesIsTheCurrentProjection(t *testing.T) {
	examples := filepath.Join(testRepositoryRoot(t), "examples")
	var workspaces []string
	err := filepath.WalkDir(examples, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || entry.Name() != "tei.workspace.yaml" {
			return nil
		}
		workspaces = append(workspaces, filepath.Dir(path))
		return nil
	})
	if err != nil {
		t.Fatalf("walk examples: %v", err)
	}
	checked := 0
	for _, dir := range workspaces {
		readme := filepath.Join(dir, "README.md")
		document, err := os.ReadFile(readme)
		if err != nil {
			continue
		}
		block, ok := readIndexBlock(string(document))
		if !ok {
			continue
		}
		checked++
		var out bytes.Buffer
		code, cmdErr := projectIndexCommand(&out, dir, "", "markdown", "", 0)
		if cmdErr != nil || code != 0 {
			t.Fatalf("%s: code=%d err=%v body=%s", readme, code, cmdErr, out.String())
		}
		generated := strings.TrimSpace(out.String())
		if block != generated {
			t.Fatalf("%s has a stale index block:\n--- README ---\n%s\n--- projection ---\n%s",
				readme, block, generated)
		}
	}
	if checked == 0 {
		t.Fatal("no example README carries an index block; the binding check tested nothing")
	}
	t.Logf("verified %d example README index blocks against the projection", checked)
}

// TestTheDocumentedIndexBlockIsTheNestedExampleProjection keeps the manual's
// example honest. The manual shows a block readers copy, so it must be the
// current projection of a real example, not a hand-written copy that drifts
// the moment the example changes.
func TestTheDocumentedIndexBlockIsTheNestedExampleProjection(t *testing.T) {
	manual := filepath.Join(testRepositoryRoot(t), "docs", "project-index.md")
	document, err := os.ReadFile(manual)
	if err != nil {
		t.Fatalf("read the manual: %v", err)
	}
	block, ok := readIndexBlock(string(document))
	if !ok {
		t.Fatalf("%s no longer shows an index block; the example was removed without a replacement", manual)
	}
	dir := filepath.Join(testRepositoryRoot(t), "examples", "project-index", "nested")
	var out bytes.Buffer
	code, cmdErr := projectIndexCommand(&out, dir, "", "markdown", "", 0)
	if cmdErr != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, cmdErr, out.String())
	}
	generated := strings.TrimSpace(out.String())
	if block != generated {
		t.Fatalf("%s shows a stale index block:\n--- manual ---\n%s\n--- projection ---\n%s",
			manual, block, generated)
	}
}

// TestIndexBlockBindingReportsADrift pins that the comparison above is exact
// enough to catch the drift it exists for: a moved file, an added feature, or
// hand-edited prose inside the block.
func TestIndexBlockBindingReportsADrift(t *testing.T) {
	generated := indexBlockStart + "\n- [a](semantic/a/index.tei.md)\n" + indexBlockEnd
	cases := map[string]string{
		"stale entry": strings.Replace(generated, "semantic/a/index.tei.md", "semantic/b/index.tei.md", 1),
		"added line":  strings.Replace(generated, indexBlockEnd, "  - 最初に読む: x\n"+indexBlockEnd, 1),
		"prose edit":  strings.Replace(generated, "[a]", "[A]", 1),
	}
	for name, document := range cases {
		block, ok := readIndexBlock(document)
		if !ok {
			t.Fatalf("%s: block was not found", name)
		}
		if block == generated {
			t.Fatalf("%s: the drift was not detected", name)
		}
	}
	if block, ok := readIndexBlock("no markers here"); ok {
		t.Fatalf("a document without markers reported a block: %q", block)
	}
}
