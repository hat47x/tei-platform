package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AEL reports warnings that do not fail the default check. TEI's health lane is
// where the count is meant to stay at zero: warnings include recorded debt and a
// tree the declaration claims but never reads (AEL_NESTED_MODULE_NOT_SCANNED).
// If the health step drops -fail-on warning, those findings become invisible
// again, so the decision is pinned here rather than left in a comment.
func TestAELHealthStepGatesWarnings(t *testing.T) {
	root := repositoryRoot(t)
	script, err := os.ReadFile(filepath.Join(root, "tools", "repository-health-check.sh"))
	if err != nil {
		t.Fatalf("read the health script: %v", err)
	}
	text := string(script)
	if !strings.Contains(text, "ael check -root . -format text -fail-on warning") {
		t.Fatal("the health step no longer runs tei ael check with -fail-on warning; warnings would pass silently")
	}
	if !strings.Contains(text, "AEL_NESTED_MODULE_NOT_SCANNED") {
		t.Fatal("the health script no longer names the claimed-but-unread warning it is gating")
	}

	// The documentation has to say the same thing, or a reader of the command
	// contract would not know that CI uses the stricter severity.
	docs, err := os.ReadFile(filepath.Join(root, "docs", "ael.md"))
	if err != nil {
		t.Fatalf("read docs/ael.md: %v", err)
	}
	if !strings.Contains(string(docs), "-fail-on warning") {
		t.Fatal("docs/ael.md does not record that the health check treats warnings as failures")
	}
}
