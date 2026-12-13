package driver

import (
	"tei/internal/environment"
)

// QualifyHeaderDetailCoverage matches the Query a header-detail Pattern runs
// on provider against the Workspace's relation storage. It delegates to the
// shared qualifier; the CLI read path keeps its own method so callers do not
// change.
func (r Resolver) QualifyHeaderDetailCoverage(resolution ResolvedHeaderDetailContractQuery, provider environment.DatabaseProvider) HeaderDetailCoverage {
	return Qualify(
		resolution.Binding,
		resolution.Relation.Relation.ID,
		resolution.Relation.Target.ID,
		provider,
		r.world.ContractQuerySQLRealizations,
		r.world.Persistence,
	)
}
