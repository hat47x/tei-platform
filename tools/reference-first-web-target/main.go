//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/semantic/validationeval"
	"tei/internal/validation"
	"tei/internal/workspace"
	"tei/tools/internal/postgresdb"
)

// readDSNEnv names the environment variable that carries the PostgreSQL
// connection string for the Web read. It is the same variable the PostgreSQL
// suite already exports for this target, and it is deliberately not a flag
// value: a connection string on argv is visible in process listings and logs.
const readDSNEnv = "TEI_WEB_READ_PG_DSN"

// workspaceOperatorSet resolves what a rule decided by a declared operator is
// answered with: the declarations the loaded World carries and the
// implementation the Workspace's own manifest selected. A selection this
// binary cannot carry, or two selections for one operator, is an error here
// rather than a per-request fallback.
func workspaceOperatorSet(loaded workspace.Result) (validationeval.Operators, error) {
	selected := make([]validationeval.ImplementationSelection, 0, len(loaded.OperatorImplementations))
	for _, selection := range loaded.OperatorImplementations {
		selected = append(selected, validationeval.ImplementationSelection{
			Operator:       core.CanonicalID(selection.Operator),
			Implementation: selection.Implementation,
		})
	}
	implementations, err := validationeval.ResolveImplementations(
		selected,
		validationeval.BuiltinImplementations(),
		nil,
	)
	if err != nil {
		return validationeval.Operators{}, err
	}
	return validationeval.Operators{
		Declared:        driver.NewResolver(loaded.World).Operators(),
		Implementations: implementations,
	}, nil
}

