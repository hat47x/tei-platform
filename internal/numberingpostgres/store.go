package numberingpostgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"tei/internal/numbering"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// schema is the same shape the SQLite store uses: one row per rule, holding the
// counter and the version the conditional write checks.
//
// The table name is given by the caller so a test can use a throwaway table and a
// host can name its own. It is quoted as an identifier, never interpolated as a
// value.
const schemaTemplate = `CREATE TABLE IF NOT EXISTS %s (
	rule_id TEXT PRIMARY KEY,
	current BIGINT NOT NULL,
	version BIGINT NOT NULL
)`

// Store is a PostgreSQL-backed numbering.CounterStore that commits each write by
// itself: the store for gaps: allowed. InTx gives the store for gaps:
// not-allowed.
type Store struct {
	db    *sql.DB
	table string
}

// Open connects to the DSN and creates the counter table when it is missing.
//
// The same invariant the SQLite store holds is kept here, but by a different
// mechanism: SQLite relies on _txlock=immediate and one connection to keep two
// writers apart. PostgreSQL keeps a store that commits on its own apart with the
// conditional WHERE clause on the version (numbering.Contract.Issue re-reads
// after a lost race), and a store joined by InTx with a row lock (SELECT ... FOR
// UPDATE) held until the business transaction ends. There is therefore no need
// for a single connection, and the pool is left at its default.
func Open(ctx context.Context, dsn, table string) (*Store, error) {
	if dsn == "" {
		return nil, fmt.Errorf("numbering store: postgres dsn is required")
	}
	if table == "" {
		return nil, fmt.Errorf("numbering store: postgres table name is required")
	}
	if quoteIdentifier(table) == "" {
		return nil, fmt.Errorf("numbering store: postgres table name %q contains a double quote", table)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("numbering store: open postgres: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("numbering store: reach postgres: %w", err)
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf(schemaTemplate, quoteIdentifier(table))); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("numbering store: create %s: %w", table, err)
	}
	return &Store{db: db, table: table}, nil
}

// InTx returns the counter store that joins the caller's business transaction,
// which must be on the database Open connected to. The counter row stays locked
// until the transaction ends, so another issuer of the same counter waits for it.
func (s *Store) InTx(tx *sql.Tx) numbering.JoinedStore { return joined{tx: tx, table: s.table} }

// querier is what both *sql.DB and *sql.Tx offer.
type querier interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type joined struct {
	tx    *sql.Tx
	table string
}

func (joined) JoinsBusinessTransaction() {}

// Load locks the counter row. Only a rule with no row yet inserts one: an insert
// ahead of every lock would hide a missing lock behind its own implicit wait.
func (j joined) Load(ctx context.Context, ruleID string) (numbering.State, int, error) {
	state, version, found, err := load(ctx, j.tx, j.table, ruleID, " FOR UPDATE")
	if err != nil || found {
		return state, version, err
	}
	if _, err := j.tx.ExecContext(ctx,
		fmt.Sprintf(`INSERT INTO %s (rule_id, current, version) VALUES ($1, 0, 0) ON CONFLICT (rule_id) DO NOTHING`, quoteIdentifier(j.table)),
		ruleID); err != nil {
		return numbering.State{}, 0, fmt.Errorf("numbering store: open %s: %w", ruleID, err)
	}
	state, version, _, err = load(ctx, j.tx, j.table, ruleID, " FOR UPDATE")
	return state, version, err
}

// Save writes the row Load locked.
func (j joined) Save(ctx context.Context, ruleID string, expectedVersion int, state numbering.State) error {
	if state.Current < 0 {
		return fmt.Errorf("numbering store: counter %d is negative", state.Current)
	}
	return update(ctx, j.tx, j.table, ruleID, expectedVersion, state)
}

// Close closes the store.
func (s *Store) Close() error { return s.db.Close() }

// Load returns the counter and its version. A rule with no row reads as zero at
// version zero, which is the state a rule starts in.
func (s *Store) Load(ctx context.Context, ruleID string) (numbering.State, int, error) {
	state, version, _, err := load(ctx, s.db, s.table, ruleID, "")
	return state, version, err
}

func load(ctx context.Context, q querier, table, ruleID, lock string) (numbering.State, int, bool, error) {
	if ruleID == "" {
		return numbering.State{}, 0, false, fmt.Errorf("numbering store: rule id is required")
	}
	var current, version int64
	err := q.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT current, version FROM %s WHERE rule_id = $1`, quoteIdentifier(table))+lock,
		ruleID).Scan(&current, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return numbering.State{Current: 0}, 0, false, nil
	}
	if err != nil {
		return numbering.State{}, 0, false, fmt.Errorf("numbering store: load %s: %w", ruleID, err)
	}
	return numbering.State{Current: int(current)}, int(version), true, nil
}

// Save writes the counter when the version still matches.
//
// The update carries the version check inside the statement, so a concurrent writer
// either sees the old version and is refused, or the other one is: the two cannot
// both succeed. The first write inserts, and the primary key refuses a duplicate,
// so a first write also races safely.
func (s *Store) Save(ctx context.Context, ruleID string, expectedVersion int, state numbering.State) error {
	if ruleID == "" {
		return fmt.Errorf("numbering store: rule id is required")
	}
	if state.Current < 0 {
		return fmt.Errorf("numbering store: counter %d is negative", state.Current)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("numbering store: begin %s: %w", ruleID, err)
	}
	defer func() { _ = tx.Rollback() }()

	if expectedVersion == 0 {
		result, err := tx.ExecContext(ctx,
			// A row at version 0 was opened by a joined store and never written.
			fmt.Sprintf(`INSERT INTO %[1]s (rule_id, current, version) VALUES ($1, $2, 1)
				ON CONFLICT (rule_id) DO UPDATE SET current = excluded.current, version = 1 WHERE %[1]s.version = 0`, quoteIdentifier(s.table)),
			ruleID, state.Current)
		if err != nil {
			return fmt.Errorf("numbering store: insert %s: %w", ruleID, err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("numbering store: insert %s: %w", ruleID, err)
		}
		if affected != 1 {
			return fmt.Errorf("%w: rule %s", numbering.ErrNumberingConflict, ruleID)
		}
		return tx.Commit()
	}

	if err := update(ctx, tx, s.table, ruleID, expectedVersion, state); err != nil {
		return err
	}
	return tx.Commit()
}

func update(ctx context.Context, q querier, table, ruleID string, expectedVersion int, state numbering.State) error {
	result, err := q.ExecContext(ctx,
		fmt.Sprintf(`UPDATE %s SET current = $1, version = version + 1 WHERE rule_id = $2 AND version = $3`, quoteIdentifier(table)),
		state.Current, ruleID, expectedVersion)
	if err != nil {
		return fmt.Errorf("numbering store: save %s: %w", ruleID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("numbering store: save %s: %w", ruleID, err)
	}
	if affected != 1 {
		return fmt.Errorf("%w: rule %s moved from version %d", numbering.ErrNumberingConflict, ruleID, expectedVersion)
	}
	return nil
}

// quoteIdentifier quotes a table name so it is used as an identifier and never as a
// value.
//
// A name containing a double quote is refused: the name comes from host
// configuration, and escaping it would make the resulting identifier depend on the
// quoting rules rather than on the name the host wrote. Returning an empty string
// makes the statement fail, which is the fail-closed outcome.
func quoteIdentifier(name string) string {
	if strings.Contains(name, `"`) {
		return ""
	}
	return `"` + name + `"`
}
