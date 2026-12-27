package main

import (
	"strings"
	"testing"

	"tei/internal/database/physical"
	"tei/internal/environment"
)

func TestDesiredSchemaSQLRefusesReservedMigrationHistory(t *testing.T) {
	for _, name := range []string{"tei_migration_history", "TEI_MIGRATION_HISTORY"} {
		t.Run(name, func(t *testing.T) {
			snap := physical.SchemaSnapshot{Database: "sales_core", Tables: []physical.Table{{Schema: "public", Name: name}}}
			statements, err := desiredSchemaSQL(snap, environment.ProviderPostgres)
			if err == nil || !strings.Contains(err.Error(), "reserved") || len(statements) != 0 {
				t.Fatalf("must refuse before rendering reserved DDL: %v, %v", statements, err)
			}
		})
	}
	snap := physical.SchemaSnapshot{Database: "sales_core", Tables: []physical.Table{{Schema: "public", Name: "orders"}}}
	statements, err := desiredSchemaSQL(snap, environment.ProviderPostgres)
	if err != nil || len(statements) != 1 || statements[0] != `CREATE TABLE "public"."orders" ();` {
		t.Fatalf("ordinary DDL changed: %v, %v", statements, err)
	}
}
