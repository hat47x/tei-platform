package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/permission"
	"tei/internal/resource"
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
	// An unselected secret may be absent, but no second binding may
	// overwrite the selected variable before the CLI reads it.
	code, env = runMigrationApply(t, "-workspace", root, "-version", "20261211_004", "-instance", "sales_core.east")
	if code != 0 {
		t.Fatalf("an unset west credential blocked east: %s", migrationErrorMessage(env))
	}
	implicitWest := strings.Replace(westInst, "migration-credential west-secret", "", 1)
	runtimeSecret := `    resource secret runtime -> vault.runtime inject environment "MIGRATION_EAST" refresh live
`
	legacySecret := `    resource secret database-credential -> development.sales_core.migration_credential inject environment "LEGACY" refresh live
`
	t.Run("implicit-binding-of-another-definition", func(t *testing.T) {
		inventory := strings.ReplaceAll(implicitWest, "sales_core", "inventory")
		implicit := strings.Replace(legacySecret, "sales_core", "inventory", 1)
		t.Setenv("LEGACY", "postgres://inventory/shared")
		claim := strings.Replace(eastInst, "east-secret", "database-credential", 1)
		withInventory := func(body string) string {
			t.Helper()
			dir := scopeWorkspace(t, body)
			path := filepath.Join(dir, "databases", "inventory")
			if err := os.MkdirAll(path, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(path, "database.tei"), []byte("database inventory {\n    kind relational\n    ownership managed-here\n}\n"), 0600); err != nil {
				t.Fatal(err)
			}
			return dir
		}
		code, env := runMigrationApply(t, "-workspace", withInventory(inventory+claim+implicit), "-version", "20261211_004", "-instance", "sales_core.east")
		if code == 0 || !strings.Contains(migrationErrorMessage(env), "INVALID_MIGRATION_CREDENTIAL") {
			t.Fatal("explicit instance claimed inventory's implicit binding")
		}
		loaded := loadProbe(t, withInventory(inventory+eastInst+eastSecret+implicit))
		if errs := validationErrorsOfWorkspace(loaded); len(errs) != 0 {
			t.Fatalf("independent definitions: %v", errs)
		}
		envs := loaded.World.Environments
		if target, err := resolveConnectionTarget(envs, "inventory", "inventory.west"); err != nil || target.CredentialEnvVar != "LEGACY" {
			t.Fatal("separate implicit binding must still work")
		}
		if target, err := resolveConnectionTarget(envs, "sales_core", "sales_core.east"); err != nil || target.CredentialEnvVar != "MIGRATION_EAST" {
			t.Fatal("independent explicit binding must still work")
		}
	})
	for _, other := range []string{
		strings.NewReplacer("vault.runtime", "vault.blue", "MIGRATION_EAST", "APP_RUNTIME").Replace(runtimeSecret),
		strings.Replace(runtimeSecret, "MIGRATION_EAST", "APP_RUNTIME", 1),
		strings.Replace(runtimeSecret, "inject environment", "inject file", 1),
	} {
		code, env = runMigrationApply(t, "-workspace", scopeWorkspace(t, eastInst+eastSecret+other), "-version", "20261211_004", "-instance", "sales_core.east")
		if code != 0 {
			t.Fatalf("unrelated binding blocked east: %s", migrationErrorMessage(env))
		}
	}
	for _, tc := range []struct{ name, body, reason string }{
		{"mixed-siblings", eastInst + implicitWest + eastSecret + legacySecret, "INVALID_MIGRATION_CREDENTIAL"},
		{"mixed-reverse-order", implicitWest + eastInst + legacySecret + eastSecret, "INVALID_MIGRATION_CREDENTIAL"},
		{"runtime-overwrites-selected", eastInst + eastSecret + runtimeSecret, "INVALID_MIGRATION_CREDENTIAL"},
		{"runtime-first", eastInst + runtimeSecret + eastSecret, "INVALID_MIGRATION_CREDENTIAL"},
		{"runtime-case-alias", eastInst + eastSecret + strings.Replace(runtimeSecret, "MIGRATION_EAST", "migration_east", 1), "INVALID_MIGRATION_CREDENTIAL"},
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

func migrationPair(t *testing.T, variables [2]string) []*sql.DB {
	t.Helper()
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
		t.Setenv(variables[i], os.Getenv("TEI_PROBE_CREDENTIAL"))
	}
	if ids[0] == ids[1] {
		t.Fatal("requires distinct clusters")
	}
	return dbs
}

