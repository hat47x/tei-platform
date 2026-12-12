package sharedacceptance

import (
	"fmt"
	"regexp"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/permission"
)

// MigrationCredentialSpec adds a dedicated injection for an existing resource.
// The candidate carries a variable name, never a connection string.
type MigrationCredentialSpec struct {
	Environment string `json:"environment"`
	Instance    string `json:"instance"`
	Scope       string `json:"scope"`
	ResourceID  string `json:"resourceId"`
	Variable    string `json:"variable"`
}

var migrationScopePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
var migrationVariablePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func normalizeAddMigrationCredential(op Operation) (Operation, error) {
	if err := onlyFields(op, "placement", "migrationCredential"); err != nil {
		return op, err
	}
	if op.MigrationCredential == nil {
		return op, fmt.Errorf("%s requires migrationCredential", op.Op)
	}
	spec := *op.MigrationCredential
	for _, field := range []struct {
		name  string
		value *string
	}{{"environment", &spec.Environment}, {"instance", &spec.Instance}, {"resourceId", &spec.ResourceID}} {
		id, err := canonical("migrationCredential."+field.name, *field.value)
		if err != nil {
			return op, err
		}
		*field.value = string(id)
	}
	if !migrationScopePattern.MatchString(spec.Scope) {
		return op, fmt.Errorf("migrationCredential.scope must be a local scope name")
	}
	if !migrationVariablePattern.MatchString(spec.Variable) {
		return op, fmt.Errorf("migrationCredential.variable must name an environment variable")
	}
	placement, err := normalizePlacement(op)
	if err != nil {
		return op, err
	}
	if placement == "" {
		return op, fmt.Errorf("%s requires placement", op.Op)
	}
	return Operation{Op: op.Op, Placement: placement, MigrationCredential: &spec}, nil
}

func checkMigrationCredential(s snapshot, index worldIndex, op Operation) error {
	spec := op.MigrationCredential
	if index.environments[core.CanonicalID(spec.Environment)] != op.Placement {
		return fmt.Errorf("placement must identify the managed source of environment %s", spec.Environment)
	}
	for _, env := range s.loaded.World.Environments {
		if string(env.ID) != spec.Environment {
			continue
		}
		instance, ok := env.InstanceByID(core.CanonicalID(spec.Instance))
		if !ok || instance.Provider != environment.ProviderPostgres || instance.MigrationCredentialScope != "" {
			return fmt.Errorf("instance %s must be a PostgreSQL instance without a dedicated migration scope", spec.Instance)
		}
		previous, err := environment.ResolveMigrationCredential(env, instance)
		if err != nil {
			return err
		}
		if string(previous.ResourceID) != spec.ResourceID {
			return fmt.Errorf("instance %s must retain its existing migration resource", spec.Instance)
		}
		for _, grant := range env.PermissionGrants {
			if grant.Permission.Kind == permission.KindSecret && grant.Permission.Scope == spec.Scope {
				return fmt.Errorf("scope %s already has a runtime grant in %s", spec.Scope, spec.Environment)
			}
		}
		return nil
	}
	return fmt.Errorf("environment %s does not exist", spec.Environment)
}

func insertMigrationCredential(content []byte, spec MigrationCredentialSpec) ([]byte, string, error) {
	edited, scopeLine, err := insertIntoNamedBlock(content, "database-instance", spec.Instance, func(newline string) string {
		return fmt.Sprintf("        migration-credential %s%s", spec.Scope, newline)
	})
	if err != nil {
		return nil, "", err
	}
	edited, resourceLine, err := insertIntoNamedBlock(edited, "environment", spec.Environment, func(newline string) string {
		return fmt.Sprintf("    resource secret %s -> %s inject environment %q refresh none%s", spec.Scope, spec.ResourceID, spec.Variable, newline)
	})
	return edited, scopeLine + resourceLine, err
}

func validateAcceptedMigrationCredentials(environments []environment.Environment, operations []Operation) []Diagnostic {
	var diagnostics []Diagnostic
	for _, op := range operations {
		if op.Op != opAddMigrationCredential {
			continue
		}
		spec := op.MigrationCredential
		for _, env := range environments {
			if string(env.ID) != spec.Environment {
				continue
			}
			instance, ok := env.InstanceByID(core.CanonicalID(spec.Instance))
			if !ok || instance.MigrationCredentialScope != spec.Scope {
				diagnostics = append(diagnostics, Diagnostic{Code: "MIGRATION_CREDENTIAL_MISSING", Subject: operationKey(op), Message: "requested instance scope was not loaded"})
				continue
			}
			binding, err := environment.ResolveMigrationCredentialForWorkspace(environments, env, instance)
			if err != nil {
				diagnostics = append(diagnostics, Diagnostic{Code: "MIGRATION_CREDENTIAL_INVALID", Subject: operationKey(op), Message: err.Error()})
			} else if string(binding.ResourceID) != spec.ResourceID || binding.SecretTarget != spec.Variable {
				diagnostics = append(diagnostics, Diagnostic{Code: "MIGRATION_CREDENTIAL_MISMATCH", Subject: operationKey(op), Message: "loaded binding differs from the candidate"})
			}
		}
	}
	return diagnostics
}
