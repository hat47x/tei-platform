package main

import (
	"reflect"
	"testing"

	"tei/internal/environment"
)

func TestBuiltinIntrospectorTableNamesExactlyTheCLIProviders(t *testing.T) {
	want := []string{"postgres", "sqlite"}
	if got := introspectableProviderNames(); !reflect.DeepEqual(got, want) {
		t.Fatalf("registered introspectors = %v, want %v", got, want)
	}
	for _, id := range []environment.DatabaseProvider{environment.ProviderPostgres, environment.ProviderSQLite} {
		entry, ok := providerFor(id)
		if !ok || entry.id != id || entry.driver == "" || entry.open == nil || entry.instance == nil {
			t.Fatalf("providerFor(%q) = %+v, registered=%v", id, entry, ok)
		}
	}
	for _, id := range []environment.DatabaseProvider{environment.ProviderOracle, environment.ProviderMySQL, environment.ProviderGeneric, "unknown"} {
		if entry, ok := providerFor(id); ok {
			t.Fatalf("providerFor(%q) selected an unregistered provider: %+v", id, entry)
		}
	}
}
