package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A resolver probe: one workspace whose development environment declares the
// instance and the credential the way the shipped one spells them.
func writeConnectionProbeWorkspace(t *testing.T, environmentBody string) string {
	t.Helper()
	root := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "tei.workspace.yaml"),
		"workspace: connection_probe\nformatVersion: 1\nsources:\n  - databases\n  - environments\n")
	write(filepath.Join(root, "databases", "sales-core", "database.tei"),
		"database sales_core {\n    kind relational\n    ownership managed-here\n}\n")
	write(filepath.Join(root, "environments", "development", "environment.tei"), environmentBody)
	return root
}

// The resolver walks the declared environments the way the ADR fixes the
// flow: the version names a database definition, the environment declares an
// instance of it, and the credential the instance injects carries the
// connection (ADR-0049, decision 5).
func TestConnectionTargetResolvesThroughTheEnvironment(t *testing.T) {
	root := writeConnectionProbeWorkspace(t, `environment development {
    database-instance sales_core.dev {
        definition sales_core
        provider postgres
    }

    resource secret database-credential -> development.sales_core.migration_credential inject environment "TEI_DATABASE_CREDENTIAL" refresh live
}
`)
	t.Setenv("TEI_DATABASE_CREDENTIAL", "postgres://postgres:secret@127.0.0.1:5432/tei_probe?sslmode=disable")
	loaded := loadProbe(t, root)
	target, err := resolveConnectionTarget(loaded.World.Environments, "sales_core", "")
	if err != nil {
		t.Fatalf("resolve the connection: %v", err)
	}
	if target.DSN != "postgres://postgres:secret@127.0.0.1:5432/tei_probe?sslmode=disable" {
		t.Fatalf("the credential value is not the DSN: %q", target.DSN)
	}
	if target.CredentialEnvVar != "TEI_DATABASE_CREDENTIAL" {
		t.Fatalf("the resolver does not name the injected variable: %+v", target)
	}
	if target.Instance.ID != "sales_core.dev" {
		t.Fatalf("the instance is not the one the environment declares: %+v", target.Instance)
	}
	if !strings.Contains(target.DSN, "secret") {
		t.Fatalf("the DSN lost its credential: %q", target.DSN)
	}
}

// Two environments instancing the same definition leave the choice ambiguous:
// the resolver refuses and names both, instead of picking one.
func TestConnectionTargetRefusesTwoInstancesOfOneDefinition(t *testing.T) {
	root := writeConnectionProbeWorkspace(t, `environment development {
    database-instance sales_core.dev {
        definition sales_core
        provider postgres
    }

    resource secret database-credential -> development.sales_core.migration_credential inject environment "TEI_DATABASE_CREDENTIAL" refresh live
}
`)
	t.Setenv("TEI_DATABASE_CREDENTIAL", "postgres://dev")
	t.Setenv("TEI_DATABASE_CREDENTIAL_STAGING", "postgres://staging")
	writeStagingEnvironment(t, root)
	loaded := loadProbe(t, root)
	_, err := resolveConnectionTarget(loaded.World.Environments, "sales_core", "")
	if err == nil {
		t.Fatal("two instances of one definition resolved without a naming")
	}
	if !strings.Contains(err.Error(), "-instance") {
		t.Fatalf("the refusal does not point at -instance: %v", err)
	}
	// Naming one resolves the ambiguity.
	target, err := resolveConnectionTarget(loaded.World.Environments, "sales_core", "sales_core.staging")
	if err != nil {
		t.Fatalf("resolve with a naming: %v", err)
	}
	if target.DSN != "postgres://staging" {
		t.Fatalf("the naming picked the wrong instance: %+v", target)
	}
}

// A credential the process does not carry is an error, not an empty DSN: an
// apply that connected with an empty connection string would fail at the
// driver with a message about the URL, not about the missing credential.
func TestConnectionTargetRefusesAnUnsetCredential(t *testing.T) {
	root := writeConnectionProbeWorkspace(t, `environment development {
    database-instance sales_core.dev {
        definition sales_core
        provider postgres
    }

    resource secret database-credential -> development.sales_core.migration_credential inject environment "TEI_DATABASE_CREDENTIAL" refresh live
}
`)
	t.Setenv("TEI_DATABASE_CREDENTIAL", "")
	loaded := loadProbe(t, root)
	_, err := resolveConnectionTarget(loaded.World.Environments, "sales_core", "")
	if err == nil {
		t.Fatal("an unset credential resolved to a connection")
	}
	if !strings.Contains(err.Error(), "TEI_DATABASE_CREDENTIAL") {
		t.Fatalf("the refusal does not name the injected variable: %v", err)
	}
}

// writeStagingEnvironment writes the staging environment into its own
// directory, because one file carries one environment declaration.
func writeStagingEnvironment(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, "environments", "staging", "environment.tei")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`environment staging {
    database-instance sales_core.staging {
        definition sales_core
        provider postgres
    }

    resource secret database-credential -> staging.sales_core.migration_credential inject environment "TEI_DATABASE_CREDENTIAL_STAGING" refresh live
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
}
