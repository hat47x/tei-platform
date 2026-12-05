package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// §35.1's Function row states a count and lists the subcommands. It said "15" while
// listing 13 names, and the fixture then had 16 Functions — a count, a list and the
// fixture that had all drifted apart. The Data row had the same problem (#7186).
//
// These expectations tie the row's count AND its list to the fixture.

// corpusFunctionRow returns §35.1's Function row.
func corpusFunctionRow(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(designDocPath)
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}
	text := string(raw)
	start := strings.Index(text, "### 35.1 ")
	if start < 0 {
		t.Fatalf("the design doc has no §35.1")
	}
	end := strings.Index(text[start:], "### 35.1b")
	if end < 0 {
		t.Fatalf("§35.1 has no end marker")
	}
	section := text[start : start+end]

	rowStart := strings.Index(section, "| Function |")
	if rowStart < 0 {
		t.Fatalf("§35.1 has no Function row")
	}
	rowEnd := strings.Index(section[rowStart:], "\n")
	if rowEnd < 0 {
		t.Fatalf("the Function row has no end")
	}
	return section[rowStart : rowStart+rowEnd]
}

// The row's count equals the fixture's Function count.
func TestDesignFunctionRowCountMatchesTheFixture(t *testing.T) {
	row := corpusFunctionRow(t)
	model := loadSelfModel(t)

	match := regexp.MustCompile(`\| Function \| (\d+) \|`).FindStringSubmatch(row)
	if match == nil {
		t.Fatalf("the Function row does not state a count")
	}
	if match[1] != itoa(len(model.FunctionElements)) {
		t.Fatalf("the Function row says %s functions; the fixture has %d", match[1], len(model.FunctionElements))
	}
}

// The row lists every Function the fixture declares, spelled as a subcommand.
func TestDesignFunctionRowListsEveryFunction(t *testing.T) {
	row := corpusFunctionRow(t)
	model := loadSelfModel(t)

	for _, function := range model.FunctionElements {
		// camelCase fixture id -> subcommand spelling.
		name := regexp.MustCompile(`([A-Z])`).ReplaceAllStringFunc(function.ID, func(m string) string {
			return "-" + strings.ToLower(m)
		})
		if !strings.Contains(row, "`"+name+"`") {
			t.Errorf("the Function row does not list the subcommand %q for Function %q", name, function.ID)
		}
	}
}
