// This file keeps every advertised CLI command named in docs/status.md.
//
// docs/status.md is the repository's statement of what the product actually
// implements. `cliCommandDecl` is the single declaration of the commands the
// CLI advertises (the catalogue is derived from it). When the two drift, a
// command exists and is discoverable through `tei commands`, yet the document a
// reader is told to consult for implementation status never mentions it.
//
// The drift is real and repeated: a declaration count of 53 commands against
// status.md found 17 commands the document did not name. They were closed over
// five changes (plugin inventory, the model read surface, the knowledge review
// round trip, and the rule/document/OKF reads), and this check is what keeps
// the next one from surviving. Each of those commands was documented somewhere
// in the repository; what was missing was the implementation-status row.
//
// The check reads two things and compares them: the `Name:` literals in
// cmd/tei/cli_command_decl.go, and the text of docs/status.md. A name counts as
// covered when status.md contains it as text. The check does not judge whether
// the row that names it says the right thing — only that a row exists — because
// wording is reviewed by people, while a missing row is invisible.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// cliDeclaredCommandRe finds the command names in the declaration file.
// The declaration writes them as `Name:` followed by a quoted literal.
var cliDeclaredCommandRe = regexp.MustCompile(`Name:\s*"([^"]+)"`)

// statusCoverageProblems reports command names that docs/status.md never names.
func statusCoverageProblems(root string) ([]string, error) {
	declPath := filepath.Join(root, "cmd", "tei", "cli_command_decl.go")
	declBytes, err := os.ReadFile(declPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declPath, err)
	}
	statusPath := filepath.Join(root, "docs", "status.md")
	statusBytes, err := os.ReadFile(statusPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", statusPath, err)
	}
	return uncoveredCommandNames(string(declBytes), string(statusBytes)), nil
}

// uncoveredCommandNames is the comparison without file access, so the negative
// test can exercise it on a synthetic pair.
func uncoveredCommandNames(declText, statusText string) []string {
	seen := map[string]bool{}
	var names []string
	for _, m := range cliDeclaredCommandRe.FindAllStringSubmatch(declText, -1) {
		name := m[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	sort.Strings(names)

	var missing []string
	for _, name := range names {
		if !strings.Contains(statusText, name) {
			missing = append(missing, name)
		}
	}
	return missing
}

// TestEveryAdvertisedCommandAppearsInStatus pins the rule.
func TestEveryAdvertisedCommandAppearsInStatus(t *testing.T) {
	missing, err := statusCoverageProblems(repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) > 0 {
		t.Errorf("docs/status.md が広告している CLI コマンドを名指していません:\n%s\n"+
			"status の該当行へ追記するか、コマンドを広告しないようにしてください。",
			strings.Join(missing, "\n"))
	}
}

// The check has to fail when a command is not named, otherwise it cannot keep
// the rule true. This uses a synthetic pair rather than editing the real
// declaration or status document.
func TestStatusCoverageCheckDetectsAnUnnamedCommand(t *testing.T) {
	decl := "var x = cliCommandDecl{\n\t\tName:          \"covered\",\n\t}\n" +
		"var y = cliCommandDecl{\n\t\tName:          \"not-mentioned\",\n\t}\n"
	status := "| 行 | `covered` は動く |\n"

	missing := uncoveredCommandNames(decl, status)
	if len(missing) != 1 || missing[0] != "not-mentioned" {
		t.Fatalf("uncoveredCommandNames=%v, want [not-mentioned]", missing)
	}
}

// A name mentioned only as a substring of another row still counts: status.md
// legitimately writes `tei model catalog` and `plugin-inventory` in prose, so
// the rule is "status names the command", not "a dedicated row exists".
func TestStatusCoverageCountsNamesInsideProse(t *testing.T) {
	decl := "Name:          \"model catalog\"\n"
	status := "`tei model catalog -workspace <dir>` が要素を一覧する。\n"

	if missing := uncoveredCommandNames(decl, status); len(missing) != 0 {
		t.Fatalf("uncoveredCommandNames=%v, want none", missing)
	}
}
