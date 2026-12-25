// Package changeclass judges, for each change of a physical Schema Diff,
// whether a database already in use keeps serving readers and writers built
// before the change, and whether existing rows must be written before the
// change can hold.
//
// The vocabulary follows the staged migration design: a change that an old
// consumer cannot observe is carried by the expand phase, and a change that
// takes away something an old consumer uses is carried by the contract phase.
// Data work is reported separately, because "the structure is additive" and
// "the existing rows already satisfy it" are different claims: a uniqueness
// constraint is always a narrowing for a writer, even when no stored row
// violates it today.
//
// The package answers per change. It does not decide whether to apply a change,
// does not render SQL, and does not replace the provider's readiness
// assessment: the render and apply boundaries keep their own refusals, and a
// classification is advice about sequencing, not permission.
package changeclass

import (
	"strings"

	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
	"tei/internal/releaseplan"
)

// Evidence names where the facts behind one assessment came from, so a reader
// can tell "judged from the schema structure alone" from "judged after
// existing rows were counted".
type Evidence string

const (
	// EvidenceDiff means the answer follows from the declared and observed
	// schema structure in the diff.
	EvidenceDiff Evidence = "diff"
	// EvidenceConstraintData means existing rows were counted by the provider;
	// the counts are in Assessment.ObservedRows.
	EvidenceConstraintData Evidence = "constraint-data"
	// EvidenceUnsupplied means a fact the judgement needs was not supplied, so
	// the affected verdict is undetermined rather than assumed.
	EvidenceUnsupplied Evidence = "unsupplied"
)

// EvidenceSources lists every evidence value in report order.
var EvidenceSources = []Evidence{EvidenceDiff, EvidenceConstraintData, EvidenceUnsupplied}

func (e Evidence) Valid() bool {
	for _, valid := range EvidenceSources {
		if e == valid {
			return true
		}
	}
	return false
}

// DataMigration says whether existing rows must be written for the change to
// hold. A count of zero is only reported as NotRequired when the provider
// actually observed it: an unobserved count is not zero.
type DataMigration string

const (
	DataMigrationNotRequired  DataMigration = "not-required"
	DataMigrationRequired     DataMigration = "required"
	DataMigrationUndetermined DataMigration = "undetermined"
)

// DataMigrationVerdicts lists every verdict in report order.
var DataMigrationVerdicts = []DataMigration{DataMigrationNotRequired, DataMigrationRequired, DataMigrationUndetermined}

func (d DataMigration) Valid() bool {
	for _, valid := range DataMigrationVerdicts {
		if d == valid {
			return true
		}
	}
	return false
}

// Destructiveness says whether applying the change can lose stored values. It
// is a separate verdict from the class: dropping a column is both contract and
// loss, while requiring a column is contract and no loss.
type Destructiveness string

const (
	DestructivenessKeepsValues   Destructiveness = "keeps-stored-values"
	DestructivenessMayLoseValues Destructiveness = "may-lose-stored-values"
	DestructivenessLosesValues   Destructiveness = "loses-stored-values"
	DestructivenessUndetermined  Destructiveness = "undetermined"
)

// DestructivenessVerdicts lists every verdict in report order.
var DestructivenessVerdicts = []Destructiveness{
	DestructivenessKeepsValues, DestructivenessMayLoseValues,
	DestructivenessLosesValues, DestructivenessUndetermined,
}

func (d Destructiveness) Valid() bool {
	for _, valid := range DestructivenessVerdicts {
		if d == valid {
			return true
		}
	}
	return false
}

// Assessment is the judgement for one schemadiff.Change.
type Assessment struct {
	Change          schemadiff.Change                `json:"change"`
	Class           releaseplan.ChangeClassification `json:"class"`
	DataMigration   DataMigration                    `json:"dataMigration"`
	Destructiveness Destructiveness                  `json:"destructiveness"`
	Evidence        Evidence                         `json:"evidence"`
	// Reason states, in one sentence, why the class follows. A determined
	// assessment always states a reason: for expand and contract it names the
	// old consumer that keeps working or stops working.
	Reason string `json:"reason"`
	// ObservedRows is the number of existing rows that do not satisfy a
	// constraint the change adds, when Evidence is EvidenceConstraintData.
	// It is meaningful only with ObservedRowsKnown.
	ObservedRows int64 `json:"observedRows,omitempty"`
	// ObservedRowsKnown distinguishes "counted zero" from "not counted".
	ObservedRowsKnown bool `json:"observedRowsKnown"`
}

// Facts are the observations the judgement needs beyond the diff itself.
//
// The zero value is "nothing supplied": every judgement that depends on
// existing rows then returns undetermined rather than expanding. Callers that
// hold a provider observation fill CreatedTables and ConstraintData from it.
type Facts struct {
	// ConstraintData are the existing-row counts the provider observed for the
	// constraint additions in this diff. Entries whose Observed is false mean
	// the count failed; they stay undetermined.
	ConstraintData []ConstraintRowCounts
	// CreatedTables names the tables this diff creates. A constraint added to
	// a table created by the same diff cannot be violated by existing rows,
	// so its absence from ConstraintData is not uncertainty.
	CreatedTables []string
}

