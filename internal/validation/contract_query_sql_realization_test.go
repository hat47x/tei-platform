package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"

	"tei/internal/database"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
	"tei/internal/semantic"
)

func contractQuerySQLValidationWorld() ir.World {
	return ir.World{
		Databases: []database.Database{
			{
				ID: "master_data",
				Contracts: []database.Contract{
					{
						ID:      "master_data.customer",
						Version: database.ContractVersion{Major: 2, Minor: 4},
						Queries: []database.QueryContract{
							{
								Name:              "find_by_id",
								Inputs:            []database.QueryInput{{Name: "id", Type: "customer.customer_id"}},
								Result:            "customer.customer",
								ResultCardinality: database.QueryResultZeroOrOne,
							},
						},
					},
				},
			},
		},
		Semantics: []semantic.Namespace{
			{
				ID: "customer",
				Data: []semantic.Data{
					{
						ID: "customer.customer",
						Attributes: []semantic.Attribute{
							{ID: "customer.customer.customer_id", Symbol: "customerId", TypeRef: "customer.customer_id"},
							{ID: "customer.customer.name", Symbol: "name", TypeRef: "std.text"},
						},
					},
				},
			},
		},
		ContractQuerySQLRealizations: []realization.ContractQuerySQLRealization{
			{
				Target:   realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"},
				Provider: environment.ProviderOracle,
				Source:   "select ...",
				Inputs:   []realization.ContractQueryInputParameterMapping{{Input: "id", Parameter: "customer_id"}},
				ResultColumns: []query.ResultColumnMapping{
					{Column: "CUSTOMER_ID", Attribute: "customer.customer.customer_id"},
					{Column: "NAME", Attribute: "customer.customer.name"},
				},
			},
		},
	}
}

// A realization's raw columns are read from the Desired Schema, which only
// creates the columns a persistence mapping declares. A realization that names
// a column the persistence mapping does not store reads a column the database
// does not have. Measured before this check: such a Workspace validated, and the
// read then failed with VIEW_EXECUTION_FAILED, which names neither the column
// nor the Source (#4359).
//
// The expectations below are written from that rule, not from the validator.
const (
	persistedCustomerColumn = "CUSTOMER_ID"
	persistedNameColumn     = "NAME"
)

