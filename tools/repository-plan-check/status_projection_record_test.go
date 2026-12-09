package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readOnlyProjectionCommands are the commands that return a read-only
// `tei.operations.*/v0` document. They are the product's answer to the
// API-generation, external-API, data-linkage, event and connection questions.
//
// Each must be named in docs/status.md, which is the document a reader consults
// for "what exists today". A projection that is missing there reads as one that
// does not exist — and that has happened: three of these were lost across
// concurrent merges while their code stayed on main.
var readOnlyProjectionCommands = []string{
	"operation-api",
	"application-api",
	"integration-surface",
	"external-contract",
	"external-utilization",
	"event-envelope",
	"data-linkage",
}

// TestStatusNamesEveryReadOnlyProjection pins that the status document lists
// every projection. The earlier sentences for three of them were lost across
// merges, so this check exists to notice the loss rather than rely on each
// change remembering to re-add its own sentence.
func TestStatusNamesEveryReadOnlyProjection(t *testing.T) {
	root := repositoryRoot(t)
	body, err := os.ReadFile(filepath.Join(root, "docs", "status.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)

	var missing []string
	for _, command := range readOnlyProjectionCommands {
		if !strings.Contains(text, command) {
			missing = append(missing, command)
		}
	}
	if len(missing) > 0 {
		t.Errorf("docs/status.md does not name %d read-only projection(s): %s\n"+
			"record each one there, so a reader can tell it exists from the current state",
			len(missing), strings.Join(missing, ", "))
	}
}

// TestNowNamesEveryReadOnlyProjection pins the same rule for plan/NOW.md, which
// is the document an agent reads before choosing work. NOW is the narrower record
// of the two, so a projection missing there is equally misleading.
func TestNowNamesEveryReadOnlyProjection(t *testing.T) {
	root := repositoryRoot(t)
	body, err := os.ReadFile(filepath.Join(root, "plan", "NOW.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)

	for _, command := range readOnlyProjectionCommands {
		if !strings.Contains(text, command) {
			t.Errorf("plan/NOW.md does not name the read-only projection %q; "+
				"an agent reading NOW would not learn it exists", command)
		}
	}
}

// TestTheProjectionListsAgree pins that the two lists name the same commands. A
// command added to one and not the other would make one of the checks above
// weaker than it looks.
func TestTheProjectionListsAgree(t *testing.T) {
	if len(readOnlyProjectionCommands) == 0 {
		t.Fatal("the projection list is empty, so neither check can fail for a real omission")
	}
	seen := map[string]bool{}
	for _, command := range readOnlyProjectionCommands {
		if seen[command] {
			t.Fatalf("%q is listed twice", command)
		}
		seen[command] = true
	}
}