func TestDeclaredSameNameTwoServers(t *testing.T) {
	dbs := migrationPair(t, [2]string{"MIGRATION_EAST", "MIGRATION_WEST"})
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

// The selected DSN intentionally omits a password. An unselected secret
// assigned to PGPASSWORD would otherwise become the selected password.
func TestConnectionTargetDriverInputs(t *testing.T) {
	t.Setenv("MIGRATION_EAST", "postgres://test@127.0.0.1:5432/shared?sslmode=disable")
	t.Setenv("PGPASSWORD", "unselected-marker")
	t.Setenv("PGSERVICE", "")
	t.Setenv("PGPASSFILE", filepath.Join(t.TempDir(), "absent"))
	root := scopeWorkspace(t, eastInst+westInst+eastSecret+strings.Replace(westSecret, "MIGRATION_WEST", "PGPASSWORD", 1))
	envs := loadProbe(t, root).World.Environments
	target, err := resolveConnectionTarget(envs, "sales_core", "sales_core.east")
	if err == nil {
		config, parseErr := pgx.ParseConfig(target.DSN)
		if parseErr == nil && config.Password == "unselected-marker" {
			t.Fatal("pgx inherited the unselected password")
		}
		t.Fatal("reserved driver input reached the driver")
	}
	if !strings.Contains(err.Error(), "PGPASSWORD") || strings.Contains(err.Error(), "unselected-marker") {
		t.Fatal("must identify the reserved variable without its value")
	}
	for _, name := range []string{"PGHOST", "pgport", "PGDATABASE", "PGSERVICE", "PGPASSFILE", "PGSSLPASSWORD", "PGOPTIONS", "APPDATA"} {
		envs[0].ResourceBindings[1].SecretTarget = name
		if _, err := resolveConnectionTarget(envs, "sales_core", "sales_core.east"); err == nil {
			t.Errorf("accepted driver input %s", name)
		}
	}
}

func TestConnectionTargetAcrossEnvironments(t *testing.T) {
	root := scopeWorkspace(t, eastInst+eastSecret)
	writeStagingEnvironment(t, root)
	t.Setenv("MIGRATION_EAST", "postgres://east/shared")
	t.Setenv("TEI_DATABASE_CREDENTIAL_STAGING", "postgres://staging/shared")
	envs := loadProbe(t, root).World.Environments
	for i := range envs {
		if envs[i].ID == "staging" {
			envs[i].ResourceBindings[0].SecretTarget = "MIGRATION_EAST"
		}
	}
	for range 2 {
		for _, id := range []string{"sales_core.east", "sales_core.staging"} {
			if target, err := resolveConnectionTarget(envs, "sales_core", id); err == nil || target.DSN != "" || !strings.Contains(err.Error(), "MIGRATION_EAST") {
				t.Errorf("shared variable accepted for %s", id)
			}
		}
		envs[0], envs[1] = envs[1], envs[0]
	}
}

// The implicit-input denylist is reviewed against a specific driver version.
// Keep a driver upgrade from silently reusing that review. This is a guard
// on the repository's module declaration, not a claim about go.work overrides
// or the complete environment of a running process.
func TestPostgresImplicitInputReviewedDriverVersion(t *testing.T) {
	const module = "github.com/jackc/pgx/v5"
	const reviewed = "v5.9.2"
	raw, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(strings.SplitN(line, "//", 2)[0])
		if len(fields) > 0 && (fields[0] == "require" || fields[0] == "replace") {
			fields = fields[1:]
		}
		if len(fields) == 0 || fields[0] != module {
			continue
		}
		for _, field := range fields[1:] {
			if field == "=>" {
				t.Fatal("pgx replacement requires reviewing postgresImplicitInput against the replacement driver")
			}
		}
		if len(fields) != 2 || fields[1] != reviewed || found {
			t.Fatalf("review postgresImplicitInput against the declared pgx dependency; expected %s %s", module, reviewed)
		}
		found = true
	}
	if !found {
		t.Fatal("review postgresImplicitInput: the reviewed pgx dependency was not found")
	}
}

