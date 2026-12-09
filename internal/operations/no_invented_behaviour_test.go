package operations

import (
	"os"
	"testing"
)

// notDerived is the single value every projection uses for a field whose meaning
// no declaration supplies. It is spelled here so the cross-projection guard can
// name it once instead of repeating the literal per assertion.
const notDerived = "not-derived"

// TestNoProjectionInventsConnectionBehaviour is the safety guard for the rule the
// whole projection family exists to keep: when a declaration is silent about how
// something is reached, the projection must say so and must not guess.
//
// Every projection was written under that rule and each has its own test for its
// own fields. What was missing is a check that runs all of them and asserts the
// rule holds across the family. Without it, a later change could start deriving a
// destination from a capability ID, or a retry rule from an effect kind, and only
// that projection's own test would be in a position to notice.
//
// The guard checks the fields that state connection behaviour, because those are
// the ones a guess would turn into a claim: a guessed endpoint reads as a
// deployed endpoint, and a guessed credential reads as permission to call.
func TestNoProjectionInventsConnectionBehaviour(t *testing.T) {
	t.Run("integration-surface", func(t *testing.T) {
		for name, root := range map[string]string{
			"first-integration": firstIntegrationRoot,
			"stock-ledger":      stockLedgerRoot,
		} {
			surface, err := IntegrationSurfaceWorkspace(root, "")
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if len(surface.Connections) == 0 {
				t.Fatalf("%s: declares no connection to check", name)
			}
			for _, connection := range surface.Connections {
				delivered := connection.Delivery
				for field, value := range map[string]string{
					"destination":     delivered.Destination,
					"messageFormat":   delivered.MessageFormat,
					"authentication":  delivered.Authentication,
					"retry":           delivered.Retry,
					"idempotencyKey":  delivered.IdempotencyKey,
					"deliveryReceipt": delivered.DeliveryReceipt,
				} {
					if value != notDerived {
						t.Fatalf("%s: %s.%s=%q; an effect rule states what runs, not how it is "+
							"reached, so this field must stay %q",
							name, connection.RuleID, field, value, notDerived)
					}
				}
				if delivered.Reason == "" {
					t.Fatalf("%s: %s states no reason for the not-derived delivery fields",
						name, connection.RuleID)
				}
			}
		}
	})

	t.Run("event-envelope", func(t *testing.T) {
		surface, err := EventEnvelopeWorkspace(lowcodeRoot, "order_entry")
		if err != nil {
			t.Fatalf("%v", err)
		}
		if len(surface.Events) == 0 {
			t.Fatal("the example declares no event to check")
		}
		for _, event := range surface.Events {
			transport := event.Transport
			for field, value := range map[string]string{
				"channel":       transport.Channel,
				"destination":   transport.Destination,
				"messageFormat": transport.MessageFormat,
				"delivery":      transport.Delivery,
			} {
				if value != notDerived {
					t.Fatalf("%s.%s=%q; a hook states what a step produces, not where it is "+
						"delivered, so this field must stay %q", event.Pattern, field, value, notDerived)
				}
			}
			if transport.Reason == "" {
				t.Fatalf("%s states no reason for the not-derived transport fields", event.Pattern)
			}
		}
	})

	t.Run("data-linkage", func(t *testing.T) {
		for name, root := range map[string]string{
			"reference":    referenceRoot,
			"stock-ledger": stockLedgerRoot,
		} {
			surface, err := DataLinkageWorkspace(root, "")
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if len(surface.Links) == 0 {
				t.Fatalf("%s: declares no link to check", name)
			}
			for _, link := range surface.Links {
				if link.Provider.Host != notDerived {
					t.Fatalf("%s: %s.host=%q; no declaration names the host serving an instance",
						name, link.Alias, link.Provider.Host)
				}
				if link.Provider.Reachable != notDerived {
					t.Fatalf("%s: %s.reachable=%q; no declaration states that a connection succeeds",
						name, link.Alias, link.Provider.Reachable)
				}
				if link.Provider.Reason == "" {
					t.Fatalf("%s: %s states no reason for the not-derived provider fields",
						name, link.Alias)
				}
			}
		}
	})

	t.Run("operation-api", func(t *testing.T) {
		document, err := OperationAPIWorkspace(referenceRoot, "order_entry", "order_entry.update.sales.order")
		if err != nil {
			t.Fatalf("%v", err)
		}
		transport := document.XTeiTransport
		if transport.Binding != notDerived {
			t.Fatalf("x-tei-transport.binding=%q; the contract declares no route or verb, "+
				"so this must stay %q", transport.Binding, notDerived)
		}
		if transport.Security != notDerived {
			t.Fatalf("x-tei-transport.security=%q; the contract declares no security scheme, "+
				"so this must stay %q", transport.Security, notDerived)
		}
		if transport.Reason == "" {
			t.Fatal("x-tei-transport states no reason for the not-derived fields")
		}
	})

	t.Run("application-api", func(t *testing.T) {
		document, err := ApplicationAPIWorkspace(referenceRoot, "order_entry")
		if err != nil {
			t.Fatalf("%v", err)
		}
		if len(document.Operations) == 0 {
			t.Fatal("the application document lists no operation to check")
		}
		for _, operation := range document.Operations {
			if operation.Transport.Binding != notDerived {
				t.Fatalf("%s: x-tei-transport.binding=%q; the contract declares no route or verb, "+
					"so this must stay %q", operation.Operation, operation.Transport.Binding, notDerived)
			}
			if operation.Transport.Security != notDerived {
				t.Fatalf("%s: x-tei-transport.security=%q; the contract declares no security scheme, "+
					"so this must stay %q", operation.Operation, operation.Transport.Security, notDerived)
			}
		}
	})

	t.Run("external-utilization", func(t *testing.T) {
		body, err := os.ReadFile(ekiSnapshotPath)
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}
		contract, err := ReadExternalContract(body)
		if err != nil {
			t.Fatalf("%v", err)
		}
		surface := DeriveExternalUtilizationSurface(contract)
		for _, operation := range surface.Operations {
			if len(operation.Requirements) == 0 {
				t.Fatalf("%s %s states no requirement", operation.Method, operation.Path)
			}
			for _, requirement := range operation.Requirements {
				if requirement.Source != notDerived {
					t.Fatalf("%s %s.%s source=%q; no TEI declaration supplies a base URL, a "+
						"credential, a timeout or a retry rule, so this must stay %q",
						operation.Method, operation.Path, requirement.Kind, requirement.Source, notDerived)
				}
				if requirement.Detail == "" {
					t.Fatalf("%s %s.%s states no reason", operation.Method, operation.Path, requirement.Kind)
				}
			}
		}
	})
}
