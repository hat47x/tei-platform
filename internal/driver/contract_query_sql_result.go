package driver

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/driver/queryresult"
	"tei/internal/query"
	"tei/internal/realization"
)

// MapContractQuerySQLResultは、SQL realizationが観測したraw resultへ明示result mappingを適用し、
// ContractQueryExecutor境界で扱うSemantic rowへ変換する。
//
// raw列名の類似、SELECT順序、Persistence MappingからSemantic attributeを推測しない。
// runtime値は型変換せず、そのままSemantic attributeへ対応付ける。
func MapContractQuerySQLResult(
	realizationDef realization.ContractQuerySQLRealization,
	raw queryresult.RawResult,
) (ContractQueryResult, error) {
	return MapContractQueryResultColumns(
		"Contract Query SQL realization "+realizationDef.Identity(),
		realizationDef.ResultColumns,
		raw,
	)
}

// MapContractQueryResultColumns applies an explicit raw column → Semantic
// attribute mapping to an observed raw result. Every execution form that
// returns a rowset (native SQL and a callable that returns one) uses this one
// function, so the mapping rules cannot drift between forms.
func MapContractQueryResultColumns(
	subject string,
	columns []query.ResultColumnMapping,
	raw queryresult.RawResult,
) (ContractQueryResult, error) {
	mapped, err := queryresult.MapColumns(subject, columns, raw)
	if err != nil {
		return ContractQueryResult{}, err
	}

	rows := make([]ContractQueryRow, len(mapped.Rows))
	for rowIndex, values := range mapped.Rows {
		if len(values) != len(mapped.Columns) {
			return ContractQueryResult{}, fmt.Errorf(
				"%sのmapped row %dは列数が一致しません: columns=%d values=%d",
				subject,
				rowIndex,
				len(mapped.Columns),
				len(values),
			)
		}
		attributes := make(map[core.CanonicalID]any, len(mapped.Columns))
		for columnIndex, column := range mapped.Columns {
			attributes[column.Attribute] = values[columnIndex]
		}
		rows[rowIndex] = ContractQueryRow{Attributes: attributes}
	}
	return ContractQueryResult{Rows: rows}, nil
}