// ConstraintRowCounts is the subset of the provider's constraint-data
// observation the judgement reads. It is copied rather than imported so this
// package stays free of a provider dependency and can be fed from a JSON
// observation file.
type ConstraintRowCounts struct {
	Kind            string   `json:"kind"`
	Table           string   `json:"table"`
	Columns         []string `json:"columns,omitempty"`
	ReferencedTable string   `json:"referencedTable,omitempty"`
	// ReferencedColumns are the columns a foreign key compares with. Rows
	// counted against other columns of the same table do not answer the key.
	ReferencedColumns []string `json:"referencedColumns,omitempty"`
	// BeforeColumns is, for a primary-key replacement or removal, the key the
	// provider observed as the existing one. Counts taken for another old key
	// do not answer the change.
	BeforeColumns []string `json:"beforeColumns,omitempty"`
	Observed      bool     `json:"observed"`
	Reason        string   `json:"reason,omitempty"`
	// DuplicateRows counts rows whose key repeats, MissingReferenceRows counts
	// foreign-key rows with no referenced row, and NullKeyRows counts rows
	// with a NULL in a primary-key column.
	DuplicateRows        int64 `json:"duplicateRows,omitempty"`
	MissingReferenceRows int64 `json:"missingReferenceRows,omitempty"`
	NullKeyRows          int64 `json:"nullKeyRows,omitempty"`
	// RenameKind, BeforeName, NewName, SourceFound and NameOccupiedBy describe
	// a constraint rename the provider looked up in its catalog.
	RenameKind     string `json:"renameKind,omitempty"`
	BeforeName     string `json:"beforeName,omitempty"`
	NewName        string `json:"newName,omitempty"`
	SourceFound    bool   `json:"sourceFound,omitempty"`
	NameOccupiedBy string `json:"nameOccupiedBy,omitempty"`
}

// ViolatingRows returns the number of existing rows this observation says do
// not satisfy the constraint, and whether that number is known.
func (c ConstraintRowCounts) ViolatingRows() (int64, bool) {
	if !c.Observed {
		return 0, false
	}
	return c.DuplicateRows + c.MissingReferenceRows + c.NullKeyRows, true
}

// identity reproduces the provider's ConstraintDataCheck identity so a fact is
// paired with the change that required it.
func (c ConstraintRowCounts) identity() string {
	return strings.Join([]string{
		strings.TrimSpace(c.Kind), normalizedName(c.Table),
		strings.Join(normalizedNames(c.Columns), "\x1f"),
		normalizedName(c.ReferencedTable), strings.Join(normalizedNames(c.ReferencedColumns), "\x1f"),
		strings.Join(normalizedNames(c.BeforeColumns), "\x1f"),
		strings.TrimSpace(c.RenameKind), strings.TrimSpace(c.BeforeName), strings.TrimSpace(c.NewName),
	}, "\x1e")
}

// Report is the classification of one whole diff.
type Report struct {
	Database    string       `json:"database"`
	Assessments []Assessment `json:"assessments,omitempty"`
	// UndeterminedCount is stated on its own so an empty Assessments list is
	// not read as "nothing to do": it counts the changes this package could
	// not judge.
	UndeterminedCount int `json:"undeterminedCount"`
	// DataMigrationCount counts assessments whose existing rows must be
	// written. It includes undetermined ones in UndeterminedCount only when the
	// data verdict itself is undetermined, so the two counts answer different
	// questions.
	DataMigrationCount int `json:"dataMigrationCount"`
}

// Classify judges every change in diff, in diff order.
//
// The judgement is per change and independent of the order the changes appear
// in: this package says which release phase carries a change, not what an
// execution sequence may assume. A caller sequencing an apply still owns
// ordering, transactions and re-observation.
func Classify(diff schemadiff.Diff, facts Facts) Report {
	created := map[string]bool{}
	for _, table := range facts.CreatedTables {
		created[normalizedName(table)] = true
	}
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.CreateTable {
			created[normalizedName(change.Table)] = true
		}
	}
	counts := map[string]ConstraintRowCounts{}
	for _, c := range facts.ConstraintData {
		counts[c.identity()] = c
	}

	retyped := retypedColumns(diff)

	report := Report{Database: diff.Database}
	for _, change := range diff.Changes {
		assessment := assessChange(change, created, counts, retyped)
		if assessment.Class == releaseplan.ChangeClassUndetermined {
			report.UndeterminedCount++
		}
		if assessment.DataMigration == DataMigrationRequired || assessment.DataMigration == DataMigrationUndetermined {
			report.DataMigrationCount++
		}
		report.Assessments = append(report.Assessments, assessment)
	}
	return report
}

// Summary counts assessments per class, in ChangeClassifications order.
func (r Report) Summary() map[releaseplan.ChangeClassification]int {
	out := map[releaseplan.ChangeClassification]int{}
	for _, a := range r.Assessments {
		out[a.Class]++
	}
	return out
}

// RequiresOldConsumerStop lists the changes an old reader or writer cannot
// survive, in diff order. It is the contract-phase work list.
func (r Report) RequiresOldConsumerStop() []Assessment {
	var out []Assessment
	for _, a := range r.Assessments {
		if a.Class == releaseplan.ChangeClassContract {
			out = append(out, a)
		}
	}
	return out
}

// NeedsDataMigration lists the changes that need existing rows written, in
// diff order.
func (r Report) NeedsDataMigration() []Assessment {
	var out []Assessment
	for _, a := range r.Assessments {
		if a.DataMigration == DataMigrationRequired {
			out = append(out, a)
		}
	}
	return out
}

// Unjudged lists the changes this package could not judge, in diff order.
func (r Report) Unjudged() []Assessment {
	var out []Assessment
	for _, a := range r.Assessments {
		if a.Class == releaseplan.ChangeClassUndetermined {
			out = append(out, a)
		}
	}
	return out
}

func normalizedName(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func normalizedNames(values []string) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = normalizedName(value)
	}
	return out
}

// ColumnOf returns the assessment-relevant view of a physical column. A nil
// column is reported as not readable, never guessed.
func ColumnOf(column *physical.Column) (name string, nullable bool, ok bool) {
	if column == nil {
		return "", false, false
	}
	return column.Name, column.Nullable, true
}
