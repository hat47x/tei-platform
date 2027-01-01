package targetgen

import (
	"strings"
	"testing"

	"tei/internal/core"
)

// `tei target -reader` takes a long reader ID. A caller that mistypes one gets
// "not declared"; the refusal must name the readers the Workspace declares,
// because the ID cannot be derived from the value that was typed.
//
// The expectations are written from the Resources this test builds.
func TestAnUndeclaredReaderNamesWhatTheWorkspaceDeclares(t *testing.T) {
	resources := Resources{readers: map[core.CanonicalID][]Reader{}}
	for _, reader := range []Reader{
		{ID: "sales_core/sales_core.order_line/find_by_order/sql/postgres"},
		{ID: "sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres"},
	} {
		key := core.CanonicalID("sales.order_line.quantity")
		resources.readers[key] = append(resources.readers[key], reader)
	}

	const requested = "sales_core/sales_core.order_line/find_by_order/sql/postgre"
	_, err := resources.ChooseNamedReader([]Rule{{ID: "sales.order_line.quantity", Attribute: "sales.order_line.quantity", Kind: "positive"}}, requested)
	if err == nil {
		t.Fatal("a reader the Workspace does not declare was accepted")
	}
	message := err.Error()
	if !strings.Contains(message, requested) {
		t.Fatalf("the refusal does not name the reader that was asked for: %s", message)
	}
	// Both declared readers are alternatives, sorted.
	for _, declared := range []string{
		"sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres",
	} {
		if !strings.Contains(message, declared) {
			t.Fatalf("the refusal does not name the declared reader %q: %s", declared, message)
		}
	}
	if strings.Index(message, "find_by_order/") > strings.Index(message, "find_by_order_from_day/") {
		t.Fatalf("the refusal lists the readers out of order: %s", message)
	}
}

// A Workspace that declares no reader cannot offer alternatives, so the refusal
// says that instead of printing an empty list.
func TestAWorkspaceWithNoReaderSaysSo(t *testing.T) {
	resources := Resources{readers: map[core.CanonicalID][]Reader{}}
	_, err := resources.ChooseNamedReader([]Rule{{ID: "sales.order_line.quantity", Attribute: "sales.order_line.quantity", Kind: "positive"}}, "anything")
	if err == nil {
		t.Fatal("a Workspace with no reader accepted one")
	}
	if !strings.Contains(err.Error(), "declares no reader") {
		t.Fatalf("the refusal does not say the Workspace declares no reader: %v", err)
	}
}
