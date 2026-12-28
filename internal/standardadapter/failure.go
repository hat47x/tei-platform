package standardadapter

import (
	"tei/internal/database/sqlgen"
	postgresdialect "tei/internal/database/sqlgen/postgres"
)

// failureAtStatement converts a database statement error into the repository's
// existing failure contract. A statement failure is inside the write
// transaction and is followed by a rollback, so the classification can say
// whether the database refused the statement. A non-database error is returned
// unchanged by FailureOf.
func failureAtStatement(err error) error {
	return postgresdialect.FailureOf(err)
}

// failureAtCommit converts a COMMIT error only when PostgreSQL answered COMMIT
// with an error it only gives after it has rolled back. A lost reply, 40003, or
// any error that does not prove a rollback stays unclassified so an entrance
// that reads the failure contract still treats its effect as unknown.
func failureAtCommit(err error) error {
	if sqlgen.RefusedAtCommit(err) {
		return postgresdialect.FailureOf(err)
	}
	return err
}

// commitFailure marks an error as having come from the COMMIT of a collection
// save. CollectionAdapter.Invoke converts its other database errors at the
// statement boundary; this marker keeps that conversion from turning a lost
// COMMIT reply into a known refusal. The text is the same one the adapter
// reported before.
type commitFailure struct {
	err error
}

func (e *commitFailure) Error() string { return "commit the save: " + e.err.Error() }

func (e *commitFailure) Unwrap() error { return e.err }
