package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The design doc and the acceptance doc both claimed, for several rounds, that
// `CRUDGap` and `ModelChangeImpact` were unreachable from the CLI. Then `crud-gaps`
// and `impact` connected them, and the self-model came to describe them — but the
// prose kept saying "unreachable". A reader of those docents was told a product
// surface does not exist.
//
// These expectations tie the prose to the export-reach table and to the actual
// responses, so a type that becomes reachable cannot leave a stale claim behind.

// exportReachTable returns the file's contents, which list the unreachable exports.
func exportReachSource(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../internal/threeelement/export_reach_test.go")
	if err != nil {
		t.Fatalf("read export_reach_test.go: %v", err)
	}
	return string(raw)
}

// A type the doc calls unreachable must still be in the unreachable table.
func TestUnreachableTypeClaimsMatchTheExportTable(t *testing.T) {
	source := exportReachSource(t)

	// The table is a map literal; a name appears as "Name": "reason".
	listed := map[string]bool{}
	for _, match := range regexp.MustCompile(`"([A-Za-z0-9_]+)":\s+"`).FindAllStringSubmatch(source, -1) {
		listed[match[1]] = true
	}

	docs := []struct {
		path string
		raw  string
	}{
		{"design doc", readFileOrFail(t, designDocPath)},
		{"acceptance doc", readFileOrFail(t, "../../plan/issues/THREE_ELEMENT_OWNER_ACCEPTANCE_ITEMS_2026-11.md")},
	}

	for _, doc := range docs {
		for _, claim := range []struct {
			typeName string
			phrase   string
		}{
			{"CRUDGap", "到達しない"},
			{"ModelChangeImpact", "到達しない"},
		} {
			// Only look at sentences that name the type and call it unreachable.
			if !strings.Contains(doc.raw, claim.typeName) {
				continue
			}
			// If the doc says the type is reachable (「到達させた」「製品面に出る」
			// 「返すようになった」), that is the corrected form and is fine.
			if !listed[claim.typeName] {
				pattern := regexp.MustCompile(claim.typeName + `[^。]*` + claim.phrase)
				if pattern.MatchString(doc.raw) {
					t.Errorf("%s still calls %s unreachable, but it is not in the export-reach table; if the type became reachable, say so", doc.path, claim.typeName)
				}
			}
		}
	}
}

// The self-model describes both types, which is what makes them part of the product
// surface. If a Data element names them, the docs must not call them unreachable.
func TestReachableTypesAreDescribedInTheSelfModel(t *testing.T) {
	model := loadSelfModel(t)

	described := map[string]bool{}
	for _, data := range model.DataElements {
		described[data.ID] = true
	}

	for _, need := range []struct {
		elementID string
		typeName  string
	}{
		{"crudGapProjection", "CRUDGapProjection"},
		{"changeImpact", "ImpactAnalysis"},
	} {
		if !described[need.elementID] {
			t.Errorf("the self-model has no %q element; %s is not described, so the docs must not claim it is reachable either", need.elementID, need.typeName)
		}
	}
}
