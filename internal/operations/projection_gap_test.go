package operations

import (
	"encoding/json"
	"testing"
)

// projectionGapJSON is the published shape of an unresolved entry. Four
// projections emit it — data-linkage, event-envelope, integration-surface and
// external-contract — and a consumer may read any of them.
const projectionGapJSON = `{"subject":"s","reason":"r","detail":"d"}`

// TestProjectionGapKeepsItsPublishedShape pins the JSON a consumer reads.
//
// The four projections each declared this shape separately, and consolidating
// them onto one type must not change what a reader sees: the keys, their order
// and the omission of empty values all stay as they were. A rename here would
// silently break every consumer that reads `.subject`.
func TestProjectionGapKeepsItsPublishedShape(t *testing.T) {
	encoded, err := json.Marshal(ProjectionGap{Subject: "s", Reason: "r", Detail: "d"})
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != projectionGapJSON {
		t.Fatalf("ProjectionGap JSON=%s, want %s", encoded, projectionGapJSON)
	}
}

// TestProjectionGapAliasesAreTheSameType pins that the four names still denote
// one type. If one of them were changed back to a distinct struct, a value built
// through one name would stop being assignable to the others, and the
// projections would drift apart again without any output changing yet.
func TestProjectionGapAliasesAreTheSameType(t *testing.T) {
	gap := ProjectionGap{Subject: "s", Reason: "r", Detail: "d"}

	var asDataLinkage DataLinkageGap = gap
	var asEventEnvelope EventEnvelopeGap = gap
	var asIntegration IntegrationGap = gap
	var asExternalUnresolved ExternalUnresolved = gap
	var asAPIUnresolved APIUnresolved = gap

	for name, value := range map[string]ProjectionGap{
		"DataLinkageGap":     asDataLinkage,
		"EventEnvelopeGap":   asEventEnvelope,
		"IntegrationGap":     asIntegration,
		"ExternalUnresolved": asExternalUnresolved,
		"APIUnresolved":      asAPIUnresolved,
	} {
		if value != gap {
			t.Fatalf("%s is not the shared type: %+v", name, value)
		}
	}
}
