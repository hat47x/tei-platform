package commandbinding_test

import (
	"context"
	"errors"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization/commandbinding"
	"tei/internal/semantic"
)

func TestCommandAuthorizerCanBindActionAndResourcePerTarget(t *testing.T) {
	world := authorizationCommandWorld()
	// Add a second command/capability on the same Data to the existing
	// independent command-authorization fixture. Both commands carry the same
	// complete business key input, so only the action/resource mapping can
	// distinguish the two operations and two target keys.
	world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities, semantic.Capability{
		ID:       "sales.cancel_order",
		Symbol:   "cancel_order",
		Inputs:   []semantic.Parameter{{Name: "order", Type: "std.identifier"}},
		Outcomes: []semantic.Outcome{{Name: "cancelled", Payload: "sales.order"}},
		Effect:   &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
	})
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID:   "order_entry.cancel_order",
		Kind: application.PatternCommand,
		Data: "sales.order",
		Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
			Capability: "sales.cancel_order",
			Inputs:     []application.CommandInputBinding{{Name: "order", Attribute: "sales.order.order_id"}},
		}}},
	})

	revoked := false
	store := subjectStoreFunc(func(_ context.Context, subject string) (legacyauth.User, bool, error) {
		return legacyauth.User{SubjectID: subject, LoginID: "clerk", RoleCode: "sales", Disabled: revoked}, true, nil
	})
	allowed := map[string]bool{
		"sales.submit_order|sales.order/ORD-1": true,
		"sales.cancel_order|sales.order/ORD-2": true,
	}
	authorizer := commandbinding.CommandAuthorizer{
		Subject: "user-1",
		Store:   store,
		Rule: ruleFunc(func(_ context.Context, _ legacyauth.User, action, resource string) (bool, string, error) {
			if allowed[action+"|"+resource] {
				return true, "", nil
			}
			return false, "not_authorized", nil
		}),
		Resource: func(request command.Request) string {
			return "sales.order/" + request.Inputs["order"]
		},
	}

	invoke := func(t *testing.T, executor *countingExecutor, pattern, capability, order string) error {
		t.Helper()
		invoker := command.Invoker{World: world, Executor: executor, Authorizer: authorizer}
		_, err := invoker.Invoke(context.Background(), command.Request{
			Application: "order_entry", Pattern: core.CanonicalID(pattern), Capability: core.CanonicalID(capability),
			Inputs: map[string]string{"order": order},
		})
		return err
	}
	for _, tc := range []struct {
		name       string
		pattern    string
		capability string
		order      string
		allowed    bool
	}{
		{"submit on target one", "order_entry.submit_order", "sales.submit_order", "ORD-1", true},
		{"submit on target two", "order_entry.submit_order", "sales.submit_order", "ORD-2", false},
		{"cancel on target one", "order_entry.cancel_order", "sales.cancel_order", "ORD-1", false},
		{"cancel on target two", "order_entry.cancel_order", "sales.cancel_order", "ORD-2", true},
		{"unknown target", "order_entry.submit_order", "sales.submit_order", "ORD-UNKNOWN", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			executor := &countingExecutor{}
			err := invoke(t, executor, tc.pattern, tc.capability, tc.order)
			if tc.allowed {
				if err != nil {
					t.Fatalf("allowed target+operation was refused: %v", err)
				}
				if executor.calls != 1 {
					t.Fatalf("allowed target+operation did not reach the executor: calls=%d", executor.calls)
				}
				return
			}
			var execution *command.ExecutionError
			if !errors.As(err, &execution) || execution.Code != "COMMAND_UNAUTHORIZED" {
				t.Fatalf("denied target+operation err=%v", err)
			}
			if executor.calls != 0 {
				t.Fatalf("denied target+operation reached the executor: calls=%d", executor.calls)
			}
		})
	}

	t.Run("revoked subject is refused on the next command", func(t *testing.T) {
		executor := &countingExecutor{}
		if err := invoke(t, executor, "order_entry.submit_order", "sales.submit_order", "ORD-1"); err != nil {
			t.Fatalf("allowed before revocation: %v", err)
		}
		revoked = true
		err := invoke(t, executor, "order_entry.submit_order", "sales.submit_order", "ORD-1")
		var execution *command.ExecutionError
		if !errors.As(err, &execution) || execution.Code != "COMMAND_UNAUTHORIZED" {
			t.Fatalf("revoked subject was not refused: %v", err)
		}
		if executor.calls != 1 {
			t.Fatalf("revoked subject reached the executor: calls=%d", executor.calls)
		}
	})
}

type countingExecutor struct{ calls int }

func (e *countingExecutor) Execute(context.Context, command.Request) (command.Result, error) {
	e.calls++
	return command.Result{Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"}}, nil
}
