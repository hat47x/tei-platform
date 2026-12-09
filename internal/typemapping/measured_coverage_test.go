package typemapping_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tei/internal/typemapping"
)

// measuredAgainstARealColumn is the ledger of pairs this project has measured by
// creating a REAL database column of the storage type and observing what a
// written value comes back as. Each entry names the design-record section that
// carries the measurement, so a reader can check the claim.
//
// The count in the design record's §7.15 is computed from this ledger rather
// than asserted: the totals drifted while they were hand-counted.
var measuredAgainstARealColumn = map[string]string{
	// §7.9 — the eight `exact` pairs, measured on PostgreSQL 17.12.
	"std.date|date":            "§7.9",
	"std.datetime|datetime-tz": "§7.9",
	"std.text|text":            "§7.9",
	"std.identifier|varchar":   "§7.9",
	"std.identifier|text":      "§7.9",
	"std.code|varchar":         "§7.9",
	"std.code|text":            "§7.9",
	"std.boolean|boolean":      "§7.9",
	// §7.4–7.6, §7.8 — the first corrections.
	"std.integer|int64":   "§7.4",
	"std.integer|decimal": "§7.4",
	"std.decimal|decimal": "§7.5",
	"std.money|decimal":   "§7.6",
	"std.json|json":       "§7.8",
	// §7.16 — spelling pairs and the JSON truth inversion.
	"std.boolean|varchar": "§7.16",
	"std.boolean|text":    "§7.16",
	"std.boolean|json":    "§7.16",
	"std.date|varchar":    "§7.16",
	"std.date|text":       "§7.16",
	// §7.17 — text and integer spellings.
	"std.text|varchar":    "§7.17",
	"std.text|json":       "§7.17",
	"std.integer|varchar": "§7.17",
	// §7.18 — moment, JSON, identifier, code.
	"std.datetime|varchar":   "§7.18",
	"std.json|varchar":       "§7.18",
	"std.json|text":          "§7.18",
	"std.identifier|decimal": "§7.18",
	"std.code|int64":         "§7.18",
	// §7.19 — the six that completed every declared-convention pair.
	"std.decimal|varchar":  "§7.19",
	"std.decimal|text":     "§7.19",
	"std.datetime|text":    "§7.19",
	"std.integer|text":     "§7.19",
	"std.code|decimal":     "§7.19",
	"std.identifier|int64": "§7.19",
	// §7.20 — lossy pairs where the loss was measured.
	"std.date|int64":     "§7.20",
	"std.date|decimal":   "§7.20",
	"std.datetime|int64": "§7.20",
	"std.money|int64":    "§7.20",
	"std.text|int64":     "§7.20",
	"std.code|json":      "§7.20",
	// §7.21 — the unrepresented pairs: the vocabulary has no such type.
	"std.binary|boolean":     "§7.21",
	"std.binary|date":        "§7.21",
	"std.binary|datetime-tz": "§7.21",
	"std.binary|decimal":     "§7.21",
	"std.binary|int64":       "§7.21",
	"std.binary|json":        "§7.21",
	"std.binary|text":        "§7.21",
	"std.binary|varchar":     "§7.21",
	"std.time|boolean":       "§7.21",
	"std.time|date":          "§7.21",
	"std.time|datetime-tz":   "§7.21",
	"std.time|decimal":       "§7.21",
	"std.time|int64":         "§7.21",
	"std.time|json":          "§7.21",
	"std.time|text":          "§7.21",
	"std.time|varchar":       "§7.21",
	// §7.22 — the remaining lossy pairs, measured as a matrix: what the
	// column does with the written value and what the reader does with a value
	// of another storage kind.
	"std.boolean|date":           "§7.22",
	"std.boolean|datetime-tz":    "§7.22",
	"std.boolean|decimal":        "§7.22",
	"std.boolean|int64":          "§7.22",
	"std.code|boolean":           "§7.22",
	"std.code|date":              "§7.22",
	"std.code|datetime-tz":       "§7.22",
	"std.date|boolean":           "§7.22",
	"std.date|datetime-tz":       "§7.22",
	"std.date|json":              "§7.22",
	"std.datetime|boolean":       "§7.22",
	"std.datetime|date":          "§7.22",
	"std.datetime|decimal":       "§7.22",
	"std.datetime|json":          "§7.22",
	"std.decimal|boolean":        "§7.22",
	"std.decimal|date":           "§7.22",
	"std.decimal|datetime-tz":    "§7.22",
	"std.decimal|int64":          "§7.22",
	"std.decimal|json":           "§7.22",
	"std.identifier|boolean":     "§7.22",
	"std.identifier|date":        "§7.22",
	"std.identifier|datetime-tz": "§7.22",
	"std.identifier|json":        "§7.22",
	"std.integer|boolean":        "§7.22",
	"std.integer|date":           "§7.22",
	"std.integer|datetime-tz":    "§7.22",
	"std.integer|json":           "§7.22",
	"std.json|boolean":           "§7.22",
	"std.json|date":              "§7.22",
	"std.json|datetime-tz":       "§7.22",
	"std.json|decimal":           "§7.22",
	"std.json|int64":             "§7.22",
	"std.money|boolean":          "§7.22",
	"std.money|date":             "§7.22",
	"std.money|datetime-tz":      "§7.22",
	"std.money|json":             "§7.22",
	"std.money|text":             "§7.22",
	"std.money|varchar":          "§7.22",
	"std.text|boolean":           "§7.22",
	"std.text|date":              "§7.22",
	"std.text|datetime-tz":       "§7.22",
	"std.text|decimal":           "§7.22",
}

