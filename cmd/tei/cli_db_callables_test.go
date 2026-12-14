package main

import (
	"strings"
	"testing"
)

func TestDBCallablesSchemaVersionIsPinned(t *testing.T) {
	if DBCallablesSchemaVersion != "tei.cli.db-callables/v0" {
		t.Fatalf("db-callables schema version changed: %q", DBCallablesSchemaVersion)
	}
}

func TestNewDBCallableAssetReadsTheCatalogFacts(t *testing.T) {
	cases := []struct {
		name           string
		schema         string
		routine        string
		kind           string
		arguments      string
		result         string
		volatility     string
		returnsSet     bool
		wantKind       string
		wantReturnset  bool
		wantVolatility string
		wantForm       string
	}{
		{"setof function", "customer_api", "find_customer", "f", "p_customer_id bigint", "TABLE(customer_id bigint, name text)", "s", true, "function", true, "stable", "database-function"},
		{"scalar function", "public", "total", "f", "amount numeric", "numeric", "i", false, "function", false, "immutable", "database-function"},
		{"setof detected from text", "public", "rows_of", "f", "", "SETOF record", "v", false, "function", true, "volatile", "database-function"},
		{"procedure", "public", "maintain", "p", "", "", "v", false, "procedure", false, "volatile", "stored-procedure"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			asset := newDBCallableAsset(testCase.schema, testCase.routine, testCase.kind, testCase.arguments, testCase.result, testCase.volatility, testCase.returnsSet)
			if asset.Identity != testCase.schema+"."+testCase.routine {
				t.Fatalf("identity changed: %s", asset.Identity)
			}
			if asset.Kind != testCase.wantKind || asset.DeclarableForm != testCase.wantForm {
				t.Fatalf("kind/form changed: %#v", asset)
			}
			if asset.ReturnsRowset != testCase.wantReturnset {
				t.Fatalf("rowset detection changed: %#v", asset)
			}
			if asset.Volatility != testCase.wantVolatility {
				t.Fatalf("volatility changed: %#v", asset)
			}
			if asset.Arguments != testCase.arguments || asset.Result != testCase.result {
				t.Fatalf("catalog text changed: %#v", asset)
			}
			if testCase.kind == "p" && !strings.Contains(asset.ReuseNote, "does not return a rowset") {
				t.Fatalf("a procedure lost its reuse note: %#v", asset)
			}
		})
	}
}

func TestDBCallablesCommandRequiresTheDSN(t *testing.T) {
	t.Setenv("TEI_DB_CALL_PG_DSN", "")
	if err := runDBCallablesCommand("", "", false, ""); err == nil || !strings.Contains(err.Error(), "TEI_DB_CALL_PG_DSN") {
		t.Fatalf("a missing DSN was accepted: %v", err)
	}
}

func TestDBCallablesVolatilityKeepsUnknownCodes(t *testing.T) {
	if got := volatilityName("x"); got != "x" {
		t.Fatalf("an unknown volatility code was interpreted: %q", got)
	}
}

func TestDBCallablesDeclarationCheckRequiresAWorkspace(t *testing.T) {
	t.Setenv("TEI_DB_CALL_PG_DSN", "postgres://unused")
	err := runDBCallablesCommand("", "", true, "")
	if err == nil || !strings.Contains(err.Error(), "-workspace") {
		t.Fatalf("a declaration check without a Workspace was accepted: %v", err)
	}
}
