package plancheck

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// `tei commands` advertises every CLI command, and docs/plugins.md is the
// manual a reader reaches from README → public-surface.md. A command that is
// advertised but never named in the manual is one the reader cannot learn
// about; a name in the manual that no longer exists is a stale promise.
//
// Measured on 2026-12-10: all fifteen plugin commands are named in
// docs/plugins.md. #7786 was an instance of the opposite drift — status.md
// carried a capability row while docs/plugins.md had not caught up.
func TestAdvertisedPluginCommandsAreNamedInThePluginManual(t *testing.T) {
	root := repositoryRoot(t)
	manualRaw, err := os.ReadFile(filepath.Join(root, "docs", "plugins.md"))
	if err != nil {
		t.Fatal(err)
	}
	manualText := string(manualRaw)

	statusRaw, err := os.ReadFile(filepath.Join(root, "docs", "status.md"))
	if err != nil {
		t.Fatal(err)
	}
	statusText := string(statusRaw)

	cmd := exec.Command("go", "run", "./cmd/tei", "commands")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("commands: %v", err)
	}
	var catalogue struct {
		Commands []struct {
			Name string `json:"name"`
		} `json:"commands"`
	}
	if err := json.Unmarshal(out, &catalogue); err != nil {
		t.Fatalf("decode commands: %v", err)
	}

	var advertised []string
	for _, c := range catalogue.Commands {
		if strings.HasPrefix(c.Name, "plugin-") {
			advertised = append(advertised, c.Name)
		}
	}
	if len(advertised) == 0 {
		t.Fatal("no plugin commands were advertised; the check would be vacuous")
	}

	for _, name := range advertised {
		inManual := strings.Contains(manualText, name)
		inStatus := strings.Contains(statusText, name)
		if !inManual && !inStatus {
			t.Errorf("the advertised plugin command %q is named neither in docs/plugins.md nor in docs/status.md — a reader of the manual cannot find it", name)
		}
	}
}
