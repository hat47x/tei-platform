package architecturecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A `-run '…'` written inside a comment is prose. The catalog, reachability and
// duplicate checks now ignore comments, but a guard that still reads `-run` text
// directly can pick up such a commented argument and treat it as a selection.
// Recording none keeps every guard honest without teaching each one to strip
// comments.
func TestNoWorkflowCommentStatesARunArgument(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		for i, line := range strings.Split(string(body), "\n") {
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(trimmed, "#") {
				continue
			}
			if !strings.Contains(trimmed, "-run '") {
				continue
			}
			// Generated markers name the region's expression but are the one
			// comment the scanners are meant to read; they use double quotes.
			if strings.HasPrefix(trimmed, "# BEGIN generated: ci-selection") ||
				strings.HasPrefix(trimmed, "# END generated: ci-selection") ||
				strings.HasPrefix(trimmed, "# BEGIN generated: ci-selection required") {
				continue
			}
			t.Errorf("%s:%d states a -run argument inside a comment; scanners read comments in some checks, so keep commented-out selectors out of the workflow: %s",
				filepath.Base(path), i+1, trimmed)
		}
	}
}
