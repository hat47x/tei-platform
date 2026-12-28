package workspace

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/syntax"
)

// SettingsSheet is one settings sheet of a loaded Workspace: the structure of a
// set of named values, and the declaration of who owns their values.
//
// A sheet is not part of the World. The World's fingerprint names definitions,
// and a sheet whose only change is where its values live still defines the same
// names, types and required flags. Keeping the sheet beside the World means a
// change from owner=design to owner=operation does not read as a change to the
// meaning model, which is what lets the two be reviewed apart.
//
// A sheet is not a store. This type records what the design declared; it holds
// no current operational value, no environment's value, and no secret. Reading
// those belongs to the generated application at run time, against the
// deployment's own configuration and storage.
type SettingsSheet struct {
	// File is the Workspace-relative path of the document, with slashes.
	File  string
	Sheet core.CanonicalID
	Owner syntax.SettingOwner
	// Refresh is the stated read time of a delegated value. It is empty for a
	// design-owned sheet, whose values travel with the application.
	Refresh syntax.SettingRefresh
	// DatabaseAlias is the optional Application-local placement of an operation sheet.
	DatabaseAlias core.LocalName
	// Settings is the declared structure, in the order the table wrote it.
	Settings []SettingDefinition
}

// SettingDefinition is one named setting of a SettingsSheet.
type SettingDefinition struct {
	Name string
	// Type is the semantic type the value must have. It is resolved against
	// the loaded World: a sheet cannot name a type no source declares.
	Type semantic.Type
	// TypeName is the type as the sheet wrote it, for a projection that has to
	// show the declaration rather than the resolved identity.
	TypeName   core.CanonicalID
	Required   bool
	HasSecret  bool
	Secret     bool
	HasInitial bool
	Initial    string
	Note       string

	NameRange     sourceindex.Range
	TypeRange     sourceindex.Range
	RequiredRange sourceindex.Range
	InitialRange  sourceindex.Range
	SheetRange    sourceindex.Range
}

// pendingSettingsSheet is a settings table read during Load and not yet
// resolved against the World it names types in.
type pendingSettingsSheet struct {
	filename string
	relative string
	table    syntax.SettingSheetAuthoring
}

// resolveSettingsSheets checks every settings table against the loaded World
// and keeps the ones whose types exist. It runs after every source is read,
// because a type may be declared in another document.
//
// A sheet that names a type nothing declares stops the Load at the type cell.
// Whether an operational value is current, and whether a deployment supplied an
// environment value, is not decided here: this reads the design, not a runtime.
func resolveSettingsSheets(r *Result) error {
	types := map[core.CanonicalID]semantic.Type{}
	for _, namespace := range r.World.Semantics {
		for _, typ := range namespace.Types {
			types[typ.ID] = typ
		}
	}

	seenSheet := map[core.CanonicalID]sourceSettingsSheet{}

	for _, pending := range r.pendingSettingsSheets {
		table := pending.table
		rejected := false
		reject := func(span syntax.Anchor, message string) error {
			rejected = true
			return r.collectSourceError(pending.filename, &syntax.ParseError{Pos: span.Start, End: span.End, Msg: message})
		}

		if prior, duplicate := seenSheet[table.Sheet]; duplicate {
			if err := reject(table.SheetSpan, fmt.Sprintf(
				"settings sheet %s is already declared at %s:%d:%d; one identity cannot have two declarations",
				table.Sheet, prior.file, prior.line, prior.column)); err != nil {
				return err
			}
			continue
		}
		seenSheet[table.Sheet] = sourceSettingsSheet{
			file: pending.relative, line: table.SheetSpan.Start.Line, column: table.SheetSpan.Start.Column,
		}

		sheet := SettingsSheet{
			File:          pending.relative,
			Sheet:         table.Sheet,
			Owner:         table.Owner,
			Refresh:       table.Refresh,
			DatabaseAlias: table.DatabaseAlias,
		}
		for _, row := range table.Rows {
			typ, known := types[row.Type]
			if !known {
				if err := reject(row.TypeSpan, fmt.Sprintf(
					"setting %s declares type %s, but no source declares that type",
					row.Name, row.Type)); err != nil {
					return err
				}
				continue
			}
			sheet.Settings = append(sheet.Settings, SettingDefinition{
				Name:          row.Name,
				Type:          typ,
				TypeName:      row.Type,
				Required:      row.Required,
				HasSecret:     row.HasSecret,
				Secret:        row.Secret,
				HasInitial:    row.HasInitial,
				Initial:       row.Initial,
				Note:          row.Note,
				NameRange:     sourceRange(row.NameSpan),
				TypeRange:     sourceRange(row.TypeSpan),
				RequiredRange: sourceRange(row.RequiredSpan),
				InitialRange:  sourceRange(row.InitialSpan),
				SheetRange:    sourceRange(table.SheetSpan),
			})
		}
		if rejected {
			continue
		}
		r.SettingsSheets = append(r.SettingsSheets, sheet)
	}
	r.pendingSettingsSheets = nil
	return nil
}

// sourceSettingsSheet is the position of an already-declared sheet, for a
// duplicate diagnostic that names where the first declaration is.
type sourceSettingsSheet struct {
	file   string
	line   int
	column int
}
