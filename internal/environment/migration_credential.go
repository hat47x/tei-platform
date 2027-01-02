package environment

import (
	"fmt"
	"strings"

	"tei/internal/permission"
	"tei/internal/resource"
)

// ResolveMigrationCredential resolves only the binding, never the injected value.
// An explicit scope is authoritative. Older declarations can use the shipped
// resource name only when the definition identifies a single instance.
func ResolveMigrationCredential(e Environment, inst DatabaseInstance) (ResourceBinding, error) {
	scope := inst.MigrationCredentialScope
	legacy := scope == ""
	if legacy {
		scope = "database-credential"
	}
	// All siblings must name a scope. Otherwise only one direction of a
	// mixed pair would be usable and the other would still be ambiguous.
	for _, other := range e.Instances {
		if other.ID == inst.ID {
			continue
		}
		if other.Definition == inst.Definition && (legacy || other.MigrationCredentialScope == "") {
			return ResourceBinding{}, fmt.Errorf("ambiguous migration credential for %s in %s: declare migration-credential on each instance of %s", inst.ID, e.ID, inst.Definition)
		}
		if other.MigrationCredentialScope == scope {
			return ResourceBinding{}, fmt.Errorf("ambiguous migration credential: %s and %s share scope %s", inst.ID, other.ID, scope)
		}
	}
	var found *ResourceBinding
	for i := range e.ResourceBindings {
		b := &e.ResourceBindings[i]
		if b.Kind != permission.KindSecret || b.Scope != scope {
			continue
		}
		if found != nil {
			return ResourceBinding{}, fmt.Errorf("multiple migration credentials for scope %s in %s", scope, e.ID)
		}
		found = b
	}
	if found == nil || found.SecretDelivery != resource.SecretDeliveryEnvironment || strings.TrimSpace(found.SecretTarget) == "" || found.ResourceID == "" {
		return ResourceBinding{}, fmt.Errorf("instance %s requires an environment-injected secret for scope %s in %s", inst.ID, scope, e.ID)
	}
	if legacy && !e.isImplicitMigrationBinding(inst, *found) {
		return ResourceBinding{}, fmt.Errorf("instance %s requires an explicit migration-credential for this resource", inst.ID)
	}
	// An explicit scope cannot claim another definition's implicit binding.
	for _, other := range e.Instances {
		if other.ID != inst.ID && e.isImplicitMigrationBinding(other, *found) {
			return ResourceBinding{}, fmt.Errorf("ambiguous migration credential: %s claims the implicit binding of %s", inst.ID, other.ID)
		}
	}
	// A second injection can replace the selected DSN even if its scope is
	// never named by a database instance. Compare names portably on Windows.
	for i := range e.ResourceBindings {
		b := &e.ResourceBindings[i]
		if b == found || b.Kind != permission.KindSecret {
			continue
		}
		if b.SecretDelivery == resource.SecretDeliveryEnvironment && strings.EqualFold(b.SecretTarget, found.SecretTarget) {
			return ResourceBinding{}, fmt.Errorf("ambiguous migration credential for %s: secret scopes %s and %s share an environment variable", inst.ID, scope, b.Scope)
		}
		if b.ResourceID != found.ResourceID {
			continue
		}
		// A runtime consumer can use the same resource through a separate
		// variable. Only two migration instances need distinct resource IDs.
		for _, other := range e.Instances {
			if other.ID == inst.ID {
				continue
			}
			if other.MigrationCredentialScope == b.Scope || e.isImplicitMigrationBinding(other, *b) {
				return ResourceBinding{}, fmt.Errorf("ambiguous migration credential: %s and %s share a migration resource", inst.ID, other.ID)
			}
		}
	}
	return *found, nil
}

// HasImplicitMigrationBinding reports whether an instance of this environment
// takes b through the omitted migration-credential form.
func (e Environment) HasImplicitMigrationBinding(b ResourceBinding) bool {
	claimed := false
	for _, inst := range e.Instances {
		if inst.MigrationCredentialScope == b.Scope {
			return false
		}
		claimed = claimed || e.isImplicitMigrationBinding(inst, b)
	}
	return claimed
}

func (e Environment) isImplicitMigrationBinding(inst DatabaseInstance, b ResourceBinding) bool {
	return inst.MigrationCredentialScope == "" && b.Scope == "database-credential" && string(b.ResourceID) == fmt.Sprintf("%s.%s.migration_credential", e.ID, inst.Definition)
}
