package planningcpm

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// ExpectedTask names the fields of one task's schedule that the hand-written
// expectation fixes. A nil field is not compared; a present field must match.
type ExpectedTask struct {
	ID             string `json:"id"`
	EarliestStart  *int   `json:"earliestStart,omitempty"`
	EarliestFinish *int   `json:"earliestFinish,omitempty"`
	LatestStart    *int   `json:"latestStart,omitempty"`
	LatestFinish   *int   `json:"latestFinish,omitempty"`
	Slack          *int   `json:"slack,omitempty"`
	Critical       *bool  `json:"critical,omitempty"`
}

// ExpectedResource is the hand-computed answer of one resource scenario. The
// order is part of the stated rule, so it is part of the expectation. When
// Completion is nil the scenario's completion is not fixed; a scenario that
// reports no completion then still matches.
type ExpectedResource struct {
	Name       string   `json:"name"`
	Order      []string `json:"order"`
	Completion *int     `json:"completion,omitempty"`
}

// ExpectedDiagnostic is one rejection the expectation wants to see, paired
// one-to-one with a reported diagnostic of the same code. CycleMembers names
// the exact member set the report's structured field must carry: an extra or
// missing member is a mismatch, so an upstream task outside the loop cannot
// sneak into the diagnosis.
type ExpectedDiagnostic struct {
	Code         string   `json:"code"`
	CycleMembers []string `json:"cycleMembers,omitempty"`
}

// Expected is the independent expectation for one input file. It is written
// from the hand computation in the design document, never from this package's
// output. CompletionAbsent states that the report must carry no completion at
// all — a rejection whose completion field is present (including a zero) is a
// mismatch, because a missing schedule is not a zero.
type Expected struct {
	SchemaVersion    string               `json:"schemaVersion"`
	Verdict          string               `json:"verdict"`
	Completion       *int                 `json:"completion,omitempty"`
	CompletionAbsent bool                 `json:"completionAbsent,omitempty"`
	TaskCount        *int                 `json:"taskCount,omitempty"`
	CriticalTasks    []string             `json:"criticalTasks,omitempty"`
	Tasks            []ExpectedTask       `json:"tasks,omitempty"`
	Resources        []ExpectedResource   `json:"resources,omitempty"`
	Diagnostics      []ExpectedDiagnostic `json:"diagnostics,omitempty"`
}

// Mismatch is one field the report and the expectation disagree on.
type Mismatch struct {
	Field    string `json:"field"`
	Expected string `json:"expected"`
	Observed string `json:"observed"`
}

// Comparison is the outcome of matching one report against one expectation.
type Comparison struct {
	SchemaVersion string     `json:"schemaVersion"`
	Status        string     `json:"status"`
	Matched       int        `json:"matched"`
	Total         int        `json:"total"`
	Mismatches    []Mismatch `json:"mismatches,omitempty"`
}

// LoadExpected reads a hand-written expectation file.
func LoadExpected(path string) (Expected, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Expected{}, err
	}
	return LoadExpectedRaw(raw)
}

// LoadExpectedRaw parses the expectation bytes and rejects the form a reader
// cannot honor, before any report is compared.
func LoadExpectedRaw(raw []byte) (Expected, error) {
	var expected Expected
	if err := json.Unmarshal(raw, &expected); err != nil {
		return Expected{}, fmt.Errorf("planningcpm: parse expected: %w", err)
	}
	if expected.SchemaVersion != ExpectedSchema {
		return Expected{}, fmt.Errorf("planningcpm: unsupported expected schema %q; want %q", expected.SchemaVersion, ExpectedSchema)
	}
	if expected.CompletionAbsent && expected.Completion != nil {
		return Expected{}, fmt.Errorf("planningcpm: the expectation fixes a completion and requires it absent at the same time")
	}
	return expected, nil
}

