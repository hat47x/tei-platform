package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/workspace"
)

// This test fixes, from the syntax rules alone, that a browse read's synthetic
// relation can never collide with a relation a validation may name.
//
// Why that matters: a browse read reports the relation as the read Data's own id
// (`browseRelation` returns `ID: data.ID`), and `ruleNotAskedReason` declines a
// rule whose `rule.Relation` differs from that id. So a rule about every row of
// a relation could reach that check only if a rule were allowed to name a
// relation whose id equals some Data's id.
//
// Measured, from the parser:
//
//   - a Data's id is `namespace + "." + SymbolToSegment(symbol)` — always two
//     segments (internal/syntax/parser.go, parseSemanticData);
//   - a relation's id is `parentDataID + "." + relationName` — always at least
//     three segments (internal/syntax/parser.go, the relation branch).
//
// Two ids built this way can only be equal if a relation's name is empty, which
// the parser refuses. So every relation-wide rule is declined by the
// "different relation" condition before the "every row" condition can apply,
// which is why the companion refusal test
// (`TestARelationWideRuleOverTheSyntheticBrowseRelationIsRefusedAtAccept`)
// records the shape being refused at accept time instead.
//
// The test below proves the claim on the syntax level by parsing the reference
// Workspace and asserting the segment counts of every Data and every relation
// in it. If the parser ever changes to allow either form to vary, this test
// fails and names the change.

func TestARelationIDAlwaysHasOneMoreSegmentThanItsParentDataID(t *testing.T) {
	loaded := loadReferenceWorld(t)
	world := loaded.World

	// Every Data id in the reference Workspace has exactly two segments.
	dataIDs := map[string]int{}
	for _, doc := range world.Semantics {
		for _, data := range doc.Data {
			segments := strings.Count(string(data.ID), ".") + 1
			dataIDs[string(data.ID)] = segments
			if segments != 2 {
				t.Fatalf("data %s has %d id segments; the parser builds a data id as namespace + \".\" + one segment, so this shape is new and the browse not-asked reasoning has to be re-measured", data.ID, segments)
			}
		}
	}
	if len(dataIDs) == 0 {
		t.Fatal("the reference Workspace declares no Data")
	}

	// Every relation id has at least three segments, and is its parent Data's id
	// plus one segment — never equal to any Data id.
	relationCount := 0
	for _, doc := range world.Semantics {
		for _, data := range doc.Data {
			parent := string(data.ID)
			for _, relation := range data.Relations {
				relationCount++
				segments := strings.Count(string(relation.ID), ".") + 1
				if segments < 3 {
					t.Fatalf("relation %s has %d id segments; the parser builds a relation id as parentDataID + \".\" + name, so this shape is new", relation.ID, segments)
				}
				if !strings.HasPrefix(string(relation.ID), parent+".") {
					t.Fatalf("relation %s is not prefixed by its parent data id %s", relation.ID, parent)
				}
				// The collision the browse not-asked check would need: a relation
				// whose id equals some Data's id.
				if _, equal := dataIDs[string(relation.ID)]; equal {
					t.Fatalf("relation %s has the same id as a Data; a relation-wide rule could now reach the browse not-asked check and the reasoning has to be re-measured", relation.ID)
				}
			}
		}
	}
	if relationCount == 0 {
		t.Fatal("the reference Workspace declares no relations")
	}
}

// loadReferenceWorld loads the reference Workspace through the product Load.
func loadReferenceWorld(t *testing.T) workspace.Result {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the reference Workspace did not load: %v", err)
	}
	return loaded
}
