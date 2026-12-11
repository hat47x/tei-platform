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
// Two environments that declare instances of the same definition leave the
// choice ambiguous: the caller names one with -instance. Within one environment the migration credential
// is definition-scoped, so a name alone cannot disambiguate sibling instances.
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
		// A name selects an instance, but a definition-scoped credential
		// cannot tell two instances of this definition apart.
		for _, sibling := range selected.Instances {
			if sibling.Definition == chosen.Definition && sibling.ID != chosen.ID {
				return ConnectionTarget{}, fmt.Errorf("ambiguous migration credential in %s: instances %s and %s share definition %s; -instance cannot select separate credentials", selected.ID, chosen.ID, sibling.ID, chosen.Definition)
			}
		}
		return connectionTargetFor(selected, chosen)
	default:
		return ConnectionTarget{}, fmt.Errorf("ambiguous database-instances for %s: %s; select a unique -instance", versionDatabase, strings.Join(matches, ", "))
	}
}

// Match the complete migration resource used by the shipped environments.
// A runtime secret or a similarly named database must never supply this DSN.
func connectionTargetFor(env environment.Environment, instance environment.DatabaseInstance) (ConnectionTarget, error) {
	want := fmt.Sprintf("%s.%s.migration_credential", env.ID, instance.Definition)
	var credential *environment.ResourceBinding
	for i := range env.ResourceBindings {
		binding := &env.ResourceBindings[i]
		if binding.Kind != permission.KindSecret || binding.Scope != "database-credential" || string(binding.ResourceID) != want {
			continue
		}
		if credential != nil {
			return ConnectionTarget{}, fmt.Errorf("multiple migration credentials for %s in %s", instance.ID, env.ID)
		}
		credential = binding
	}
	if credential == nil || credential.SecretDelivery != resource.SecretDeliveryEnvironment || strings.TrimSpace(credential.SecretTarget) == "" {
		return ConnectionTarget{}, fmt.Errorf("the environment %s declares the instance %s but no environment-injected database-credential for %s", env.ID, instance.ID, want)
	}
	dsn := strings.TrimSpace(os.Getenv(credential.SecretTarget))
	if dsn == "" {
		return ConnectionTarget{}, fmt.Errorf("the credential for %s injects %s, which is not set in this process", instance.ID, credential.SecretTarget)
	}
	return ConnectionTarget{Environment: env.ID, Instance: instance, DSN: dsn, CredentialEnvVar: credential.SecretTarget}, nil
}