// TestTheMeasuredLedgerNamesOnlyRealPairs keeps the ledger from claiming a pair
// the table does not have: a typo would silently inflate the coverage count.
func TestTheMeasuredLedgerNamesOnlyRealPairs(t *testing.T) {
	var known []string
	for _, pair := range typemapping.Correspondence().Pairs {
		known = append(known, string(pair.StdType)+"|"+string(pair.Storage))
	}
	set := map[string]bool{}
	for _, k := range known {
		set[k] = true
	}
	for key, section := range measuredAgainstARealColumn {
		if !set[key] {
			t.Errorf("the ledger records %q, which is not a pair of the table", key)
		}
		if section == "" {
			t.Errorf("the ledger records %q without naming the section that measured it", key)
		}
	}
}

// TestTheMeasuredCoverageMatchesTheDesignRecord computes the coverage from the
// ledger and the table, and checks the numbers the design record states.
func TestTheMeasuredCoverageMatchesTheDesignRecord(t *testing.T) {
	table := typemapping.Correspondence()
	total := len(table.Pairs)
	measured := len(measuredAgainstARealColumn)
	unmeasured := total - measured

	// Which pairs are NOT measured, by meaning, so the record's per-class
	// sentence can be checked.
	var unmeasuredByMeaning = map[typemapping.Meaning]int{}
	var unmeasuredDeclaredConvention []string
	for _, pair := range table.Pairs {
		key := string(pair.StdType) + "|" + string(pair.Storage)
		if _, ok := measuredAgainstARealColumn[key]; ok {
			continue
		}
		unmeasuredByMeaning[pair.Meaning]++
		if pair.Meaning == typemapping.MeaningDeclaredConvention {
			unmeasuredDeclaredConvention = append(unmeasuredDeclaredConvention, key)
		}
	}
	sort.Strings(unmeasuredDeclaredConvention)

	// The test lives in internal/typemapping, so the repository root is two up.
	designPath := filepath.Join("..", "..", "plan", "design",
		"STANDARD_TYPE_STORAGE_CORRESPONDENCE_2026-12.md")
	body, err := os.ReadFile(designPath)
	if err != nil {
		t.Fatal(err)
	}
	design := string(body)

	// The record's coverage sentence.
	if got := fmt.Sprintf("**96組のうち %d組。**", measured); !strings.Contains(design, got) {
		t.Errorf("§7.15 does not state %q (measured from the ledger: %d pairs)", got, measured)
	}
	if unmeasured == 0 {
		// Every pair measured: the record must say so, not "残る 0 組".
		if !strings.Contains(design, "実データベースの列で測っていない組は無い") {
			t.Error("every pair is measured but §7.15 does not say so")
		}
	} else if got := fmt.Sprintf("**残る %d 組は", unmeasured); !strings.Contains(design, got) {
		t.Errorf("§7.15 does not state %q (unmeasured from the ledger: %d pairs)", got, unmeasured)
	}

	// Every `exact` pair must be measured: the table's strongest claim.
	for _, pair := range table.Pairs {
		if pair.Meaning != typemapping.MeaningExact {
			continue
		}
		key := string(pair.StdType) + "|" + string(pair.Storage)
		if _, ok := measuredAgainstARealColumn[key]; !ok {
			t.Errorf("the table calls %s exact but the ledger has no real-column measurement for it", key)
		}
	}

	t.Logf("coverage: %d of %d pairs measured; remaining declared-convention: %v (%d)",
		measured, total, unmeasuredDeclaredConvention, len(unmeasuredDeclaredConvention))
}
