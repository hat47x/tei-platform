package reggov

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestImpactReadsTheSharedChangePacket checks the governance side of the shared
// change packet (#8019).
//
// One packet carries the change identity and both readers' facets: the
// governance facet (changeKind, clauseId, periods) and the assurance facet
// (subject, aspects). This tool reads only its own facet: the impact report's
// change ids are the packet's ids, and the assurance vocabulary never appears in
// the governance answer. The change-assurance tool reads the same file in its
// own test, so the two tools do not grow two change vocabularies.
func TestImpactReadsTheSharedChangePacket(t *testing.T) {
	model := loadModel(t)
	packet := loadSamplePacket(t)
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "regulation-governance", "shared-change-packet.json"))
	if err != nil {
		t.Fatalf("cannot read the shared change packet: %v", err)
	}
	var change Change
	if err := json.Unmarshal(data, &change); err != nil {
		t.Fatalf("the shared change packet is not one Change: %v", err)
	}
	if change.ChangeID != "CHG-2026-1209" || len(change.Changes) != 3 {
		t.Fatalf("shared change = %+v, want CHG-2026-1209 with three items", change)
	}
	report, err := Impact(model, packet, change)
	if err != nil {
		t.Fatalf("impact failed: %v", err)
	}
	if report.ChangeID != change.ChangeID {
		t.Fatalf("report changeId = %q, want %q", report.ChangeID, change.ChangeID)
	}
	known := map[string]bool{}
	for _, item := range change.Changes {
		known[item.ChangeID] = true
	}
	if len(report.Items) != len(change.Changes) {
		t.Fatalf("items = %d, want %d", len(report.Items), len(change.Changes))
	}
	for _, item := range report.Items {
		if !known[item.ChangeID] {
			t.Fatalf("the report invented a change id %q", item.ChangeID)
		}
	}
	// The assurance facet is not read here: its words must not become a second
	// governance vocabulary.
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, assuranceWord := range []string{"order.approve", "approval.threshold", "display"} {
		if strings.Contains(string(encoded), assuranceWord) {
			t.Fatalf("the governance report carries the assurance word %q", assuranceWord)
		}
	}
	// The governance facet still drives the answer: the clause-text,
	// effective-period and clause-scope changes are three items, and the declared
	// bindings are followed.
	if report.Counts.Changes != 3 || report.Counts.AffectedBindings == 0 {
		t.Fatalf("counts = %+v, want three changes and at least one affected binding", report.Counts)
	}
}
