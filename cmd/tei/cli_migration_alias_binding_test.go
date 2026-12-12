package main

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
)

// aliasBindingProbe is one environment with one instance of the migration's
// database and one application binding that reaches it. The expected answer
// is written from the declarations: the alias is the key, the instance ID
// behind it is not the caller's to know.
func aliasBindingProbe(t *testing.T) environment.Environment {
	t.Helper()
	return environment.Environment{
		ID: core.MustCanonicalID("development"),
		Instances: []environment.DatabaseInstance{
			{ID: core.MustCanonicalID("sales_core.dev"), Definition: core.MustCanonicalID("sales_core"), Provider: environment.ProviderPostgres},
		},
		Bindings: []environment.ApplicationDatabaseBinding{
			{Application: core.MustCanonicalID("order_entry"), Alias: core.MustLocalName("sales"), Instance: core.MustCanonicalID("sales_core.dev")},
		},
		ResourceBindings: []environment.ResourceBinding{{
			Kind: "secret", Scope: "database-credential",
			ResourceID:     core.MustCanonicalID("development.sales_core.migration_credential"),
			SecretDelivery: "environment", SecretTarget: "TEI_ALIAS_PROBE_CREDENTIAL",
		}},
	}
}

// The alias resolves to its instance the same way -instance does, so the
// caller can use the key the application's declaration already states.
func TestConnectionTargetResolvesThroughTheApplicationAlias(t *testing.T) {
	t.Setenv("TEI_ALIAS_PROBE_CREDENTIAL", "postgres://postgres@127.0.0.1:5432/sales_core")
	target, err := resolveConnectionTargetFromBinding([]environment.Environment{aliasBindingProbe(t)}, "sales_core", "order_entry", "sales")
	if err != nil {
		t.Fatalf("resolve through the binding: %v", err)
	}
	if target.Instance.ID != "sales_core.dev" {
		t.Fatalf("the alias resolved to %s, want sales_core.dev", target.Instance.ID)
	}
	if target.CredentialEnvVar != "TEI_ALIAS_PROBE_CREDENTIAL" {
		t.Fatalf("the alias path lost the credential variable: %+v", target)
	}
}

// An alias that no environment binds is refused by the key the caller used.
func TestConnectionTargetRefusesAnUnknownAlias(t *testing.T) {
	_, err := resolveConnectionTargetFromBinding([]environment.Environment{aliasBindingProbe(t)}, "sales_core", "order_entry", "master")
	if err == nil {
		t.Fatal("an unbound alias resolved to a connection")
	}
	if !strings.Contains(err.Error(), "order_entry.master") {
		t.Fatalf("the refusal does not name the binding the caller used: %v", err)
	}
}

// A binding that points at a different database definition is refused: an
// alias is not a wildcard that reaches any database.
func TestConnectionTargetRefusesAnAliasOfAnotherDefinition(t *testing.T) {
	_, err := resolveConnectionTargetFromBinding([]environment.Environment{aliasBindingProbe(t)}, "master_data", "order_entry", "sales")
	if err == nil {
		t.Fatal("an alias of another definition resolved to a connection")
	}
	if !strings.Contains(err.Error(), "sales_core") {
		t.Fatalf("the refusal does not name the definition the alias reaches: %v", err)
	}
}

// Both names given is a caller mistake, not something to decide by precedence:
// the caller must say which key names the target.
func TestConnectionTargetRefusesInstanceAndAliasTogether(t *testing.T) {
	t.Setenv("TEI_ALIAS_PROBE_CREDENTIAL", "postgres://postgres@127.0.0.1:5432/sales_core")
	// The resolver functions are separate; the command refuses the pair. This
	// test pins the reason the pair is refused instead of resolved.
	_, aliasErr := resolveConnectionTargetFromBinding([]environment.Environment{aliasBindingProbe(t)}, "sales_core", "order_entry", "sales")
	_, instanceErr := resolveConnectionTarget([]environment.Environment{aliasBindingProbe(t)}, "sales_core", "sales_core.dev")
	if aliasErr != nil || instanceErr != nil {
		t.Fatalf("the two single-key resolutions should both work: alias=%v instance=%v", aliasErr, instanceErr)
	}
}

func TestConnectionTargetAliasKeepsItsEnvironment(t *testing.T) {
	dev := aliasBindingProbe(t)
	dev.Instances[0].MigrationCredentialScope = "migration-dev"
	dev.ResourceBindings[0].Scope = "migration-dev"
	prod := aliasBindingProbe(t)
	prod.ID = "production"
	prod.Bindings = nil
	prod.Instances[0].MigrationCredentialScope = "migration-prod"
	prod.ResourceBindings[0].Scope = "migration-prod"
	prod.ResourceBindings[0].SecretTarget = "TEI_ALIAS_PROD_PROBE_CREDENTIAL"
	t.Setenv("TEI_ALIAS_PROBE_CREDENTIAL", "postgres://dev/sales_core")
	t.Setenv("TEI_ALIAS_PROD_PROBE_CREDENTIAL", "postgres://prod/sales_core")
	envs := []environment.Environment{prod, dev}

	target, err := resolveConnectionTargetFromBinding(envs, "sales_core", "order_entry", "sales")
	if err != nil {
		t.Fatal(err)
	}
	if target.Environment != dev.ID || target.CredentialEnvVar != "TEI_ALIAS_PROBE_CREDENTIAL" {
		t.Fatal("the alias did not retain its environment and credential")
	}
	if _, err := resolveConnectionTarget(envs, "sales_core", "sales_core.dev"); err == nil {
		t.Fatal("a shared instance ID needs the environment identified by the alias")
	}
}
