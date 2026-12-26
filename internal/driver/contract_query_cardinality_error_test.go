package driver

import (
	"errors"
	"testing"

	"tei/internal/database"
)

func TestContractQueryCardinalityViolationIsATypedError(t *testing.T) {
	for _, testCase := range []struct {
		cardinality database.QueryResultCardinality
		rows        int
		violates    bool
	}{
		{database.QueryResultOne, 1, false},
		{database.QueryResultOne, 0, true},
		{database.QueryResultOne, 2, true},
		{database.QueryResultZeroOrOne, 0, false},
		{database.QueryResultZeroOrOne, 1, false},
		{database.QueryResultZeroOrOne, 2, true},
		{database.QueryResultMany, 5, false},
	} {
		err := validateContractQueryResultCardinality(database.QueryContract{Name: "q", ResultCardinality: testCase.cardinality}, testCase.rows)
		var violation ContractQueryCardinalityError
		if testCase.violates != errors.As(err, &violation) || (!testCase.violates && err != nil) {
			t.Fatalf("%s with %d rows: violates=%v err=%v", testCase.cardinality, testCase.rows, testCase.violates, err)
		}
		if testCase.violates && violation.Rows != testCase.rows {
			t.Fatalf("the violation must carry the observed row count: %+v", violation)
		}
	}
}
