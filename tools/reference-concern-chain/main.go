// Command reference-concern-chain runs one command boundary through the
// cross-cutting concern chain and prints the records the chain produced.
//
// The read mode (-read) uses the existing legacy authentication adapter
// (internal/security/legacyauth) as the concern handler: the guard delegates the
// decision to the same adapter a Host would use for security.authenticate, and
// this tool does not decide credentials itself. The fixtures are the synthetic
// reference values in reference/legacy-auth; they are not production
// credentials.
//
// It is a reference tool, not a product entry point. Its purpose is to show,
// with a runnable program rather than a test-only fixture, that the concerns
// attach to an existing command boundary without changing it:
//
//   - the command boundary is the existing command.Invoker, with the existing
//     command.ReferenceAuthorizer and command.MemoryUnitOfWork;
//   - the boundary is composed through commandwrap.Compose, which installs
//     commandwrap.Executor inside the existing invoker, so the transaction
//     opens after the boundary's authorization and period checks and the
//     composition conflicts are refused before the boundary runs;
//   - the records the plan produced are printed as JSON, including every
//     not-reached or skipped-unresolved entry.
//
// The tool states what it does not demonstrate: it uses a synthetic World and a
// reference executor, so a record is what a contribution reported, not proof
// that a database changed. Real PostgreSQL, real notification delivery and
// external metrics are not connected.
//
// Usage:
//
//	go run ./tools/reference-concern-chain
//	go run ./tools/reference-concern-chain -refuse
//	go run ./tools/reference-concern-chain -fail-observer
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/concern/commandwrap"
	"tei/internal/concern/securityguard"
	"tei/internal/core"
	"tei/internal/failure"
	"tei/internal/ir"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
	"tei/internal/semantic"
)

func main() {
	os.Exit(run(os.Stdout, os.Stderr, os.Args[1:]))
}

// run is the tool's body, separated so a test can call it without a process.
func run(stdout, stderr io.Writer, args []string) int {
	flags := flag.NewFlagSet("reference-concern-chain", flag.ContinueOnError)
	flags.SetOutput(stderr)
	refuse := flags.Bool("refuse", false, "make the guard refuse before the effect or the read")
	failObserver := flags.Bool("fail-observer", false, "make the required audit observer fail after the commit")
	readMode := flags.Bool("read", false, "demonstrate a read boundary: authentication, audit and metrics, with no transaction")
	login := flags.String("login", "legacy-order-editor", "read mode: login identity presented to the existing authentication adapter")
	credential := flags.String("credential", "editor-secret", "read mode: synthetic reference credential presented to the adapter")
	authDir := flags.String("legacy-auth-dir", "reference/legacy-auth", "directory holding the legacy authentication fixtures")
	subject := flags.String("subject", "subject-order-editor", "read mode: authenticated subject presented to the existing authorization adapter")
	action := flags.String("action", "browse", "read mode: action presented to the existing authorization adapter")
	resource := flags.String("resource", "order_entry.recent_orders", "read mode: resource presented to the existing authorization adapter")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *readMode {
		return runRead(stdout, stderr, readOptions{
			login:      *login,
			credential: *credential,
			fixtureDir: *authDir,
			subject:    *subject,
			action:     *action,
			resource:   *resource,
		})
	}

	world := referenceWorld()
	plan, err := buildPlan(*refuse, *failObserver)
	if err != nil {
		fmt.Fprintf(stderr, "concern plan: %v\n", err)
		return 1
	}
	sink := &captureSink{}
	unit := &command.MemoryUnitOfWork{}
	engine := concern.Engine{
		Plan:       plan,
		UnitOfWork: commandwrap.UnitOfWork{Next: unit},
		Sink:       sink,
		Now:        fixedClock(time.Millisecond),
	}
	// The boundary is composed through commandwrap.Compose, not assembled by
	// hand. Compose refuses the declarations a manual composition would leave
	// unchecked (an authorization contribution, a second transaction provider,
	// a plan that requires a transaction with no engine unit of work, and a
	// required record with no usable sink) before the boundary runs.
	inner := command.Invoker{
		World:      world,
		Executor:   command.ReferenceExecutor{World: world},
		Authorizer: command.ReferenceAuthorizer{},
	}
	invoke, err := commandwrap.Compose(inner, engine)
	if err != nil {
		fmt.Fprintf(stderr, "concern composition: %v\n", err)
		return 1
	}
	request := command.Request{
		Application: "order_entry",
		Pattern:     "order_entry.order_record",
		Capability:  "sales.submit",
		Inputs:      map[string]string{"order": "ORD-1"},
	}
	result, invokeErr := invoke(context.Background(), request)
	commits, rollbacks := unit.Counts()
	output := outputEnvelope{
		Mode:                 "command",
		Operation:            "order_entry/order_entry.order_record#sales.submit",
		Records:              sink.records,
		AuthorizationMode:    string(result.AuthorizationMode),
		EffectReported:       result.Effect != nil,
		TransactionCommits:   commits,
		TransactionRollbacks: rollbacks,
		Limits:               concern.AuthorityLimits(),
	}
	if invokeErr != nil {
		output.Failure = describeFailure(invokeErr)
	}
	return writeEnvelope(stdout, stderr, output, invokeErr != nil)
}

