package threeelement

import "sort"

// Diagnosis progress: did the edit fix what it meant to fix?
//
// DiagnoseModel answers "what is wrong with this model". After a developer edits,
// nothing answered "which findings did that edit remove, which did it leave, and
// which did it introduce". That question is the debug loop's missing half: without
// it a developer has two reports and no statement of what changed between them.
//
// What it must not be read as: that a smaller finding count is a better model. An
// edit can remove one finding and introduce a worse one; the report names the
// three sets separately and does not rank them.

// DiagnosisProgressKind is the closed vocabulary of how one finding relates to the
// earlier report.
const (
	// DiagnosisProgressFixed: the earlier model had this finding and the later one
	// does not.
	DiagnosisProgressFixed = "fixed"
	// DiagnosisProgressRemaining: both models have it. The edit did not address it.
	DiagnosisProgressRemaining = "remaining"
	// DiagnosisProgressIntroduced: the later model has it and the earlier one did
	// not. The edit or its surroundings created it.
	DiagnosisProgressIntroduced = "introduced"
)

var diagnosisProgressKindList = []string{
	DiagnosisProgressFixed, DiagnosisProgressRemaining, DiagnosisProgressIntroduced,
}

// DiagnosisProgressKinds returns the closed set of progress kinds.
func DiagnosisProgressKinds() []string {
	return append([]string(nil), diagnosisProgressKindList...)
}

// DiagnosisProgress is one finding's relation to the earlier report.
type DiagnosisProgress struct {
	Kind     string `json:"kind"` // one of DiagnosisProgressKinds()
	Code     string `json:"code"`
	Severity string `json:"severity"`
	// Subjects is the finding's subjects, in the form the report that has it
	// carries. An introduced finding takes the later model's subjects; a fixed one
	// takes the earlier model's.
	Subjects []DiagnosisSubject `json:"subjects"`
	// NextAction is the later model's next action for remaining and introduced
	// findings. A fixed finding states the earlier action, so a reader can see what
	// was done.
	NextAction string `json:"nextAction,omitempty"`
}

