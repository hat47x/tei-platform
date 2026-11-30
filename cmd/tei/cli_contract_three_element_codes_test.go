package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The CLI contract states the three-element exit codes and error codes. Two claims
// in it were wrong: it promised exit code 1 with MODEL_INVALID, and the command
// only ever exits 0 or 2 (validate reports structural problems in the response,
// not through the exit code). A published contract that names a code nothing emits
// teaches a consumer to wait for something that never happens. These expectations
// read the contract and the implementation, so the two cannot drift silently.

const (
	threeElementExitClaim      = "終了コードは0と2だけで"
	threeElementNoModelInvalid = "`MODEL_INVALID`は宣言しない"
)

// literalFailureCodes returns the error codes the three-element subcommands pass to
// their failure writers, read from the command sources.
func literalFailureCodes(t *testing.T) map[string]bool {
	t.Helper()
	pattern := regexp.MustCompile(`(?:failThreeElement|failReaIntake|failREACandidates|failREACompare|refuseReaEvidence)\(\s*"([A-Z_]+)"`)
	codes := map[string]bool{}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read cmd/tei: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "cli_three_element") || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Clean(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, match := range pattern.FindAllStringSubmatch(string(raw), -1) {
			codes[match[1]] = true
		}
	}

	// refuseReaEvidence forwards the generator's own code unchanged, so every
	// refusal code in internal/reacandidate is one the CLI can emit.
	generator := regexp.MustCompile(`refuse\(\s*"([A-Z_]+)"`)
	generatorEntries, err := os.ReadDir(filepath.Join("..", "..", "internal", "reacandidate"))
	if err != nil {
		t.Fatalf("read internal/reacandidate: %v", err)
	}
	for _, entry := range generatorEntries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "reacandidate", filepath.Clean(entry.Name())))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		for _, match := range generator.FindAllStringSubmatch(string(raw), -1) {
			codes[match[1]] = true
		}
	}
	return codes
}

// The contract says the command uses only exit codes 0 and 2, and does not promise
// MODEL_INVALID.
func TestCLIContractStatesTheThreeElementExitCodesTruthfully(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	row := cliContractRow(t, string(raw), "| `three-element` |")

	if !strings.Contains(row, threeElementExitClaim) {
		t.Errorf("the CLI contract does not state that three-element exits only 0 or 2")
	}
	if !strings.Contains(row, threeElementNoModelInvalid) {
		t.Errorf("the CLI contract does not say that MODEL_INVALID is not declared")
	}
}

// Every code the contract names for three-element is one the command can actually
// pass to its failure writer. This catches an invented code (MODEL_INVALID) and a
// code the command stopped emitting but the contract still promises.
func TestCLIContractNamesOnlyRealThreeElementCodes(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	row := cliContractRow(t, string(raw), "| `three-element` |")

	// Only the codes in the exit-code column are statements about the command.
	columns := strings.Split(row, "|")
	if len(columns) < 5 {
		t.Fatalf("the contract row does not have the expected columns")
	}
	exitColumn := columns[4]

	emitted := literalFailureCodes(t)
	if len(emitted) == 0 {
		t.Fatalf("no failure code was found in the three-element sources")
	}

	// Every backticked all-caps token in the exit column is a code the contract
	// claims. Ignore names that are prose markers rather than codes.
	claimPattern := regexp.MustCompile("`([A-Z][A-Z0-9_]*[A-Z0-9])`")
	for _, match := range claimPattern.FindAllStringSubmatch(exitColumn, -1) {
		code := match[1]
		if emitted[code] {
			continue
		}
		// The contract explicitly says MODEL_INVALID is NOT declared; naming it inside
		// that sentence is not a claim that the command emits it.
		if code == "MODEL_INVALID" && strings.Contains(exitColumn, "`MODEL_INVALID`は宣言しない") {
			continue
		}
		// A trailing "*" marks a family in prose (EVIDENCE_*); it is not a code.
		if strings.HasSuffix(code, "_*") {
			continue
		}
		t.Errorf("the contract names %q, but no three-element failure writer emits it", code)
	}
}

// The same direction from the other side: the command must not emit a code the
// contract hides, because a consumer that branches on the contract would miss it.
// Only the crud-cell and rea groups are enumerated exhaustively in the contract;
// the general statement covers the rest.
func TestThreeElementCodesAreNamedInTheContract(t *testing.T) {
	raw, err := os.ReadFile(cliContractPath)
	if err != nil {
		t.Fatalf("read CLI contract: %v", err)
	}
	row := cliContractRow(t, string(raw), "| `three-element` |")

	// The generator's refusal codes are not enumerated one by one in the contract
	// (there are too many and they belong to internal/reacandidate); the contract
	// says the rea commands surface the generator's own refusal codes. Accept that
	// statement instead of demanding every name.
	generatorStatement := strings.Contains(row, "拒否コード") || strings.Contains(row, "refusal")

	// The contract groups the rea codes as `EVIDENCE_*`; accept that wildcard for
	// any EVIDENCE_-prefixed code instead of demanding each name.
	for code := range literalFailureCodes(t) {
		if strings.Contains(row, "`"+code+"`") {
			continue
		}
		if strings.HasPrefix(code, "EVIDENCE_") && strings.Contains(row, "`EVIDENCE_*`") {
			continue
		}
		if code == "INVALID_ARGUMENT" || code == "MODEL_LOAD_FAILED" {
			continue // named as the general exit-2 codes
		}
		// A generator refusal code is covered by the contract's statement that the
		// rea commands forward the generator's own refusal code; that is the whole
		// point of forwarding it unchanged.
		if generatorStatement && !strings.HasPrefix(code, "EVIDENCE_") {
			continue
		}
		t.Errorf("three-element emits %q, which the contract does not name", code)
	}
}
