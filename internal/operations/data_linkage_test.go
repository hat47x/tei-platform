package operations

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// linkageWorld is a small World with one application, two aliases, one database
// and two Data. The `sales` alias requires a contract the database declares;
// the `master` alias requires one it does not, and one of the application's
// patterns uses a Data no alias stores. Both gaps are therefore exercised.
func linkageWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "shop",
			Data: []semantic.Data{
				{
					ID: "shop.order",
					Attributes: []semantic.Attribute{
						{ID: "shop.order.id", TypeRef: "std.identifier"},
						{ID: "shop.order.state", TypeRef: "std.code"},
					},
				},
				{
					ID: "shop.customer",
					Attributes: []semantic.Attribute{
						{ID: "shop.customer.id", TypeRef: "std.identifier"},
					},
				},
				{
					// Used by a pattern but stored nowhere.
					ID: "shop.audit",
					Attributes: []semantic.Attribute{
						{ID: "shop.audit.id", TypeRef: "std.identifier"},
					},
				},
			},
		}},
		Databases: []database.Database{{
			ID:        "shop_core",
			Kind:      "relational",
			Ownership: database.OwnershipManagedHere,
			Contracts: []database.Contract{
				{
					ID:      "shop_core.order",
					Version: database.ContractVersion{Major: 4, Minor: 2},
					Reads:   []core.CanonicalID{"shop.order"},
					// The contract writes one attribute of the Data, not the whole
					// Data. Both are different permissions, so the projection has
					// to tell them apart.
					Writes: []core.CanonicalID{"shop.order.state"},
				},
				{
					ID:      "shop_core.customer",
					Version: database.ContractVersion{Major: 1, Minor: 0},
					Reads:   []core.CanonicalID{"shop.customer"},
				},
			},
		}},
		Persistence: []persistence.Mapping{
			{
				ID:           "shop_core.order",
				Database:     "shop_core",
				SemanticData: "shop.order",
				Table:        "public.orders",
				Columns: []persistence.ColumnMapping{
					{Attribute: "shop.order.id", Column: "id", Storage: persistence.StorageInt64},
					{Attribute: "shop.order.state", Column: "state", Storage: persistence.StorageVarchar},
				},
				PrimaryKey: []core.CanonicalID{"shop.order.id"},
			},
			{
				ID:           "shop_core.customer",
				Database:     "shop_core",
				SemanticData: "shop.customer",
				Table:        "public.customers",
				Columns: []persistence.ColumnMapping{
					{Attribute: "shop.customer.id", Column: "id", Storage: persistence.StorageInt64},
				},
				PrimaryKey: []core.CanonicalID{"shop.customer.id"},
			},
		},
		Applications: []application.Application{{
			ID:           "shop_desk",
			SemanticUses: []core.CanonicalID{"shop"},
			Databases: []application.DatabaseRequirement{
				{
					Alias:          "sales",
					TargetDatabase: "shop_core",
					Access:         database.AccessReadWrite,
					RequiredContracts: []database.ContractRequirement{
						{ContractID: "shop_core.order", CompatibleMajor: 4},
					},
				},
				{
					Alias:          "master",
					TargetDatabase: "shop_core",
					Access:         database.AccessRead,
					RequiredContracts: []database.ContractRequirement{
						{ContractID: "shop_core.customer", CompatibleMajor: 1},
					},
				},
				{
					// An alias whose required contract the database does not
					// declare. The requirement is still reported, because a
					// reader who saw only the satisfied ones would believe
					// every requirement was met.
					Alias:          "archive",
					TargetDatabase: "shop_core",
					Access:         database.AccessRead,
					RequiredContracts: []database.ContractRequirement{
						{ContractID: "shop_core.archive", CompatibleMajor: 1},
					},
				},
			},
			Patterns: []application.Pattern{
				{ID: "shop_desk.order", Kind: application.PatternRecord, Data: "shop.order"},
				{ID: "shop_desk.customer", Kind: application.PatternRecord, Data: "shop.customer"},
				{ID: "shop_desk.audit", Kind: application.PatternRecord, Data: "shop.audit"},
			},
		}},
	}
}

