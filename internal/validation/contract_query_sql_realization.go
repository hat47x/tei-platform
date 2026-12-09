package validation

import (
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/ir"
)

// sqlRealizationCodes names the diagnostics of the native SQL form.
var sqlRealizationCodes = contractQueryRealizationCodePrefixes{
	SubjectKind:         "contract-query-sql-realization",
	DisplayName:         "Contract Query SQL realization",
	ReferenceCodePrefix: "CONTRACT_QUERY_SQL_REALIZATION",
	ResultCodePrefix:    "CONTRACT_QUERY_SQL",
}

// ValidateContractQuerySQLRealizationsは、Database-owned Contract QueryのSQL realizationについて、
// target Database / Contract / Query、signature、result Semantic Dataとの参照整合性を確認する。
//
// 物理SQL本文を解析してparameterや列の意味を推測せず、authoringで明示されたmappingだけを検査する。
// 参照・signature・resultの規則はcontract_query_realization_common.goの一箇所にあり、
// ストアドプロシージャ・DB関数のrealizationと同じ規則を使う。
func ValidateContractQuerySQLRealizations(w ir.World) []Diagnostic {
	views := make([]contractQueryRealizationView, 0, len(w.ContractQuerySQLRealizations))
	for _, realizationDef := range w.ContractQuerySQLRealizations {
		views = append(views, contractQueryRealizationView{
			Identity:         realizationDef.Identity(),
			Target:           realizationDef.Target,
			ResultColumns:    realizationDef.ResultColumns,
			ValidateContract: realizationDef.ValidateContract,
		})
	}
	return validateContractQueryRealizations(w, sqlRealizationCodes, views)
}

func databaseForContractQueryRealization(w ir.World, id core.CanonicalID) (database.Database, bool, bool) {
	var found database.Database
	count := 0
	for _, db := range w.Databases {
		if db.ID == id {
			found = db
			count++
		}
	}
	return found, count == 1, count > 1
}

func contractForSQLRealization(db database.Database, id core.CanonicalID) (database.Contract, bool, bool) {
	var found database.Contract
	count := 0
	for _, contract := range db.Contracts {
		if contract.ID == id {
			found = contract
			count++
		}
	}
	return found, count == 1, count > 1
}

func queryForSQLRealization(contract database.Contract, name core.LocalName) (database.QueryContract, bool, bool) {
	var found database.QueryContract
	count := 0
	for _, queryContract := range contract.Queries {
		if queryContract.Name == string(name) {
			found = queryContract
			count++
		}
	}
	return found, count == 1, count > 1
}

// persistedColumnsFor reports which raw column the persistence mapping of one
// database and one semantic data stores each attribute in, or nil when the
// database stores that Data nowhere. A Data with no persistence mapping has no
// columns the Desired Schema creates, and that is the persistence validator's
// own subject, so this check stays silent about it.
func persistedColumnsFor(w ir.World, databaseID, dataID core.CanonicalID) map[core.CanonicalID]string {
	for _, mapping := range w.Persistence {
		if mapping.Database != databaseID || mapping.SemanticData != dataID {
			continue
		}
		byAttribute := make(map[core.CanonicalID]string, len(mapping.Columns))
		for _, column := range mapping.Columns {
			byAttribute[column.Attribute] = column.Column
		}
		return byAttribute
	}
	return nil
}
