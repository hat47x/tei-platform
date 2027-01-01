//go:build (tei_order_only && !tei_repair_only) || (tei_repair_only && !tei_order_only)

package main

import (
	"cmp"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/settingsenv"
)

// singleApplicationConfig contains startup inputs, not a new declaration of
// Application meaning, permissions, or Provider selection.
type singleApplicationConfig struct {
	LegacyUsers         string
	LegacyAuthorization string
}

type singleApplicationRunnerFactory func(ir.World, singleApplicationConfig) (
	readScenarioRunner, commandScenarioRunner, []webTargetOption, error,
)

// runSingleApplicationTarget deliberately has no runtime switch over
// Application-specific business implementations. The injected factory is
// fixed by the compiled main and uses the unchanged Driver-facing Runners.
func runSingleApplicationTarget(application string, factory singleApplicationRunnerFactory) error {
	flags := flag.NewFlagSet(application+"-web-target", flag.ContinueOnError)
	workspacePath := flags.String("workspace", "reference/workspace", "TEI workspace directory")
	requestedApplication := flags.String("application", application, "must match the compiled Application")
	baselineID := flags.String("baseline-id", "", "accepted Handover Baseline B")
	baselineRev := flags.String("baseline-revision", "", "accepted baseline repository revision R")
	targetRev := flags.String("target-revision", "", "Target build revision T")
	listen := flags.String("listen", "127.0.0.1:8080", "HTTP listen address")
	legacyUsers := flags.String("legacy-users", "reference/legacy-auth/users.json", "Reference legacy authentication fixture")
	legacyAuthorization := flags.String("legacy-authorization", "reference/legacy-auth/authorization.json", "Reference legacy authorization fixture")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if *requestedApplication != application {
		return fmt.Errorf("compiled Application %s refuses requested Application %q", application, *requestedApplication)
	}
	if *baselineID == "" || *baselineRev == "" || *targetRev == "" {
		return fmt.Errorf("-baseline-id, -baseline-revision and -target-revision are required")
	}
	// Reject non-loopback listeners before loading even synthetic fixtures.
	// The E1 JSON API has not acquired production Identity/TLS/Host authority;
	// existing presentation-bearing reference Targets keep their old contract.
	if err := validateReferenceListenAddress(*listen); err != nil {
		return err
	}
	// The diagnostic API must not describe a caller-invented Target build
	// revision T as the revision of the actual executable. This comparison
	// precedes Workspace/frozen-World or synthetic credential loading.
	if err := validateReferenceBuildRevision(*targetRev); err != nil {
		return err
	}
	appID, err := core.ParseCanonicalID(application)
	if err != nil {
		return err
	}
	world, startup, err := loadSingleApplicationWorkspace(*workspacePath, *baselineID, *baselineRev, *targetRev)
	if err != nil {
		return fmt.Errorf("load reference Application model: %w", err)
	}
	// Resolve the deployment's environment-owned settings before binding a
	// port. An application that starts listening and then discovers it cannot
	// reach its database has told the caller it is healthy when it is not.
	//
	// The design's settings sheets split three ways: design values travel with
	// this binary, operation values are read per operation from the store, and
	// environment values are this deployment's. Only the last is a startup
	// condition.
	//
	// A frozen-World build has no Workspace to inspect, so the generic check
	// reports FrozenWorld rather than a silent pass. A failed check stops the
	// process before the listener binds.
	settings, err := resolveStartupSettings(startup, startupEnvironmentSource(startup), settingsenv.SecretDelivery(""))
	if err != nil {
		return fmt.Errorf("resolve deployment settings: %w", err)
	}
	log.Printf("TEI %s: %s", application, settings.Startup.Summary())
	projection, err := buildWebTargetProjection(world, projectionConfig{
		HandoverBaselineID:         *baselineID,
		BaselineRepositoryRevision: *baselineRev,
		TargetBuildRevision:        *targetRev,
		ApplicationID:              appID,
	})
	if err != nil {
		return err
	}
	read, command, options, err := factory(world, singleApplicationConfig{
		LegacyUsers:         *legacyUsers,
		LegacyAuthorization: *legacyAuthorization,
	})
	if err != nil {
		return err
	}
	// The operation-owned values are read per operation, not at startup: a
	// missing one is reported when the operation runs. The reader is attached
	// so the health answer accounts for a value that can no longer be read.
	//
	// The reference Target has no store of its own, so a design that declares
	// operation-owned sheets is refused here rather than serving an application
	// whose values are permanently absent. A deployment supplies the store.
	operation, err := newOperationSettings(startup.OperationDeclarations, nil)
	if err != nil {
		return fmt.Errorf("operation-owned settings: %w", err)
	}
	if operation != nil {
		options = append(options, withOperationSettings(operation))
	}
	// The leaf message tables serve the display-text route. They traveled in
	// the startup input, so a frozen-World build that excludes the loader still
	// carries them. The route serves the design's texts; an operator's store
	// would be attached here by a deployment that supplies one.
	if len(startup.MessageDeclarations) > 0 {
		options = append(options, withMessageDeclarations(startup.MessageDeclarations))
	}
	target, err := newWebTargetServer(projection, read, command, options...)
	if err != nil {
		return err
	}
	// Each tagged binary registers only its own route group. This source
	// split alone does not establish real Provider or authorization trust.
	server := &http.Server{Addr: *listen, Handler: target.Handler()}
	log.Printf("TEI compiled %s reference Web Target: http://%s/ baseline=%s R=%s T=%s",
		application, *listen, *baselineID, *baselineRev, *targetRev)
	listener, err := net.Listen("tcp", cmp.Or(*listen, ":http")) // an empty address means port 80, as in ListenAndServe
	if err != nil {
		return fmt.Errorf("serve compiled %s reference target: %w", application, err)
	}
	stop, release := stopOnSignal()
	defer release()
	if err := serveUntilStopped(stop, server, listener, stopWait); err != nil {
		return fmt.Errorf("serve compiled %s reference target: %w", application, err)
	}
	return nil
}
