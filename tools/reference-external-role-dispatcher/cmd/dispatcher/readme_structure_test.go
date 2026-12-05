package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The README's 構成 block must name every non-test source file under internal/.
//
// It listed five of nine: step.go (the Step Code adapter), fallback.go (which model
// carries a task when the preferred one cannot start), unavailable.go (the
// unavailable-versus-failed line escalation depends on) and util.go were missing.
// A structure list that hides the worker, the fallback and the distinction the
// escalation rests on misleads exactly the reader it is written for, so the list is
// checked rather than trusted.
func TestReadmeStructureNamesEverySourceFile(t *testing.T) {
	readme := filepath.Join("..", "..", "README.md")
	body, err := os.ReadFile(readme)
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	text := string(body)

	// Find the ```text block that holds the tree.
	start := strings.Index(text, "## 構成")
	if start < 0 {
		t.Fatal("README has no 構成 section")
	}
	open := strings.Index(text[start:], "```text")
	if open < 0 {
		t.Fatal("構成 section has no ```text block")
	}
	open += start
	closeRel := strings.Index(text[open+len("```text"):], "```")
	if closeRel < 0 {
		t.Fatal("構成 text block is not closed")
	}
	block := text[open+len("```text") : open+len("```text")+closeRel]

	// Only the internal/ tree is compared here: cmd/ and config.example.json are
	// small and named already.
	internalEnd := strings.Index(block, "cmd/dispatcher/")
	if internalEnd < 0 {
		t.Fatal("構成 block does not separate internal/ from cmd/")
	}
	internalPart := block[:internalEnd]

	entries, err := os.ReadDir(filepath.Join("..", "..", "internal"))
	if err != nil {
		t.Fatalf("read internal/: %v", err)
	}
	listed := regexp.MustCompile(`(\w+\.go)`).FindAllString(internalPart, -1)

	var missing []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		found := false
		for _, l := range listed {
			if l == name {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("README 構成 lists no entry for: %s -- either add the file with one line "+
			"describing what it does, or delete it", strings.Join(missing, ", "))
	}

	// Every file the list names must exist, so a rename cannot leave a ghost.
	for _, l := range listed {
		// The block names the test group as a glob ("*_test.go"), so the regex
		// yields "_test.go": that is a group label, not a file.
		if l == "_test.go" {
			continue
		}
		if _, err := os.Stat(filepath.Join("..", "..", "internal", l)); err != nil {
			t.Errorf("README 構成 names %s, which does not exist", l)
		}
	}
}
