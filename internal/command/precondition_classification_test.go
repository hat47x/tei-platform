package command

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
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
	unit := &MemoryUnitOfWork{}
	invoker := Invoker{
		World:      world,
		Executor:   PostgresDataExecutor{World: world, Store: store},
		UnitOfWork: unit,
		Periods:    NewMemoryPeriodState(),
		Authorizer: AllowListAuthorizer{versionTestUpdate, versionTestCreate},
	}
	version := "7"
	badVersion := "not-a-number"

	cases := []struct {
		name            string
		capability      core.CanonicalID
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
		{
			name: "reserved version input is not an integer counter",
			inputs: map[string]string{
				"order_id": "9001", "status": "closed",
				"expected:status": "open", "expected_version": "not-a-number",
			},
		},
		{
			name: "the same expected attribute is named by its local and canonical names with different values",
			inputs: map[string]string{
				"order_id": "9001", "status": "closed", "expected_version": "7",
				"expected:status": "open", "expected:sales.order.status": "won",
			},
		},
		{
			name: "reserved expected-state version disagrees with the stated version",
			inputs: map[string]string{
				"order_id": "9001", "status": "closed",
				"expected_version": "7", "expected:revision": "8",
			},
		},
		{
			name:       "a create states a reserved expectation",
			capability: versionTestCreate,
			inputs: map[string]string{
				"order_id": "9100", "status": "open", "order_date": "2026-12-07", "expected_version": "0",
			},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			capability := test.capability
			if capability == "" {
				capability = versionTestUpdate
			}
			commitsBefore, _ := unit.Counts()
			result, err := invoker.Invoke(context.Background(), Request{
				Application:     versionTestApplication,
				Pattern:         versionTestPattern,
				Capability:      capability,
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
			if strings.Contains(execution.Message, badVersion) {
				t.Fatalf("message=%s repeats the value", execution.Message)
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
			if EffectMayBeUnknown(err) {
				t.Fatal("a precondition refusal has an effect-unknown cause")
			}
			if result.Effect != nil || result.Outcome != nil || len(result.Applied) != 0 {
				t.Fatalf("result=%+v, want no effect, outcome or applied operation", result)
			}
			if commitsAfter, _ := unit.Counts(); commitsAfter != commitsBefore {
				t.Fatalf("commits=%d before=%d, want the precondition refusal to commit nothing", commitsAfter, commitsBefore)
			}
		})
	}
}