// TestDataLinkageNamesWhereEachDataLives pins the derived half: which alias
// reaches which Data, through which table, under which contract.
func TestDataLinkageNamesWhereEachDataLives(t *testing.T) {
	surface := DeriveDataLinkageSurface(linkageWorld(), "")
	if surface.SchemaVersion != "tei.operations.data-linkage/v0" {
		t.Fatalf("schemaVersion=%q", surface.SchemaVersion)
	}
	if surface.Effect != "read-only" {
		t.Fatalf("effect=%q", surface.Effect)
	}
	if len(surface.Links) != 2 {
		t.Fatalf("projected %d links, want 2: %+v", len(surface.Links), surface.Links)
	}

	var order *DataLinkage
	for i := range surface.Links {
		if surface.Links[i].Data == "shop.order" {
			order = &surface.Links[i]
		}
	}
	if order == nil {
		t.Fatalf("shop.order was not linked: %+v", surface.Links)
	}
	if order.Application != "shop_desk" || order.Alias != "sales" {
		t.Fatalf("link identity=%v/%v", order.Application, order.Alias)
	}
	if order.Access != string(database.AccessReadWrite) {
		t.Fatalf("access=%q", order.Access)
	}
	if order.TargetDatabase != "shop_core" {
		t.Fatalf("targetDatabase=%q", order.TargetDatabase)
	}
	if order.Table != "public.orders" {
		t.Fatalf("table=%q", order.Table)
	}
	if order.Mapping != "shop_core.order" {
		t.Fatalf("mapping=%q", order.Mapping)
	}
	// The contract writes one attribute, not the whole Data. Carrying the
	// attribute is what tells a reader that writing shop.order is not the same
	// permission as writing shop.order.state.
	if len(order.Writes) != 1 || order.Writes[0] != "shop.order.state" {
		t.Fatalf("writes=%v", order.Writes)
	}
	if len(order.RequiredContracts) != 1 || order.RequiredContracts[0].Contract != "shop_core.order" {
		t.Fatalf("requiredContracts=%+v", order.RequiredContracts)
	}
	if len(order.ContractCoverage) != 1 || !order.ContractCoverage[0].Declared {
		t.Fatalf("contractCoverage=%+v", order.ContractCoverage)
	}
	if order.ContractCoverage[0].Version != "4.2" {
		t.Fatalf("declared version=%q", order.ContractCoverage[0].Version)
	}
}

// linkageWorldWithEnvironment is linkageWorld plus an environment that binds the
// shop_desk application's sales alias to a postgres database instance. That is
// the shape a real Workspace has, and the shape the Provider derivation needs.
func linkageWorldWithEnvironment() ir.World {
	world := linkageWorld()
	world.Environments = []environment.Environment{{
		ID: "development",
		Instances: []environment.DatabaseInstance{{
			ID:         "shop_core.dev",
			Definition: "shop_core",
			Provider:   environment.ProviderPostgres,
		}},
		Bindings: []environment.ApplicationDatabaseBinding{{
			Application: "shop_desk",
			Alias:       "sales",
			Instance:    "shop_core.dev",
		}},
	}}
	return world
}

// TestDataLinkageDerivesTheSelectedProvider pins the correction this change
// makes. An environment declares a database instance with a Provider and binds
// an application's alias to it, so the selected Provider IS derivable. The
// projection previously reported it as not-derived, which was simply wrong.
func TestDataLinkageDerivesTheSelectedProvider(t *testing.T) {
	surface := DeriveDataLinkageSurface(linkageWorldWithEnvironment(), "")

	var bound *DataLinkage
	for i := range surface.Links {
		if surface.Links[i].Alias == "sales" {
			bound = &surface.Links[i]
		}
	}
	if bound == nil {
		t.Fatalf("the bound alias was not linked: %+v", surface.Links)
	}
	if bound.Provider.Selected != string(environment.ProviderPostgres) {
		t.Fatalf("sales.provider.selected=%q, want %q from the environment's instance",
			bound.Provider.Selected, environment.ProviderPostgres)
	}

	// The two fields no declaration supplies stay not-derived, and saying so is
	// the point: a selected Provider is not a connection.
	if bound.Provider.Host != DataLinkageProviderNotDerived {
		t.Fatalf("host=%q, want not-derived: no declaration names a host", bound.Provider.Host)
	}
	if bound.Provider.Reachable != DataLinkageProviderNotDerived {
		t.Fatalf("reachable=%q, want not-derived: no declaration states that a connection succeeds", bound.Provider.Reachable)
	}
	if bound.Provider.Reason == "" {
		t.Fatalf("the link states no reason for the not-derived fields")
	}
}