// outputEnvelope is what the tool prints: the concern evidence, the existing
// boundary's own answer, and the failure when one was reported.
type outputEnvelope struct {
	Mode                 string           `json:"mode"`
	Operation            string           `json:"operation"`
	Records              []concern.Record `json:"records"`
	AuthorizationMode    string           `json:"authorizationMode,omitempty"`
	EffectReported       bool             `json:"effectReported"`
	TransactionCommits   int              `json:"transactionCommits"`
	TransactionRollbacks int              `json:"transactionRollbacks"`
	Failure              *failureSummary  `json:"failure,omitempty"`
	ReadRows             int              `json:"readRows,omitempty"`
	Limits               []string         `json:"authorityLimits"`
}

// failureSummary is the shared failure contract projected for a reader.
//
// The cause chain is projected too. The existing command boundary wraps an
// executor's failure as COMMAND_EXECUTION_FAILED; the concern chain's own code
// (a guard refusal, for example) survives in the cause, and a reader that only
// sees the outer code would lose the guard's classification.
type failureSummary struct {
	Code          string          `json:"code"`
	Message       string          `json:"message"`
	Kind          string          `json:"kind"`
	Retryable     string          `json:"retryable"`
	EffectUnknown bool            `json:"effectUnknown"`
	Cause         *failureSummary `json:"cause,omitempty"`
}

func describeFailure(err error) *failureSummary {
	classified, ok := failure.AsFailure(err)
	if !ok {
		return &failureSummary{Message: err.Error()}
	}
	summary := &failureSummary{
		Code:          classified.FailureCode(),
		Message:       classified.FailureMessage(),
		Kind:          string(classified.Kind()),
		Retryable:     string(classified.Retryable()),
		EffectUnknown: classified.HasEffectUnknown(),
	}
	if cause, isClassified := failure.AsFailure(classified.FailureCause()); isClassified {
		summary.Cause = describeFailure(cause)
	}
	return summary
}

// runRead demonstrates the same foundation on a boundary that has no
// transaction: the read path. Authentication runs before the read; the audit
// and metrics observers run after it; the operation reports no effect.
//
// This is the generic engine path, not the command adapter. There is no existing
// command boundary to wrap, so a guard refusal keeps its own code and
// classification instead of being re-wrapped as COMMAND_EXECUTION_FAILED.
func runRead(stdout, stderr io.Writer, options readOptions) int {
	plan, err := buildReadPlan(options)
	if err != nil {
		fmt.Fprintf(stderr, "concern plan: %v\n", err)
		return 1
	}
	sink := &captureSink{}
	engine := concern.Engine{Plan: plan, Sink: sink, Now: fixedClock(time.Millisecond)}
	var rows []string
	_, readErr := engine.Run(context.Background(), concern.Operation{
		Name: "read/order_entry.recent_orders",
		Reads: map[string]string{
			"from":       "2026-09-01",
			"login":      options.login,
			"credential": options.credential,
			"subject":    options.subject,
			"action":     options.action,
			"resource":   options.resource,
		},
	}, func(context.Context) (concern.Outcome, error) {
		read, err := readRecentOrders()
		if err != nil {
			return concern.Outcome{}, err
		}
		rows = read
		// A read reports no effect: it observed rows, it did not change them.
		return concern.Outcome{EffectApplied: false}, nil
	})
	output := outputEnvelope{
		Mode:      "read",
		Operation: "read/order_entry.recent_orders",
		Records:   sink.records,
		ReadRows:  len(rows),
		Limits:    concern.AuthorityLimits(),
	}
	if readErr != nil {
		output.Failure = describeFailure(readErr)
	}
	return writeEnvelope(stdout, stderr, output, readErr != nil)
}

// readRecentOrders is the read boundary the plan wraps. It returns reference
// rows; nothing here touches a database.
func readRecentOrders() ([]string, error) {
	return []string{"1001", "1002"}, nil
}

