// Package postgres loads the organization Dataset that orgaccess consumes from
// deployment-fixed PostgreSQL tables.
//
// It reads the whole table set inside one repeatable-read, read-only
// transaction so one Dataset is built from one consistent snapshot. It does
// not interpret Tenant, permission or membership meaning; it only maps the
// fixed columns to orgaccess values. For a large organization the deployment
// must decide whether a scoped query is required: this reference loads every
// row and is not a production-scale reader.
package postgres

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/orgaccess"
)

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// Loader reads one fixed schema. Table and column names are part of the
// deployment contract; they are not read from a request body.
type Loader struct {
	pool   *pgxpool.Pool
	schema string
}

// New validates the fixed schema name. It does not create tables.
func New(pool *pgxpool.Pool, schema string) (Loader, error) {
	if pool == nil {
		return Loader{}, fmt.Errorf("organization dataset loader needs a database pool")
	}
	if !identifier.MatchString(schema) {
		return Loader{}, fmt.Errorf("organization dataset loader needs a valid schema identifier")
	}
	return Loader{pool: pool, schema: schema}, nil
}

// SchemaSQL returns the reference table layout. The function applies nothing;
// a deployment embeds it into its own migration procedure.
func (l Loader) SchemaSQL() []string {
	if l.pool == nil || !identifier.MatchString(l.schema) {
		return nil
	}
	s := pgx.Identifier{l.schema}.Sanitize()
	return []string{
		`CREATE TABLE IF NOT EXISTS ` + s + `.person (
			person_id text PRIMARY KEY
		)`,
		`CREATE TABLE IF NOT EXISTS ` + s + `.org_unit (
			org_unit_id text PRIMARY KEY,
			supervisor_id text
		)`,
		`CREATE TABLE IF NOT EXISTS ` + s + `.membership (
			person_id text NOT NULL,
			org_unit_id text NOT NULL,
			valid_from timestamptz NOT NULL,
			valid_to timestamptz
		)`,
		`CREATE TABLE IF NOT EXISTS ` + s + `.position (
			position_id text PRIMARY KEY,
			org_unit_id text NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS ` + s + `.occupancy (
			person_id text NOT NULL,
			position_id text NOT NULL,
			valid_from timestamptz NOT NULL,
			valid_to timestamptz
		)`,
		`CREATE TABLE IF NOT EXISTS ` + s + `.role_assignment (
			person_id text NOT NULL,
			role_id text NOT NULL,
			valid_from timestamptz NOT NULL,
			valid_to timestamptz
		)`,
		`CREATE TABLE IF NOT EXISTS ` + s + `.responsibility (
			person_id text NOT NULL,
			org_unit_id text NOT NULL,
			valid_from timestamptz NOT NULL,
			valid_to timestamptz
		)`,
		`CREATE INDEX IF NOT EXISTS membership_by_person ON ` + s + `.membership (person_id, valid_from)`,
		`CREATE INDEX IF NOT EXISTS occupancy_by_person ON ` + s + `.occupancy (person_id, valid_from)`,
		`CREATE INDEX IF NOT EXISTS role_assignment_by_person ON ` + s + `.role_assignment (person_id, valid_from)`,
		`CREATE INDEX IF NOT EXISTS responsibility_by_unit ON ` + s + `.responsibility (org_unit_id, valid_from)`,
	}
}

