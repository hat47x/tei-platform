package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/environment"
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

func TestConnectionTargetSelectsBeforeReadingSecrets(t *testing.T) {
	root := writeConnectionProbeWorkspace(t, `environment development {
    database-instance sales_core.dev {
        definition sales_core
        provider postgres
    }
    resource secret database-credential -> development.sales_core.migration_credential inject environment "TEI_DATABASE_CREDENTIAL" refresh live
}
`)
	writeStagingEnvironment(t, root)
	envs := loadProbe(t, root).World.Environments
	t.Setenv("TEI_DATABASE_CREDENTIAL", "")
	t.Setenv("TEI_DATABASE_CREDENTIAL_STAGING", "postgres://staging")
	if _, err := resolveConnectionTarget(envs, "sales_core", ""); err == nil || !strings.Contains(err.Error(), "-instance") {
		t.Errorf("ambiguity must precede secret lookup: %v", err)
	}
	if target, err := resolveConnectionTarget(envs, "sales_core", "sales_core.staging"); err != nil || target.Environment != "staging" {
		t.Errorf("unselected environment blocked staging: %v", err)
	}
	t.Setenv("TEI_DATABASE_CREDENTIAL", "postgres://development")
	for _, env := range envs {
		if env.ID != "development" {
			continue
		}
		original := env.ResourceBindings[0]
		for _, tc := range []struct {
			name   string
			mutate func(*environment.Environment)
		}{
			{"substring", func(e *environment.Environment) {
				e.ResourceBindings[0].ResourceID = "development.sales_core_archive.migration_credential"
			}},
			{"other-purpose", func(e *environment.Environment) {
				e.ResourceBindings[0].ResourceID = "development.sales_core.runtime_credential"
			}},
			{"wrong-environment", func(e *environment.Environment) {
				e.ResourceBindings[0].ResourceID = "staging.sales_core.migration_credential"
			}},
			{"wrong-scope", func(e *environment.Environment) { e.ResourceBindings[0].Scope = "report-credential" }},
			{"duplicate-binding", func(e *environment.Environment) {
				other := original
				other.SecretTarget = "TEI_DATABASE_CREDENTIAL_STAGING"
				e.ResourceBindings = append(e.ResourceBindings, other)
			}},
			{"wrong-provider", func(e *environment.Environment) { e.Instances[0].Provider = environment.ProviderOracle }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				candidate := env
				candidate.ResourceBindings = []environment.ResourceBinding{original}
				candidate.Instances = append([]environment.DatabaseInstance(nil), env.Instances...)
				tc.mutate(&candidate)
				if _, err := resolveConnectionTarget([]environment.Environment{candidate}, "sales_core", "sales_core.dev"); err == nil {
					t.Fatal("unsafe credential was selected")
				}
			})
		}
		if _, err := resolveConnectionTarget([]environment.Environment{env, env}, "sales_core", "sales_core.dev"); err == nil {
			t.Error("duplicate named instance selected by order")
		}
		return
	}
	t.Fatal("development environment missing")
}

func TestConnectionTargetSiblingInstances(t *testing.T) {
	root := writeConnectionProbeWorkspace(t, `environment development {
    database-instance sales_core.east {
        definition sales_core
        provider postgres
    }
    database-instance sales_core.west {
        definition sales_core
        provider postgres
    }
    resource secret database-credential -> development.sales_core.migration_credential inject environment "EAST_MIGRATION_DSN" refresh live
}
`)
	envs := loadProbe(t, root).World.Environments
	if len(envs) != 1 || len(envs[0].Instances) != 2 {
		t.Fatal("expected two sibling instances")
	}
	for _, secret := range []string{"postgres://east/shared", ""} {
		t.Setenv("EAST_MIGRATION_DSN", secret)
		for range 2 {
			for _, name := range []string{"", "sales_core.west", "sales_core.east"} {
				target, err := resolveConnectionTarget(envs, "sales_core", name)
				if err == nil || target.DSN != "" || !strings.Contains(err.Error(), "ambiguous") || strings.Contains(err.Error(), "EAST_MIGRATION_DSN") {
					t.Errorf("instance %q must be refused before credential lookup", name)
				}
			}
			ii := envs[0].Instances
			ii[0], ii[1] = ii[1], ii[0]
		}
	}
}
