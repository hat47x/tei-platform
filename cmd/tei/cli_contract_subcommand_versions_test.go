package main

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The CLI contract's three-element row states how many subcommand versions it lists
// and enumerates them. When `impact` was added as the eleventh subcommand, the row
// still said "10サブコマンド" and did not name `.impact/v0`, so a consumer reading
// only the contract could not know the subcommand existed — the same shape of drift
// the other three-element checks catch for the guide, status page and self-model.
//
// These expectations read the subcommand set from `tei commands` and compare.

// contractThreeElementRow returns the contract table's three-element row.
func contractThreeElementRow(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	return cliContractRow(t, string(raw), "| `three-element` |")
}

// The row names every advertised subcommand's schema version.
func TestCLIContractNamesEveryAdvertisedSubcommandVersion(t *testing.T) {
	row := contractThreeElementRow(t)

	for _, sub := range advertisedSubcommands(t) {
		version := sub.Output
		// The row abbreviates later entries as ".name/v0"; accept either spelling.
		short := version
		if index := strings.Index(version, "tei.cli.three-element."); index >= 0 {
			short = "." + version[index+len("tei.cli.three-element."):]
		}
		if !strings.Contains(row, version) && !strings.Contains(row, "`"+short+"`") {
			t.Errorf("the CLI contract's three-element row does not name %s (subcommand %q); a consumer reading only the contract cannot know it exists", version, sub.Name)
		}
	}
}

// The stated count equals the number of advertised subcommands.
func TestCLIContractSubcommandCountMatchesDiscovery(t *testing.T) {
	row := contractThreeElementRow(t)

	claim := regexp.MustCompile("([0-9]+)サブコマンド").FindStringSubmatch(row)
	if claim == nil {
		t.Fatalf("the CLI contract's three-element row does not state a subcommand count")
	}
	want := strconv.Itoa(len(advertisedSubcommands(t)))
	if claim[1] != want {
		t.Fatalf("the contract says %sサブコマンド; `tei commands` advertises %s", claim[1], want)
	}
}

// The row does not name a subcommand the CLI does not dispatch: an invented
// subcommand would send a consumer to a command that does not exist.
func TestCLIContractNamesNoInventedSubcommandVersion(t *testing.T) {
	row := contractThreeElementRow(t)

	known := map[string]bool{}
	for _, sub := range advertisedSubcommands(t) {
		name := sub.Name
		known[name] = true
	}

	for _, match := range regexp.MustCompile("`\\.([a-z-]+)/v0`").FindAllStringSubmatch(row, -1) {
		name := match[1]
		if !known[name] {
			t.Errorf("the CLI contract names .%s/v0, which is not an advertised subcommand", name)
		}
	}
}
