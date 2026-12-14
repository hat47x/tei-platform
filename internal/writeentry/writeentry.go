// Package writeentry composes the write execution service both entrances use:
// the Studio's screen entrance and the CLI's collection-save command. One
// composition, because the Owner decision of 2026-12-12 (#8095) made the
// executor one: operation contract -> standardadapter.CollectionAdapter, with
// the same resolver choosing the adapter per binding and the same digest read
// half.
//
// The composition is OPT-IN by DSN: a write changes business data, so the caller
// must state which database to reach. An empty DSN is not an error here - it
// simply means no service is composed and the entrance says so.
package writeentry

import (
	"context"
	"fmt"
	"strconv"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/realization"
	"tei/internal/receiptjournal"
	"tei/internal/semantic"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/sourceindex"
	"tei/internal/standardadapter"
	"tei/internal/studiohost"
)

// Entry is one composed write service over one World and one database.
type Entry struct {
	world      ir.World
	collection *standardadapter.CollectionAdapter
	service    studiohost.ExecutionService
	digests    studiohost.DigestResolver
	closeDB    func() error
}

// Compose builds the write execution service for the given World and DSN. The
// caller owns Close.
func Compose(ctx context.Context, dsn string, world ir.World, options ...Option) (*Entry, error) {
	writer, err := standardadapter.OpenPostgres(ctx, dsn)
	if err != nil {
		return nil, err
	}
	adapter, err := standardadapter.New(world, writer, standardadapter.PostgresDialect(), "")
	if err != nil {
		writer.Close()
		return nil, err
	}
	collection, err := standardadapter.NewCollection(world, writer, standardadapter.PostgresDialect(), "")
	if err != nil {
		writer.Close()
		return nil, err
	}
	// EXPERIMENT (adoption undecided, Owner call is #1127): the words a
	// capability may answer are read from that capability's own declaration,
	// per binding, instead of the adapter's package defaults. The rule is
	// stated in DeriveOutcomeWords below.
	adapter.OutcomeWords = standardadapter.Outcomes{}
	collection.OutcomeWords = standardadapter.Outcomes{}
	settings := compositionSettings{}
	for _, option := range options {
		option(&settings)
	}
	if settings.receipts != "" {
		withReceipts, err := collection.WithReceipts(settings.receipts)
		if err != nil {
			writer.Close()
			return nil, err
		}
		collection = withReceipts
	}
	// The composition states the World it was built from, so the Studio entrances
	// can compare a request's freshly loaded World with this one and refuse a
	// save under an old contract (#8364, 12/12 addendum). The fingerprint is the
	// existing world half of operations.WorkspaceProjectionFingerprints; this
	// package does not invent a second version scheme.
	worldFingerprint, _, fingerprintErr := operations.WorkspaceProjectionFingerprints(world, sourceindex.Index{})
	if fingerprintErr != nil {
		writer.Close()
		return nil, fmt.Errorf("fingerprint the composed world: %w", fingerprintErr)
	}
	resolver := Resolver{world: world, adapter: adapter, collection: collection}
	return &Entry{
		world:      world,
		collection: collection,
		service: studiohost.DriverExecutionService{
			Resolver:         driver.NewResolver(world),
			Adapters:         resolver,
			WorldFingerprint: worldFingerprint,
		},
		digests: resolver,
		closeDB: writer.Close,
	}, nil
}

// Service is the execution service both entrances invoke through.
func (e *Entry) Service() studiohost.ExecutionService { return e.service }

// Digests is the read half of the detailGuard digest: the value a caller states
// back when it saves a collection.
func (e *Entry) Digests() studiohost.DigestResolver { return e.digests }

// World is the model this entry was composed from.
func (e *Entry) World() ir.World { return e.world }

// Close releases the database pool.
func (e *Entry) Close() error {
	if e.closeDB == nil {
		return nil
	}
	return e.closeDB()
}

// Resolver chooses the adapter each binding is served by, and sets the outcome
// words from the capability the binding names before the write runs.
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
type Resolver struct {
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
func (r Resolver) StoredDigest(ctx context.Context, capability core.CanonicalID, parentKey string) (string, error) {
	declaration, _ := CapabilityDeclaration(r.world, capability)
	if declaration == nil || declaration.DetailGuard != "digest" {
		return "", fmt.Errorf("capability %s declares no digest guard this compositor serves", capability)
	}
	words, err := DeriveOutcomeWords(r.world, capability)
	if err != nil {
		return "", err
	}
	collection := *r.collection
	collection.OutcomeWords = words
	if numeric, convErr := strconv.ParseInt(parentKey, 10, 64); convErr == nil {
		return collection.StoredDigest(ctx, capability, numeric)
	}
	return collection.StoredDigest(ctx, capability, parentKey)
}

// ResolveAdapter picks the adapter for one binding.
func (r Resolver) ResolveAdapter(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	declaration, detail := CapabilityDeclaration(r.world, binding.Capability)
	if detail != "" {
		// A save_collection whose capability declares a detail guard: the
		// collection adapter reads and replaces that detail set.
		if declaration != nil && declaration.DetailGuard != "" {
			c := *r.collection
			c.Database = ""
			c.Application = binding.Application
			collection := &c
			words, err := DeriveOutcomeWords(r.world, binding.Capability)
			if err != nil {
				return nil, err
			}
			collection.OutcomeWords = words
			return collection, nil
		}
	}
	words, err := DeriveOutcomeWords(r.world, binding.Capability)
	if err != nil {
		return nil, err
	}
	r.adapter.OutcomeWords = words
	return r.adapter, nil
}

// CapabilityDeclaration returns the declared Capability, and whether its
// effect's Data is carried by a relation (the detail-set shape a save_collection
// needs).
func CapabilityDeclaration(world ir.World, capability core.CanonicalID) (*semantic.Capability, core.CanonicalID) {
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

// DeriveOutcomeWords reads the outcome vocabulary a capability declares, using
// the rule documented on Resolver. A capability the World does not declare
// keeps the adapter's defaults, which capabilityinvoke will then check against
// the declaration as usual.
func DeriveOutcomeWords(world ir.World, capability core.CanonicalID) (standardadapter.Outcomes, error) {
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

// compositionSettings is what the deployment states at startup: today the
// confirmed-result table (#8096). It is a startup setting, not a model or
// environment declaration, and it is passed in rather than discovered.
type compositionSettings struct {
	receipts string
}

// Option sets one startup setting of the composition.
type Option func(*compositionSettings)

// WithReceiptTable names the confirmed-result table the deployment created. An
// empty name means no table, and a capability that requires a receipt is then
// refused before it runs.
func WithReceiptTable(table string) Option {
	return func(settings *compositionSettings) { settings.receipts = table }
}

// LookupReceipt answers the READ half of the confirmed result (found says
// whether a record exists). A missing record is `unknown`, not "not applied".
func (e *Entry) LookupReceipt(ctx context.Context, operationID string) (receiptjournal.Receipt, bool, error) {
	if e.collection == nil {
		return receiptjournal.Receipt{}, false, fmt.Errorf("this composition carries no collection adapter, so there is no confirmed-result record to look up")
	}
	return e.collection.LookupReceipt(ctx, operationID)
}
