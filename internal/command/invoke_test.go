package command

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/failure"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

func commandWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{
				ID: "sales.order",
				Attributes: []semantic.Attribute{
					{ID: "sales.order.order_id", TypeRef: "std.identifier"},
				},
			}},
			Capabilities: []semantic.Capability{{
				ID:       "sales.submit",
				Symbol:   "submit",
				Inputs:   []semantic.Parameter{{Name: "order", Type: "std.identifier"}},
				Outcomes: []semantic.Outcome{{Name: "submitted", Payload: "sales.order"}},
				Effect:   &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
			}},
		}},
		Applications: []application.Application{{
			ID:           "order_entry",
			SemanticUses: []core.CanonicalID{"sales"},
			Patterns: []application.Pattern{{
				ID:   "order_entry.order_record",
				Kind: application.PatternRecord,
				Data: "sales.order",
				Interaction: &application.Interaction{
					Items: []application.InteractionItem{{Attribute: "sales.order.order_id"}},
					Commands: []application.InteractionCommand{{
						Capability: "sales.submit",
						Inputs:     []application.CommandInputBinding{{Name: "order", Attribute: "sales.order.order_id"}},
					}},
				},
			}},
		}},
	}
}

type fakeExecutor struct {
	result Result
	err    error
}

func (f fakeExecutor) Execute(context.Context, Request) (Result, error) {
	return f.result, f.err
}

func request() Request {
	return Request{
		Application: "order_entry",
		Pattern:     "order_entry.order_record",
		Capability:  "sales.submit",
		Inputs:      map[string]string{"order": "ORD-1"},
	}
}

func executionCode(t *testing.T, err error) string {
	t.Helper()
	var execution *ExecutionError
	if !errors.As(err, &execution) {
		t.Fatalf("error is not ExecutionError: %T %v", err, err)
	}
	return execution.Code
}

func TestInvokeReturnsDeclaredOutcome(t *testing.T) {
	invoker := Invoker{
		Authorizer: ReferenceAuthorizer{},
		World:      commandWorld(),
		Executor: fakeExecutor{result: Result{
			Outcome: &semantic.Outcome{Name: "submitted", Payload: "sales.order"},
			Effect:  &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
		}},
	}
	result, err := invoker.Invoke(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome == nil || result.Outcome.Name != "submitted" {
		t.Fatalf("result=%+v", result)
	}
}

func TestInvokeRejectsIncompleteInput(t *testing.T) {
	invoker := Invoker{World: commandWorld(), Authorizer: ReferenceAuthorizer{}, Executor: fakeExecutor{}}
	invalid := request()
	invalid.Inputs = nil
	_, err := invoker.Invoke(context.Background(), invalid)
	if code := executionCode(t, err); code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("code=%s err=%v", code, err)
	}
}

func TestInvokeRequiresExecutor(t *testing.T) {
	invoker := Invoker{Authorizer: ReferenceAuthorizer{}, World: commandWorld()}
	_, err := invoker.Invoke(context.Background(), request())
	if code := executionCode(t, err); code != "COMMAND_EXECUTOR_UNAVAILABLE" {
		t.Fatalf("code=%s err=%v", code, err)
	}
}

func TestInvokeSeparatesExecutionFailure(t *testing.T) {
	invoker := Invoker{World: commandWorld(), Authorizer: ReferenceAuthorizer{}, Executor: fakeExecutor{err: errors.New("connection lost")}}
	_, err := invoker.Invoke(context.Background(), request())
	if code := executionCode(t, err); code != "COMMAND_EXECUTION_FAILED" {
		t.Fatalf("code=%s err=%v", code, err)
	}
}

