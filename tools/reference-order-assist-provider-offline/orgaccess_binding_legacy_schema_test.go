package orderassistoffline

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// A deployment whose policy_role table predates the bases has only
// (policy_role, org_role). LoadBinding must refuse that by name rather than
// read it a second way, and MappingSQL must be what brings the table to the
// current layout. #8961 records both.
func TestCaseDatabaseRefusesAnOldPolicyRoleTableByNameAndMappingSQLRepairsIt(t *testing.T) {
	dsn := os.Getenv("TEI_ORGACCESS_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_ORGACCESS_PG_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	// A dedicated schema. The pre-bases shape: three mapping tables, where
	// policy_role has only the two original columns.
	schema := fmt.Sprintf("legacy_policy_role_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()
	db := CaseDatabase{Pool: pool, MappingSchema: schema}
	for _, statement := range []string{
		`CREATE TABLE ` + schema + `.person_principal (principal_id text PRIMARY KEY, person_id text NOT NULL)`,
		`CREATE TABLE ` + schema + `.policy_role (policy_role text PRIMARY KEY, org_role text NOT NULL)`,
		`CREATE TABLE ` + schema + `.case_handling_unit (case_id text PRIMARY KEY, org_unit_id text NOT NULL)`,
		`INSERT INTO ` + schema + `.person_principal (principal_id, person_id) VALUES ('principal-manager', 'person-01')`,
		`INSERT INTO ` + schema + `.policy_role (policy_role, org_role) VALUES ('manager', 'approver')`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("create the old shape: %v", err)
		}
	}
	var columns []string
	rows, err := pool.Query(ctx, `SELECT column_name FROM information_schema.columns
		WHERE table_schema=$1 AND table_name='policy_role' ORDER BY column_name`, schema)
	if err != nil {
		t.Fatalf("read columns: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		columns = append(columns, name)
	}
	if strings.Join(columns, ",") != "org_role,policy_role" {
		t.Fatalf("the legacy fixture is not the pre-bases shape: %v", columns)
	}

	// (a) The old table is refused by name, not by a raw PostgreSQL message.
	_, err = db.LoadBinding(ctx)
	if err == nil {
		t.Fatal("LoadBinding must refuse a policy_role table without the bases columns")
	}
	for _, want := range []string{"include_responsibility", "include_supervisor", "ADD COLUMN IF NOT EXISTS"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal must name %s and the repair: %v", want, err)
		}
	}

	// (b) Applying MappingSQL repairs the table: the original row survives and
	//     the bases read as undeclared, which is role-only selection.
	for _, statement := range db.MappingSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("MappingSQL statement: %v", err)
		}
	}
	binding, err := db.LoadBinding(ctx)
	if err != nil {
		t.Fatalf("LoadBinding after MappingSQL: %v", err)
	}
	if role, ok := binding.OrgRoleByPolicyRole["manager"]; !ok || role != "approver" {
		t.Fatalf("the original row must survive the repair: %+v", binding.OrgRoleByPolicyRole)
	}
	if bases, ok := binding.ApproverBasesByPolicyRole["manager"]; ok && (bases.Responsibility || bases.Supervisor) {
		t.Fatalf("an undeclared deployment must not gain a base: %+v", bases)
	}

	// (c) Applying MappingSQL again is safe: the statements are idempotent.
	for _, statement := range db.MappingSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("re-applying MappingSQL must be safe: %v", err)
		}
	}
	if _, err := db.LoadBinding(ctx); err != nil {
		t.Fatalf("LoadBinding after the second MappingSQL: %v", err)
	}
}
