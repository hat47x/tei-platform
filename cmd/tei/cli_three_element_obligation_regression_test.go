package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// The obligation-regression subcommand answers what an obligation list cannot:
// which checks a model change added, removed, or changed the status of. These
// expectations are written from the meaning of a regression comparison, not read
// back from the command.

type obligationRegressionEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	OKScope       string `json:"okScope"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		SchemaVersion   string                               `json:"schemaVersion"`
		BeforeID        string                               `json:"beforeId"`
		AfterID         string                               `json:"afterId"`
		Changes         []threeelement.ObligationChange      `json:"changes"`
		Summary         threeelement.ObligationChangeSummary `json:"summary"`
		Described       []string                             `json:"described"`
		EmptyMeans      string                               `json:"emptyMeans"`
		NotCovered      []string                             `json:"notCovered"`
		AuthorityLimits []string                             `json:"authorityLimits"`
	} `json:"result"`
}

func runObligationRegression(t *testing.T, args ...string) (obligationRegressionEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runThreeElementCommand(append([]string{"obligation-regression"}, args...), &out)
	if err != nil {
		t.Fatalf("obligation-regression %v: %v", args, err)
	}
	var envelope obligationRegressionEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("obligation-regression %v produced invalid JSON: %v\n%s", args, err, out.String())
	}
	return envelope, code
}

// Comparing the shipped self-model with itself yields no change, and the answer
// says what an empty list does not establish.
func TestObligationRegressionOfAModelWithItselfIsEmpty(t *testing.T) {
	envelope, code := runObligationRegression(t, "-before", selfModelPath, "-after", selfModelPath)
	if code != 0 || !envelope.OK {
		t.Fatalf("exited %d: %+v", code, envelope)
	}
	if envelope.OKScope != threeelement.OKScopeComparisonProducedOnly {
		t.Fatalf("okScope = %q, want %q", envelope.OKScope, threeelement.OKScopeComparisonProducedOnly)
	}
	if envelope.SchemaVersion != "tei.cli.three-element.obligation-regression/v0" {
		t.Fatalf("envelope schemaVersion = %q", envelope.SchemaVersion)
	}
	if len(envelope.Result.Changes) != 0 {
		t.Fatalf("a model compared with itself reported %d change(s)", len(envelope.Result.Changes))
	}
	if !strings.Contains(envelope.Result.EmptyMeans, "does not prove") {
		t.Fatalf("emptyMeans does not say an empty list is not proof: %q", envelope.Result.EmptyMeans)
	}
	// The models are named, so a reviewer knows which pair was compared.
	if envelope.Result.BeforeID == "" || envelope.Result.AfterID == "" {
		t.Fatalf("the answer does not name both models: %+v", envelope.Result)
	}
}

// The order-system model and the fixed fixture state different obligations, so a
// comparison between them reports changes and describes each one in a line.
func TestObligationRegressionBetweenTwoShippedModels(t *testing.T) {
	before := "../../testdata/three-element/order-system/model.json"
	after := "../../testdata/three-element/obligation-fixture/model.json"
	envelope, code := runObligationRegression(t, "-before", before, "-after", after)
	if code != 0 || !envelope.OK {
		t.Fatalf("exited %d: %+v", code, envelope)
	}
	if envelope.Result.Summary.Total != len(envelope.Result.Changes) {
		t.Fatalf("summary total %d, list %d",
			envelope.Result.Summary.Total, len(envelope.Result.Changes))
	}
	if len(envelope.Result.Changes) == 0 {
		t.Fatalf("two models with different declarations reported no change")
	}
	// Every change is described, one line each, so a caller printing the answer
	// does not have to build a sentence from the fields.
	if len(envelope.Result.Described) != len(envelope.Result.Changes) {
		t.Fatalf("described %d change(s), list has %d",
			len(envelope.Result.Described), len(envelope.Result.Changes))
	}
	for i, line := range envelope.Result.Described {
		if strings.TrimSpace(line) == "" {
			t.Fatalf("described[%d] is empty", i)
		}
		// The line starts with the sign that says which direction the change went.
		switch envelope.Result.Changes[i].Kind {
		case threeelement.ObligationChangeAdded:
			if !strings.HasPrefix(line, "+") {
				t.Errorf("described[%d] = %q, want it to start with +", i, line)
			}
		case threeelement.ObligationChangeRemoved:
			if !strings.HasPrefix(line, "-") {
				t.Errorf("described[%d] = %q, want it to start with -", i, line)
			}
		case threeelement.ObligationChangeStatus:
			if !strings.HasPrefix(line, "~") {
				t.Errorf("described[%d] = %q, want it to start with ~", i, line)
			}
		}
	}
	// The limits travel with the answer.
	if len(envelope.Result.NotCovered) != 4 {
		t.Fatalf("notCovered = %v, want the 4 limits", envelope.Result.NotCovered)
	}
	if len(envelope.Result.AuthorityLimits) == 0 {
		t.Fatalf("the answer states no authority limit")
	}
}

// A missing required flag is refused before any file is read.
func TestObligationRegressionRefusesMissingFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no flags", nil},
		{"only before", []string{"-before", selfModelPath}},
		{"only after", []string{"-after", selfModelPath}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			envelope, code := runObligationRegression(t, tc.args...)
			if code != 2 {
				t.Fatalf("exited %d, want 2", code)
			}
			if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
				t.Fatalf("error = %+v, want INVALID_ARGUMENT", envelope.Error)
			}
			for _, flag := range []string{"-before", "-after"} {
				if !strings.Contains(envelope.Error.Message, flag) {
					t.Errorf("the refusal does not name %s: %q", flag, envelope.Error.Message)
				}
			}
		})
	}
}

// A model that does not load keeps the shared MODEL_LOAD_FAILED code.
func TestObligationRegressionReportsAModelThatDoesNotLoad(t *testing.T) {
	envelope, code := runObligationRegression(t,
		"-before", "../../testdata/three-element/no-such-model.json", "-after", selfModelPath)
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "MODEL_LOAD_FAILED" {
		t.Fatalf("error = %+v, want MODEL_LOAD_FAILED", envelope.Error)
	}
}

// The command is advertised with the flags it requires and the version it writes.
func TestObligationRegressionIsAdvertised(t *testing.T) {
	var record *cliSubcommandRecord
	for i := range threeElementSubcommands {
		if threeElementSubcommands[i].Name == "obligation-regression" {
			record = &threeElementSubcommands[i]
		}
	}
	if record == nil {
		t.Fatalf("the discovery table has no obligation-regression subcommand")
	}
	if len(record.RequiredFlags) != 2 || record.RequiredFlags[0] != "before" || record.RequiredFlags[1] != "after" {
		t.Fatalf("advertised required flags = %v, want [before after]", record.RequiredFlags)
	}
	if record.Output != "tei.cli.three-element.obligation-regression/v0" {
		t.Fatalf("advertised output = %q", record.Output)
	}
}