// Whatever an unknown Executor reports, it may have written first: none of these
// becomes a refusal. The proven side runs against PostgreSQL.
func TestInvokeNeverTakesARefusalFromAnExecutorItCannotProve(t *testing.T) {
	denial := &ExecutionError{Code: "COMMAND_UNAUTHORIZED", Message: "revoked"}
	unknown := &ExecutionError{Code: "COMMAND_UNAUTHORIZED", Message: "revoked", EffectUnknown: true}
	confirm := func(answer error) error {
		return markRefusal(func(context.Context, *sql.Tx, Request) error { return answer }, Request{})(context.Background(), nil)
	}
	for _, c := range []struct {
		err  error
		code string
	}{
		{fmt.Errorf("save: %w", confirm(denial)), "COMMAND_EXECUTION_FAILED"},
		{&saveunit.ExpectedStateConflict{}, "COMMAND_EXECUTION_FAILED"},
		{&saveunit.SaveError{Code: "SAVE_PG_KEY_NOT_UNIQUE"}, "COMMAND_EXECUTION_FAILED"},
		{&ExecutionError{Code: "COMMAND_BUSINESS_DENIED"}, "COMMAND_EXECUTION_FAILED"},
		{&expectedInputError{}, "COMMAND_EXECUTION_FAILED"},
		{errors.New("write failed"), "COMMAND_EXECUTION_FAILED"},
		// A setting that is missing is a fault, not a refusal, and resending cannot help.
		{&saveunit.ConfigError{Code: "SAVE_PG_NO_MAPPING"}, "UNDECLARED_COMMAND_EFFECT"},
		{errors.Join(&saveunit.ConfigError{Code: "SAVE_PG_NO_MAPPING"}, unknown), "COMMAND_EXECUTION_FAILED"},
		{errors.Join(confirm(denial), unknown), "COMMAND_EXECUTION_FAILED"},
		{confirm(errors.New("could not serialize access")), "COMMAND_EXECUTION_FAILED"},
		// Not from the check: the Executor may already have written.
		{fmt.Errorf("after a write: %w", denial), "COMMAND_EXECUTION_FAILED"},
	} {
		invoker := Invoker{World: commandWorld(), Authorizer: ReferenceAuthorizer{}, Executor: fakeExecutor{err: c.err}}
		_, err := invoker.Invoke(context.Background(), request())
		if code := executionCode(t, err); code != c.code {
			t.Fatalf("code=%s want %s for %v", code, c.code, c.err)
		}
		var got *ExecutionError
		if !EffectMayBeUnknown(err) || !errors.As(err, &got) || got.Retryable() != failure.LookupFirst {
			t.Errorf("%v: want an unknown effect to look up first", err)
		}
	}
}

func TestAnUnknownEffectIsNeverProvenUnwritten(t *testing.T) {
	invoker := Invoker{Executor: PostgresDataExecutor{}}
	refusal := &saveunit.ExpectedStateConflict{}
	if !invoker.provesNothingWritten(refusal) || invoker.provesNothingWritten(errors.Join(refusal, &saveunit.SaveError{Code: "SAVE_TRANSACTION_COMMIT_FAILED", EffectUnknown: true})) {
		t.Fatal("only a refusal without an unknown effect proves nothing was written")
	}
}

func TestInvokeRejectsUndeclaredOutcome(t *testing.T) {
	invoker := Invoker{
		Authorizer: ReferenceAuthorizer{},
		World:      commandWorld(),
		Executor:   fakeExecutor{result: Result{Outcome: &semantic.Outcome{Name: "unknown", Payload: "sales.order"}}},
	}
	_, err := invoker.Invoke(context.Background(), request())
	if code := executionCode(t, err); code != "UNDECLARED_COMMAND_OUTCOME" {
		t.Fatalf("code=%s err=%v", code, err)
	}
}

func TestInvokeRejectsUnknownCommand(t *testing.T) {
	invoker := Invoker{World: commandWorld(), Authorizer: ReferenceAuthorizer{}, Executor: fakeExecutor{}}
	invalid := request()
	invalid.Capability = "sales.missing"
	_, err := invoker.Invoke(context.Background(), invalid)
	if code := executionCode(t, err); code != "COMMAND_NOT_DECLARED" {
		t.Fatalf("code=%s err=%v", code, err)
	}
}

// effectlessCommandWorld declares a capability with no DataEffect so a test
// can separate "nothing to compare" from "the executor could not say".
func effectlessCommandWorld() ir.World {
	world := commandWorld()
	world.Semantics[0].Capabilities[0].Effect = nil
	return world
}

func requestForEffectlessWorld() Request {
	return request()
}

// An entrance returns this message to the caller, so it never repeats a value.
func TestInvokeRefusesTwoVersionsWithoutRepeatingThem(t *testing.T) {
	stated := "7001"
	req := request()
	req.ExpectedVersion = &stated
	req.Inputs = map[string]string{ExpectedVersionAlias: "7002"}
	_, err := Invoker{World: commandWorld(), Authorizer: ReferenceAuthorizer{}}.Invoke(context.Background(), req)
	if executionCode(t, err) != "INVALID_COMMAND_INPUT" || !strings.Contains(err.Error(), "business version") || strings.Contains(err.Error(), "700") {
		t.Fatalf("err = %v, want the mismatch without either version", err)
	}
}