// persistedContractQueryWorld is the consistent world above, with the
// persistence mapping that creates the two columns the Query returns.
func persistedContractQueryWorld() ir.World {
	world := contractQuerySQLValidationWorld()
	world.Persistence = []persistence.Mapping{{
		ID: "master_data.customer", Database: "master_data", SemanticData: "customer.customer",
		Table: "public.customer",
		Columns: []persistence.ColumnMapping{
			{Attribute: "customer.customer.customer_id", Column: persistedCustomerColumn,
				Storage: persistence.StorageInt64, Nullability: persistence.Required},
			{Attribute: "customer.customer.name", Column: persistedNameColumn,
				Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
		},
	}}
	return world
}

func TestARealizationColumnTheSchemaDoesNotCreateIsRefused(t *testing.T) {
	cases := []struct {
		name      string
		attribute core.CanonicalID
		read      string
		refused   bool
	}{
		{"the read names the stored columns", "", "", false},
		{"the read names a column nothing stores", "customer.customer.name", "NAME_TEXT", true},
		{"the read names a column the schema stores elsewhere", "customer.customer.name", "customer_id", true},
	}
	for _, c := range cases {
		world := persistedContractQueryWorld()
		if c.attribute != "" {
			for i, mapping := range world.ContractQuerySQLRealizations[0].ResultColumns {
				if mapping.Attribute == c.attribute {
					world.ContractQuerySQLRealizations[0].ResultColumns[i].Column = c.read
				}
			}
		}
		diagnostics := ValidateContractQuerySQLRealizations(world)
		count := 0
		for _, d := range diagnostics {
			if d.Code == "CONTRACT_QUERY_SQL_RESULT_COLUMN_NOT_PERSISTED" {
				count++
			}
		}
		want := 0
		if c.refused {
			want = 1
		}
		if count != want {
			t.Errorf("%s: reported %d times, want %d; all: %#v", c.name, count, want, diagnostics)
		}
	}
}

// A Data the database stores nowhere is the persistence validator's subject, so
// this check stays silent about it.
func TestARealizationForADataWithNoPersistenceMappingIsNotJudgedHere(t *testing.T) {
	world := contractQuerySQLValidationWorld()
	if hasCode(ValidateContractQuerySQLRealizations(world), "CONTRACT_QUERY_SQL_RESULT_COLUMN_NOT_PERSISTED") {
		t.Fatal("a Data with no persistence mapping was judged as a missing column")
	}
}

func TestTheRealizationColumnMessageSaysWhatToWriteInstead(t *testing.T) {
	world := persistedContractQueryWorld()
	world.ContractQuerySQLRealizations[0].ResultColumns[1].Column = "NAME_TEXT"
	message := ""
	for _, d := range ValidateContractQuerySQLRealizations(world) {
		if d.Code == "CONTRACT_QUERY_SQL_RESULT_COLUMN_NOT_PERSISTED" {
			message = d.Message
		}
	}
	if message == "" {
		t.Fatal("the diagnostic was not reported")
	}
	for _, part := range []string{"find_by_id", "NAME_TEXT", "customer.customer.name", "customer.customer", persistedNameColumn} {
		if !strings.Contains(message, part) {
			t.Errorf("the message does not name %q: %s", part, message)
		}
	}
}

func TestValidateContractQuerySQLRealizationsAcceptsExplicitConsistentRealization(t *testing.T) {
	diagnostics := ValidateContractQuerySQLRealizations(contractQuerySQLValidationWorld())
	if len(diagnostics) != 0 {
		t.Fatalf("整合したSQL realizationに診断が出ています: %#v", diagnostics)
	}
}

func TestValidateContractQuerySQLRealizationsRejectsUnknownTargetQuery(t *testing.T) {
	world := contractQuerySQLValidationWorld()
	world.ContractQuerySQLRealizations[0].Target.Query = "find_by_name"

	diagnostics := ValidateContractQuerySQLRealizations(world)
	if !hasCode(diagnostics, "UNKNOWN_CONTRACT_QUERY_SQL_REALIZATION_QUERY") {
		t.Fatalf("存在しないContract Query targetを拒否していません: %#v", diagnostics)
	}
}

func TestValidateContractQuerySQLRealizationsRejectsInputMappingGap(t *testing.T) {
	world := contractQuerySQLValidationWorld()
	world.ContractQuerySQLRealizations[0].Inputs = nil

	diagnostics := ValidateContractQuerySQLRealizations(world)
	if !hasCode(diagnostics, "INVALID_CONTRACT_QUERY_SQL_REALIZATION") {
		t.Fatalf("Query input→物理parameter mapping欠如を拒否していません: %#v", diagnostics)
	}
}

func TestValidateContractQuerySQLRealizationsRejectsAttributeOutsideResultData(t *testing.T) {
	world := contractQuerySQLValidationWorld()
	world.ContractQuerySQLRealizations[0].ResultColumns[1].Attribute = "sales.order.order_id"

	diagnostics := ValidateContractQuerySQLRealizations(world)
	if !hasCode(diagnostics, "CONTRACT_QUERY_SQL_RESULT_ATTRIBUTE_OUTSIDE_RESULT_DATA") {
		t.Fatalf("Query result Data外のSemantic attributeへのmappingを拒否していません: %#v", diagnostics)
	}
}

func TestValidateContractQuerySQLRealizationsRejectsDuplicateIdentity(t *testing.T) {
	world := contractQuerySQLValidationWorld()
	world.ContractQuerySQLRealizations = append(world.ContractQuerySQLRealizations, world.ContractQuerySQLRealizations[0])

	diagnostics := ValidateContractQuerySQLRealizations(world)
	if !hasCode(diagnostics, "DUPLICATE_CONTRACT_QUERY_SQL_REALIZATION") {
		t.Fatalf("同一target + providerのSQL realization重複を拒否していません: %#v", diagnostics)
	}
}

func hasCode(diagnostics []Diagnostic, code string) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code {
			return true
		}
	}
	return false
}
