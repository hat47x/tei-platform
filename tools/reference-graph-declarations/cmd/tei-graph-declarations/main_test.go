package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The package's readers have their own tests. This file covers the command that
// wires them: which flags it accepts, what it writes, and what it refuses. A flag
// that silently falls back to a default, or a refusal that writes a partial
// document, would leave the caller with a file that draws something the rows did
// not say.

func writeTSV(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

const cliPositionsTSV = "scope\tkind\tid\tx\ty\ndefault\tapplication\twarehouse\t10\t10\ndefault\tapplication\torder_entry\t0\t0\n"
const cliInstantsTSV = "scope\tkind\tid\tat\ndefault\tapplication\torder_entry\t0\ndefault\tapplication\trepair_intake\t90\n"

// runCLI invokes the command's run function and returns its streams and code.
func runCLI(t *testing.T, args []string, env map[string]string) (string, string, int) {
	t.Helper()
	for name, value := range env {
		t.Setenv(name, value)
	}
	var stdout, stderr bytes.Buffer
	code := run(&stdout, &stderr, args)
	return stdout.String(), stderr.String(), code
}

// TestTheCommandWritesTheDeclaredDocument is the end-to-end shape of the success
// path: the flags declare the CRS, axis order and clock, and the document carries
// them beside the rows.
func TestTheCommandWritesTheDeclaredDocument(t *testing.T) {
	positionsPath := writeTSV(t, "positions.tsv", cliPositionsTSV)
	instantsPath := writeTSV(t, "instants.tsv", cliInstantsTSV)
	stdout, stderr, code := runCLI(t, []string{
		"-positions-tsv", positionsPath,
		"-instants-tsv", instantsPath,
		"-crs", "EPSG:4326",
		"-axis-order", "lat-lon",
		"-clock", "unix-seconds-utc",
	}, nil)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", code, stderr)
	}

	var document struct {
		CRS       string `json:"crs"`
		AxisOrder string `json:"axisOrder"`
		Clock     string `json:"clock"`
		Positions []struct {
			Scope string  `json:"scope"`
			Kind  string  `json:"kind"`
			ID    string  `json:"id"`
			X     float64 `json:"x"`
			Y     float64 `json:"y"`
		} `json:"positions"`
		Instants []struct {
			ID string  `json:"id"`
			At float64 `json:"at"`
		} `json:"instants"`
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("the command did not write JSON: %v\n%s", err, stdout)
	}
	if document.CRS != "EPSG:4326" || document.AxisOrder != "lat-lon" || document.Clock != "unix-seconds-utc" {
		t.Fatalf("declarations = %q/%q/%q, want the flags' values",
			document.CRS, document.AxisOrder, document.Clock)
	}
	if len(document.Positions) != 2 || len(document.Instants) != 2 {
		t.Fatalf("wrote %d positions and %d instants, want 2 and 2",
			len(document.Positions), len(document.Instants))
	}
	// The document is sorted by qualified key, so order_entry precedes warehouse.
	if document.Positions[0].ID != "order_entry" {
		t.Fatalf("first position = %q, want order_entry (sorted by key)", document.Positions[0].ID)
	}
	// The stored coordinate is carried, not clamped or swapped.
	for _, position := range document.Positions {
		if position.ID == "warehouse" && (position.X != 10 || position.Y != 10) {
			t.Fatalf("warehouse = (%v,%v), want (10,10)", position.X, position.Y)
		}
	}
}

// A command with no source writes nothing and says which flags name one.
func TestTheCommandRefusesWithoutASource(t *testing.T) {
	stdout, stderr, code := runCLI(t, nil, nil)
	if code == 0 {
		t.Fatalf("no source must be refused; stdout: %s", stdout)
	}
	if stdout != "" {
		t.Fatalf("a refused command wrote a document:\n%s", stdout)
	}
	if !strings.Contains(stderr, "-positions-tsv") || !strings.Contains(stderr, "-positions-relation") {
		t.Fatalf("the refusal does not name the sources: %s", stderr)
	}
}

// Two sources of the same kind are ambiguous: the command refuses rather than
// picking one and dropping the other.
func TestTheCommandRefusesTwoSourcesOfOneKind(t *testing.T) {
	one := writeTSV(t, "one.tsv", cliPositionsTSV)
	two := writeTSV(t, "two.tsv", cliPositionsTSV)
	stdout, stderr, code := runCLI(t, []string{"-positions-tsv", one, "-positions-relation", "graph_positions"}, nil)
	if code == 0 {
		t.Fatalf("two position sources must be refused; stdout: %s", stdout)
	}
	if stdout != "" {
		t.Fatalf("a refused command wrote a document:\n%s", stdout)
	}
	if !strings.Contains(stderr, "not both") {
		t.Fatalf("the refusal does not say what is wrong: %s", stderr)
	}
	_ = two
}

// A relation source needs the name of the environment variable, and the command
// refuses to look for a DSN anywhere else. An empty variable is refused by name.
func TestTheCommandRefusesARelationWithoutADSN(t *testing.T) {
	stdout, stderr, code := runCLI(t, []string{"-positions-relation", "graph_positions"}, nil)
	if code == 0 {
		t.Fatalf("a relation without -dsn-env must be refused; stdout: %s", stdout)
	}
	if !strings.Contains(stderr, "-dsn-env") {
		t.Fatalf("the refusal does not name -dsn-env: %s", stderr)
	}
	stdout, stderr, code = runCLI(t, []string{
		"-positions-relation", "graph_positions",
		"-dsn-env", "TEI_GRAPH_DECLARATIONS_CLI_TEST_DSN",
	}, map[string]string{"TEI_GRAPH_DECLARATIONS_CLI_TEST_DSN": ""})
	if code == 0 {
		t.Fatalf("an empty DSN variable must be refused; stdout: %s", stdout)
	}
	if !strings.Contains(stderr, "TEI_GRAPH_DECLARATIONS_CLI_TEST_DSN") {
		t.Fatalf("the refusal does not name the empty variable: %s", stderr)
	}
}

// A malformed row is refused before anything is written: a half-written document
// would draw the rows that happened to parse and hide the one that did not.
func TestTheCommandRefusesAMalformedRowWithoutAPartialDocument(t *testing.T) {
	broken := writeTSV(t, "broken.tsv", "scope\tkind\tid\tx\ty\ndefault\tapplication\torder_entry\tnope\t0\n")
	stdout, stderr, code := runCLI(t, []string{"-positions-tsv", broken}, nil)
	if code == 0 {
		t.Fatalf("a non-numeric coordinate must be refused; stdout: %s", stdout)
	}
	if stdout != "" {
		t.Fatalf("a refused command wrote a document:\n%s", stdout)
	}
	if !strings.Contains(stderr, "line 2") {
		t.Fatalf("the refusal does not name the line: %s", stderr)
	}
}

// Positional arguments are refused: every input is a flag, so a stray word cannot
// be mistaken for a file.
func TestTheCommandRefusesPositionalArguments(t *testing.T) {
	stdout, _, code := runCLI(t, []string{"positions.tsv"}, nil)
	if code == 0 {
		t.Fatalf("a positional argument must be refused; stdout: %s", stdout)
	}
}
