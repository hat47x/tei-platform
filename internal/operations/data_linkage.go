package operations

import (
	"fmt"
	"sort"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// DataLinkageSchemaVersion identifies the read-only projection of how an
// application's data is linked to the databases that hold it.
const DataLinkageSchemaVersion = "tei.operations.data-linkage/v0"

// DataLinkageProviderNotDerived is the value a field carries when no
// declaration states it.
//
// A Provider IS derivable: an environment declares a database instance with a
// Provider and binds an application's alias to that instance. What is not
// derivable is the host serving it and whether it is reachable today, because
// no declaration names a host or states that a connection succeeds.
const DataLinkageProviderNotDerived = "not-derived"

// DataLinkageSurface is how an application's data is linked, read without
// executing or connecting to anything.
//
// The question it answers is the one a person integrating two systems asks
// first: "where does this Data live, under which contract, through which
// alias, and what does the declaration say about who may read or write it?"
//
// It answers that from the declaration and stops there. The Provider is
// derivable — an environment selects one per database instance and binds an
// alias to it — but the host serving that instance, whether it is reachable
// today and what a read would return are different questions, and answering
// them here would turn a declaration into a claim.
type DataLinkageSurface struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	// Application is the application whose linkage is read. It is empty when
	// every application in the World was read.
	Application      string `json:"application,omitempty"`
	WorldFingerprint string `json:"worldFingerprint,omitempty"`
	ModelRevision    string `json:"modelRevision,omitempty"`
	// Links lists one entry per (alias, Data) pair the application declares.
	Links []DataLinkage `json:"links"`
	// UnlinkedData names the Data an application's patterns use but no database
	// alias stores. It is stated rather than dropped: a Data with no storage is
	// a gap somebody must see, not an absence.
	UnlinkedData []DataLinkageGap `json:"unlinkedData,omitempty"`
	// UnlinkedAliases names the aliases that produced no link. It exists so
	// "this alias reaches nothing" is distinguishable from "this alias was
	// never examined": the declaration count says how many aliases were read,
	// and this says which of them reached no Data.
	UnlinkedAliases []DataLinkageGap `json:"unlinkedAliases,omitempty"`
	// UnmetRequirements names the contract requirements a database does not
	// satisfy. They are reported at the alias level, because an alias whose
	// requirement is unmet may reach nothing at all.
	UnmetRequirements []DataLinkageGap `json:"unmetRequirements,omitempty"`
	// Declarations counts what was read.
	Declarations DataLinkageDeclarations `json:"declarations"`
	// AuthorityLimits states what this answer does not grant.
	AuthorityLimits []string `json:"authorityLimits"`
}

// DataLinkage is one Data's linkage to a database, through one alias.
type DataLinkage struct {
	// Application and Alias identify the route: the application reaches the
	// database through a named alias, and the alias carries the access mode.
	Application core.CanonicalID `json:"application"`
	Alias       core.LocalName   `json:"alias"`
	// Access is the declared access mode ("read" / "read-write").
	Access string `json:"access"`
	// TargetDatabase is the database the alias points at.
	TargetDatabase core.CanonicalID `json:"targetDatabase"`
	// Data is the semantic Data the alias reaches.
	Data core.CanonicalID `json:"data"`
	// Table is the physical table the persistence mapping declares. It is the
	// mapping's own statement, not a guess from the Data name.
	Table string `json:"table,omitempty"`
	// Mapping names the persistence mapping that binds them.
	Mapping core.CanonicalID `json:"mapping,omitempty"`
	// RequiredContracts lists the contracts the alias requires, with the
	// compatible major version the alias asks for.
	RequiredContracts []DataLinkageContract `json:"requiredContracts,omitempty"`
	// ContractCoverage names, per required contract, whether the target
	// database declares a matching contract. A missing one is a gap the
	// declaration carries, not a reason to omit the requirement.
	ContractCoverage []DataLinkageCoverage `json:"contractCoverage,omitempty"`
	// Writes names the Data the database contract declares as writable. It is
	// the contract's own statement; the linkage does not widen it.
	Writes []core.CanonicalID `json:"writes,omitempty"`
	// Provider states that no Provider is selected by this projection.
	Provider DataLinkageProvider `json:"provider"`
	// Unresolved names what could not be resolved for this link.
	Unresolved []DataLinkageGap `json:"unresolved,omitempty"`
}

// DataLinkageContract is one contract the alias requires.
type DataLinkageContract struct {
	Contract core.CanonicalID `json:"contract"`
	// CompatibleMajor is the major version the alias requires.
	CompatibleMajor int `json:"compatibleMajor"`
}

