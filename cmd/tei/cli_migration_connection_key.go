package main

import (
	"fmt"
	"os"
	"strings"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/permission"
	"tei/internal/resource"
)

// ConnectionTarget is the resolved connection for one migration apply: the
// environment that declares the instance, the instance itself, and the DSN the
// credential resource injects into this process.
type ConnectionTarget struct {
	// Environment is the ID of the environment the instance was found in.
	Environment core.CanonicalID
	// Instance is the database-instance declaration the version's database
	// definition resolved to.
	Instance environment.DatabaseInstance
	// DSN is the connection string the credential resource carries.
	DSN string
	// CredentialEnvVar is the environment variable the credential resource
	// injects, so the caller can see where the value came from.
	CredentialEnvVar string
}

// resolveConnectionTarget resolves the connection for one migration version
// from the Workspace's environments, instead of from a raw -dsn flag
// (ADR-0049, decision 5).
//
// The version names a database definition; the environments declare
// database-instances of that definition. The credential the instance's
// migration needs is a `resource secret` binding that injects an environment
// variable — the shipped environment spells it
// `resource secret database-credential -> development.sales_core.migration_credential
// inject environment "TEI_DATABASE_CREDENTIAL"` — and the value is read from
// this process's environment. The caller sets that variable as part of the
// development start-up procedure; the command never carries or echoes it.
//
// Select the instance before reading any secret. Siblings require explicit
// migration credential scopes to distinguish their connections.
func resolveConnectionTarget(environments []environment.Environment, versionDatabase core.CanonicalID, namedInstance string) (ConnectionTarget, error) {
	namedInstance = strings.TrimSpace(namedInstance)
	var selected environment.Environment
	var chosen environment.DatabaseInstance
	var matches []string
	for _, env := range environments {
		for _, instance := range env.Instances {
			if instance.Definition != versionDatabase || (namedInstance != "" && string(instance.ID) != namedInstance) {
				continue
			}
			matches = append(matches, fmt.Sprintf("%s (%s)", instance.ID, env.ID))
			selected, chosen = env, instance
		}
	}
	switch len(matches) {
	case 0:
		if namedInstance != "" {
			return ConnectionTarget{}, fmt.Errorf("no database-instance named %s for %s", namedInstance, versionDatabase)
		}
		return ConnectionTarget{}, fmt.Errorf("no environment declares a database-instance of %s", versionDatabase)
	case 1:
		if chosen.Provider != environment.ProviderPostgres {
			return ConnectionTarget{}, fmt.Errorf("database-instance %s requires provider postgres for declared migration apply", chosen.ID)
		}
		return connectionTargetFor(environments, selected, chosen)
	default:
		return ConnectionTarget{}, fmt.Errorf("ambiguous database-instances for %s: %s; select a unique -instance", versionDatabase, strings.Join(matches, ", "))
	}
}

func connectionTargetFor(environments []environment.Environment, env environment.Environment, instance environment.DatabaseInstance) (ConnectionTarget, error) {
	credential, err := environment.ResolveMigrationCredential(env, instance)
	if err != nil {
		return ConnectionTarget{}, err
	}
	// Check declarations before reading the process environment. Even an
	// unselected secret can be consumed by pgx while parsing the selected DSN.
	for _, candidate := range environments {
		for _, b := range candidate.ResourceBindings {
			if b.Kind != permission.KindSecret || b.SecretDelivery != resource.SecretDeliveryEnvironment {
				continue
			}
			if postgresImplicitInput(b.SecretTarget) {
				return ConnectionTarget{}, fmt.Errorf("secret scope %s in %s injects %s, an implicit PostgreSQL input; use a dedicated variable", b.Scope, candidate.ID, b.SecretTarget)
			}
			if candidate.ID != env.ID && strings.EqualFold(credential.SecretTarget, b.SecretTarget) {
				return ConnectionTarget{}, fmt.Errorf("ambiguous migration credential: environments %s and %s both inject %s; use separate variables or load only the selected environment", env.ID, candidate.ID, credential.SecretTarget)
			}
		}
	}
	dsn := strings.TrimSpace(os.Getenv(credential.SecretTarget))
	if dsn == "" {
		return ConnectionTarget{}, fmt.Errorf("the credential for %s injects %s, which is not set in this process", instance.ID, credential.SecretTarget)
	}
	return ConnectionTarget{Environment: env.ID, Instance: instance, DSN: dsn, CredentialEnvVar: credential.SecretTarget}, nil
}

// pgx v5.9.2 pgconn/config.go parseEnvSettings and defaults_windows.go.
// Update with the driver. This checks declared injection targets only; it
// neither clears unrelated process variables nor mutates global state.
func postgresImplicitInput(name string) bool {
	switch strings.ToUpper(name) {
	case "PGHOST", "PGPORT", "PGDATABASE", "PGUSER", "PGPASSWORD", "PGPASSFILE",
		"PGAPPNAME", "PGCONNECT_TIMEOUT", "PGSSLMODE", "PGSSLKEY", "PGSSLCERT",
		"PGSSLSNI", "PGSSLROOTCERT", "PGSSLPASSWORD", "PGSSLNEGOTIATION",
		"PGTARGETSESSIONATTRS", "PGSERVICE", "PGSERVICEFILE", "PGTZ", "PGOPTIONS",
		"PGMINPROTOCOLVERSION", "PGMAXPROTOCOLVERSION", "APPDATA":
		return true
	}
	return false
}