// readOptions is what the read mode presents to the existing authentication
// adapter.
type readOptions struct {
	login      string
	credential string
	fixtureDir string
	// subject / action / resource are what the existing authorization adapter
	// decides on. In a real Host the subject comes from the authenticated
	// identity, not from a request field; the flag exists so the reference tool
	// can present a concrete case.
	subject  string
	action   string
	resource string
}

// resolveFixtureDir finds the fixture directory. The default is relative to the
// repository root; a test runs with the package directory as its working
// directory, so the same name is also tried one directory family up.
func resolveFixtureDir(dir string) string {
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	if _, err := os.Stat(filepath.Join("..", "..", dir)); err == nil {
		return filepath.Join("..", "..", dir)
	}
	return dir
}

// buildReadPlan declares the read plan: authentication before the read, an audit
// record and metrics after it, and no transaction (a read opens none).
//
// The authentication guard is backed by the existing legacy authentication
// adapter. The plan does not carry a reference credential check of its own.
func buildReadPlan(options readOptions) (concern.Plan, error) {
	store, err := legacyauth.LoadFixtureStore(filepath.Join(resolveFixtureDir(options.fixtureDir), "users.json"))
	if err != nil {
		return concern.Plan{}, err
	}
	authentication := securityguard.Authentication(
		legacyauth.Adapter{Store: store, Verifier: referenceCredentialVerifier{}},
		legacyauth.AuthenticationCapability,
		"authenticated",
		func(operation concern.Operation) (any, error) {
			return legacyauth.Input{LoginID: operation.Reads["login"], Credential: operation.Reads["credential"]}, nil
		},
	)
	authentication.DenialReason = func(payload any) string {
		if denial, ok := payload.(legacyauth.AuthenticationDenial); ok {
			return denial.Reason
		}
		return ""
	}
	rule, err := legacyauthorization.LoadFixtureRule(filepath.Join(resolveFixtureDir(options.fixtureDir), "authorization.json"))
	if err != nil {
		return concern.Plan{}, err
	}
	authorization := securityguard.Authorization(
		legacyauthorization.Adapter{Store: store, Rule: rule, Now: capstoneFixedNowForTool},
		legacyauthorization.AuthorizationCapability,
		"allowed",
		func(operation concern.Operation) (any, error) {
			return legacyauthorization.Input{
				SubjectID: operation.Reads["subject"],
				Action:    operation.Reads["action"],
				Resource:  operation.Reads["resource"],
			}, nil
		},
	)
	authorization.DenialReason = func(payload any) string {
		if denial, ok := payload.(legacyauthorization.AuthorizationDenial); ok {
			return denial.Reason
		}
		return ""
	}
	return concern.Resolve([]concern.Contribution{
		{
			ID:       "authentication",
			Kind:     concern.KindAuthentication,
			Join:     concern.JoinBeforeEffect,
			Role:     concern.RoleGuard,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  authentication,
		},
		{
			ID:       "authorization",
			Kind:     concern.KindAuthorization,
			Join:     concern.JoinBeforeEffect,
			Role:     concern.RoleGuard,
			Order:    1,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  authorization,
		},
		{
			ID:       "read-audit",
			Kind:     concern.KindAudit,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  concern.HandlerFunc(staticHandler("read-logged", nil, "")),
		},
		{
			ID:       "read-metrics",
			Kind:     concern.KindMetrics,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    1,
			Required: false,
			Contract: "tei.concern/v1",
			Handler: concern.HandlerFunc(func(context.Context, concern.Operation) (concern.Observation, error) {
				return concern.Observation{Code: "read-counted", Counts: map[string]int64{"reads": 1}}, nil
			}),
		},
	})
}

// writeEnvelope encodes and prints the envelope, returning the process code.
func writeEnvelope(stdout, stderr io.Writer, output outputEnvelope, failed bool) int {
	encoded, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "encode output: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, string(encoded))
	if failed {
		return 1
	}
	return 0
}

// captureSink keeps the records so the tool can print them.
type captureSink struct {
	records []concern.Record
}

func (s *captureSink) Emit(_ context.Context, records []concern.Record) error {
	s.records = append(s.records, records...)
	return nil
}

// fixedClock gives each call a fixed 1ms step so the printed durations are
// deterministic. It measures the handler, not the provider.
func fixedClock(step time.Duration) func() time.Time {
	current := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	return func() time.Time {
		at := current
		current = current.Add(step)
		return at
	}
}

