package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The rea subcommands share one envelope and now qualify their ok boolean. The
// published contract and the guide must name those subcommands beside the scope
// value, or a reader still cannot tell which scope applies to which command.
// PR #6400 made the values package constants; this expectation keeps the two
// documents in step with that set.

// The CLI contract's three-element row lists each subcommand beside its scope.
func TestCLIContractNamesTheREAOKScope(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	row := cliContractRow(t, string(raw), "| `three-element` |")

	for _, sub := range []string{"rea-intake", "rea-candidates", "rea-compare"} {
		if !strings.Contains(row, "`"+sub+"`") {
			t.Errorf("the CLI contract's three-element row does not name %s beside its scope", sub)
		}
	}
	if !strings.Contains(row, "OKScopes()") {
		t.Errorf("the CLI contract does not say the okScope values are readable as a set")
	}
}

// The guide's reading rules name the three rea subcommands and the closed set.
func TestGettingStartedNamesTheREAOKScope(t *testing.T) {
	section := threeElementGuideSection(t, readGettingStarted(t))
	for _, need := range []string{"rea-intake", "rea-candidates", "rea-compare", "OKScopes()"} {
		if !strings.Contains(section, need) {
			t.Errorf("the getting-started three-element section does not mention %q", need)
		}
	}
}

// The public status table must name the adapter that actually exists. It used
// to send readers to `rea-evidence -observation-id ... -relation-id ...`, but
// that command has no candidate mode; `external-candidates` owns that projection.
func TestStatusNamesTheActualREACandidateAdapter(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "status.md"))
	if err != nil {
		t.Fatalf("read docs/status.md: %v", err)
	}
	text := string(raw)
	if strings.Contains(text, "rea-evidence -observation-id") {
		t.Fatal("docs/status.md still names the nonexistent rea-evidence candidate mode")
	}
	if !strings.Contains(text, "tei external-candidates -evidence-path") {
		t.Fatal("docs/status.md does not name the external-candidates adapter")
	}
}

// The T1-A work ticket is historical, but its current-tense adapter claim must
// not send readers to a mode that was never implemented.
func TestREAT1AD2NamesTheActualCandidateAdapter(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "plan", "design", "REA_T1A_EXTERNAL_OBSERVATION_ADMISSION_2026-11.md"))
	if err != nil {
		t.Fatalf("read T1-A work ticket: %v", err)
	}
	text := string(raw)
	if strings.Contains(text, "rea-evidence -observation-id") {
		t.Fatal("T1-A D2 still names the nonexistent rea-evidence candidate mode")
	}
	if !strings.Contains(text, "tei external-candidates -evidence-path") {
		t.Fatal("T1-A D2 does not name the external-candidates adapter")
	}
}