// DataLinkageCoverage says whether the target database declares the contract the
// alias requires.
type DataLinkageCoverage struct {
	Contract core.CanonicalID `json:"contract"`
	// Declared is true when the target database declares a contract with that
	// ID. A false value means the requirement is unmet, which the reader states.
	Declared bool `json:"declared"`
	// Version is the version the target database declares, when it declares one.
	Version string `json:"version,omitempty"`
}

// DataLinkageProvider states the connection behaviour TEI does not derive.
type DataLinkageProvider struct {
	Selected  string `json:"selected"`
	Host      string `json:"host"`
	Reachable string `json:"reachable"`
	Reason    string `json:"reason"`
}

type DataLinkageGap = ProjectionGap

// DataLinkageDeclarations counts the declarations this projection read.
type DataLinkageDeclarations struct {
	Applications     int `json:"applications"`
	Aliases          int `json:"aliases"`
	Links            int `json:"links"`
	UnlinkedData     int `json:"unlinkedData"`
	MissingContracts int `json:"missingContracts"`
}

// DataLinkageAuthorityLimits is the fixed set of statements this projection
// makes about its own authority.
func DataLinkageAuthorityLimits() []string {
	return []string{
		"data-linkage-is-a-derived-read-only-projection",
		"a-selected-provider-is-a-declaration-not-a-connection",
		"declared-contract-is-not-a-reachable-database",
		"no-connection-or-read-authority-is-granted",
	}
}

