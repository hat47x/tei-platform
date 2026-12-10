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
// choice ambiguous: the caller names one with -instance. The same ambiguity
// inside one environment is resolved the same way.
func resolveConnectionTarget(environments []environment.Environment, versionDatabase core.CanonicalID, namedInstance string) (ConnectionTarget, error) {
	var matches []ConnectionTarget
	for _, env := range environments {
		for _, instance := range env.Instances {
			if instance.Definition != versionDatabase {
				continue
			}
			target, err := connectionTargetFor(env, instance)
			if err != nil {
				return ConnectionTarget{}, err
			}
			matches = append(matches, target)
		}
	}
	if len(matches) == 0 {
		return ConnectionTarget{}, fmt.Errorf("no environment declares a database-instance of %s, so the migration's connection cannot be resolved from the Workspace; declare one, or run the apply through the development start-up procedure that resolves the credential", versionDatabase)
	}
	if len(matches) == 1 && strings.TrimSpace(namedInstance) == "" {
		return matches[0], nil
	}
	if strings.TrimSpace(namedInstance) != "" {
		for _, match := range matches {
			if string(match.Instance.ID) == namedInstance {
				return match, nil
			}
		}
		return ConnectionTarget{}, fmt.Errorf("no database-instance named %s instances the definition %s", namedInstance, versionDatabase)
	}
	var ids []string
	for _, match := range matches {
		ids = append(ids, fmt.Sprintf("%s (%s)", match.Instance.ID, match.CredentialEnvVar))
	}
	return ConnectionTarget{}, fmt.Errorf("the definition %s is instanced by %d database-instances: %s; name one with -instance, because a connection the caller did not choose cannot be told apart from another one by name alone",
		versionDatabase, len(matches), strings.Join(ids, ", "))
}

// connectionTargetFor resolves one instance's credential through the
// environment's resource bindings: a secret binding whose inject target names
// the environment variable the caller set.
func connectionTargetFor(env environment.Environment, instance environment.DatabaseInstance) (ConnectionTarget, error) {
	for _, binding := range env.ResourceBindings {
		if binding.Kind != permission.KindSecret {
			continue
		}
		if binding.SecretDelivery != resource.SecretDeliveryEnvironment || binding.SecretTarget == "" {
			continue
		}
		// The credential's resource ID names the instance's definition (the
		// shipped environment spells it development.sales_core.migration_
		// credential for sales_core.dev); matching on the definition's local
		// name keeps the pairing without hard-coding one environment's
		// spelling.
		if !strings.Contains(string(binding.ResourceID), localNameOf(instance.Definition)) {
			continue
		}
		dsn := os.Getenv(binding.SecretTarget)
		if strings.TrimSpace(dsn) == "" {
			return ConnectionTarget{}, fmt.Errorf("the credential for %s injects %s, which is not set in this process; set it as part of the development start-up procedure",
				instance.ID, binding.SecretTarget)
		}
		return ConnectionTarget{
			Environment:      env.ID,
			Instance:         instance,
			DSN:              strings.TrimSpace(dsn),
			CredentialEnvVar: binding.SecretTarget,
		}, nil
	}
	return ConnectionTarget{}, fmt.Errorf("the environment %s declares the instance %s but no secret credential that injects its connection; declare a resource secret for it", env.ID, instance.ID)
}

// localNameOf reads the local part of a canonical ID — the segment after the
// last dot — so a credential whose resource ID carries the definition's name
// pairs with the instance without hard-coding one environment's spelling.
func localNameOf(id core.CanonicalID) string {
	text := string(id)
	if at := strings.LastIndex(text, "."); at >= 0 {
		return strings.ToLower(text[at+1:])
	}
	return strings.ToLower(text)
}
