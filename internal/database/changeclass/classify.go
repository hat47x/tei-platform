package changeclass

import (
	"fmt"
	"strings"

	"tei/internal/database/schemadiff"
	"tei/internal/releaseplan"
)

// assessChange judges one change. The switch is exhaustive over the change
// kinds schemadiff declares; an unknown kind is undetermined rather than
// silently accepted, so a new kind cannot inherit a neighbour's answer.
func assessChange(change schemadiff.Change, created map[string]bool, counts map[string]ConstraintRowCounts, retyped map[string]bool) Assessment {
	assessment := Assessment{
		Change:          change,
		Class:           releaseplan.ChangeClassUndetermined,
		DataMigration:   DataMigrationNotRequired,
		Destructiveness: DestructivenessKeepsValues,
		Evidence:        EvidenceDiff,
	}

	switch change.Kind {
	case schemadiff.CreateTable:
		assessment.Class = releaseplan.ChangeClassExpand
		assessment.Reason = "a new table is invisible to readers and writers built before it exists"

	case schemadiff.DropTable:
		assessment.Class = releaseplan.ChangeClassContract
		assessment.Destructiveness = DestructivenessLosesValues
		assessment.Reason = "dropping the table removes every column a reader or writer built before the drop may address, and the stored values go with it"

	case schemadiff.AddColumn:
		assessAddColumn(&assessment, change, created)

	case schemadiff.DropColumn:
		assessment.Class = releaseplan.ChangeClassContract
		assessment.Destructiveness = DestructivenessLosesValues
		assessment.Reason = "dropping the column removes a column a reader or writer built before the drop may address, and the stored values go with it"

	case schemadiff.AlterColumn:
		assessAlterColumn(&assessment, change)

	case schemadiff.ChangePrimaryKey:
		assessPrimaryKey(&assessment, change, created, counts, retyped)

	case schemadiff.AddUniqueConstraint:
		assessNarrowingConstraint(&assessment, change, created, counts, retyped, "unique constraint")
	case schemadiff.DropUniqueConstraint:
		assessment.Class = releaseplan.ChangeClassExpand
		assessment.Reason = "dropping the uniqueness constraint removes nothing a reader addresses; a writer gains what it could not write before"

	case schemadiff.AddForeignKey:
		assessNarrowingConstraint(&assessment, change, created, counts, retyped, "foreign key")
	case schemadiff.DropForeignKey:
		assessment.Class = releaseplan.ChangeClassExpand
		assessment.Reason = "dropping the foreign key removes nothing a reader addresses; a writer gains what it could not write before"

	case schemadiff.RenameConstraint:
		assessment.Class = releaseplan.ChangeClassExpand
		assessment.Reason = "renaming a constraint changes the name the desired schema declares, not the enforcement a reader or writer observes"
		assessRenameConstraint(&assessment, change, counts)

	case schemadiff.AddIndex:
		assessment.Class = releaseplan.ChangeClassExpand
		assessment.Reason = "an added index changes the access path, not what a reader may address or a writer may write"

	case schemadiff.DropIndex:
		assessment.Class = releaseplan.ChangeClassExpand
		assessment.Reason = "a dropped index changes the access path, not what a reader may address or a writer may write"

	case schemadiff.IndexStateDrift:
		assessment.Class = releaseplan.ChangeClassExpand
		assessment.Reason = "the declared index already exists but is not usable; repairing it restores the declared access path"

	default:
		assessment.Evidence = EvidenceUnsupplied
		assessment.Destructiveness = DestructivenessUndetermined
		assessment.Reason = fmt.Sprintf("change kind %q has no stated compatibility rule", change.Kind)
	}

	return assessment
}

