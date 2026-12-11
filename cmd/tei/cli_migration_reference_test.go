package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/plugin"
	pruntime "tei/internal/plugin/runtime"
)

// Only modify a disposable copy. The shared environment files have accepted
// decisions and the released 20260826_001 declaration must keep its checksum.
func referenceMigrationCopy(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "reference", "workspace")
	root := filepath.Join(t.TempDir(), "workspace")
	if err := os.CopyFS(root, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	for name, variable := range map[string]string{"development": "TEI_DEV_MIGRATION_DSN", "production": "TEI_PROD_MIGRATION_DSN"} {
		file := filepath.Join(root, "environments", name, "environment.tei")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		data := string(raw)
		host := `resource secret database-credential -> ` + name + `.sales_core.migration_credential inject environment "TEI_DATABASE_CREDENTIAL" refresh live`
		if strings.Count(data, host) != 1 || strings.Count(data, "provider postgres") != 1 {
			t.Fatal("reference binding changed; review the proposed migration scope")
		}
		cli := strings.NewReplacer("database-credential", "cli-migration", "TEI_DATABASE_CREDENTIAL", variable).Replace(host)
		data = strings.Replace(data, "provider postgres", "provider postgres\n        migration-credential cli-migration", 1)
		data = strings.Replace(data, host, host+"\n    "+cli, 1)
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestDeclaredReferenceHostPlan(t *testing.T) {
	plans := func(root string) map[string]pruntime.EnvironmentPlan {
		t.Helper()
		loaded := loadProbe(t, root)
		if errs := validationErrorsOfWorkspace(loaded); len(errs) > 0 {
			t.Fatalf("invalid reference: %v", errs)
		}
		raw, err := os.ReadFile(filepath.Join(root, ".tei", "plugin-lock.json"))
		if err != nil {
			t.Fatal(err)
		}
		var lock plugin.Lock
		if err := json.Unmarshal(raw, &lock); err != nil {
			t.Fatal(err)
		}
		catalog := plugin.Catalog{Plugins: loaded.World.Plugins, Bundles: loaded.World.Bundles}
		result := map[string]pruntime.EnvironmentPlan{}
		for _, env := range loaded.World.Environments {
			plan, err := pruntime.BuildPlan(catalog, env, lock)
			if err != nil {
				t.Fatal(err)
			}
			result[string(env.ID)] = plan
		}
		return result
	}
	before := plans(filepath.Join("..", "..", "reference", "workspace"))
	after := plans(referenceMigrationCopy(t))
	if before["development"].RuntimePolicyFingerprint == "" || before["production"].RuntimePolicyFingerprint == "" || !reflect.DeepEqual(before, after) {
		t.Fatal("CLI migration scopes changed the host plan, permissions or lock")
	}
}

func TestDeclaredReferenceTwoServers(t *testing.T) {
	dbs := migrationPair(t, [2]string{"TEI_DEV_MIGRATION_DSN", "TEI_PROD_MIGRATION_DSN"})
	t.Setenv("TEI_DATABASE_CREDENTIAL", "invalid-host-credential")
	root := referenceMigrationCopy(t)
	const version = "20261211_005"
	path := filepath.Join(root, "databases", "sales-core", "migrations", version)
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "migration.tei"), []byte(`migration 20261211_005 {
    database sales_core
    recovery forward-fix
    schema sql postgres {
        CREATE TABLE public.cli_target(id integer);
    }
    verify sql postgres expect 0 {
        SELECT count(*) FROM public.cli_target;
    }
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"sales_core.dev", "sales_core.prod"} {
		code, env := runMigrationApply(t, "-workspace", root, "-version", version, "-instance", id, "-apply")
		if code != 0 {
			t.Fatalf("%s: %s", id, migrationErrorMessage(env))
		}
		for j, db := range dbs {
			var table, history bool
			if err := db.QueryRow("SELECT to_regclass('public.cli_target') IS NOT NULL,to_regclass('public.tei_migration_history') IS NOT NULL").Scan(&table, &history); err != nil {
				t.Fatal(err)
			}
			if table != (j <= i) || history != (j <= i) {
				t.Fatalf("after %s: cluster %d table=%v history=%v", id, j, table, history)
			}
			if history {
				var n int
				if err := db.QueryRow("SELECT count(*) FROM public.tei_migration_history WHERE id=$1 AND state='applied'", version).Scan(&n); err != nil || n != 1 {
					t.Fatalf("cluster %d: missing successful version", j)
				}
			}
		}
	}
}
