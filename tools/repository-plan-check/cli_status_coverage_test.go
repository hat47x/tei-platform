// This file keeps every advertised CLI command named in docs/status.md.
//
// docs/status.md is the repository's statement of what the product actually
// implements. `commandCatalog` is the single list of the commands the CLI
// advertises, and `tei commands` prints it. When the two drift, a command
// exists and is discoverable, yet the document a reader is told to consult for
// implementation status never mentions it.
//
// The drift is real and repeated: 53 declared commands against status.md found
// 17 the document did not name. They were closed over five changes (plugin
// inventory, the model read surface, the knowledge review round trip, and the
// rule/document/OKF reads). Two days later the check caught a fresh one:
// `plugin-plan-recheck` was advertised and status.md did not name it, which took
// main's repository-health red until another change named it.
//
// The catalogue has two sources, and the check reads both:
//
//   - a `XxxCommandDecl.record()` call per migrated command, whose `Name:` lives
//     in cmd/tei/cli_command_decl.go;
//   - a literal `cliCommandRecord{Name: "..."}` per command not yet migrated, in
//     cmd/tei/cli_contract.go.
//
// Reading only the declaration file covers 54 of the 59 catalogue commands and
// would leave a new literal record unchecked; the measurement that found the
// five literal names is why the second source is here.
//
// A name counts as covered when status.md contains it as text. The check does
// not judge whether the row that names it says the right thing — only that a
// row exists — because wording is reviewed by people, while a missing row is
// invisible.
//
// Scope, measured on 2026-12-16: this check covers the catalogue (59 names), not
// the whole CLI surface. `acceptedCommands` in cmd/tei/cli_commands.go plus
// `helperDispatchedCommands` is what the usage line and the unknown-command
// rejection read; measured together they hold 126 names. The 73 dispatched-but-
// not-catalogued names are real command words (`deployment-*`, `migration-*`,
// `grants`, `workbench-model`, `issue-grant`, `relation-query`, ...); 27 of them
// are not named in status.md either. *
// The catalogue also holds six display names (`model catalog`, `model overview`,
// `model locate`, `model search`, `model document-draft`,
// `model document-reconcile`) that a caller reaches as `tei model <name>`, not as
// one argv token; the CLI dispatches them through `command == "model <name>"` in
// cli_commands.go, so `tei model overview -workspace <dir>` answers (measured
// exit 0 with the projection receipt). They must not be added to
// acceptedCommands: doing so advertises an argv the dispatcher refuses.
// * Extending this check to the 73 would demand rows for command words that
// status.md is not; so the check deliberately stops at the catalogue and the
// difference is recorded in TEI_REPO_HYGIENE rather than silently assumed to be
// empty.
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
var cliDeclaredCommandRe = regexp.MustCompile(`Name:\s*"([^"]+)"`)

// cliLegacyCommandRe finds the command names the catalogue still writes as a
// literal record: either `cliCommandRecord{Name: "x"` or the one-line
// `{Name: "x"` entry used inside the catalogue slice.
var cliLegacyCommandRe = regexp.MustCompile(`cliCommandRecord\{Name:\s*"([^"]+)"|\{Name:\s*"([^"]+)"`)

// statusCoverageProblems reports command names that docs/status.md never names.
func statusCoverageProblems(root string) ([]string, error) {
	declPath := filepath.Join(root, "cmd", "tei", "cli_command_decl.go")
	declBytes, err := os.ReadFile(declPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declPath, err)
	}
	contractPath := filepath.Join(root, "cmd", "tei", "cli_contract.go")
	contractBytes, err := os.ReadFile(contractPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", contractPath, err)
	}
	statusPath := filepath.Join(root, "docs", "status.md")
	statusBytes, err := os.ReadFile(statusPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", statusPath, err)
	}
	return uncoveredCommandNames(
		commandNamesFrom(string(declBytes), string(contractBytes)),
		string(statusBytes)), nil
}

// commandNamesFrom unions the two catalogue sources.
func commandNamesFrom(declText, contractText string) []string {
	seen := map[string]bool{}
	var names []string
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		names = append(names, name)
	}
	for _, m := range cliDeclaredCommandRe.FindAllStringSubmatch(declText, -1) {
		add(m[1])
	}
	for _, m := range cliLegacyCommandRe.FindAllStringSubmatch(contractText, -1) {
		name := m[1]
		if name == "" {
			name = m[2]
		}
		add(name)
	}
	sort.Strings(names)
	return names
}

// uncoveredCommandNames is the comparison without file access, so the negative
// tests can exercise it on synthetic inputs.
func uncoveredCommandNames(names []string, statusText string) []string {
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
// the rule true. This uses synthetic inputs rather than editing the real
// catalogue or status document.
func TestStatusCoverageCheckDetectsAnUnnamedCommand(t *testing.T) {
	decl := "var x = cliCommandDecl{\n\t\tName:          \"covered\",\n\t}\n" +
		"var y = cliCommandDecl{\n\t\tName:          \"not-mentioned\",\n\t}\n"
	contract := ""
	status := "| 行 | `covered` は動く |\n"

	names := commandNamesFrom(decl, contract)
	missing := uncoveredCommandNames(names, status)
	if len(missing) != 1 || missing[0] != "not-mentioned" {
		t.Fatalf("uncoveredCommandNames=%v, want [not-mentioned]", missing)
	}
}

// The second catalogue source has to be read. A command that only appears as a
// literal record (not in the declaration file) must still be checked, otherwise
// a new literal command could be advertised and left out of status.md.
func TestStatusCoverageReadsTheLegacyLiteralRecords(t *testing.T) {
	decl := "Name:          \"declared-only\"\n"
	contract := "\t\t{Name: \"legacy-only\", Effect: \"read-only\", Output: \"json\"},\n"
	status := "`declared-only` は動く。\n"

	names := commandNamesFrom(decl, contract)
	if len(names) != 2 {
		t.Fatalf("commandNamesFrom=%v, want both sources", names)
	}
	missing := uncoveredCommandNames(names, status)
	if len(missing) != 1 || missing[0] != "legacy-only" {
		t.Fatalf("uncoveredCommandNames=%v, want [legacy-only]", missing)
	}
}

// A name mentioned only as a substring of prose still counts: status.md
// legitimately writes `tei model catalog` and `plugin-inventory` in prose, so
// the rule is "status names the command", not "a dedicated row exists".
func TestStatusCoverageCountsNamesInsideProse(t *testing.T) {
	names := commandNamesFrom("Name:          \"model catalog\"\n", "")
	status := "`tei model catalog -workspace <dir>` が要素を一覧する。\n"

	if missing := uncoveredCommandNames(names, status); len(missing) != 0 {
		t.Fatalf("uncoveredCommandNames=%v, want none", missing)
	}
}