// assessAddColumn judges one column addition. Whether an old writer keeps
// working is decided by whether it can omit the new column: a nullable column
// can be omitted, a required column cannot. A column of a table the same diff
// creates has neither an old writer nor an existing row, so it is expand
// whatever its nullability.
func assessAddColumn(assessment *Assessment, change schemadiff.Change, created map[string]bool) {
	name, nullable, ok := ColumnOf(change.Column)
	if !ok {
		assessment.Evidence = EvidenceUnsupplied
		assessment.Destructiveness = DestructivenessUndetermined
		assessment.Reason = "add-column carries no column definition, so it cannot be judged"
		return
	}
	if created[normalizedName(change.Table)] {
		assessment.Class = releaseplan.ChangeClassExpand
		assessment.Reason = "the column belongs to a table the same diff creates, so no reader or writer built before it can observe the column"
		return
	}
	switch {
	case nullable:
		assessment.Class = releaseplan.ChangeClassExpand
		assessment.Reason = "a nullable column can be omitted by a writer built before the column exists, and no reader built before it asked for the column"
	case strings.TrimSpace(change.Column.Default) != "":
		// The structure is additive, but the value written into existing rows
		// is a data decision, so the column is not simply "expand".
		assessment.Class = releaseplan.ChangeClassPopulate
		assessment.DataMigration = DataMigrationRequired
		assessment.Reason = "a required column with a default writes that default into existing rows, so the value it puts there is a data decision"
	default:
		// The change is contract for an old writer, and it cannot be applied to
		// a table that already holds rows without writing them: PostgreSQL
		// refuses ADD COLUMN ... NOT NULL on a non-empty table. Whether the
		// table is empty was not observed, so the data verdict stays
		// undetermined rather than claiming nothing needs writing.
		assessment.Class = releaseplan.ChangeClassContract
		assessment.DataMigration = DataMigrationUndetermined
		assessment.Evidence = EvidenceUnsupplied
		assessment.Reason = "a required column (" + name + ") with no default cannot be omitted by a writer built before the column exists, and adding it to a table that already holds rows fails; whether the table holds rows was not observed"
	}
}

// assessAlterColumn judges one column alteration. Loosening keeps old writers
// working; tightening does not. A tightening whose existing NULLs were never
// counted stays undetermined: an unobserved count is not zero.
func assessAlterColumn(assessment *Assessment, change schemadiff.Change) {
	_, afterNullable, afterOK := ColumnOf(change.Column)
	_, beforeNullable, beforeOK := ColumnOf(change.BeforeColumn)
	if !afterOK || !beforeOK {
		assessment.Evidence = EvidenceUnsupplied
		assessment.Destructiveness = DestructivenessUndetermined
		assessment.Reason = "alter-column does not carry both the declared and the observed column"
		return
	}
	after, before := change.Column, change.BeforeColumn
	typeChanged := physicalTypeChanged(change)
	defaultChanged := strings.TrimSpace(after.Default) != strings.TrimSpace(before.Default)

	switch {
	case typeChanged:
		assessment.Class = releaseplan.ChangeClassContract
		assessment.Destructiveness = DestructivenessMayLoseValues
		assessment.Reason = fmt.Sprintf("changing the physical type from %q to %q changes the values a reader receives and the values a writer must send", before.PhysicalType, after.PhysicalType)
		if defaultChanged {
			assessment.Reason += "; the default changes with it"
		}
		// A widening type change may keep every value; a narrowing one may
		// round or truncate. Without a declared conversion the judgement is
		// undetermined, and undetermined is never read as "keeps values".
		assessment.Destructiveness = DestructivenessUndetermined
		assessment.Evidence = EvidenceUnsupplied
		// A value may not convert, may collide in a key after it converts, or may
		// be a NULL the same change forbids, and none of those was counted.
		assessment.DataMigration = DataMigrationUndetermined
		assessment.Reason += "; whether every existing row converts and still satisfies the keys, constraints and nullability of the column was not observed"
	case !beforeNullable && afterNullable:
		assessment.Class = releaseplan.ChangeClassExpand
		assessment.Reason = "allowing NULL accepts writers that omitted the column, and removes no value a reader could address"
	case beforeNullable && !afterNullable:
		assessment.Class = releaseplan.ChangeClassUndetermined
		assessment.Evidence = EvidenceUnsupplied
		assessment.Reason = "making the column required needs every existing row to hold a value, and the existing NULL count was not observed"
		assessment.DataMigration = DataMigrationUndetermined
	case defaultChanged && strings.TrimSpace(after.Default) == "":
		assessment.Class = releaseplan.ChangeClassContract
		assessment.Reason = "removing the default changes what a writer that omits the column stores, so a reader built before the change sees a different value"
	case defaultChanged:
		assessment.Class = releaseplan.ChangeClassContract
		assessment.Reason = "changing the default changes what a writer that omits the column stores, so a reader built before the change sees a different value"
	}
}

// assessPrimaryKey judges one primary-key change. Adding a key to an existing
// table, or replacing its key, needs the existing rows to satisfy the new key,
// so the provider's counts decide whether the data question is answered and
// whether it needs data work.
func assessPrimaryKey(assessment *Assessment, change schemadiff.Change, created map[string]bool, counts map[string]ConstraintRowCounts, retyped map[string]bool) {
	before, after := change.BeforePrimaryKey, change.PrimaryKey
	switch {
	case len(after) == 0 && len(before) == 0:
		assessment.Evidence = EvidenceUnsupplied
		assessment.Destructiveness = DestructivenessUndetermined
		assessment.Reason = "change-primary-key names neither the observed nor the declared key"
	case len(after) == 0:
		assessment.Class = releaseplan.ChangeClassContract
		assessment.Reason = "removing the primary key removes the uniqueness and identity a writer and a reader built before the change rely on"
	case len(before) == 0:
		assessNarrowingConstraint(assessment, change, created, counts, retyped, "primary key")
	default:
		assessment.Class = releaseplan.ChangeClassContract
		assessment.Reason = "replacing the primary key changes the identity a writer and a reader built before the change address a row by"
		assessExistingRows(assessment, change, counts, retyped)
	}
}

