package command

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"tei/internal/failure"
	"tei/internal/saveunit"
)

// Expected-state and business-version refusals are deterministic input errors.
// They happen before any Store write, so the command boundary must classify
// them as INVALID_COMMAND_INPUT / business rejection / not retryable rather
// than as a retryable COMMAND_EXECUTION_FAILED technical failure. The
// zero-valued *sql.DB is never reached: each case fails while building the
// save change's preconditions.
func TestInvalidExpectedPreconditionsAreInvalidCommandInputs(t *testing.T) {
	world := loadVersionedStoreWorld(t)
	mappings, err := PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatalf("derive mappings: %v", err)
	}
	store, err := saveunit.NewPostgresStore(&sql.DB{}, WorldSemantics{World: world}, mappings)
	if err != nil {
		t.Fatalf("create the store: %v", err)
	}
	invoker := Invoker{
		World:      world,
		Executor:   PostgresDataExecutor{World: world, Store: store},
		UnitOfWork: &MemoryUnitOfWork{},
		Periods:    NewMemoryPeriodState(),
		Authorizer: AllowListAuthorizer{versionTestUpdate},
	}
	version := "7"
	badVersion := "not-a-number"

	cases := []struct {
		name            string
		inputs          map[string]string
		expectedState   map[string]*string
		expectedVersion *string
	}{
		{
			name: "expected attribute outside the Data",
			inputs: map[string]string{
				"order_id": "9001", "status": "closed",
				"expected:status": "open", "expected:bogus": "x",
			},
			expectedVersion: &version,
		},
		{
			name: "expected attribute has no mapped column",
			inputs: map[string]string{
				"order_id": "9001", "status": "closed",
				"expected:status": "open", "expected:sales.order.customerId": "42",
			},
			expectedVersion: &version,
		},
		{
			name: "missing business version",
			inputs: map[string]string{
				"order_id": "9001", "status": "closed",
				"expected:status": "open",
			},
		},
		{
			name: "business version is not an integer counter",
			inputs: map[string]string{
				"order_id": "9001", "status": "closed",
				"expected:status": "open",
			},
			expectedVersion: &badVersion,
		},
		{
			name: "expected state disagrees between the two input sources",
			inputs: map[string]string{
				"order_id": "9001", "status": "closed",
				"expected:status": "open",
			},
			expectedState:   map[string]*string{"status": ptr("closed")},
			expectedVersion: &version,
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := invoker.Invoke(context.Background(), Request{
				Application:     versionTestApplication,
				Pattern:         versionTestPattern,
				Capability:      versionTestUpdate,
				Inputs:          test.inputs,
				ExpectedState:   test.expectedState,
				ExpectedVersion: test.expectedVersion,
			})
			if err == nil {
				t.Fatal("the invalid precondition was accepted")
			}
			var execution *ExecutionError
			if !errors.As(err, &execution) {
				t.Fatalf("err=%T %v, want an ExecutionError", err, err)
			}
			if execution.Code != "INVALID_COMMAND_INPUT" {
				t.Fatalf("code=%s, want INVALID_COMMAND_INPUT; message=%s", execution.Code, execution.Message)
			}
			if execution.Kind() != failure.BusinessRejection {
				t.Fatalf("kind=%v, want business rejection", execution.Kind())
			}
			if execution.Retryable() != failure.NotRetryable {
				t.Fatalf("retryable=%v, want not-retryable", execution.Retryable())
			}
			if execution.EffectUnknown {
				t.Fatal("a precondition refusal was marked as an unknown effect")
			}
		})
	}
}