// DeriveDataLinkageSurface projects how an application's data is linked to the
// databases that hold it.
//
// An application filter restricts the result to that application. A Data the
// application's patterns use but no alias stores is reported as unlinked, because
// a Data with no storage is a gap somebody must see.
func DeriveDataLinkageSurface(world ir.World, applicationFilter string) DataLinkageSurface {
	out := DataLinkageSurface{
		SchemaVersion:   DataLinkageSchemaVersion,
		Effect:          "read-only",
		Application:     applicationFilter,
		Links:           []DataLinkage{},
		AuthorityLimits: DataLinkageAuthorityLimits(),
	}

	databases := databaseIndex(world)
	mappings := persistenceIndex(world)
	declaredData := semanticDataIndex(world)
	owners := attributeOwners(world)

	applications := append([]application.Application(nil), world.Applications...)
	sort.Slice(applications, func(i, j int) bool { return applications[i].ID < applications[j].ID })

	for _, app := range applications {
		if applicationFilter != "" && string(app.ID) != applicationFilter {
			continue
		}
		out.Declarations.Applications++

		aliases := append([]application.DatabaseRequirement(nil), app.Databases...)
		sort.Slice(aliases, func(i, j int) bool { return aliases[i].Alias < aliases[j].Alias })
		for _, alias := range aliases {
			out.Declarations.Aliases++
			linksBefore := out.Declarations.Links

			target, hasTarget := databases[alias.TargetDatabase]
			// An unmet requirement is reported even when the alias reaches
			// nothing. It is a requirement the database does not satisfy, and
			// a reader who saw only the satisfied ones would believe every
			// requirement was met.
			for _, requirement := range alias.RequiredContracts {
				if contractDeclared(target, hasTarget, requirement.ContractID) {
					continue
				}
				out.Declarations.MissingContracts++
				out.UnmetRequirements = append(out.UnmetRequirements, DataLinkageGap{
					Subject: string(app.ID) + "/" + string(alias.Alias),
					Reason:  "required-contract-not-declared",
					Detail:  "the alias requires contract " + string(requirement.ContractID) + ", which database " + string(alias.TargetDatabase) + " does not declare",
				})
			}
			for _, semanticData := range persistenceDataFor(mappings, alias.TargetDatabase) {
				mapping, hasMapping := mappings[semanticData]
				// An alias reaches the Data its contracts cover, not every Data
				// the database happens to store. A read-only alias that listed
				// the whole database's contents would read as a permission it
				// does not have.
				if !aliasCoversData(alias, target, hasTarget, semanticData, owners) {
					continue
				}
				link := DataLinkage{
					Application:    app.ID,
					Alias:          alias.Alias,
					Access:         string(alias.Access),
					TargetDatabase: alias.TargetDatabase,
					Data:           semanticData,
					Mapping:        mapping.ID,
					Table:          mapping.Table,
					Provider: DataLinkageProvider{
						Selected:  selectedProviderFor(world.Environments, app.ID, alias.Alias),
						Host:      DataLinkageProviderNotDerived,
						Reachable: DataLinkageProviderNotDerived,
						Reason:    "an environment selects a Provider per database instance and binds an alias to it, so the Provider is derived; no declaration names the host serving it or states that a connection succeeds, so those stay not-derived",
					},
				}
				for _, requirement := range alias.RequiredContracts {
					link.RequiredContracts = append(link.RequiredContracts, DataLinkageContract{
						Contract:        requirement.ContractID,
						CompatibleMajor: requirement.CompatibleMajor,
					})
					coverage := DataLinkageCoverage{Contract: requirement.ContractID}
					if hasTarget {
						for _, contract := range target.Contracts {
							if contract.ID != requirement.ContractID {
								continue
							}
							coverage.Declared = true
							coverage.Version = fmt.Sprintf("%d.%d", contract.Version.Major, contract.Version.Minor)
						}
					}
					if !coverage.Declared {
						link.Unresolved = append(link.Unresolved, DataLinkageGap{
							Subject: string(app.ID) + "/" + string(alias.Alias),
							Reason:  "required-contract-not-declared",
							Detail:  "the alias requires contract " + string(requirement.ContractID) + ", which database " + string(alias.TargetDatabase) + " does not declare",
						})
					}
					link.ContractCoverage = append(link.ContractCoverage, coverage)
				}
				// The writable Data the target database's contracts declare. It is
				// the contract's own statement: the linkage does not widen a
				// contract's write set by what an alias can access.
				//
				// A contract may write a Data or one of its attributes, and the
				// two mean different things to a reader: writing the whole Data
				// and writing one of its columns are not the same permission.
				// Both are carried, so the reader sees which one the contract
				// actually declares.
				if hasTarget {
					for _, contract := range target.Contracts {
						for _, written := range contract.Writes {
							if written == semanticData {
								link.Writes = append(link.Writes, written)
								continue
							}
							if owner, ok := owners[written]; ok && owner == semanticData {
								link.Writes = append(link.Writes, written)
							}
						}
					}
				}
				sort.Slice(link.Writes, func(i, j int) bool { return link.Writes[i] < link.Writes[j] })
				if !hasMapping {
					link.Unresolved = append(link.Unresolved, DataLinkageGap{
						Subject: string(app.ID) + "/" + string(alias.Alias),
						Reason:  "no-persistence-mapping",
						Detail:  "database " + string(alias.TargetDatabase) + " declares no persistence mapping for " + string(semanticData),
					})
				}
				if _, known := declaredData[semanticData]; !known {
					link.Unresolved = append(link.Unresolved, DataLinkageGap{
						Subject: string(app.ID) + "/" + string(alias.Alias),
						Reason:  "unknown-data",
						Detail:  "the persistence mapping stores " + string(semanticData) + ", which the World does not declare as Data",
					})
				}
				out.Links = append(out.Links, link)
				out.Declarations.Links++
			}
			// An alias that produced no link is reported. Three aliases
			// declared and two links emitted leaves a reader unable to tell
			// whether the third reaches nothing or was never examined; that is
			// exactly the silent drop this projection exists to prevent.
			if out.Declarations.Links == linksBefore {
				out.UnlinkedAliases = append(out.UnlinkedAliases, DataLinkageGap{
					Subject: string(app.ID) + "/" + string(alias.Alias),
					Reason:  "alias-reaches-no-data",
					Detail:  "the alias targets " + string(alias.TargetDatabase) + " but no contract it requires covers a Data that database stores with a persistence mapping",
				})
			}
		}

		// Data the application uses but no alias stores.
		stored := map[core.CanonicalID]bool{}
		for _, link := range out.Links {
			if link.Application == app.ID {
				stored[link.Data] = true
			}
		}
		for _, semanticData := range applicationData(app) {
			if stored[semanticData] {
				continue
			}
			out.UnlinkedData = append(out.UnlinkedData, DataLinkageGap{
				Subject: string(semanticData),
				Reason:  "no-database-alias-stores-this-data",
				Detail:  "application " + string(app.ID) + " uses this Data, but none of its database aliases declares a persistence mapping for it",
			})
			out.Declarations.UnlinkedData++
		}
	}

	sort.Slice(out.Links, func(i, j int) bool {
		if out.Links[i].Application != out.Links[j].Application {
			return out.Links[i].Application < out.Links[j].Application
		}
		if out.Links[i].Alias != out.Links[j].Alias {
			return out.Links[i].Alias < out.Links[j].Alias
		}
		return out.Links[i].Data < out.Links[j].Data
	})
	sort.Slice(out.UnlinkedData, func(i, j int) bool { return out.UnlinkedData[i].Subject < out.UnlinkedData[j].Subject })
	sort.Slice(out.UnmetRequirements, func(i, j int) bool { return out.UnmetRequirements[i].Subject < out.UnmetRequirements[j].Subject })
	if len(out.UnlinkedData) == 0 {
		out.UnlinkedData = nil
	}
	if len(out.UnmetRequirements) == 0 {
		out.UnmetRequirements = nil
	}
	return out
}

