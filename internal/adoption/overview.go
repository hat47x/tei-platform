package adoption

import (
	"sort"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/ir"
	"tei/internal/releaseplan"
)

// OverviewSchemaVersion identifies the shape of one multi-database overview.
const OverviewSchemaVersion = "tei.adoption.overview/v0"

// DatabaseSummary is one database's contribution to the overview.
type DatabaseSummary struct {
	Database core.CanonicalID `json:"database"`
	// Tables is the total observed tables in this database.
	Tables int `json:"tables"`
	// Adopted is how many tables are modelled.
	Adopted int `json:"adopted"`
	// NotAdopted is how many are not modelled (drifted, candidate-only, or
	// undecidable). It is reported as one number because an overview answers
	// "how much of this database is still outside TEI", not per-state detail:
	// the per-state detail is the table plan's job.
	NotAdopted int `json:"notAdopted"`
	// Relations and RelationsAdopted are the same counts for foreign keys.
	Relations        int `json:"relations"`
	RelationsAdopted int `json:"relationsAdopted"`
	// Stage counts this database's objects per release-plan phase.
	Stage StageTotals `json:"stage"`
	// Action counts this database's next actions by who does them.
	Action NextActionTotals `json:"action"`
	// ObservedFingerprint is the catalog read this summary came from.
	ObservedFingerprint string `json:"observedFingerprint,omitempty"`
}

// OverviewTotals sums the databases.
type OverviewTotals struct {
	Databases        int `json:"databases"`
	Tables           int `json:"tables"`
	Adopted          int `json:"adopted"`
	NotAdopted       int `json:"notAdopted"`
	Relations        int `json:"relations"`
	RelationsAdopted int `json:"relationsAdopted"`
	// AskOwner and Author are the whole-system next actions. An overview reports
	// them because a reader deciding where to start needs the split, not a queue.
	AskOwner int `json:"askOwner"`
	Author   int `json:"author"`
	Observe  int `json:"observe"`
}

// Overview is the whole existing system across several databases.
//
// A legacy system is rarely one database. Reporting one at a time answers "how
// far is this database" but not "how far is the system", and a caller cannot
// tell whether it has looked at everything. This report exists to make partial
// adoption legible: each database keeps its own progress, and nothing is merged
// across them, because a table in one database is not the same object as a
// table with the same name in another.
type Overview struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	// Databases holds one summary per observed database, sorted by ID.
	Databases []DatabaseSummary `json:"databases"`
	// Totals sums them, so a caller reads the system figure without adding up.
	Totals OverviewTotals `json:"totals"`
	// Unmanaged lists observed databases the Workspace does not declare, or
	// declares with an ownership this report does not treat as managed here.
	// They are reported, not dropped: a database outside the managed set is the
	// clearest form of coexistence this report can show.
	Unmanaged []UnmanagedDatabase `json:"unmanaged,omitempty"`
	// AuthorityLimits states what this overview is not.
	AuthorityLimits []string `json:"authorityLimits"`
}

// UnmanagedDatabase is an observed database this report cannot plan against.
type UnmanagedDatabase struct {
	Database core.CanonicalID `json:"database"`
	// Tables is how many tables were observed, so a reader can see the size of
	// what is outside the managed set.
	Tables int `json:"tables"`
	// Reasons explains why it is unmanaged.
	Reasons []string `json:"reasons"`
}

var overviewAuthorityLimits = []string{
	"overview-is-read-only-and-does-not-change-the-world-databases-or-sources",
	"a-per-database-count-is-not-a-system-migration-status",
	"databases-are-not-merged-because-a-table-name-does-not-identify-an-object-across-them",
	"an-unmanaged-database-is-coexistence-not-a-failure",
	"an-overview-is-not-evidence-that-any-migration-was-applied",
}

// BuildOverview plans each observed database separately and sums the results.
// Every database is planned against the same World, because one World may
// describe several databases.
//
// A database the Workspace does not declare, or declares without managed-here
// ownership, is reported as unmanaged with its table count. Its tables are
// excluded from the totals: counting them as "not adopted" would suggest TEI is
// responsible for them, which is the opposite of coexistence.
func BuildOverview(w ir.World, observed []physical.SchemaSnapshot) Overview {
	out := Overview{
		SchemaVersion:   OverviewSchemaVersion,
		Effect:          "read-only",
		Databases:       []DatabaseSummary{},
		AuthorityLimits: append([]string(nil), overviewAuthorityLimits...),
	}

	declared := map[core.CanonicalID]bool{}
	for _, database := range w.Databases {
		if database.Ownership == "managed-here" {
			declared[database.ID] = true
		}
	}
	known := map[core.CanonicalID]bool{}
	for _, database := range w.Databases {
		known[database.ID] = true
	}

	for _, snapshot := range observed {
		normalized := snapshot.Normalize()
		id := normalized.Database
		if id == "" {
			continue
		}
		if !declared[id] {
			entry := UnmanagedDatabase{Database: id, Tables: len(normalized.Tables)}
			if known[id] {
				entry.Reasons = append(entry.Reasons, "the-workspace-declares-this-database-with-an-ownership-this-report-does-not-manage")
			} else {
				entry.Reasons = append(entry.Reasons, "the-workspace-does-not-declare-this-database")
			}
			entry.Reasons = append(entry.Reasons, "its-tables-are-excluded-from-the-totals")
			out.Unmanaged = append(out.Unmanaged, entry)
			continue
		}
		out.Databases = append(out.Databases, summarizeDatabase(w, normalized))
	}

	sort.SliceStable(out.Databases, func(i, j int) bool {
		return out.Databases[i].Database < out.Databases[j].Database
	})
	sort.SliceStable(out.Unmanaged, func(i, j int) bool {
		return out.Unmanaged[i].Database < out.Unmanaged[j].Database
	})
	out.Totals = sumOverview(out.Databases)
	return out
}

// summarizeDatabase plans one database and reduces the answers to counts.
func summarizeDatabase(w ir.World, observed physical.SchemaSnapshot) DatabaseSummary {
	tables := Build(w, observed)
	relations := BuildRelations(w, observed)
	stages := BuildStages(w, observed)
	actions := BuildNextActions(stages)

	summary := DatabaseSummary{
		Database:            tables.Database,
		Tables:              len(tables.Tables),
		Adopted:             tables.Totals.Modelled,
		Relations:           len(relations.Relations),
		RelationsAdopted:    relations.Totals.Modelled,
		Stage:               stages.Totals,
		Action:              actions.Totals,
		ObservedFingerprint: tables.ObservedFingerprint,
	}
	summary.NotAdopted = summary.Tables - summary.Adopted
	return summary
}

func sumOverview(summaries []DatabaseSummary) OverviewTotals {
	total := OverviewTotals{Databases: len(summaries)}
	for _, summary := range summaries {
		total.Tables += summary.Tables
		total.Adopted += summary.Adopted
		total.NotAdopted += summary.NotAdopted
		total.Relations += summary.Relations
		total.RelationsAdopted += summary.RelationsAdopted
		total.AskOwner += summary.Action.AskOwner
		total.Author += summary.Action.Author
		total.Observe += summary.Action.Observe
	}
	return total
}

// SortedStages is a small helper so a consumer can print the stages in order
// without hard-coding the sequence.
func SortedStages() []releaseplan.Phase {
	return append([]releaseplan.Phase(nil), releaseplan.Phases...)
}
