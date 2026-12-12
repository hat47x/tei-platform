package operations

import (
	"testing"
)

// The dialogue index carries the declared route and method on its http-api
// entries, the same values the channel projection and `tei operation-api`
// publish, and leaves them absent when no binding declares them.

func TestDialogueIndexCarriesTheDeclaredRoute(t *testing.T) {
	index, err := BuildDialogueIndex(u13DialogueWorld(), "app", "http-api")
	if err != nil {
		t.Fatalf("BuildDialogueIndex: %v", err)
	}
	for _, entry := range index.Entries {
		if entry.Operation != "app.create.sales.customer" {
			continue
		}
		if entry.Route != "/customers" || entry.Method != "post" {
			t.Fatalf("route=%q method=%q, want the binding's", entry.Route, entry.Method)
		}
		return
	}
	t.Fatalf("the bound operation is missing from the index: %#v", index.Entries)
}

func TestDialogueIndexKeepsRouteAbsentWhenUnbound(t *testing.T) {
	index, err := BuildDialogueIndex(contractWorld(), "app", "http-api")
	if err != nil {
		t.Fatalf("BuildDialogueIndex: %v", err)
	}
	for _, entry := range index.Entries {
		if entry.Route != "" || entry.Method != "" {
			t.Fatalf("route=%q method=%q, want absent without a binding", entry.Route, entry.Method)
		}
	}
}
