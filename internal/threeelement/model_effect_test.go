package threeelement

import "testing"

// #6212: ThreeElementModel.Effect was declared, defaulted to read-only, and read
// by nobody. A model saying effect: "write-allowed" came back ok=true with no
// sign that the declaration was ignored. These expectations are written from
// the vocabulary, not from the diagnostic code.

// A model that declares an effect outside the vocabulary is told so, while the
// report keeps saying ok: it is a declaration nothing acts on, not a structural
// break.
func TestValidateReportsAModelEffectNothingCanActOn(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.Effect = "write-allowed"

	diagnostics := model.Validate()
	found := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Code != "UNKNOWN_MODEL_EFFECT" {
			continue
		}
		found = true
		if diagnostic.Severity != "warning" {
			t.Fatalf("severity = %q, want warning", diagnostic.Severity)
		}
	}
	if !found {
		t.Fatalf("an effect outside the vocabulary was accepted silently: %+v", diagnostics)
	}
	if report := ValidateModel(model); !report.OK {
		t.Fatalf("a declaration nothing acts on is not a structural error: %+v", report.Diagnostics)
	}
}

// read-only is the one effect this package can state, and it produces no
// finding.
func TestValidateAcceptsTheReadOnlyEffect(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	if model.Effect != EffectReadOnly {
		t.Fatalf("NewThreeElementModel effect = %q", model.Effect)
	}
	for _, diagnostic := range model.Validate() {
		if diagnostic.Code == "UNKNOWN_MODEL_EFFECT" {
			t.Fatalf("read-only was reported as unknown: %+v", diagnostic)
		}
	}
}

// An empty effect means the declaration is absent, which is the state a model
// built by hand starts from. It is not a claim outside the vocabulary, so it is
// not reported the same way.
func TestValidateDoesNotReportAnAbsentEffect(t *testing.T) {
	model := ThreeElementModel{ModelID: "probe", Name: "Probe"}
	for _, diagnostic := range model.Validate() {
		if diagnostic.Code == "UNKNOWN_MODEL_EFFECT" {
			t.Fatalf("an absent effect was reported as unknown: %+v", diagnostic)
		}
	}
}

// The effect travels through the admission rules like any declared field, so a
// document saying read-only is admitted and one saying write-allowed reaches
// validation rather than being refused at decode.
func TestDecodeAdmitsBothEffectsAndValidationJudgesThem(t *testing.T) {
	document := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "write-allowed",
  "modelId": "effect",
  "name": "Effect"
}`
	model, err := DecodeModel([]byte(document))
	if err != nil {
		t.Fatalf("a model declaring an effect was refused at decode: %v", err)
	}
	if model.Effect != "write-allowed" {
		t.Fatalf("effect did not survive decoding: %q", model.Effect)
	}
	report := ValidateModel(model)
	if report.WarningCount == 0 {
		t.Fatalf("the declaration produced no finding: %+v", report)
	}
}

// The vocabulary is published as a package value, so a caller can tell which
// effects a model may state without parsing a message.
func TestModelEffectVocabularyIsTheDeclaredSet(t *testing.T) {
	if len(modelEffectList) != 1 || modelEffectList[0] != EffectReadOnly {
		t.Fatalf("modelEffectList = %v", modelEffectList)
	}
	if _, ok := modelEffects[EffectReadOnly]; !ok {
		t.Fatalf("read-only is not in the effect set")
	}
}