// Compare matches a report against the hand-written expectation. Every present
// expectation field must match; the expectation is the buyer. Identifier lists
// are compared element-wise, so a report that joins two members into one entry
// cannot pass by accident.
func Compare(report Report, expected Expected) Comparison {
	comparison := Comparison{SchemaVersion: ReportSchema, Total: 1}
	var mismatches []Mismatch
	if expected.CompletionAbsent && expected.Completion != nil {
		// The expectation contradicts itself: it cannot both fix a value and
		// require the field to be absent. No report can satisfy both, so the
		// comparison fails on the expectation itself.
		mismatches = append(mismatches, Mismatch{Field: "expected:completion", Expected: "(absent)", Observed: fmt.Sprint(*expected.Completion)})
	}
	if report.Verdict != expected.Verdict {
		mismatches = append(mismatches, Mismatch{Field: "verdict", Expected: expected.Verdict, Observed: report.Verdict})
	}
	if expected.CompletionAbsent {
		if report.Completion != nil {
			mismatches = append(mismatches, Mismatch{
				Field:    "completion",
				Expected: "(absent)",
				Observed: fmt.Sprint(*report.Completion),
			})
		}
	} else if expected.Completion != nil && (report.Completion == nil || *report.Completion != *expected.Completion) {
		mismatches = append(mismatches, Mismatch{Field: "completion", Expected: fmt.Sprint(*expected.Completion), Observed: formatPointer(report.Completion)})
	}
	if expected.TaskCount != nil && len(report.Tasks) != *expected.TaskCount {
		mismatches = append(mismatches, Mismatch{Field: "taskCount", Expected: fmt.Sprint(*expected.TaskCount), Observed: fmt.Sprint(len(report.Tasks))})
	}
	if expected.CriticalTasks != nil && !equalElements(report.CriticalTasks, expected.CriticalTasks) {
		mismatches = append(mismatches, Mismatch{Field: "criticalTasks", Expected: renderList(expected.CriticalTasks), Observed: renderList(report.CriticalTasks)})
	}
	byID := map[string]*TaskSchedule{}
	for index := range report.Tasks {
		byID[report.Tasks[index].ID] = &report.Tasks[index]
	}
	for _, want := range expected.Tasks {
		row, ok := byID[want.ID]
		if !ok {
			mismatches = append(mismatches, Mismatch{Field: "task:" + want.ID, Expected: "scheduled", Observed: "absent"})
			continue
		}
		for _, pair := range []struct {
			field string
			want  *int
			got   int
		}{
			{"earliestStart", want.EarliestStart, row.EarliestStart},
			{"earliestFinish", want.EarliestFinish, row.EarliestFinish},
			{"latestStart", want.LatestStart, row.LatestStart},
			{"latestFinish", want.LatestFinish, row.LatestFinish},
			{"slack", want.Slack, row.Slack},
		} {
			if pair.want != nil && *pair.want != pair.got {
				mismatches = append(mismatches, Mismatch{
					Field:    "task:" + want.ID + ":" + pair.field,
					Expected: fmt.Sprint(*pair.want),
					Observed: fmt.Sprint(pair.got),
				})
			}
		}
		if want.Critical != nil && *want.Critical != row.Critical {
			mismatches = append(mismatches, Mismatch{
				Field:    "task:" + want.ID + ":critical",
				Expected: fmt.Sprint(*want.Critical),
				Observed: fmt.Sprint(row.Critical),
			})
		}
	}
	if expected.Resources != nil {
		if len(report.Resources) != len(expected.Resources) {
			mismatches = append(mismatches, Mismatch{
				Field:    "resourceCount",
				Expected: fmt.Sprint(len(expected.Resources)),
				Observed: fmt.Sprint(len(report.Resources)),
			})
		}
		byResource := map[string]*ResourceSchedule{}
		for index := range report.Resources {
			byResource[report.Resources[index].Name] = &report.Resources[index]
		}
		for _, want := range expected.Resources {
			row, ok := byResource[want.Name]
			if !ok {
				mismatches = append(mismatches, Mismatch{Field: "resource:" + want.Name, Expected: "reported", Observed: "absent"})
				continue
			}
			if !equalElements(row.Order, want.Order) {
				mismatches = append(mismatches, Mismatch{
					Field:    "resource:" + want.Name + ":order",
					Expected: renderList(want.Order),
					Observed: renderList(row.Order),
				})
			}
			if want.Completion != nil && (row.Completion == nil || *row.Completion != *want.Completion) {
				mismatches = append(mismatches, Mismatch{
					Field:    "resource:" + want.Name + ":completion",
					Expected: fmt.Sprint(*want.Completion),
					Observed: formatPointer(row.Completion),
				})
			}
		}
	}
	if expected.Diagnostics != nil {
		if len(report.Diagnostics) != len(expected.Diagnostics) {
			mismatches = append(mismatches, Mismatch{
				Field:    "diagnosticCount",
				Expected: fmt.Sprint(len(expected.Diagnostics)),
				Observed: fmt.Sprint(len(report.Diagnostics)),
			})
		}
		// One-to-one pairing, order-free within a code: an expectation that
		// fixes the cycle members consumes a report diagnostic with exactly
		// that member set; a member-less expectation then consumes any
		// remaining report of the same code. Pairing by array position alone
		// would fail a valid correspondence and accept an invalid one.
		expectedByCode := map[string][]ExpectedDiagnostic{}
		for index := range expected.Diagnostics {
			expectedByCode[expected.Diagnostics[index].Code] = append(expectedByCode[expected.Diagnostics[index].Code], expected.Diagnostics[index])
		}
		reportedByCode := map[string][]Diagnostic{}
		for _, got := range report.Diagnostics {
			reportedByCode[got.Code] = append(reportedByCode[got.Code], got)
		}
		for code, wants := range expectedByCode {
			gots := append([]Diagnostic(nil), reportedByCode[code]...)
			consumed := make([]bool, len(gots))
			// Expectations that fix the members are matched first.
			for _, want := range wants {
				if want.CycleMembers == nil {
					continue
				}
				matched := false
				for index, got := range gots {
					if consumed[index] || !equalMembers(got.CycleMembers, want.CycleMembers) {
						continue
					}
					consumed[index] = true
					matched = true
					break
				}
				if !matched {
					mismatches = append(mismatches, Mismatch{
						Field:    "diagnostic:" + code + ":cycleMembers",
						Expected: renderList(want.CycleMembers),
						Observed: "no reported diagnostic carries exactly these members",
					})
				}
			}
			for _, want := range wants {
				if want.CycleMembers != nil {
					continue
				}
				matched := false
				for index := range gots {
					if consumed[index] {
						continue
					}
					consumed[index] = true
					matched = true
					break
				}
				if !matched {
					mismatches = append(mismatches, Mismatch{Field: "diagnostic:" + code, Expected: "reported", Observed: "absent"})
				}
			}
			for index, got := range gots {
				if !consumed[index] {
					mismatches = append(mismatches, Mismatch{Field: "diagnostic:" + code, Expected: "not expected", Observed: got.Detail})
				}
			}
		}
		for code, gots := range reportedByCode {
			if _, wanted := expectedByCode[code]; !wanted {
				mismatches = append(mismatches, Mismatch{Field: "diagnostic:" + code, Expected: "not expected", Observed: fmt.Sprint(len(gots))})
			}
		}
	}
	if len(mismatches) == 0 {
		comparison.Status = "ok"
		comparison.Matched = 1
	} else {
		comparison.Status = "mismatch"
		sort.SliceStable(mismatches, func(i, j int) bool {
			if mismatches[i].Field != mismatches[j].Field {
				return mismatches[i].Field < mismatches[j].Field
			}
			return mismatches[i].Expected < mismatches[j].Expected
		})
		comparison.Mismatches = mismatches
	}
	return comparison
}

// equalElements compares identifier lists element-wise. Joining with a
// separator first would let ["A,B"] and ["A","B"] pass, which two different
// reads of one schedule must not.
func equalElements(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range want {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

// equalMembers compares the cycle member sets exactly, order-insensitively.
// A nil expectation side means "any members"; a present side must match exactly,
// so an upstream task outside the loop cannot sneak into the diagnosis.
func equalMembers(got, want []string) bool {
	if want == nil {
		return true
	}
	if len(got) != len(want) {
		return false
	}
	gotSorted := append([]string(nil), got...)
	wantSorted := append([]string(nil), want...)
	sort.Strings(gotSorted)
	sort.Strings(wantSorted)
	for index := range wantSorted {
		if gotSorted[index] != wantSorted[index] {
			return false
		}
	}
	return true
}

func renderList(items []string) string {
	if len(items) == 0 {
		return "(none)"
	}
	out := ""
	for index, item := range items {
		if index > 0 {
			out += ", "
		}
		out += item
	}
	return out
}

func formatPointer(value *int) string {
	if value == nil {
		return "(absent)"
	}
	return fmt.Sprint(*value)
}
