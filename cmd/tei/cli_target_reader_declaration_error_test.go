package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A Workspace may validly declare more than one execution form for a target.
// Converting its declaration into a generated reader can still be refused:
// the generated artifact cannot honor an executor binding to a callable form.
func TestTargetReadersClassifiesADeclarationRefusalAsValidation(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join("..", "..", "reference", "workspace")
	copyTreeForDestination(t, source, root)
	const query = "find_by_order"
	const executor = "development/sales_core.dev/sales_core/sales_core.order_line/" + query
	const reader = "sales_core/sales_core.order_line/" + query + "/sql/postgres"
	binding := filepath.Join(root, "environments", "development", "contract-query-executors", "order-line-find-by-order.tei")
	raw, err := os.ReadFile(binding)
	if err != nil {
		t.Fatal(err)
	}
	modified := bytes.Replace(raw, []byte("    executor database.query.postgres\n"), []byte("    executor database.query.postgres\n    form database-function\n"), 1)
	if bytes.Equal(modified, raw) {
		t.Fatal("the reference no longer declares the expected executor")
	}
	if err := os.WriteFile(binding, modified, 0o600); err != nil {
		t.Fatal(err)
	}
	queryDir := filepath.Join(root, "databases", "sales-core", "query-realizations")
	raw, err = os.ReadFile(filepath.Join(queryDir, "order-line-find-by-order.tei"))
	if err != nil {
		t.Fatal(err)
	}
	callable := bytes.Replace(raw, []byte("contract-query-sql-realization"), []byte("contract-query-database-function-realization"), 1)
	modified = bytes.Replace(callable, []byte(`sql postgres file "order-line-find-by-order.sql"`), []byte(`function postgres "public.order_lines_for_order"`), 1)
	if bytes.Equal(callable, raw) || bytes.Equal(modified, callable) {
		t.Fatal("the reference no longer declares the expected native SQL realization")
	}
	if err := os.WriteFile(filepath.Join(queryDir, "order-line-find-by-order-function.tei"), modified, 0o600); err != nil {
		t.Fatal(err)
	}

	binary := sharedCLIBinary(t)
	checked := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root, "-json")
	var validation struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal([]byte(checked.stdout), &validation); err != nil || checked.code != 0 ||
		checked.stderr != "" || !validation.OK {
		t.Fatalf("the fixture must be a valid Workspace, got %d %s%s (%v)", checked.code, checked.stdout, checked.stderr, err)
	}

	listed := runCLIProcessWithStreams(t, binary, "target-readers", "-workspace", root)
	var envelope targetReadersEnvelope
	if err := json.Unmarshal([]byte(listed.stdout), &envelope); err != nil || listed.code != 1 ||
		listed.stderr != "" || envelope.OK || envelope.Error == nil || len(envelope.Result.Readers) != 0 {
		t.Fatalf("expected one declaration refusal and no reader list, got %d %s%s (%v)", listed.code, listed.stdout, listed.stderr, err)
	}
	if envelope.Error.Code != resultCodeValidationFailed ||
		!strings.Contains(envelope.Error.Message, executor) ||
		!strings.Contains(envelope.Error.Message, "database-function") ||
		!strings.Contains(envelope.Error.Message, reader) {
		t.Fatalf("the declaration refusal must be a validation failure naming both forms, got %+v", envelope.Error)
	}
}