// contractDeclared reports whether a database declares a contract with an ID.
func contractDeclared(target database.Database, hasTarget bool, contractID core.CanonicalID) bool {
	if !hasTarget {
		return false
	}
	for _, contract := range target.Contracts {
		if contract.ID == contractID {
			return true
		}
	}
	return false
}

// DataLinkageWorkspace reads a Workspace root and derives the data linkage
// surface, adding the fingerprints the other read-only commands publish.
func DataLinkageWorkspace(root, applicationID string) (DataLinkageSurface, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return DataLinkageSurface{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	idx, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return DataLinkageSurface{}, &ValidationFailure{Stage: StageSourceIndex, Err: err}
	}
	out := DeriveDataLinkageSurface(loaded.World, applicationID)
	worldFP, _, err := workspaceProjectionFingerprints(loaded.World, idx)
	if err != nil {
		return DataLinkageSurface{}, err
	}
	out.WorldFingerprint = worldFP
	out.ModelRevision = sourceindex.ModelRevision(idx)
	return out, nil
}

// databaseIndex indexes every declared database by canonical ID.
func databaseIndex(world ir.World) map[core.CanonicalID]database.Database {
	out := map[core.CanonicalID]database.Database{}
	for _, declared := range world.Databases {
		if _, exists := out[declared.ID]; exists {
			continue
		}
		out[declared.ID] = declared
	}
	return out
}

// persistenceIndex indexes every persistence mapping by the Data it stores.
func persistenceIndex(world ir.World) map[core.CanonicalID]persistence.Mapping {
	out := map[core.CanonicalID]persistence.Mapping{}
	for _, mapping := range world.Persistence {
		if _, exists := out[mapping.SemanticData]; exists {
			continue
		}
		out[mapping.SemanticData] = mapping
	}
	return out
}

// persistenceDataFor lists the Data a database stores, in a deterministic order.
func persistenceDataFor(mappings map[core.CanonicalID]persistence.Mapping, databaseID core.CanonicalID) []core.CanonicalID {
	var out []core.CanonicalID
	for data, mapping := range mappings {
		if mapping.Database == databaseID {
			out = append(out, data)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// applicationData lists the Data an application's patterns use.
func applicationData(app application.Application) []core.CanonicalID {
	seen := map[core.CanonicalID]bool{}
	var out []core.CanonicalID
	for _, pattern := range app.Patterns {
		if pattern.Data == "" || seen[pattern.Data] {
			continue
		}
		seen[pattern.Data] = true
		out = append(out, pattern.Data)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// aliasCoversData reports whether an alias's required contracts cover a Data.
//
// The coverage comes from the contracts the alias requires: a contract that
// reads or writes the Data (or one of its attributes) covers it. An alias that
// requires no contract covers nothing, because the declaration then says
// nothing about what the alias may reach.
func aliasCoversData(
	alias application.DatabaseRequirement,
	target database.Database,
	hasTarget bool,
	data core.CanonicalID,
	owners map[core.CanonicalID]core.CanonicalID,
) bool {
	if !hasTarget {
		return false
	}
	for _, requirement := range alias.RequiredContracts {
		for _, contract := range target.Contracts {
			if contract.ID != requirement.ContractID {
				continue
			}
			for _, read := range contract.Reads {
				if read == data {
					return true
				}
				if owner, ok := owners[read]; ok && owner == data {
					return true
				}
			}
			for _, written := range contract.Writes {
				if written == data {
					return true
				}
				if owner, ok := owners[written]; ok && owner == data {
					return true
				}
			}
		}
	}
	return false
}

// attributeOwners indexes, for each declared attribute, the Data that owns it.
func attributeOwners(world ir.World) map[core.CanonicalID]core.CanonicalID {
	out := map[core.CanonicalID]core.CanonicalID{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				if _, exists := out[attribute.ID]; exists {
					continue
				}
				out[attribute.ID] = data.ID
			}
		}
	}
	return out
}

// selectedProviderFor returns the Provider an environment selects for an
// application's alias, or not-derived when no environment binds it.
//
// The chain is the declaration's own: an environment binds (application, alias)
// to a database instance, and that instance names its Provider. A Provider is
// therefore a declaration, not an inference. Where no environment binds the
// alias, this reports not-derived rather than guessing, because "no environment
// declares this alias" and "the alias needs no Provider" are different
// statements — and an empty Provider on an instance is likewise treated as
// nothing stated, not as a generic Provider.
func selectedProviderFor(environments []environment.Environment, application core.CanonicalID, alias core.LocalName) string {
	for _, env := range environments {
		for _, binding := range env.Bindings {
			if binding.Application != application || binding.Alias != alias {
				continue
			}
			instance, ok := env.InstanceByID(binding.Instance)
			if !ok || instance.Provider == "" {
				continue
			}
			return string(instance.Provider)
		}
	}
	return DataLinkageProviderNotDerived
}
