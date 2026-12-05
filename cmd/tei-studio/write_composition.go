//go:build !studio_generated

package main

import (
	"context"
	"fmt"

	"tei/internal/driver"
	"tei/internal/realization"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/standardadapter"
	"tei/internal/studiohost"
	"tei/internal/workspace"
)

// This file composes the Studio's write execution service.
//
// It is OPT-IN by the same rule the CLI states for its own business-data
// entrance: a write changes business data, so the Host must be told which
// database to reach rather than discovering one. `tei run-plan -output-dsn`
// documents that convention ("reads business data, so it is opt-in"), and this
// compositor follows it instead of inventing a second one.
//
// When no DSN is supplied the Studio keeps its read-only behaviour and the
// derived-write entrance answers EXECUTION_UNSERVICEABLE. That is the honest
// state of a Studio started without a database: a screen still shows the
// operations it derived, and a write reports why it cannot run. Reporting a
// successful write would be the dishonest alternative.

// composeWriteService builds the execution service for the single allowed
// workspace.
//
// ONE WORKSPACE ONLY. The host's ExecutionService interface receives an
// application and a capability but no workspace root, so a single service is
// shared by every root the host allows. Building it from one workspace's World
// while another root was also allowed would write through the wrong model, so
// this compositor refuses that configuration instead of guessing. A Host that
// serves several roots with writes needs a per-root service.
//
// An empty DSN returns (nil, nil, nil): the caller leaves the Studio read-only.
// The pool is opened through standardadapter so this nested module does not add
// a database dependency of its own.
func composeWriteService(ctx context.Context, dsn string, roots []string) (studiohost.ExecutionService, func() error, error) {
	if dsn == "" {
		return nil, nil, nil
	}
	if len(roots) != 1 {
		return nil, nil, fmt.Errorf(
			"-write-dsn requires exactly one -workspace (got %d): the Studio's write service is shared by every allowed root, so it cannot serve more than one workspace's model",
			len(roots))
	}
	writer, err := standardadapter.OpenPostgres(ctx, dsn)
	if err != nil {
		return nil, nil, err
	}
	// The World comes from the root the host already validated at startup, so
	// the write cannot reach a workspace the allowlist rejected.
	loaded, err := workspace.Load(roots[0])
	if err != nil {
		writer.Close()
		return nil, nil, fmt.Errorf("load %s for write execution: %w", roots[0], err)
	}
	adapter, err := standardadapter.New(loaded.World, writer, standardadapter.PostgresDialect(), "")
	if err != nil {
		writer.Close()
		return nil, nil, err
	}
	service := studiohost.DriverExecutionService{
		Resolver: driver.NewResolver(loaded.World),
		Adapters: singleWriteAdapter{adapter: adapter},
	}
	return service, writer.Close, nil
}

// singleWriteAdapter hands one adapter to every binding, which is what a Host
// with a single writable database composes. The adapter reads the effect each
// capability declares, so it needs no per-binding wiring.
type singleWriteAdapter struct{ adapter *standardadapter.Adapter }

func (s singleWriteAdapter) ResolveAdapter(_ context.Context, _ realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return s.adapter, nil
}
