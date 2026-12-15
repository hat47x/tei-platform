package externalcall

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// independentExpected is the scenario table read from testdata. It was written
// from the specification rather than derived from the classifier, so a change to
// the classifier that changes an answer fails here instead of quietly redefining
// the expected value.
type independentExpected struct {
	Scenarios []struct {
		Name                   string `json:"name"`
		HTTPStatus             int    `json:"httpStatus"`
		Conformance            string `json:"conformance"`
		ExpectedOutcome        string `json:"expectedOutcome"`
		ExpectedRetryPolicy    string `json:"expectedRetryPolicy"`
		ExpectedExternalEffect string `json:"expectedExternalEffect"`
	} `json:"scenarios"`
}

func TestClassifierMatchesTheIndependentExpectedTable(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "external-api", "independent-expected.json"))
	if err != nil {
		t.Fatalf("read the independent expected table: %v", err)
	}
	var expected independentExpected
	if err := json.Unmarshal(body, &expected); err != nil {
		t.Fatalf("decode the independent expected table: %v", err)
	}
	if len(expected.Scenarios) == 0 {
		t.Fatal("the independent expected table declares no scenario")
	}
	for _, scenario := range expected.Scenarios {
		conformance := Conformance{Status: ConformanceStatus(scenario.Conformance)}
		outcome, retry := classifyResponse(scenario.HTTPStatus, conformance)
		if outcome != scenario.ExpectedOutcome {
			t.Errorf("%s: outcome = %s, independent expected %s", scenario.Name, outcome, scenario.ExpectedOutcome)
		}
		if string(retry.Policy) != scenario.ExpectedRetryPolicy {
			t.Errorf("%s: retry = %s, independent expected %s", scenario.Name, retry.Policy, scenario.ExpectedRetryPolicy)
		}
		if scenario.ExpectedExternalEffect != "unknown" {
			t.Errorf("%s: the independent table expects a business-effect claim (%s); a response cannot establish it", scenario.Name, scenario.ExpectedExternalEffect)
		}
	}
}