// assessNarrowingConstraint judges a change that restricts what a writer may
// store: a unique constraint, a foreign key, or a primary key added to a table
// that already exists.
func assessNarrowingConstraint(assessment *Assessment, change schemadiff.Change, created map[string]bool, counts map[string]ConstraintRowCounts, retyped map[string]bool, what string) {
	assessment.Class = releaseplan.ChangeClassContract
	assessment.Reason = fmt.Sprintf("adding a %s narrows what a writer built before it may write", what)
	if created[normalizedName(change.Table)] {
		assessment.Class = releaseplan.ChangeClassExpand
		assessment.Reason = fmt.Sprintf("the %s is added to a table the same diff creates, so no writer built before it can observe the restriction", what)
		return
	}
	assessExistingRows(assessment, change, counts, retyped)
}

// assessExistingRows answers whether existing rows must be written before the
// constraint can hold, and appends that answer to the reason the caller already
// stated. An absent or failed count stays undetermined, and so does a zero
// counted under a column type the same diff changes: values that differ before
// the conversion may be equal after it.
func assessExistingRows(assessment *Assessment, change schemadiff.Change, counts map[string]ConstraintRowCounts, retyped map[string]bool) {
	check, ok := lookupConstraintCounts(change, counts)
	if !ok {
		assessment.DataMigration = DataMigrationUndetermined
		assessment.Evidence = EvidenceUnsupplied
		assessment.Reason += "; the existing rows that would violate it were not counted, so whether they must be written is not judged"
		return
	}
	violating, known := check.ViolatingRows()
	if !known {
		assessment.DataMigration = DataMigrationUndetermined
		assessment.Evidence = EvidenceUnsupplied
		assessment.Reason += "; counting the existing rows failed (" + firstNonEmpty(check.Reason, "no reason recorded") + "), so whether they must be written is not judged"
		return
	}
	columns := retypedConstraintColumns(change, retyped)
	if violating == 0 && len(columns) > 0 {
		assessment.DataMigration = DataMigrationUndetermined
		assessment.Evidence = EvidenceUnsupplied
		assessment.Reason += "; no violating row was counted, but the same diff changes the type of " + strings.Join(columns, ", ") + ", and the count was taken before that conversion, so whether rows must be written is not judged"
		return
	}
	assessment.Evidence = EvidenceConstraintData
	assessment.ObservedRows = violating
	assessment.ObservedRowsKnown = true
	if violating > 0 {
		assessment.DataMigration = DataMigrationRequired
		assessment.Reason += fmt.Sprintf("; %d existing row(s) do not satisfy it, so they must be written before the constraint can hold", violating)
		if len(columns) > 0 {
			assessment.Reason += "; the count was taken before the same diff changes the type of " + strings.Join(columns, ", ") + ", and the conversion may change which rows violate it"
		}
		return
	}
	assessment.DataMigration = DataMigrationNotRequired
	assessment.Reason += "; the observed rows already satisfy it, so no backfill is needed even though the restriction still belongs to the contract phase"
}

// retypedColumns names, as table.column, every column whose physical type this
// diff changes.
func retypedColumns(diff schemadiff.Diff) map[string]bool {
	out := map[string]bool{}
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.AlterColumn && change.Column != nil && change.BeforeColumn != nil && physicalTypeChanged(change) {
			out[normalizedName(change.Table)+"."+normalizedName(change.Column.Name)] = true
		}
	}
	return out
}

func physicalTypeChanged(change schemadiff.Change) bool {
	return !strings.EqualFold(strings.TrimSpace(change.Column.PhysicalType), strings.TrimSpace(change.BeforeColumn.PhysicalType))
}

