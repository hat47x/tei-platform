package mdpverify

import (
	"context"
	"database/sql"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/effectcommit"
	effectpostgres "tei/internal/security/effectcommit/postgres"
	"tei/internal/security/effectcommit/submit"
	"tei/internal/security/legacyauthorization"
	"tei/internal/semantic/capabilityinvoke"
)

// TestHandwrittenNotifyCommitAnswerLossIsNotSuccess covers the response-loss
// limit the objective asks to return to the specification: when the commit
// succeeded but its answer was lost, the call must not become a business
// success, and the stored result must be recoverable by the same OperationID.
//
// The wrapper below commits for real and then reports failure, which is exactly
// the ambiguous case. Recovery uses Lookup, not a second Execute.
func TestHandwrittenNotifyCommitAnswerLossIsNotSuccess(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader := independentReader(t, dsn)

	world, resolver := loadWorld(t)
	ensureTables(t, writer, world)
	seedFixture(t, writer)

	dsnURL := dsnForDatabase(t, dsn, fixtureDatabase)
	pool, err := pgxpool.New(context.Background(), dsnURL)
	if err != nil {
		t.Fatalf("open effect pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(context.Background(), effectSchemaDDL()); err != nil {
		t.Fatalf("install effect schema: %v", err)
	}
	inner, err := newNotifyFixtureFromPool(t, pool)
	if err != nil {
		t.Fatalf("build effect provider: %v", err)
	}

	losing := effectcommit.Runner{Provider: ackLossProvider{inner: inner.provider}}
	adapter := &handwrittenNotifyAdapter{runner: losing, grant: inner.grant}
	bindings := handwrittenBindings{adapter: adapter}
	request := notifyRequest{StudentID: 303, Notification: "N-303", Channel: "email"}

	invocation, err := resolver.InvokeCapability(context.Background(), applicationID, notifyCapability, bindings, request)
	if err == nil {
		t.Fatalf("a lost commit answer became a business success: %+v", invocation.Result)
	}
	// The typed uncertainty must survive the capability boundary: the caller can
	// still ask whether the effect was stored.
	var uncertain *effectcommit.CommitUncertainError
	if !asCommitUncertain(err, &uncertain) {
		t.Fatalf("the lost answer did not stay a commit-uncertain error: %v", err)
	}

	// The effect and the receipt really were stored: the loss was only in the
	// answer. An independent read must show the row, and the record must exist.
	var stored int
	if err := reader.QueryRow(
		`SELECT count(*) FROM public.school_notifications WHERE notification_id='N-303'`,
	).Scan(&stored); err != nil {
		t.Fatalf("independent read after the lost answer: %v", err)
	}
	if stored != 1 {
		t.Fatalf("the committed-but-unanswered effect stored %d rows", stored)
	}

	recovery := &handwrittenNotifyAdapter{runner: effectcommit.Runner{Provider: inner.provider}, grant: inner.grant}
	lookup, err := recovery.lookupNotify(context.Background(), request)
	if err != nil {
		t.Fatalf("lookup after the lost answer: %v", err)
	}
	if lookup.Disposition != submit.Replayed {
		t.Fatalf("lookup disposition=%s, want replayed", lookup.Disposition)
	}

	// A new attempt with a new OperationID would be a new send: this harness does
	// not do that, and the specification must not present that as recovery.
	t.Log("case 3 limit: after a lost commit answer the outcome is unknown, not a refusal; " +
		"recovery is Lookup with the same OperationID, which observes the receipt but does not prove the " +
		"external effect was observed by its receiver")
}

// newNotifyFixtureFromPool wires the effectcommit provider over an existing pool.
func newNotifyFixtureFromPool(t *testing.T, pool *pgxpool.Pool) (*notifyFixture, error) {
	t.Helper()
	provider, err := effectpostgres.NewWithTrustedOwnerRoutine(pool, effectSchema)
	if err != nil {
		return nil, err
	}
	epochs := legacyauthorization.AuthorityEpochs{Source: "mdp-authority", SubjectLink: 1, Membership: 1, Policy: 1}
	return &notifyFixture{
		pool:     pool,
		provider: provider,
		runner:   effectcommit.Runner{Provider: provider},
		grant: legacyauthorization.AuthorizationGrant{
			SubjectID: "legacy-editor",
			Action:    "execute",
			Resource:  notifyCapability,
			Epochs:    &epochs,
		},
	}, nil
}

// asCommitUncertain reports whether err carries a commit-uncertain cause.
func asCommitUncertain(err error, target **effectcommit.CommitUncertainError) bool {
	for err != nil {
		if typed, ok := err.(*effectcommit.CommitUncertainError); ok {
			*target = typed
			return true
		}
		unwrapper, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = unwrapper.Unwrap()
	}
	return false
}

var _ = capabilityinvoke.ResultOutcome
