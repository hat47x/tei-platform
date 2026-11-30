package validation

import (
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/subject"
)

// ValidateContractQuerySQLRealizationsは、Database-owned Contract QueryのSQL realizationについて、
// target Database / Contract / Query、signature、result Semantic Dataとの参照整合性を確認する。
//
// 物理SQL本文を解析してparameterや列の意味を推測せず、authoringで明示されたmappingだけを検査する。
func ValidateContractQuerySQLRealizations(w ir.World) []Diagnostic {
	dataByID := map[core.CanonicalID]semantic.Data{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			dataByID[data.ID] = data
		}
	}
	// persistedColumns is what the Desired Schema creates, keyed by database and
	// semantic data: the attributes a persistence mapping stores, and the raw
	// column each of them is stored in.
	persistedColumns := map[core.CanonicalID]map[core.CanonicalID]string{}
	for _, mapping := range w.Persistence {
		byAttribute := make(map[core.CanonicalID]string, len(mapping.Columns))
		for _, column := range mapping.Columns {
			byAttribute[column.Attribute] = column.Column
		}
		persistedColumns[mapping.ID] = byAttribute
	}

	seen := map[string]struct{}{}
	var out []Diagnostic
	for _, realizationDef := range w.ContractQuerySQLRealizations {
		identity := realizationDef.Identity()
		realizationSubject := subject.Subject{Kind: "contract-query-sql-realization", ID: identity}
		if _, duplicate := seen[identity]; duplicate {
			out = append(out, errFor(
				realizationSubject,
				"DUPLICATE_CONTRACT_QUERY_SQL_REALIZATION",
				"Contract Query SQL realization %s is defined more than once",
				identity,
			))
			continue
		}
		seen[identity] = struct{}{}

		db, ok, ambiguous := databaseForContractQueryRealization(w, realizationDef.Target.Database)
		if ambiguous {
			out = append(out, errFor(
				realizationSubject,
				"AMBIGUOUS_CONTRACT_QUERY_SQL_REALIZATION_DATABASE",
				"Contract Query SQL realization %s refers to Database %s, which is defined more than once",
				identity,
				realizationDef.Target.Database,
			))
			continue
		}
		if !ok {
			out = append(out, errFor(
				realizationSubject,
				"UNKNOWN_CONTRACT_QUERY_SQL_REALIZATION_DATABASE",
				"Contract Query SQL realization %s refers to Database %s, which does not exist",
				identity,
				realizationDef.Target.Database,
			))
			continue
		}

		contract, ok, ambiguous := contractForSQLRealization(db, realizationDef.Target.Contract)
		if ambiguous {
			out = append(out, errFor(
				realizationSubject,
				"AMBIGUOUS_CONTRACT_QUERY_SQL_REALIZATION_CONTRACT",
				"Contract Query SQL realization %s refers to Contract %s, which is defined more than once in Database %s",
				identity,
				realizationDef.Target.Contract,
				db.ID,
			))
			continue
		}
		if !ok {
			out = append(out, errFor(
				realizationSubject,
				"UNKNOWN_CONTRACT_QUERY_SQL_REALIZATION_CONTRACT",
				"Contract Query SQL realization %s refers to Contract %s, which does not exist in Database %s",
				identity,
				db.ID,
				realizationDef.Target.Contract,
			))
			continue
		}

		queryContract, ok, ambiguous := queryForSQLRealization(contract, realizationDef.Target.Query)
		if ambiguous {
			out = append(out, errFor(
				realizationSubject,
				"AMBIGUOUS_CONTRACT_QUERY_SQL_REALIZATION_QUERY",
				"Contract Query SQL realization %s refers to Query %s, which is defined more than once in Contract %s",
				identity,
				realizationDef.Target.Query,
				contract.ID,
			))
			continue
		}
		if !ok {
			out = append(out, errFor(
				realizationSubject,
				"UNKNOWN_CONTRACT_QUERY_SQL_REALIZATION_QUERY",
				"Contract Query SQL realization %s refers to Query %s, which does not exist in Contract %s",
				identity,
				contract.ID,
				realizationDef.Target.Query,
			))
			continue
		}

		if err := realizationDef.ValidateContract(queryContract); err != nil {
			out = append(out, errFor(
				realizationSubject,
				"INVALID_CONTRACT_QUERY_SQL_REALIZATION",
				"Contract Query SQL realization %s does not agree with the Query signature: %v",
				identity,
				err,
			))
			continue
		}

		resultData, exists := dataByID[queryContract.Result]
		if !exists {
			// result Data自体の欠如はDatabase Contract Query signature Validationへ委ね、
			// ここでは派生した二次診断を増やさない。
			continue
		}
		attributes := map[core.CanonicalID]struct{}{}
		for _, attribute := range resultData.Attributes {
			attributes[attribute.ID] = struct{}{}
		}
		for _, mapping := range realizationDef.ResultColumns {
			if _, exists := attributes[mapping.Attribute]; exists {
				continue
			}
			out = append(out, errFor(
				realizationSubject,
				"CONTRACT_QUERY_SQL_RESULT_ATTRIBUTE_OUTSIDE_RESULT_DATA",
				"Contract Query SQL realization %s maps raw column %q to Semantic attribute %s, which is not part of Query result Data %s",
				identity,
				mapping.Column,
				queryContract.Result,
				mapping.Attribute,
			))
		}
		// A raw column the realization returns that is not the column the Desired
		// Schema creates under that attribute is a contradiction: the read names
		// a column the schema does not create, and it cannot succeed. Measured
		// before this check, such a Workspace validated and the read then failed
		// with VIEW_EXECUTION_FAILED, which names neither the column nor the
		// Source (#4359). A column the persistence mapping stores nowhere is
		// only a warning: the Query's projection may name a column the Data does
		// not persist, and the attribute then arrives as not read, which a
		// Workspace is allowed to do -- the real-DB fixtures of the typed
		// absence mapping rely on exactly that.
		persistedFor := persistedColumnsFor(w, db.ID, queryContract.Result)
		if persistedFor == nil {
			continue
		}
		for _, mapping := range realizationDef.ResultColumns {
			column, stored := persistedFor[mapping.Attribute]
			if !stored {
				// A warning, not an error: the columns a Query returns are the
				// Query's own projection, and a Data whose persistence mapping
				// omits a column it otherwise stores is a Workspace the product
				// still reads (the attribute arrives not-fetched). The refusal
				// below is for the case the schema contradicts the read: a
				// column the persistence mapping stores under another name.
				out = append(out, warnd(
					"CONTRACT_QUERY_SQL_RESULT_COLUMN_NOT_PERSISTED",
					"Contract Query SQL realization %s returns raw column %q as Semantic attribute %s, which the persistence mapping of %s does not store; the attribute arrives as not read",
					identity,
					mapping.Column,
					mapping.Attribute,
					queryContract.Result,
				))
				continue
			}
			if column != mapping.Column {
				out = append(out, errFor(
					realizationSubject,
					"CONTRACT_QUERY_SQL_RESULT_COLUMN_NOT_PERSISTED",
					"Contract Query SQL realization %s returns raw column %q as Semantic attribute %s, which the persistence mapping of %s stores in column %q; the read names a column the Desired Schema does not create",
					identity,
					mapping.Column,
					mapping.Attribute,
					queryContract.Result,
					column,
				))
			}
		}
	}
	return out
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
