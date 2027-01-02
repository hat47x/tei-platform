package main

import (
	"database/sql"
	"fmt"
	"os"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/referenceread"
)

// The read itself is shared with the generated application's Host (#1127).
type (
	referenceKeyRead = referenceread.Key
	referenceRead    = referenceread.Result
	physicalColumns  = referenceread.PhysicalColumns
)

const referenceReadNote = referenceread.Note

var (
	errViewEnvironmentInput      = referenceread.ErrInput
	composeContractQueryExecutor = referenceread.ComposeExecutor
	environmentHeaderInputValue  = referenceread.InputValue
	equalDBCallValue             = referenceread.EqualValue
	numericDBCallValue           = referenceread.NumericValue
	textDBCallValue              = referenceread.TextValue
	declaredEnvironmentIDs       = referenceread.DeclaredEnvironmentIDs
	environmentNotDeclared       = referenceread.EnvironmentNotDeclared
	referenceKeyBasis            = referenceread.KeyBasis
	mappedColumn                 = referenceread.MappedColumn
	sameReferenceKey             = referenceread.SameKey
)

func noEnvironmentMessage(world ir.World, environmentID core.CanonicalID) string {
	return referenceread.NoEnvironmentMessage(world, environmentID)
}

// readReferenceRows is the read with the CLI's connection, TEI_VIEW_PG_DSN.
func readReferenceRows(world ir.World, appID, patternID, envID core.CanonicalID, inputs map[string]string) (referenceRead, error) {
	return referenceread.Rows(world, appID, patternID, envID, inputs, func() (*sql.DB, error) {
		dsn := os.Getenv("TEI_VIEW_PG_DSN")
		if dsn == "" {
			return nil, fmt.Errorf("TEI_VIEW_PG_DSN must be set outside the Workspace")
		}
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			return nil, fmt.Errorf("PostgreSQL connection initialization failed")
		}
		return db, nil
	})
}