// DiagnosisComparison is the read-only comparison of two diagnosis reports.
type DiagnosisComparison struct {
	SchemaVersion string              `json:"schemaVersion"`
	BeforeModelID string              `json:"beforeModelId"`
	AfterModelID  string              `json:"afterModelId"`
	Progress      []DiagnosisProgress `json:"progress"`
	// Counts are derived from Progress, so a caller can tell an empty comparison
	// from one it failed to read.
	Fixed      int `json:"fixed"`
	Remaining  int `json:"remaining"`
	Introduced int `json:"introduced"`
	// BeforeOK and AfterOK let a reader see whether the edit reached a structurally
	// sound model without recounting.
	BeforeOK bool `json:"beforeOk"`
	AfterOK  bool `json:"afterOk"`
	// EmptyMeans is present only when Progress is empty.
	EmptyMeans      string   `json:"emptyMeans,omitempty"`
	NotCovered      []string `json:"notCovered"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// Diagnosis comparison schema version.
const diagnosisComparisonSchemaVersion = "tei.three-element.diagnosis-progress/v0"

// What comparing diagnostics does not judge. They are values, not prose.
const (
	// DiagnosisProgressNotCoveredBetterModel: fewer findings is not a better model.
	DiagnosisProgressNotCoveredBetterModel = "model-quality"
	// DiagnosisProgressNotCoveredIntent: the comparison cannot know what the edit
	// was meant to achieve.
	DiagnosisProgressNotCoveredIntent = "the-developers-intent"
	// DiagnosisProgressNotCoveredSourceEdit: the comparison reads two model
	// documents, not what was actually changed between them.
	DiagnosisProgressNotCoveredSourceEdit = "the-edit-itself"
	// DiagnosisProgressNotCoveredRuntime: no database or provider is read.
	DiagnosisProgressNotCoveredRuntime = "runtime-state"
)

// DiagnosisProgressNotCoveredValues returns the closed list of what comparing does
// not judge.
func DiagnosisProgressNotCoveredValues() []string {
	return []string{
		DiagnosisProgressNotCoveredBetterModel,
		DiagnosisProgressNotCoveredIntent,
		DiagnosisProgressNotCoveredSourceEdit,
		DiagnosisProgressNotCoveredRuntime,
	}
}

// diagnosisIdentity decides whether two findings are the same finding. The message
// text is excluded: it is prose, and a reworded message is not a different finding.
// The code and the resolved subjects are what a developer acts on.
func diagnosisIdentity(diagnosis Diagnosis) string {
	identity := diagnosis.Code + "\x00"
	for _, subject := range diagnosis.Subjects {
		identity += subject.Kind + ":" + subject.ID + "\x00"
	}
	return identity
}

// CompareDiagnoses reports how the finding list changed between two models.
//
// A finding that is textually identical on both sides is "remaining": the developer
// did not address it. A finding present only before is "fixed"; only after is
// "introduced". The three are separate because they lead to different actions.
func CompareDiagnoses(before, after ThreeElementModel) DiagnosisComparison {
	beforeReport := DiagnoseModel(before)
	afterReport := DiagnoseModel(after)

	out := DiagnosisComparison{
		SchemaVersion: diagnosisComparisonSchemaVersion,
		BeforeModelID: before.ModelID,
		AfterModelID:  after.ModelID,
		Progress:      []DiagnosisProgress{},
		BeforeOK:      beforeReport.OK,
		AfterOK:       afterReport.OK,
		NotCovered:    DiagnosisProgressNotCoveredValues(),
		AuthorityLimits: []string{
			"fewer-findings-is-not-a-better-model",
			"the-comparison-cannot-know-what-the-edit-was-meant-to-achieve",
			"the-comparison-reads-two-documents-not-what-was-changed-between-them",
			"message-text-is-excluded-so-rewording-is-not-a-fix",
		},
	}

	beforeByIdentity := map[string]Diagnosis{}
	for _, diagnosis := range beforeReport.Diagnoses {
		beforeByIdentity[diagnosisIdentity(diagnosis)] = diagnosis
	}
	afterByIdentity := map[string]Diagnosis{}
	for _, diagnosis := range afterReport.Diagnoses {
		afterByIdentity[diagnosisIdentity(diagnosis)] = diagnosis
	}

	// Fixed first: a reader wants to see what the edit achieved before what it
	// left behind.
	for identity, diagnosis := range beforeByIdentity {
		if _, ok := afterByIdentity[identity]; ok {
			continue
		}
		out.Progress = append(out.Progress, DiagnosisProgress{
			Kind: DiagnosisProgressFixed, Code: diagnosis.Code, Severity: diagnosis.Severity,
			Subjects: diagnosis.Subjects, NextAction: diagnosis.NextAction,
		})
	}
	for identity, diagnosis := range afterByIdentity {
		// A finding is introduced only when the earlier report did NOT have it.
		if _, ok := beforeByIdentity[identity]; !ok {
			out.Progress = append(out.Progress, DiagnosisProgress{
				Kind: DiagnosisProgressIntroduced, Code: diagnosis.Code, Severity: diagnosis.Severity,
				Subjects: diagnosis.Subjects, NextAction: diagnosis.NextAction,
			})
		}
	}
	for identity, afterDiagnosis := range afterByIdentity {
		beforeDiagnosis, ok := beforeByIdentity[identity]
		if !ok {
			continue
		}
		progress := DiagnosisProgress{
			Kind: DiagnosisProgressRemaining, Code: afterDiagnosis.Code, Severity: afterDiagnosis.Severity,
			Subjects: afterDiagnosis.Subjects, NextAction: afterDiagnosis.NextAction,
		}
		// A finding whose severity changed is still remaining; the change is stated
		// rather than hidden, because severity decides whether it blocks.
		if beforeDiagnosis.Severity != afterDiagnosis.Severity {
			progress.NextAction = "the severity changed from " + beforeDiagnosis.Severity +
				" to " + afterDiagnosis.Severity + "; " + afterDiagnosis.NextAction
		}
		out.Progress = append(out.Progress, progress)
	}

	sort.SliceStable(out.Progress, func(i, j int) bool {
		a, b := out.Progress[i], out.Progress[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return subjectKey(a.Subjects) < subjectKey(b.Subjects)
	})

	for _, progress := range out.Progress {
		switch progress.Kind {
		case DiagnosisProgressFixed:
			out.Fixed++
		case DiagnosisProgressRemaining:
			out.Remaining++
		case DiagnosisProgressIntroduced:
			out.Introduced++
		}
	}
	if len(out.Progress) == 0 {
		out.EmptyMeans = "both models have the same findings; this does not mean either one is correct"
	}
	return out
}
