package syntax

import (
	"strings"
	"testing"

	"tei/internal/realization"
)

func TestParseContractQueryExecutorBindingReadsTheForm(t *testing.T) {
	src := `contract-query-executor-binding {
    environment development
    instance master_data.dev
    database master_data
    contract master_data.customer
    query find_by_id
    executor database.query.postgres
    form database-function
}`

	binding, err := NewParser(src).ParseContractQueryExecutorBinding()
	if err != nil {
		t.Fatalf("executor binding with formを読み込めません: %v", err)
	}
	if binding.Form != realization.DBExecutionFormDatabaseFunction {
		t.Fatalf("formが変わっています: %q", binding.Form)
	}
	if binding.EffectiveForm() != realization.DBExecutionFormDatabaseFunction {
		t.Fatalf("EffectiveFormが宣言と一致しません: %q", binding.EffectiveForm())
	}
}

func TestParseContractQueryExecutorBindingDefaultsToNativeSQLForm(t *testing.T) {
	src := `contract-query-executor-binding {
    environment development
    instance master_data.dev
    database master_data
    contract master_data.customer
    query find_by_id
    executor database.query.postgres
}`

	binding, err := NewParser(src).ParseContractQueryExecutorBinding()
	if err != nil {
		t.Fatalf("formのないexecutor bindingを読み込めません: %v", err)
	}
	if binding.Form != "" || binding.EffectiveForm() != realization.DBExecutionFormNativeSQL {
		t.Fatalf("省略時のformがnative-sqlではありません: form=%q effective=%q", binding.Form, binding.EffectiveForm())
	}
}

func TestParseContractQueryExecutorBindingRefusesUnknownForm(t *testing.T) {
	src := `contract-query-executor-binding {
    environment development
    instance master_data.dev
    database master_data
    contract master_data.customer
    query find_by_id
    executor database.query.postgres
    form native-sql-v2
}`

	_, err := NewParser(src).ParseContractQueryExecutorBinding()
	if err == nil || !strings.Contains(err.Error(), "form must be native-sql, stored-procedure, or database-function") {
		t.Fatalf("an unknown form was accepted: %v", err)
	}
}

func TestParseContractQueryExecutorBindingRefusesDuplicateForm(t *testing.T) {
	src := `contract-query-executor-binding {
    environment development
    instance master_data.dev
    database master_data
    contract master_data.customer
    query find_by_id
    executor database.query.postgres
    form native-sql
    form database-function
}`

	_, err := NewParser(src).ParseContractQueryExecutorBinding()
	if err == nil || !strings.Contains(err.Error(), "form is declared more than once") {
		t.Fatalf("a duplicated form field was accepted: %v", err)
	}
}
