package operations

import "testing"

// The declared update body fields are the contract between the generated route
// and the Host handler. Pin the read-value field name separately from the row
// version and Workspace revision fields, because the caller must state each at
// the boundary and the Host must not guess what a body key means.
func TestDeclaredUpdateNamesItsReadValueFieldSeparately(t *testing.T) {
	if DeclaredUpdateExpectedField != "expected" {
		t.Fatalf("DeclaredUpdateExpectedField=%q, want expected", DeclaredUpdateExpectedField)
	}
	if DeclaredUpdateExpectedVersionField != "expectedVersion" {
		t.Fatalf("DeclaredUpdateExpectedVersionField=%q, want expectedVersion", DeclaredUpdateExpectedVersionField)
	}
	if DeclaredUpdateWorkspaceRevisionField != "workspaceRevision" {
		t.Fatalf("DeclaredUpdateWorkspaceRevisionField=%q, want workspaceRevision", DeclaredUpdateWorkspaceRevisionField)
	}
}