// buildPlan declares the reference plan. The contributions are reference
// implementations: an inspection guard, a prepared audit record, the
// transaction boundary, an outcome audit record and a metrics observer.
func buildPlan(refuse, failObserver bool) (concern.Plan, error) {
	inspectionErr := error(nil)
	if refuse {
		inspectionErr = referenceRefusal{code: "REFERENCE_INSPECTION_REFUSED"}
	}
	auditErr := error(nil)
	if failObserver {
		auditErr = referenceTechnicalFailure{code: "REFERENCE_AUDIT_STORE_UNAVAILABLE"}
	}
	return concern.Resolve([]concern.Contribution{
		{
			ID:       "inspection",
			Kind:     concern.KindInspection,
			Join:     concern.JoinBeforeEffect,
			Role:     concern.RoleGuard,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  concern.HandlerFunc(staticHandler("inputs-ok", inspectionErr, "")),
		},
		{
			ID:       "prepared-audit",
			Kind:     concern.KindAudit,
			Join:     concern.JoinBeforeEffect,
			Role:     concern.RoleGuard,
			Order:    1,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  concern.HandlerFunc(staticHandler("prepared", nil, "")),
		},
		{
			ID:       "transaction",
			Kind:     concern.KindTransaction,
			Join:     concern.JoinTransaction,
			Role:     concern.RoleBoundary,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  concern.HandlerFunc(staticHandler("boundary-ok", nil, "")),
		},
		{
			ID:       "outcome-audit",
			Kind:     concern.KindAudit,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  concern.HandlerFunc(staticHandler("audited", auditErr, "")),
		},
		{
			ID:       "metrics",
			Kind:     concern.KindMetrics,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    1,
			Required: false,
			Contract: "tei.concern/v1",
			Handler: concern.HandlerFunc(func(context.Context, concern.Operation) (concern.Observation, error) {
				return concern.Observation{Code: "counted", Counts: map[string]int64{"commands": 1}}, nil
			}),
		},
		{
			ID:       "notification",
			Kind:     concern.KindNotification,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    2,
			Required: false,
			Contract: "tei.concern/v1",
			Handler:  concern.HandlerFunc(staticHandler("delivered", nil, concern.DeliveryNotAttempted)),
		},
	})
}

// capstoneFixedNowForTool pins the clock for the existing authorization adapter
// so the reference decision does not change with the wall clock. The fixtures
// are valid in 2026.
func capstoneFixedNowForTool() time.Time {
	return time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
}

// referenceCredentialVerifier checks the synthetic reference credentials the
// fixture users declare by credential_ref. It is a reference adapter for the
// fixtures, not a production credential check.
type referenceCredentialVerifier struct{}

func (referenceCredentialVerifier) Verify(_ context.Context, credentialRef, presented string) (bool, error) {
	expected := map[string]string{
		"credential-ref://legacy/order-editor":   "editor-secret",
		"credential-ref://legacy/order-viewer":   "viewer-secret",
		"credential-ref://legacy/order-locked":   "locked-secret",
		"credential-ref://legacy/order-disabled": "disabled-secret",
	}
	value, known := expected[credentialRef]
	return known && value == presented, nil
}

// staticHandler builds a handler that reports a fixed answer.
func staticHandler(code string, err error, delivery string) func(context.Context, concern.Operation) (concern.Observation, error) {
	return func(context.Context, concern.Operation) (concern.Observation, error) {
		return concern.Observation{Code: code, Delivery: delivery}, err
	}
}

// referenceRefusal is a classified reference refusal (business rejection).
type referenceRefusal struct{ code string }

func (r referenceRefusal) Error() string                  { return r.code + ": refused" }
func (r referenceRefusal) FailureCode() string            { return r.code }
func (r referenceRefusal) FailureMessage() string         { return "refused" }
func (r referenceRefusal) FailureCause() error            { return nil }
func (r referenceRefusal) Kind() failure.Kind             { return failure.BusinessRejection }
func (r referenceRefusal) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (r referenceRefusal) HasEffectUnknown() bool         { return false }

var _ failure.Failure = referenceRefusal{}

// referenceTechnicalFailure is a classified reference technical failure.
type referenceTechnicalFailure struct{ code string }

func (r referenceTechnicalFailure) Error() string                  { return r.code + ": unavailable" }
func (r referenceTechnicalFailure) FailureCode() string            { return r.code }
func (r referenceTechnicalFailure) FailureMessage() string         { return "unavailable" }
func (r referenceTechnicalFailure) FailureCause() error            { return nil }
func (r referenceTechnicalFailure) Kind() failure.Kind             { return failure.TechnicalFailure }
func (r referenceTechnicalFailure) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (r referenceTechnicalFailure) HasEffectUnknown() bool         { return false }

var _ failure.Failure = referenceTechnicalFailure{}

// referenceWorld is the minimal World shape the command boundary's own tests
// use: one application, one record pattern, one capability that declares an
// update effect and one outcome.
func referenceWorld() ir.World {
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