func TestPostgresImplicitInputReviewedNames(t *testing.T) {
	// pgconn/config.go parseEnvSettings and defaults_windows.go at v5.9.2.
	for _, name := range []string{
		"PGHOST", "PGPORT", "PGDATABASE", "PGUSER", "PGPASSWORD", "PGPASSFILE",
		"PGAPPNAME", "PGCONNECT_TIMEOUT", "PGSSLMODE", "PGSSLKEY", "PGSSLCERT",
		"PGSSLSNI", "PGSSLROOTCERT", "PGSSLPASSWORD", "PGSSLNEGOTIATION",
		"PGTARGETSESSIONATTRS", "PGSERVICE", "PGSERVICEFILE", "PGTZ", "PGOPTIONS",
		"PGMINPROTOCOLVERSION", "PGMAXPROTOCOLVERSION", "APPDATA",
	} {
		if !postgresImplicitInput(name) || !postgresImplicitInput(strings.ToLower(name)) {
			t.Errorf("implicit PostgreSQL input %s was not refused in both spellings", name)
		}
	}
	for _, name := range []string{"MIGRATION_EAST", "PGHOST_BACKUP", "APPDATA_MIGRATION"} {
		if postgresImplicitInput(name) {
			t.Errorf("dedicated injection target %s was refused", name)
		}
	}
}

// The shipped environments share one variable and both omit the scope. Any
// other form of the other side keeps the refusal, whichever side is selected.
func TestConnectionTargetSharedVariableNeedsBothOmitted(t *testing.T) {
	environmentOf := func(id, variable, scope string, instances ...environment.DatabaseInstance) environment.Environment {
		e := environment.Environment{ID: core.CanonicalID(id), Instances: instances}
		e.ResourceBindings = []environment.ResourceBinding{{Kind: permission.KindSecret, Scope: scope, ResourceID: core.CanonicalID(id + ".sales_core.migration_credential"), SecretDelivery: resource.SecretDeliveryEnvironment, SecretTarget: variable}}
		return e
	}
	instance := func(id, definition, scope string) environment.DatabaseInstance {
		return environment.DatabaseInstance{ID: core.CanonicalID(id), Definition: core.CanonicalID(definition), Provider: environment.ProviderPostgres, MigrationCredentialScope: scope}
	}
	t.Setenv("SHARED_DSN", "postgres://shared")
	dev := environmentOf("development", "SHARED_DSN", "database-credential", instance("sales_core.dev", "sales_core", ""))
	for name, c := range map[string]struct {
		other  environment.Environment
		accept bool
	}{
		"both omitted":        {environmentOf("production", "SHARED_DSN", "database-credential", instance("sales_core.prod", "sales_core", "")), true},
		"explicit same name":  {environmentOf("production", "shared_dsn", "database-credential", instance("sales_core.prod", "sales_core", "database-credential")), false},
		"explicit other name": {environmentOf("production", "SHARED_DSN", "prod-secret", instance("sales_core.prod", "sales_core", "prod-secret")), false},
		"unused same name":    {environmentOf("production", "SHARED_DSN", "database-credential"), false},
	} {
		for _, envs := range [][]environment.Environment{{dev, c.other}, {c.other, dev}} {
			_, err := resolveConnectionTarget(envs, "sales_core", "sales_core.dev")
			if (err == nil) != c.accept {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}
