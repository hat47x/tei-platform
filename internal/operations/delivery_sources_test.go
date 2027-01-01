package operations

import (
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

// inspect names a migration or a release by its own or its owner's ID and
// reaches every declaration of it, at the declared name (#4128).
func TestInspectReachesDeliveryDeclarations(t *testing.T) {
	for _, c := range []struct {
		kind, id string
		want     int
	}{
		{"migration", "20260826_001", 1},
		{"application-release", "order_entry", 2},
		{"database-release", "sales_core", 3},
		{"solution-release", "order_rollout", 1},
		{"solution-release", "order_rollout_fix", 1},
	} {
		got, err := InspectSubject("../../reference/workspace", sourceindex.Subject{Kind: c.kind, ID: c.id})
		if err != nil {
			t.Fatalf("%s %s: %v", c.kind, c.id, err)
		}
		if got.SourceStatus != "indexed" || len(got.Sources.References) != c.want || len(got.Sources.Artifacts) != c.want {
			t.Fatalf("%s %s: %s refs=%d artifacts=%d", c.kind, c.id, got.SourceStatus, len(got.Sources.References), len(got.Sources.Artifacts))
		}
		for _, ref := range got.Sources.References {
			if ref.Subject.Kind != c.kind || !strings.Contains(ref.Subject.ID, c.id) || ref.Range.Start.Column != len(c.kind)+2 {
				t.Fatalf("%s %s: %+v", c.kind, c.id, ref)
			}
		}
	}
}
