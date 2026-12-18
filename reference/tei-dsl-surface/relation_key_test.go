package dslsurface

import (
	"path/filepath"
	"strings"
	"testing"
)

// A relation key written with bare local symbols is qualified against the Data
// that owns each end: the source attribute against the owning Data, the target
// attribute against the target Data. The product's native grammar requires
// qualified ids, and its validate rejects a single-segment key endpoint as an
// unknown attribute. This pins the lowering fix that the product validate path
// surfaced (the one-concept projection previously wrote `key line_id -> id`).
func TestOneConceptRelationKeysAreCanonical(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
	var found bool
	for _, data := range w.Namespace.Data {
		for _, rel := range data.Relations {
			if string(rel.ID) != "demo.line.pair" {
				continue
			}
			found = true
			if len(rel.Keys) != 1 {
				t.Fatalf("keys = %+v", rel.Keys)
			}
			key := rel.Keys[0]
			if string(key.SourceAttribute) != "demo.line.line_id" || string(key.TargetAttribute) != "demo.pair.id" {
				t.Fatalf("key endpoints are not qualified: %+v", key)
			}
		}
	}
	if !found {
		t.Fatalf("relation demo.line.pair missing")
	}
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if !strings.Contains(native, "key demo.line.line_id -> demo.pair.id") {
		t.Fatalf("native projection wrote unqualified key endpoints:\n%s", native)
	}
}

// The two ends of a relation key must share a semantic type identity for the
// product validate to accept the projection. The one-concept fixture aligns
// Line.line_id with Pair.id (both demo.code); this records that alignment so a
// later edit that re-introduces the integer/code mismatch is caught here rather
// than only at the product validate boundary.
func TestOneConceptKeyEndpointsShareType(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
	typeOf := func(id string) string {
		for _, data := range w.Namespace.Data {
			for _, attr := range data.Attributes {
				if string(attr.ID) == id {
					return string(attr.TypeRef)
				}
			}
		}
		return ""
	}
	src := typeOf("demo.line.line_id")
	dst := typeOf("demo.pair.id")
	if src == "" || dst == "" || src != dst {
		t.Fatalf("key endpoint types differ: source=%q target=%q", src, dst)
	}
}
