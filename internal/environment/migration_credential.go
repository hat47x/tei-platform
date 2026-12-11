package environment

import (
	"fmt"
	"strings"

	"tei/internal/permission"
	"tei/internal/resource"
)

// MigrationCredential resolves only the binding, never the injected value.
// An explicit scope is authoritative. Older declarations can use the shipped
// resource name only when the definition identifies a single instance.
func (e Environment) MigrationCredential(inst DatabaseInstance) (ResourceBinding, error) {
	scope := inst.MigrationCredentialScope
	legacy := scope == ""
	if legacy {
		scope = "database-credential"
		for _, other := range e.Instances {
			if other.ID != inst.ID && other.Definition == inst.Definition {
				return ResourceBinding{}, fmt.Errorf("ambiguous migration credential for %s in %s: declare migration-credential on each instance of %s", inst.ID, e.ID, inst.Definition)
			}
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
	if legacy && string(found.ResourceID) != fmt.Sprintf("%s.%s.migration_credential", e.ID, inst.Definition) {
		return ResourceBinding{}, fmt.Errorf("instance %s requires an explicit migration-credential for this resource", inst.ID)
	}
	for _, other := range e.Instances {
		if other.ID == inst.ID {
			continue
		}
		if other.MigrationCredentialScope == scope {
			return ResourceBinding{}, fmt.Errorf("ambiguous migration credential: %s and %s share scope %s", inst.ID, other.ID, scope)
		}
		for _, b := range e.ResourceBindings {
			if b.Kind != permission.KindSecret {
				continue
			}
			if other.MigrationCredentialScope == "" {
				if b.Scope != "database-credential" || string(b.ResourceID) != fmt.Sprintf("%s.%s.migration_credential", e.ID, other.Definition) {
					continue
				}
			} else if b.Scope != other.MigrationCredentialScope {
				continue
			}
			if b.ResourceID == found.ResourceID || strings.EqualFold(b.SecretTarget, found.SecretTarget) {
				return ResourceBinding{}, fmt.Errorf("ambiguous migration credential: %s and %s share a resource or injection target", inst.ID, other.ID)
			}
		}
	}
	return *found, nil
}