// TestDataLinkageDoesNotInventAProviderForAnUnboundAlias pins the other side. An
// alias no environment binds has no selected Provider, and the projection must
// report that as not-derived rather than assume a default. "No environment
// declares this alias" and "the alias needs no Provider" are different
// statements.
func TestDataLinkageDoesNotInventAProviderForAnUnboundAlias(t *testing.T) {
	surface := DeriveDataLinkageSurface(linkageWorld(), "")
	if len(surface.Links) == 0 {
		t.Fatal("no link to check")
	}
	for _, link := range surface.Links {
		provider := link.Provider
		if provider.Selected != DataLinkageProviderNotDerived {
			t.Fatalf("%s.provider.selected=%q although no environment binds it", link.Alias, provider.Selected)
		}
		if provider.Host != DataLinkageProviderNotDerived || provider.Reachable != DataLinkageProviderNotDerived {
			t.Fatalf("%s invents a host or reachability: %+v", link.Alias, provider)
		}
		if provider.Reason == "" {
			t.Fatalf("%s states no reason for the not-derived fields", link.Alias)
		}
	}
	for _, limit := range surface.AuthorityLimits {
		if limit == "a-selected-provider-is-a-declaration-not-a-connection" {
			return
		}
	}
	t.Fatalf("authorityLimits does not separate a selected Provider from a connection: %v", surface.AuthorityLimits)
}

// TestDataLinkageNamesAnUnmetContractRequirement pins that a requirement the
// target database does not meet is named rather than dropped. A reader who saw
// only the satisfied requirements would believe every requirement was met.
func TestDataLinkageNamesAnUnmetContractRequirement(t *testing.T) {
	surface := DeriveDataLinkageSurface(linkageWorld(), "")
	if surface.Declarations.MissingContracts != 1 {
		t.Fatalf("missingContracts=%d, want 1: %+v", surface.Declarations.MissingContracts, surface.Declarations)
	}
	found := false
	for _, gap := range surface.UnmetRequirements {
		if gap.Reason == "required-contract-not-declared" {
			found = true
			if gap.Detail == "" {
				t.Fatalf("the gap names no detail: %+v", gap)
			}
		}
	}
	if !found {
		t.Fatalf("the unmet requirement is not named: %+v", surface.UnmetRequirements)
	}
}

// TestDataLinkageNamesDataNoAliasStores pins that Data an application uses but
// no alias stores is reported. A Data with no storage is a gap somebody must
// see, not an absence.
func TestDataLinkageNamesDataNoAliasStores(t *testing.T) {
	surface := DeriveDataLinkageSurface(linkageWorld(), "")
	if len(surface.UnlinkedData) != 1 {
		t.Fatalf("unlinkedData=%+v", surface.UnlinkedData)
	}
	if surface.UnlinkedData[0].Subject != "shop.audit" {
		t.Fatalf("unlinkedData=%+v", surface.UnlinkedData)
	}
	if surface.Declarations.UnlinkedData != 1 {
		t.Fatalf("declarations=%+v", surface.Declarations)
	}
}

// TestDataLinkageApplicationFilterNarrowsTheAnswer pins that an unknown
// application answers nothing rather than falling back to every application.
func TestDataLinkageApplicationFilterNarrowsTheAnswer(t *testing.T) {
	filtered := DeriveDataLinkageSurface(linkageWorld(), "shop_desk")
	if len(filtered.Links) != 2 {
		t.Fatalf("the application declares two links: %+v", filtered.Links)
	}
	unknown := DeriveDataLinkageSurface(linkageWorld(), "no_such_application")
	if len(unknown.Links) != 0 {
		t.Fatalf("an unknown application projected %d links", len(unknown.Links))
	}
}

// TestDataLinkageIsDeterministic pins the ordering, so a consumer can pin the
// answer by digest.
func TestDataLinkageIsDeterministic(t *testing.T) {
	first := DeriveDataLinkageSurface(linkageWorld(), "")
	second := DeriveDataLinkageSurface(linkageWorld(), "")
	if len(first.Links) != len(second.Links) {
		t.Fatalf("link counts differ")
	}
	for i := range first.Links {
		if first.Links[i].Alias != second.Links[i].Alias ||
			first.Links[i].Data != second.Links[i].Data {
			t.Fatalf("order differs at %d", i)
		}
	}
}