// LoadDataset reads every table inside one repeatable-read read-only
// transaction. Missing tables and invalid values are errors; an empty result
// is not a missing source.
func (l Loader) LoadDataset(ctx context.Context) (orgaccess.Dataset, error) {
	if ctx == nil {
		return orgaccess.Dataset{}, fmt.Errorf("organization dataset loader needs a context")
	}
	if l.pool == nil || !identifier.MatchString(l.schema) {
		return orgaccess.Dataset{}, fmt.Errorf("organization dataset loader is not configured")
	}
	tx, err := l.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return orgaccess.Dataset{}, fmt.Errorf("begin organization dataset read: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var dataset orgaccess.Dataset
	if dataset.Persons, err = l.loadPersons(ctx, tx); err != nil {
		return orgaccess.Dataset{}, err
	}
	if dataset.OrgUnits, err = l.loadOrgUnits(ctx, tx); err != nil {
		return orgaccess.Dataset{}, err
	}
	if dataset.Memberships, err = l.loadMemberships(ctx, tx); err != nil {
		return orgaccess.Dataset{}, err
	}
	if dataset.Positions, err = l.loadPositions(ctx, tx); err != nil {
		return orgaccess.Dataset{}, err
	}
	if dataset.Occupancies, err = l.loadOccupancies(ctx, tx); err != nil {
		return orgaccess.Dataset{}, err
	}
	if dataset.RoleAssignments, err = l.loadRoleAssignments(ctx, tx); err != nil {
		return orgaccess.Dataset{}, err
	}
	if dataset.Responsibilities, err = l.loadResponsibilities(ctx, tx); err != nil {
		return orgaccess.Dataset{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return orgaccess.Dataset{}, fmt.Errorf("commit organization dataset read: %w", err)
	}
	return dataset, nil
}

func (l Loader) loadPersons(ctx context.Context, tx pgx.Tx) ([]orgaccess.Person, error) {
	rows, err := tx.Query(ctx, `SELECT person_id FROM ` + pgx.Identifier{l.schema}.Sanitize() + `.person ORDER BY person_id`)
	if err != nil {
		return nil, fmt.Errorf("read organization persons: %w", err)
	}
	defer rows.Close()
	var out []orgaccess.Person
	for rows.Next() {
		var personID string
		if err := rows.Scan(&personID); err != nil {
			return nil, fmt.Errorf("scan organization person: %w", err)
		}
		out = append(out, orgaccess.Person{ID: orgaccess.PersonID(personID)})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read organization persons: %w", err)
	}
	return out, nil
}

func (l Loader) loadOrgUnits(ctx context.Context, tx pgx.Tx) ([]orgaccess.OrgUnit, error) {
	rows, err := tx.Query(ctx, `SELECT org_unit_id, COALESCE(supervisor_id, '') FROM ` + pgx.Identifier{l.schema}.Sanitize() + `.org_unit ORDER BY org_unit_id`)
	if err != nil {
		return nil, fmt.Errorf("read organization units: %w", err)
	}
	defer rows.Close()
	var out []orgaccess.OrgUnit
	for rows.Next() {
		var unit orgaccess.OrgUnit
		if err := rows.Scan(&unit.ID, &unit.SupervisorID); err != nil {
			return nil, fmt.Errorf("scan organization unit: %w", err)
		}
		out = append(out, unit)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read organization units: %w", err)
	}
	return out, nil
}

func (l Loader) loadMemberships(ctx context.Context, tx pgx.Tx) ([]orgaccess.Membership, error) {
	rows, err := tx.Query(ctx, `SELECT person_id, org_unit_id, valid_from, valid_to FROM ` + pgx.Identifier{l.schema}.Sanitize() + `.membership ORDER BY person_id, org_unit_id, valid_from`)
	if err != nil {
		return nil, fmt.Errorf("read organization memberships: %w", err)
	}
	defer rows.Close()
	var out []orgaccess.Membership
	for rows.Next() {
		var personID, unitID string
		var from time.Time
		var to *time.Time
		if err := rows.Scan(&personID, &unitID, &from, &to); err != nil {
			return nil, fmt.Errorf("scan organization membership: %w", err)
		}
		out = append(out, orgaccess.Membership{
			PersonID:  orgaccess.PersonID(personID),
			OrgUnitID: orgaccess.OrgUnitID(unitID),
			Period:    period(from, to),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read organization memberships: %w", err)
	}
	return out, nil
}

func (l Loader) loadPositions(ctx context.Context, tx pgx.Tx) ([]orgaccess.Position, error) {
	rows, err := tx.Query(ctx, `SELECT position_id, org_unit_id FROM ` + pgx.Identifier{l.schema}.Sanitize() + `.position ORDER BY position_id`)
	if err != nil {
		return nil, fmt.Errorf("read organization positions: %w", err)
	}
	defer rows.Close()
	var out []orgaccess.Position
	for rows.Next() {
		var position orgaccess.Position
		if err := rows.Scan(&position.ID, &position.OrgUnitID); err != nil {
			return nil, fmt.Errorf("scan organization position: %w", err)
		}
		out = append(out, position)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read organization positions: %w", err)
	}
	return out, nil
}

func (l Loader) loadOccupancies(ctx context.Context, tx pgx.Tx) ([]orgaccess.Occupancy, error) {
	rows, err := tx.Query(ctx, `SELECT person_id, position_id, valid_from, valid_to FROM ` + pgx.Identifier{l.schema}.Sanitize() + `.occupancy ORDER BY person_id, position_id, valid_from`)
	if err != nil {
		return nil, fmt.Errorf("read organization occupancies: %w", err)
	}
	defer rows.Close()
	var out []orgaccess.Occupancy
	for rows.Next() {
		var personID, positionID string
		var from time.Time
		var to *time.Time
		if err := rows.Scan(&personID, &positionID, &from, &to); err != nil {
			return nil, fmt.Errorf("scan organization occupancy: %w", err)
		}
		out = append(out, orgaccess.Occupancy{
			PersonID:   orgaccess.PersonID(personID),
			PositionID: positionID,
			Period:     period(from, to),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read organization occupancies: %w", err)
	}
	return out, nil
}

func (l Loader) loadRoleAssignments(ctx context.Context, tx pgx.Tx) ([]orgaccess.RoleAssignment, error) {
	rows, err := tx.Query(ctx, `SELECT person_id, role_id, valid_from, valid_to FROM ` + pgx.Identifier{l.schema}.Sanitize() + `.role_assignment ORDER BY person_id, role_id, valid_from`)
	if err != nil {
		return nil, fmt.Errorf("read organization role assignments: %w", err)
	}
	defer rows.Close()
	var out []orgaccess.RoleAssignment
	for rows.Next() {
		var personID, roleID string
		var from time.Time
		var to *time.Time
		if err := rows.Scan(&personID, &roleID, &from, &to); err != nil {
			return nil, fmt.Errorf("scan organization role assignment: %w", err)
		}
		out = append(out, orgaccess.RoleAssignment{
			PersonID: orgaccess.PersonID(personID),
			RoleID:   orgaccess.RoleID(roleID),
			Period:   period(from, to),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read organization role assignments: %w", err)
	}
	return out, nil
}

func (l Loader) loadResponsibilities(ctx context.Context, tx pgx.Tx) ([]orgaccess.Responsibility, error) {
	rows, err := tx.Query(ctx, `SELECT person_id, org_unit_id, valid_from, valid_to FROM ` + pgx.Identifier{l.schema}.Sanitize() + `.responsibility ORDER BY person_id, org_unit_id, valid_from`)
	if err != nil {
		return nil, fmt.Errorf("read organization responsibilities: %w", err)
	}
	defer rows.Close()
	var out []orgaccess.Responsibility
	for rows.Next() {
		var personID, unitID string
		var from time.Time
		var to *time.Time
		if err := rows.Scan(&personID, &unitID, &from, &to); err != nil {
			return nil, fmt.Errorf("scan organization responsibility: %w", err)
		}
		out = append(out, orgaccess.Responsibility{
			PersonID:  orgaccess.PersonID(personID),
			OrgUnitID: orgaccess.OrgUnitID(unitID),
			Period:    period(from, to),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read organization responsibilities: %w", err)
	}
	return out, nil
}

func period(from time.Time, to *time.Time) orgaccess.Period {
	period := orgaccess.Period{From: from.UTC()}
	if to != nil {
		period.To = to.UTC()
	}
	return period
}
