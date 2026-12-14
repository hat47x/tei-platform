package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestSharedChangePacketCarriesTheAssuranceFacet checks the assurance side of the
// shared change packet (#8019).
//
// The same file the regulation governance tool reads must also carry what a
// change-assurance case needs: every change names a subject and at least one
// aspect. This test does not assess claims or receipts; it proves the packet is
// one artifact both tools read, instead of two vocabularies describing the same
// change.
func TestSharedChangePacketCarriesTheAssuranceFacet(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "regulation-governance", "shared-change-packet.json"))
	if err != nil {
		t.Fatalf("cannot read the shared change packet: %v", err)
	}
	var carrier struct {
		ChangeID string   `json:"changeId"`
		Changes  []Change `json:"changes"`
	}
	if err := json.Unmarshal(data, &carrier); err != nil {
		t.Fatalf("the shared change packet is not decodable: %v", err)
	}
	if carrier.ChangeID != "CHG-2026-1209" || len(carrier.Changes) != 2 {
		t.Fatalf("shared change = %+v, want CHG-2026-1209 with two changes", carrier)
	}
	for _, change := range carrier.Changes {
		if change.Subject == "" {
			t.Fatalf("change %+v states no subject", change)
		}
		if len(change.Aspects) == 0 {
			t.Fatalf("change %+v states no aspect", change)
		}
	}
}
