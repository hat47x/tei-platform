//go:build !studio_generated

package main

import (
	"context"
	"fmt"

	"tei/internal/studiohost"
	"tei/internal/workspace"
	"tei/internal/writeentry"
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
//
// The composition itself lives in internal/writeentry, because the CLI's
// collection-save entrance uses the same one (#8095: one executor, one
// composition).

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
func composeWriteService(ctx context.Context, dsn, receiptTable string, roots []string) (studiohost.ExecutionService, func() error, error) {
	if dsn == "" {
		if receiptTable != "" {
			return nil, nil, fmt.Errorf("-write-receipts names a confirmed-result table but -write-dsn is empty: a record the deployment cannot write is not a record")
		}
		return nil, nil, nil
	}
	if len(roots) != 1 {
		return nil, nil, fmt.Errorf(
			"-write-dsn requires exactly one -workspace (got %d): the Studio's write service is shared by every allowed root, so it cannot serve more than one workspace's model",
			len(roots))
	}
	// The World comes from the root the host already validated at startup, so
	// the write cannot reach a workspace the allowlist rejected.
	loaded, err := workspace.Load(roots[0])
	if err != nil {
		return nil, nil, fmt.Errorf("load %s for write execution: %w", roots[0], err)
	}
	entry, err := writeentry.Compose(ctx, dsn, loaded.World, writeentry.WithReceiptTable(receiptTable))
	if err != nil {
		return nil, nil, err
	}
	return entry.Service(), entry.Close, nil
}
