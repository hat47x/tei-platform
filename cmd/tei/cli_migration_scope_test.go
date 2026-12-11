package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const eastInst = `    database-instance sales_core.east {
        definition sales_core
        provider postgres
        migration-credential east-secret
    }
`
const westInst = `    database-instance sales_core.west {
        definition sales_core
        provider postgres
        migration-credential west-secret
    }
`
const eastSecret = `    resource secret east-secret -> vault.blue inject environment "MIGRATION_EAST" refresh live
`
const westSecret = `    resource secret west-secret -> vault.green inject environment "MIGRATION_WEST" refresh live
`

func scopeWorkspace(t *testing.T, body string) string {
	t.Helper()
	root := writeDeclarationProbeWorkspace(t, `migration 20261211_004 {
    database sales_core
    recovery forward-fix
    schema sql postgres {
        CREATE TABLE public.selected_instance(id integer);
    }
}
`)
	src := "environment development {\n    bundle tei.reference.providers ^1\n" + body + "}\n"
	if err := os.WriteFile(filepath.Join(root, "environments", "development", "environment.tei"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestConnectionTargetExplicitScope(t *testing.T) {
	t.Setenv("MIGRATION_EAST", "postgres://east/shared")
	t.Setenv("MIGRATION_WEST", "postgres://west/shared")
	for _, body := range []string{eastInst + westInst + eastSecret + westSecret, westInst + eastInst + westSecret + eastSecret} {
		envs := loadProbe(t, scopeWorkspace(t, body)).World.Environments
		for _, side := range []string{"east", "west"} {
			target, err := resolveConnectionTarget(envs, "sales_core", "sales_core."+side)
			if err != nil || target.DSN != "postgres://"+side+"/shared" {
				t.Fatalf("wrong explicit target %s: %v", side, err)
			}
		}
	}
	t.Setenv("MIGRATION_WEST", "")
	root := scopeWorkspace(t, eastInst+westInst+eastSecret+westSecret)
	code, env := runMigrationApply(t, "-workspace", root, "-version", "20261211_004", "-instance", "sales_core.west")
	if code == 0 || !strings.Contains(migrationErrorMessage(env), "MIGRATION_WEST") {
		t.Fatalf("missing west secret must not fall back: %s", migrationErrorMessage(env))
	}
	for _, tc := range []struct{ name, body, reason string }{
		{"missing", eastInst + westInst + eastSecret, "INVALID_MIGRATION_CREDENTIAL"},
		{"shared-scope", eastInst + strings.Replace(westInst, "west-secret", "east-secret", 1) + eastSecret, "INVALID_MIGRATION_CREDENTIAL"},
		{"shared-variable", eastInst + westInst + eastSecret + strings.Replace(westSecret, "MIGRATION_WEST", "MIGRATION_EAST", 1), "INVALID_MIGRATION_CREDENTIAL"},
		{"shared-resource", eastInst + westInst + eastSecret + strings.Replace(westSecret, "vault.green", "vault.blue", 1), "INVALID_MIGRATION_CREDENTIAL"},
		{"duplicate-binding", eastInst + eastSecret + eastSecret, "DUPLICATE_ENVIRONMENT_RESOURCE_BINDING"},
		{"duplicate-field", strings.Replace(eastInst, "provider postgres", "provider postgres migration-credential east-secret", 1) + eastSecret, "duplicate migration-credential"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, env := runMigrationApply(t, "-workspace", scopeWorkspace(t, tc.body), "-version", "20261211_004", "-instance", "sales_core.east")
			if code == 0 || !strings.Contains(migrationErrorMessage(env), tc.reason) {
				t.Fatalf("expected %s, got %s", tc.reason, migrationErrorMessage(env))
			}
		})
	}
}

func TestDeclaredSameNameTwoServers(t *testing.T) {
	second := os.Getenv("TEI_TEST_POSTGRES_SECOND_DSN")
	if second == "" {
		t.Skip("second isolated PostgreSQL server is not configured")
	}
	if os.Getenv("TEI_TEST_POSTGRES_SECOND_CONFIRM_ISOLATED") != migrationApplyRealDBName {
		t.Fatal("missing second fixture confirmation")
	}
	first := os.Getenv("TEI_TEST_POSTGRES_DSN")
	name := fmt.Sprintf("tei_pair_%d", time.Now().UnixNano())
	var dbs []*sql.DB
	var ids []string
	for i, dsn := range []string{first, second} {
		t.Setenv("TEI_TEST_POSTGRES_DSN", dsn)
		db := newNamedMigrationGuardDB(t, name)
		var id string
		if err := db.QueryRow("SELECT system_identifier::text FROM pg_catalog.pg_control_system()").Scan(&id); err != nil {
			t.Fatal("cannot identify fixture cluster")
		}
		ids = append(ids, id)
		dbs = append(dbs, db)
		t.Setenv([]string{"MIGRATION_EAST", "MIGRATION_WEST"}[i], os.Getenv("TEI_PROBE_CREDENTIAL"))
	}
	if ids[0] == ids[1] {
		t.Fatal("requires distinct clusters")
	}
	root := scopeWorkspace(t, westInst+eastInst+eastSecret+westSecret)
	args := []string{"-workspace", root, "-version", "20261211_004", "-apply"}
	code, env := runMigrationApply(t, args...)
	if code == 0 || !strings.Contains(migrationErrorMessage(env), "sales_core.east") || !strings.Contains(migrationErrorMessage(env), "sales_core.west") {
		t.Fatal("must identify both choices before applying")
	}
	check := func(east, west bool) {
		t.Helper()
		for i, db := range dbs {
			var table, history bool
			if err := db.QueryRow("SELECT to_regclass('public.selected_instance') IS NOT NULL,to_regclass('public.tei_migration_history') IS NOT NULL").Scan(&table, &history); err != nil {
				t.Fatal(err)
			}
			want := []bool{east, west}[i]
			if table != want || history != want {
				t.Fatalf("cluster %d: table=%v history=%v", i, table, history)
			}
			if want {
				var n int
				if err := db.QueryRow("SELECT count(*) FROM public.tei_migration_history WHERE id='20261211_004' AND state='applied'").Scan(&n); err != nil || n != 1 {
					t.Fatalf("expected one successful version on cluster %d", i)
				}
			}
		}
	}
	check(false, false)
	for _, side := range []string{"west", "east"} {
		code, env = runMigrationApply(t, append(args, "-instance", "sales_core."+side)...)
		if code != 0 {
			t.Fatalf("%s apply failed: %s", side, migrationErrorMessage(env))
		}
		check(side == "east", true)
	}
}
