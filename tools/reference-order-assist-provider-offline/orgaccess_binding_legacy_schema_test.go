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

// A deployment created before the policy_role bases were added has a
// policy_role table with only (policy_role, org_role). LoadBinding must answer
// for that deployment. #8961 records that it currently fails instead.
func TestCaseDatabaseLoadsAPolicyRoleTableWithoutTheBasesColumns(t *testing.T) {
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

	// A dedicated schema. The pre-#8951 shape: three mapping tables, where
	// policy_role has only the two original columns.
	schema := fmt.Sprintf("legacy_policy_role_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()
	db := CaseDatabase{Pool: pool, MappingSchema: schema}
	for _, statement := range db.MappingSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("mapping DDL: %v", err)
		}
	}
	// Drop the two columns this deployment never had.
	if _, err := pool.Exec(ctx, "ALTER TABLE "+schema+".policy_role DROP COLUMN include_responsibility"); err != nil {
		t.Fatalf("drop include_responsibility: %v", err)
	}
	if _, err := pool.Exec(ctx, "ALTER TABLE "+schema+".policy_role DROP COLUMN include_supervisor"); err != nil {
		t.Fatalf("drop include_supervisor: %v", err)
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
		t.Fatalf("the legacy fixture is not the pre-#8951 shape: %v", columns)
	}
	for _, statement := range []string{
		`INSERT INTO ` + schema + `.person_principal (principal_id, person_id) VALUES ('principal-manager', 'person-01')`,
		`INSERT INTO ` + schema + `.policy_role (policy_role, org_role) VALUES ('manager', 'approver')`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	binding, err := db.LoadBinding(ctx)
	if err != nil {
		t.Fatalf("LoadBinding must read a policy_role table without the bases columns: %v", err)
	}
	if role, ok := binding.OrgRoleByPolicyRole["manager"]; !ok || role != "approver" {
		t.Fatalf("the declared role must still be read: %+v", binding.OrgRoleByPolicyRole)
	}
	// With no declared bases, only the role basis may be used.
	if bases, ok := binding.ApproverBasesByPolicyRole["manager"]; ok && (bases.Responsibility || bases.Supervisor) {
		t.Fatalf("an undeclared deployment must not gain a base: %+v", bases)
	}
}
