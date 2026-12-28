package standardadapter

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"tei/internal/database/sqlgen"
	postgresdialect "tei/internal/database/sqlgen/postgres"
	"tei/internal/failure"
)

// failureAtStatement converts a database statement error into the repository's
// existing failure contract. A statement failure is inside the write
// transaction and is followed by a rollback, so the classification can say
// whether the database refused the statement. A non-database error is returned
// unchanged by FailureOf.
//
// FailureOf falls back to message matching for a code its table does not name.
// A trigger's unnumbered RAISE (P0001) can therefore turn into a business
// rejection merely because its message contains "unique" or "foreign key". As
// in #9501's refusalOf, an acceptance is kept only for a class-23 code or a
// value classification (POSTGRES_VALUE_*). Any other message-matched rejection
// is left unclassified, so an entrance that reads the contract still says
// "lookup first, effect unknown".
func failureAtStatement(err error) error {
	converted := postgresdialect.FailureOf(err)
	if refused, ok := failure.AsFailure(converted); ok &&
		refused.Kind() == failure.BusinessRejection && !refusalStatedByCode(err, refused) {
		return err
	}
	return converted
}

func refusalStatedByCode(err error, refused failure.Failure) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && strings.HasPrefix(pgErr.Code, "23") {
		return true
	}
	return strings.HasPrefix(refused.FailureCode(), "POSTGRES_VALUE_")
}

// failureAtCommit converts a COMMIT error only when PostgreSQL answered COMMIT
// with an error it only gives after it has rolled back. A lost reply, 40003, or
// any error that does not prove a rollback stays unclassified so an entrance
// that reads the failure contract still treats its effect as unknown.
func failureAtCommit(err error) error {
	if sqlgen.RefusedAtCommit(err) {
		return failureAtStatement(err)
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

// concurrentAbortReason tells a reader of the conflict answer that the database,
// not a comparison, ended the save.
const concurrentAbortReason = "the database ended this save because of a concurrent one; nothing was stored, so read again before saving"
