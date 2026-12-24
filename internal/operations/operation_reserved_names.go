package operations

import "tei/internal/core"

// reservedUpdateInputName reports an update input that would share its name
// with a reserved field of the declared update request. The API adds expected,
// optional expectedVersion and the generated route adds workspaceRevision after
// the attribute properties, so an attribute with the same name would otherwise
// be overwritten without a diagnostic.
func reservedUpdateInputName(contract OperationContract) string {
	names := map[string]bool{}
	add := func(attribute core.CanonicalID) {
		if name, ok := localNameFor(attribute); ok {
			names[string(name)] = true
		}
	}
	for _, field := range contract.Inputs {
		add(field.Attribute)
	}
	if contract.UpdateScope != nil && contract.UpdateScope.Derived {
		for _, attribute := range contract.UpdateScope.Attributes {
			add(attribute)
		}
	}
	reservedNames := []string{
		DeclaredUpdateExpectedField,
		DeclaredUpdateExpectedVersionField,
		DeclaredUpdateWorkspaceRevisionField,
	}
	if contract.DetailSet != nil {
		reservedNames = append(reservedNames, DeclaredUpdateDetailDigestField)
	}
	for _, reserved := range reservedNames {
		if names[reserved] {
			return reserved
		}
	}
	return ""
}