func main() {
	// The shipped CLI is the development server: it loads and validates the
	// workspace, and authorizes each effect with the standard hostEffect.
	if err := runWebTarget(context.Background(), webHostWiring{stopOnSignal: true}, os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// runCombinedWebTarget remains the existing embedding entry point.
func runCombinedWebTarget(ctx context.Context, args []string) error {
	return runWebTarget(ctx, webHostWiring{}, args)
}

func runWebTarget(ctx context.Context, wiring webHostWiring, args []string) error {
	if len(args) > 0 && args[0] == "oidc-browser" {
		return runOIDCBrowser(ctx, wiring.stopOnSignal, args[1:])
	}
	return runCombinedWebTargetWithHost(ctx, wiring, args)
}

// webHostWiring is what an embedding Host (or a test acting as one) may add.
// The shipped CLI sets only stopOnSignal: it cannot
// select a real store, so it cannot write business state.
type webHostWiring struct {
	// stopOnSignal finishes the accepted requests and then returns when this
	// process is told to stop. An embedding Host owns its own signals.
	stopOnSignal bool
	// hostEffect is checked right before each state change with the
	// authenticated subject and the resource ("order/<id>"). It is where a
	// Host plugs in production IAM. nil keeps the standard implementation,
	// which re-derives authorization from the legacy authorization files.
	// Return errHostEffectDenied (wrapped is fine) for a denial; any other
	// error is reported as HOST_EFFECT_GRANT_UNAVAILABLE.
	//
	// A declared update keyed by anything but an order or order line passes the
	// resource "<Data ID>/<label>=<value>" instead. When a key value holds "/",
	// it is "<Data ID>/escaped/<label>=<value>" with "%" and "/" inside the
	// value written "%25" and "%2F". It runs no standard check when nil, and
	// reports an error as TARGET_PERMISSION_UNAVAILABLE.
	// A declared create passes the resource "<Data ID>": its row has no name yet.
	hostEffect func(ctx context.Context, subjectID, resourceID string) error
	// confirmEffect asks the same question as hostEffect once more, first in the
	// transaction that saves a declared update, so a permission revoked after
	// hostEffect cannot reach the commit. It needs the permission in the same
	// database: read it through tx and lock its row (FOR UPDATE; section 14
	// of COMMAND_BOUNDARY_SAFETY_2026-11.md says when FOR SHARE will do), and make
	// every revocation update or delete that row. Do not commit tx. nil checks nothing:
	// a revocation after the decision then applies from the next request.
	// It covers -declared-update-config routes only, not submitStore; the Host
	// refuses to start when an already composed declared update would skip it.
	confirmEffect func(ctx context.Context, tx *sql.Tx, subjectID, resourceID string) error
	// submitStore makes the order_entry submit Command write real state.
	submitStore orderSubmitStore
	// browse replaces the fixed-row browse executor of the order_entry read
	// runner, for both the read endpoint and the read the submit Command
	// validates. nil keeps the fixture.
	browse driver.BrowseQueryExecutor
	// wrapCommandRead wraps the read the submit Command validates. Tests use
	// it to present a changed synthetic fixture row; it is not a Provider.
	wrapCommandRead func(readScenarioRunner) readScenarioRunner
	// readDatabase serves the order-line read from a real PostgreSQL instance,
	// using the Workspace's own accepted SQL realization inside a read-only
	// transaction per execution. nil keeps the fixture rows, which is what the
	// shipped CLI does because it cannot select a database.
	readDatabase *sql.DB
	// readDatabaseError is set when a database was requested but the read could
	// not be built. Publishing HTTP with a fixture in its place would show a page
	// that claims a read it did not make, so the host refuses instead.
	readDatabaseError error
	// declaredUpdate is the one already-composed, Host-protected declared
	// update route an embedding Host attaches to this Target's normal server.
	// nil leaves the shipped Target unchanged.
	declaredUpdate *declaredUpdateWiring
	// declaredUpdates are the additional declared operations this same normal
	// server mounts. Each is composed behind its own existing Host boundary;
	// the routes differ, so one server can select an operation by its declared
	// route. A nil slice keeps the existing one-operation wiring unchanged.
	declaredUpdates []*declaredUpdateWiring
}

type declaredUpdateWiring struct {
	resultHandler http.Handler
	closeWriter   func()
	Route         string
	Handler       http.Handler
}

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

// bindCommandToSelectedRead gives the HTTP read and Command validation the
// same selected runner. Row indices only identify positions within each Run;
// sharing a runner prevents a different fixture/provider from being silently
// chosen for Submit. It does not make two separate Run calls one DB snapshot.
func bindCommandToSelectedRead(
	command *referenceCommandScenarioRunner,
	selected readScenarioRunner,
	wrap func(readScenarioRunner) readScenarioRunner,
) error {
	if command == nil || selected == nil {
		return fmt.Errorf("selected Web read and Command are required")
	}
	if wrap != nil {
		selected = wrap(selected)
		if selected == nil {
			return fmt.Errorf("Command read wrapper removed the selected Web read")
		}
	}
	command.read = selected
	return nil
}

// runCombinedWebTargetWithHost is runCombinedWebTarget plus the Host's
// optional wiring.
func runCombinedWebTargetWithHost(ctx context.Context, wiring webHostWiring, args []string) error {
	flags := flag.NewFlagSet("first-web-target", flag.ContinueOnError)
	var (
		workspacePath = flags.String("workspace", "reference/workspace", "TEI workspace directory")
		applicationID = flags.String("application", "order_entry", "Canonical Application ID")
		baselineID    = flags.String("baseline-id", "", "Handover Baseline ID, for example B")
		baselineRev   = flags.String("baseline-revision", "", "Handover baseline repository revision R")
		targetRev     = flags.String("target-revision", "", "Target build repository revision T")
		legacyUsers   = flags.String("legacy-users", "reference/legacy-auth/users.json", "Legacy authentication fixture")
		legacyAuthz   = flags.String("legacy-authorization", "reference/legacy-auth/authorization.json", "Legacy authorization fixture")
		listen        = flags.String("listen", "127.0.0.1:8080", "HTTP listen address")
		// The read source is selected explicitly, and the connection string is
		// read from the environment rather than argv: plan/NOW.md keeps a
		// connection secret out of process arguments and out of logs. Without
		// this flag the shipped fixture rows stay, so a page cannot claim a
		// database it was not given.
		serveReadFromDB = flags.Bool("serve-read-from-db", false, "serve the order-line read from the PostgreSQL DSN in "+readDSNEnv+" (otherwise the fixture rows stay)")
		scopedRoutes    = flags.Bool("scoped-routes", false, "diagnostic: expose only the selected Application's HTTP routes")
	)
	var declaredUpdateConfigs stringList
	flags.Var(&declaredUpdateConfigs, "declared-update-config", "JSON config for one declared update or create route; repeatable to mount several declared operations on one Host; each uses the existing session verifier, CSRF verifier, canonical authorizer and -serve-read-from-db")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}

	if *baselineID == "" || *baselineRev == "" || *targetRev == "" {
		return fmt.Errorf("-baseline-id, -baseline-revision and -target-revision are required")
	}
	appID, err := core.ParseCanonicalID(*applicationID)
	if err != nil {
		return err
	}
	// A requested database either serves the read or refuses to publish. Leaving
	// the fixture rows in place would show a page that claims a read it did not
	// make, which is what today's synthetic rows already must not be read as.
	if *serveReadFromDB {
		if wiring.readDatabase != nil {
			return fmt.Errorf("WEB_READ_DATABASE_CONFLICT: the embedding Host already supplied a read database")
		}
		dsn := os.Getenv(readDSNEnv)
		if dsn == "" {
			return fmt.Errorf("WEB_READ_DATABASE_UNCONFIGURED: -serve-read-from-db requires %s", readDSNEnv)
		}
		db, openErr := postgresdb.OpenSQL(dsn)
		if openErr != nil {
			// The error deliberately carries no connection-string fragment.
			return fmt.Errorf("WEB_READ_DATABASE_UNUSABLE: %w", openErr)
		}
		if pingErr := db.PingContext(ctx); pingErr != nil {
			_ = db.Close()
			return fmt.Errorf("WEB_READ_DATABASE_UNREACHABLE: the requested database did not answer")
		}
		wiring.readDatabase = db
		defer func() { _ = db.Close() }()
	}

	loaded, err := workspace.Load(*workspacePath)
	if err != nil {
		return fmt.Errorf("WORKSPACE_LOAD_FAILED: %w", err)
	}
	// The development server publishes only a workspace that validates; the
	// diagnostics are what the developer fixes.
	if diagnostics := validation.Validate(loaded.World); validation.HasErrors(diagnostics) {
		var lines []string
		for _, d := range diagnostics {
			if d.Severity == validation.Error {
				lines = append(lines, fmt.Sprintf("%s\t%s\t%s", d.Severity, d.Code, d.Message))
			}
		}
		return fmt.Errorf("WORKSPACE_INVALID: %s has validation errors\n%s", *workspacePath, strings.Join(lines, "\n"))
	}
	// Settings this deployment does not supply, or supplies in a form the design
	// cannot read, stop the start here rather than failing a later request.
	settings, err := resolveProcessSettings(loaded.SettingsStartupInput())
	if err != nil {
		return fmt.Errorf("WEB_SETTINGS_UNRESOLVED: %w", err)
	}
	log.Printf("TEI %s: %s", appID, settings.Startup.Summary())
	projection, err := buildWebTargetProjection(loaded.World, projectionConfig{
		HandoverBaselineID:         *baselineID,
		BaselineRepositoryRevision: *baselineRev,
		TargetBuildRevision:        *targetRev,
		ApplicationID:              appID,
	})
	if err != nil {
		return err
	}
	// Each Application gets only the scenario runners that exist for it. A runner for another
	// Application is never attached, and newWebTargetServer rejects one that is.
	var (
		readScenario    readScenarioRunner
		commandScenario commandScenarioRunner
		options         []webTargetOption
		commandEffect   func(context.Context, string, string) error
	)
	switch appID {
	case core.MustCanonicalID("order_entry"):
		// A rule decided by a declared operator is answered with the World's
		// declarations and the implementation the Workspace's manifest
		// selected. Resolution happens before any row is read, like the
		// product CLI's read does: a selection this binary cannot honour, or
		// two selections for one operator, stop the server here instead of
		// falling back to another implementation per request.
		operatorSet, err := workspaceOperatorSet(loaded)
		if err != nil {
			return err
		}
		orderRead := newReferenceReadScenarioRunner(loaded.World)
		orderRead.operators = operatorSet
		if wiring.readDatabaseError != nil {
			return wiring.readDatabaseError
		}
		if wiring.readDatabase != nil {
			var err error
			if orderRead, err = newPostgresReadRunner(loaded.World, wiring.readDatabase); err != nil {
				return err
			}
			orderRead.operators = operatorSet
		}
		// A Host may supply its own browse executor, but not on top of a
		// database read: that would let the selected order come from one source
		// while its detail rows come from another, which is the mixing
		// plan/NOW.md road item 2 forbids. The database read already serves
		// browse from the same connection, so the substitution is not needed.
		if wiring.browse != nil && wiring.readDatabase != nil {
			return fmt.Errorf("WEB_READ_BROWSE_SOURCE_CONFLICT: a database read serves browse and detail from the same connection, so a separate browse executor cannot be combined with it")
		}
		if wiring.browse != nil {
			orderRead.browse = wiring.browse
		}
		readScenario = orderRead
		// A real store must match the accepted declaration before HTTP is
		// published, and again before each write (S02, physical side).
		submitStore := wiring.submitStore
		if submitStore != nil {
			if submitStore, err = requireOrderSubmitSchema(ctx, loaded.World, submitStore); err != nil {
				return err
			}
		}
		command, err := newReferenceCommandScenarioRunner(
			loaded.World,
			*legacyUsers,
			*legacyAuthz,
		)
		if err != nil {
			return err
		}
		command.operators = operatorSet
		hostEffect := command.hostEffect
		if wiring.hostEffect != nil {
			hostEffect = wiring.hostEffect
		}
		command.hostEffect = hostBoundEffect(ctx, hostEffect)
		commandEffect = command.hostEffect
		command.submitStore = submitStore
		// The read endpoint and the Command's validation must use the same
		// selected read source. A future PostgreSQL-backed read must never
		// leave the Command silently evaluating a synthetic fixture instead.
		if err := bindCommandToSelectedRead(command, orderRead, wiring.wrapCommandRead); err != nil {
			return err
		}
		commandScenario = command
	case core.MustCanonicalID("repair_intake"):
		options = append(options, withCustomerLookup(newReferenceCustomerLookupScenarioRunner(loaded.World)))
	default:
		return fmt.Errorf("no scenario runner exists for Application %s (supported: order_entry, repair_intake)", appID)
	}
	if wiring.confirmEffect != nil && (len(declaredUpdateConfigs) == 0 || wiring.declaredUpdate != nil || len(wiring.declaredUpdates) != 0) {
		// An already composed route would save without asking it.
		return fmt.Errorf("confirmEffect applies only to -declared-update-config routes")
	}
	if len(declaredUpdateConfigs) > 0 {
		// Per-target updates take only the embedding Host's hook, never the standard
		// order permission; hostBoundEffect keeps "no write after the Host is gone".
		targetEffect := wiring.hostEffect
		if targetEffect == nil {
			targetEffect = func(context.Context, string, string) error { return nil }
		}
		if wiring.declaredUpdate != nil {
			return fmt.Errorf("declared update route is configured both by the embedding Host and by -declared-update-config")
		}
		if appID != core.MustCanonicalID("order_entry") {
			return fmt.Errorf("-declared-update-config is available only for order_entry")
		}
		seenRoutes := map[string]bool{}
		for _, configPath := range declaredUpdateConfigs {
			declared, err := buildDeclaredUpdateWiring(
				configPath, appID, loaded, *workspacePath, *legacyUsers, *legacyAuthz, wiring.readDatabase, commandEffect, nil,
				wiring.confirmEffect, hostBoundEffect(ctx, targetEffect),
			)
			if err != nil {
				return fmt.Errorf("DECLARED_UPDATE_CONFIG_INVALID: %w", err)
			}
			if declared.closeWriter != nil {
				defer declared.closeWriter()
			}
			if seenRoutes[declared.Route] {
				return fmt.Errorf("DECLARED_UPDATE_CONFIG_INVALID: declared update route %s is configured more than once", declared.Route)
			}
			seenRoutes[declared.Route] = true
			wiring.declaredUpdates = append(wiring.declaredUpdates, declared)
		}
	}
	if wiring.declaredUpdate != nil {
		options = append(options, withDeclaredUpdate(wiring.declaredUpdate.Route, wiring.declaredUpdate.Handler))
	}
	for _, declared := range wiring.declaredUpdates {
		options = append(options, withDeclaredUpdate(declared.Route, declared.Handler))
		if declared.resultHandler != nil {
			options = append(options, withDeclaredUpdate(declared.Route+"/result", declared.resultHandler))
		}
	}
	target, err := newWebTargetServer(projection, readScenario, commandScenario, options...)
	if err != nil {
		return err
	}

	// Preserve the existing multi-Application Gate C diagnostic routes by
	// default. Scoped routing is explicitly opt-in and is NOT evidence that
	// the unused Go packages were removed from the binary.
	handler := target.Handler()
	if *scopedRoutes {
		handler, err = target.ScopedHandler()
		if err != nil {
			return err
		}
	}
	server := &http.Server{
		Addr:    *listen,
		Handler: handler,
	}
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return fmt.Errorf("WEB_TARGET_LISTEN_FAILED: %w", err)
	}
	log.Printf(
		"TEI first Web Target projection: http://%s/ application=%s baseline=%s R=%s T=%s",
		*listen,
		appID,
		*baselineID,
		*baselineRev,
		*targetRev,
	)
	// The Host owns the lifetime of this HTTP endpoint. Do not leave a
	// previously verified Target serving requests when that Host exits.
	// Close promptly rather than waiting for new HTTP traffic to notice.
	// A planned stop is different: the Host is still there, so the accepted
	// requests are finished first (see serveUntilStopped).
	stopped := make(chan struct{})
	defer close(stopped)
	go func() {
		select {
		case <-ctx.Done():
			_ = server.Close()
		case <-stopped:
		}
	}()
	stop := context.Background()
	if wiring.stopOnSignal {
		var release context.CancelFunc
		stop, release = stopOnSignal()
		defer release()
	}
	if err := serveUntilStopped(stop, server, listener, stopWait); err != nil && err != http.ErrServerClosed {
		return err
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("WEB_TARGET_HOST_CONTEXT_UNAVAILABLE: %w", err)
	}
	return nil
}

// hostBoundEffect refuses an effect after the Host has gone away, as well as
// one whose Host went away while it was being checked.
func hostBoundEffect(hostCtx context.Context, check func(context.Context, string, string) error) func(context.Context, string, string) error {
	return func(effectCtx context.Context, subjectID, resourceID string) error {
		if err := hostCtx.Err(); err != nil {
			return err
		}
		if err := check(effectCtx, subjectID, resourceID); err != nil {
			return err
		}
		return hostCtx.Err()
	}
}
