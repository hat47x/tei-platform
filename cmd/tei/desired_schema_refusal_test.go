package main

import (
	"fmt"
	"strings"
	"testing"

	"tei/internal/database"
	"tei/internal/environment"
	"tei/internal/ir"
)

// `tei desired-schema` needs `-database` and `-provider`. A caller that mistypes
// either gets a refusal; the refusal must name the values that would have worked,
// because neither is derivable from what was typed.
//
// The expectations are written from the Workspace/model this test builds and from
// the environment package's provider list.
func TestTheDatabaseAndProviderRefusalsNameTheValuesThatWork(t *testing.T) {
	t.Run("unknown database", func(t *testing.T) {
		world := ir.World{Databases: []database.Database{
			{ID: "sales_core"},
			{ID: "stock_core"},
		}}
		message := unknownDatabaseMessage(world, "sales_cor")
		if !strings.Contains(message, "sales_cor") {
			t.Fatalf("the refusal does not name the database asked for: %s", message)
		}
		for _, declared := range []string{"sales_core", "stock_core"} {
			if !strings.Contains(message, declared) {
				t.Fatalf("the refusal does not name the declared database %s: %s", declared, message)
			}
		}
	})

	t.Run("unknown database in an empty workspace", func(t *testing.T) {
		message := unknownDatabaseMessage(ir.World{}, "sales_core")
		if !strings.Contains(message, "declares no database") {
			t.Fatalf("the refusal does not say the workspace declares no database: %s", message)
		}
	})

	t.Run("unsupported provider", func(t *testing.T) {
		message := unsupportedProviderMessage("postgre")
		if !strings.Contains(message, "postgre") {
			t.Fatalf("the refusal does not name the provider asked for: %s", message)
		}
		// The providers this binary carries are the alternatives.
		for _, supported := range []string{
			string(environment.ProviderPostgres),
			string(environment.ProviderSQLite),
			string(environment.ProviderMySQL),
		} {
			if !strings.Contains(message, supported) {
				t.Fatalf("the refusal does not name the supported provider %s: %s", supported, message)
			}
		}
		// `generic` is a kind, not a concrete provider a realization can run on.
		if strings.Contains(message, string(environment.ProviderGeneric)) {
			t.Fatalf("the refusal offers the generic kind as a provider: %s", message)
		}
		t.Run("unsupported provider (introspection wording)", func(t *testing.T) {
			// The introspection commands phrase the same refusal as "unsupported
			// database provider"; the leading phrase is preserved and the supported
			// providers follow it. Only the providers this binary can introspect are
			// offered, so a known-but-unregistered provider is named as unsupported
			// instead of "not implemented".
			message := unsupportedDatabaseProviderMessage("postgre")
			if !strings.Contains(message, "unsupported database provider") {
				t.Fatalf("the introspection refusal lost its phrase: %s", message)
			}
			for _, registered := range []string{
				string(environment.ProviderPostgres),
				string(environment.ProviderSQLite),
			} {
				if !strings.Contains(message, registered) {
					t.Fatalf("the introspection refusal does not name the registered provider %s: %s", registered, message)
				}
			}
			if strings.Contains(message, string(environment.ProviderMySQL)) {
				t.Fatalf("the introspection refusal offers a provider this binary cannot introspect: %s", message)
			}
			if strings.Contains(message, string(environment.ProviderGeneric)) {
				t.Fatalf("the introspection refusal offers generic as a provider: %s", message)
			}
		})

		if fmt.Sprint(concreteProviderNames()) == "[]" {
			t.Fatal("no concrete provider is named")
		}
	})
}
