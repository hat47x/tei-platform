//go:build !studio_generated

package main

import (
	"context"
	"fmt"
	"strconv"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/semantic"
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
	collection, err := standardadapter.NewCollection(loaded.World, writer, standardadapter.PostgresDialect(), "")
	if err != nil {
		writer.Close()
		return nil, nil, err
	}
	// EXPERIMENT (adoption undecided, Owner call is #1127): the words a
	// capability may answer are read from that capability's own declaration,
	// per binding, instead of the adapter's package defaults. The rule is
	// stated in deriveOutcomeWords below and the measured result is recorded in
	// plan/design/DERIVED_CRUD_OPERATION_DESIGN_2026-11.md.
	adapter.OutcomeWords = standardadapter.Outcomes{} // defaults stay per-call
	collection.OutcomeWords = standardadapter.Outcomes{}
	service := studiohost.DriverExecutionService{
		Resolver: driver.NewResolver(loaded.World),
		Adapters: perBindingWords{world: loaded.World, adapter: adapter, collection: collection},
	}
	return service, writer.Close, nil
}

// perBindingWords chooses the adapter each binding is served by, and sets the
// outcome words from the capability the binding names before the write runs.
//
// The adapter choice follows the capability's declaration: a save_collection
// that declares `detailGuard digest` needs the collection adapter (it reads and
// replaces the detail set the guard protects), while a plain create or update
// needs the single-row adapter. Each holds its own transaction boundary, so
// sharing one write pool is safe; choosing is not guessing, because the
// declaration states which guard the binding must satisfy.
//
// The vocabulary rule (EXPERIMENT, adoption undecided): a write can answer one
// success word and one refusal word. The refusal words this adapter can produce
// are `conflict` (a stale expected state on update) and `duplicate` (a unique
// violation on create); when the declaration carries them they are used as-is.
// The success word is the FIRST declared outcome that is neither of those, in
// declaration order - "first declared" is a positional rule because a
// declaration alone does not say which word means success; that meaning is the
// Owner's. A capability that declares only refusal words has no success word,
// and the adapter will refuse rather than invent one.
type perBindingWords struct {
	world      ir.World
	adapter    *standardadapter.Adapter
	collection *standardadapter.CollectionAdapter
}

// StoredDigest answers the READ half of the detailGuard digest for one
// capability, when that capability declares the digest guard this compositor
// serves. It is what makes the write half usable: a caller cannot state a
// digest it has no way to compute. The parent key arrives as text from a
// screen, and the stored key column is a declared numeric type in the fixtures
// this serves, so the text is read as an integer first.
func (p perBindingWords) StoredDigest(_ context.Context, capability core.CanonicalID, parentKey string) (string, error) {
	declaration, _ := capabilityDeclaration(p.world, capability)
	if declaration == nil || declaration.DetailGuard != "digest" {
		return "", fmt.Errorf("capability %s declares no digest guard this compositor serves", capability)
	}
	words, err := deriveOutcomeWords(p.world, capability)
	if err != nil {
		return "", err
	}
	collection := *p.collection
	collection.OutcomeWords = words
	if numeric, convErr := strconv.ParseInt(parentKey, 10, 64); convErr == nil {
		return collection.StoredDigest(context.Background(), capability, numeric)
	}
	return collection.StoredDigest(context.Background(), capability, parentKey)
}
func (p perBindingWords) ResolveAdapter(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	declaration, detail := capabilityDeclaration(p.world, binding.Capability)
	if detail != "" {
		// A save_collection whose capability declares a detail guard: the
		// collection adapter reads and replaces that detail set.
		if declaration != nil && declaration.DetailGuard != "" {
			c := *p.collection
			c.Database = ""
			collection := &c
			words, err := deriveOutcomeWords(p.world, binding.Capability)
			if err != nil {
				return nil, err
			}
			collection.OutcomeWords = words
			return collection, nil
		}
	}
	words, err := deriveOutcomeWords(p.world, binding.Capability)
	if err != nil {
		return nil, err
	}
	p.adapter.OutcomeWords = words
	return p.adapter, nil
}

// capabilityDeclaration returns the declared Capability, and whether its
// effect's Data is carried by a relation (the detail-set shape a
// save_collection needs).
func capabilityDeclaration(world ir.World, capability core.CanonicalID) (*semantic.Capability, core.CanonicalID) {
	var found *semantic.Capability
	for _, namespace := range world.Semantics {
		for i := range namespace.Capabilities {
			if namespace.Capabilities[i].ID == capability {
				declared := namespace.Capabilities[i]
				found = &declared
				break
			}
		}
		if found != nil {
			break
		}
	}
	if found == nil || found.Effect == nil {
		return found, ""
	}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			if data.ID != found.Effect.Data {
				continue
			}
			for _, relation := range data.Relations {
				if relation.Cardinality == "many" {
					return found, relation.Target
				}
			}
		}
	}
	return found, ""
}

// deriveOutcomeWords reads the outcome vocabulary a capability declares, using
// the rule documented on perBindingWords. A capability the World does not
// declare keeps the adapter's defaults, which capabilityinvoke will then check
// against the declaration as usual.
func deriveOutcomeWords(world ir.World, capability core.CanonicalID) (standardadapter.Outcomes, error) {
	var declaration *semantic.Capability
	for _, namespace := range world.Semantics {
		for i := range namespace.Capabilities {
			if namespace.Capabilities[i].ID == capability {
				declared := namespace.Capabilities[i]
				declaration = &declared
				break
			}
		}
		if declaration != nil {
			break
		}
	}
	if declaration == nil || len(declaration.Outcomes) == 0 {
		return standardadapter.Outcomes{}, nil
	}
	if declaration.Effect == nil {
		return standardadapter.Outcomes{}, nil
	}

	words := standardadapter.Outcomes{}
	refusal := core.LocalName("conflict")
	if declaration.Effect.Kind == semantic.DataEffectCreate {
		refusal = "duplicate"
	}
	seenRefusal := false
	for _, outcome := range declaration.Outcomes {
		if outcome.Name == refusal {
			seenRefusal = true
			if declaration.Effect.Kind == semantic.DataEffectCreate {
				words.Duplicate = outcome.Name
			} else {
				words.Conflict = outcome.Name
			}
			continue
		}
		if words.Updated == "" && words.Created == "" {
			if declaration.Effect.Kind == semantic.DataEffectCreate {
				words.Created = outcome.Name
			} else {
				words.Updated = outcome.Name
			}
		}
	}
	if !seenRefusal {
		// The declaration names no refusal word this adapter can produce. Leave
		// the refusal unset: withDefaults falls back to the package word, which
		// declaredOutcome will then check against the declaration and refuse if
		// the declaration does not carry it.
		return standardadapter.Outcomes{Created: words.Created, Updated: words.Updated}, nil
	}
	return words, nil
}