// retypedConstraintColumns lists the columns the constraint compares, on either
// side of a foreign key, whose type the same diff changes.
func retypedConstraintColumns(change schemadiff.Change, retyped map[string]bool) []string {
	var out []string
	add := func(table string, columns []string) {
		for _, column := range columns {
			if name := normalizedName(table) + "." + normalizedName(column); retyped[name] {
				out = append(out, name)
			}
		}
	}
	add(change.Table, change.PrimaryKey)
	if change.UniqueConstraint != nil {
		add(change.Table, change.UniqueConstraint.Columns)
	}
	if change.ForeignKey != nil {
		add(change.Table, change.ForeignKey.Columns)
		referenced := strings.TrimSpace(change.ForeignKey.ReferencedTable)
		if schema := strings.TrimSpace(change.ForeignKey.ReferencedSchema); schema != "" {
			referenced = schema + "." + referenced
		}
		add(referenced, change.ForeignKey.ReferencedColumns)
	}
	return out
}

// assessRenameConstraint records a rename the provider observed as stale or
// blocked. A rename whose source is missing is not a rename at all, and a
// rename into an occupied name would not apply; both stay undetermined instead
// of being reported as expand.
func assessRenameConstraint(assessment *Assessment, change schemadiff.Change, counts map[string]ConstraintRowCounts) {
	check, ok := lookupConstraintCounts(change, counts)
	if !ok {
		// Rename facts are not required to judge the class; they only refine
		// it. Without them the metadata-only answer stands, and the apply
		// boundary still refuses a stale rename itself.
		return
	}
	switch {
	case !check.Observed:
		assessment.Class = releaseplan.ChangeClassUndetermined
		assessment.Evidence = EvidenceUnsupplied
		assessment.Reason = "the constraint rename facts were not observed: " + firstNonEmpty(check.Reason, "no reason recorded")
	case !check.SourceFound:
		assessment.Class = releaseplan.ChangeClassUndetermined
		assessment.Reason = "the constraint the rename starts from no longer exists, so this is not a rename of the observed schema"
	case strings.TrimSpace(check.NameOccupiedBy) != "":
		assessment.Class = releaseplan.ChangeClassUndetermined
		assessment.Reason = "the declared name is already held by " + strings.TrimSpace(check.NameOccupiedBy) + ", so the rename cannot apply"
	}
}

func lookupConstraintCounts(change schemadiff.Change, counts map[string]ConstraintRowCounts) (ConstraintRowCounts, bool) {
	identity := constraintIdentity(change)
	if identity == "" {
		return ConstraintRowCounts{}, false
	}
	check, ok := counts[identity]
	return check, ok
}

// constraintIdentity reproduces the provider's ConstraintDataCheck identity for
// the changes the provider observes. An empty result means the change carries
// no existing-data question.
func constraintIdentity(change schemadiff.Change) string {
	switch change.Kind {
	case schemadiff.ChangePrimaryKey:
		switch {
		case len(change.PrimaryKey) == 0 && len(change.BeforePrimaryKey) > 0:
			return ConstraintRowCounts{Kind: "primary-key-remove", Table: change.Table, BeforeColumns: change.BeforePrimaryKey}.identity()
		case len(change.PrimaryKey) > 0 && len(change.BeforePrimaryKey) > 0:
			return ConstraintRowCounts{Kind: "primary-key-replace", Table: change.Table, Columns: change.PrimaryKey, BeforeColumns: change.BeforePrimaryKey}.identity()
		case len(change.PrimaryKey) > 0:
			return ConstraintRowCounts{Kind: "primary-key", Table: change.Table, Columns: change.PrimaryKey}.identity()
		}
	case schemadiff.AddUniqueConstraint:
		if change.UniqueConstraint != nil {
			return ConstraintRowCounts{Kind: "unique-constraint", Table: change.Table, Columns: change.UniqueConstraint.Columns}.identity()
		}
	case schemadiff.AddForeignKey:
		if change.ForeignKey != nil {
			return ConstraintRowCounts{
				Kind: "foreign-key", Table: change.Table,
				Columns:           change.ForeignKey.Columns,
				ReferencedTable:   change.ForeignKey.ReferencedSchema + "." + change.ForeignKey.ReferencedTable,
				ReferencedColumns: change.ForeignKey.ReferencedColumns,
			}.identity()
		}
	case schemadiff.RenameConstraint:
		switch {
		case change.UniqueConstraint != nil:
			return ConstraintRowCounts{
				Kind: "rename-constraint", Table: change.Table,
				Columns:    change.UniqueConstraint.Columns,
				RenameKind: "unique", BeforeName: change.BeforeName, NewName: change.UniqueConstraint.Name,
			}.identity()
		case change.ForeignKey != nil:
			return ConstraintRowCounts{
				Kind: "rename-constraint", Table: change.Table,
				Columns:    change.ForeignKey.Columns,
				RenameKind: "foreign-key", BeforeName: change.BeforeName, NewName: change.ForeignKey.Name,
			}.identity()
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
