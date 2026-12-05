package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// §35.1's Data row states a count AND lists the type names the corpus describes. The
// count was right (48) but the prose listed only the older types: the projections
// added later (`CRUDGapProjection`, `ObligationReport`, `History*`, `ClaimReport`,
// `MergeResult`, `ReviewAggregation`) were missing, so a reader could not tell which
// output types the count covered.
//
// These expectations tie the listed names to the fixture's own descriptions.

// corpusDataRow returns §35.1's Data row.
func corpusDataRow(t *testing.T) string {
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

	rowStart := strings.Index(section, "| Data |")
	if rowStart < 0 {
		t.Fatalf("§35.1 has no Data row")
	}
	rowEnd := strings.Index(section[rowStart:], "\n")
	if rowEnd < 0 {
		t.Fatalf("the Data row has no end")
	}
	return section[rowStart : rowStart+rowEnd]
}

// Every type the fixture's Data elements describe is named in the row.
func TestDesignDataRowNamesEveryDescribedType(t *testing.T) {
	row := corpusDataRow(t)
	model := loadSelfModel(t)

	for _, data := range model.DataElements {
		words := strings.Fields(data.Description)
		if len(words) == 0 {
			continue
		}
		typeName := strings.TrimSuffix(words[0], ",")
		for _, suffix := range []string{":", ",", ";"} {
			typeName = strings.TrimSuffix(typeName, suffix)
		}
		// The fixture may spell a type package-qualified (reacandidate.X); the row
		// lists the bare name.
		bare := typeName
		if dot := strings.LastIndex(bare, "."); dot >= 0 {
			bare = bare[dot+1:]
		}
		if !strings.Contains(row, "`"+bare+"`") {
			t.Errorf("the Data row does not name the type %q that element %q describes", bare, data.ID)
		}
	}
}

// The row's stated count equals the fixture's Data element count.
func TestDesignDataRowCountMatchesTheFixture(t *testing.T) {
	row := corpusDataRow(t)
	model := loadSelfModel(t)

	match := regexp.MustCompile(`\| Data \| (\d+) \|`).FindStringSubmatch(row)
	if match == nil {
		t.Fatalf("the Data row does not state a count")
	}
	if match[1] != itoa(len(model.DataElements)) {
		t.Fatalf("the Data row says %s elements; the fixture has %d", match[1], len(model.DataElements))
	}
}
