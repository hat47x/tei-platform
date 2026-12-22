package jobflow

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
)

// ResumePlanSchemaVersion is the preview report's envelope version.
const ResumePlanSchemaVersion = "tei.reference.job-workflow.resume-plan/v0"

// ResumePlanReport answers "what would -resume do now?" without running,
// writing a journal record, or taking a lock. It is the same decision the runner
// makes; a preview that says run and an execution that refuses would be a defect.
type ResumePlanReport struct {
	SchemaVersion string   `json:"schemaVersion"`
	Mode          string   `json:"mode"`
	OK            bool     `json:"ok"`
	Verdict       string   `json:"verdict"`
	RunKey        string   `json:"runKey"`
	SpecID        string   `json:"specId"`
	SpecRevision  string   `json:"specRevision"`
	SpecDigest    string   `json:"specDigest"`
	PriorAttempt  int      `json:"priorAttempt,omitempty"`
	NextAttempt   int      `json:"nextAttempt"`
	PriorVerdict  string   `json:"priorVerdict,omitempty"`
	Carried       []string `json:"carried,omitempty"`
	Restart       []string `json:"restart,omitempty"`
	Pending       []string `json:"pendingResolutions,omitempty"`
	// PendingDetail carries the recorded observations an operator can start
	// a lookup from. They are evidence of what the attempt observed, not a
	// answer about whether the effect landed.
	PendingDetail   []PendingResolutionDetail `json:"pendingDetails,omitempty"`
	AuthorityLimits []string                  `json:"authorityLimits"`
	Error           *Failure                  `json:"error,omitempty"`
}

// PendingResolutionDetail is one step that needs an operator lookup, with the
// observations the earlier attempt actually recorded. A step name alone does
// not tell the operator which file, exit code or admitted Task to look up.
type PendingResolutionDetail struct {
	StepID      string         `json:"stepId"`
	Status      string         `json:"status"`
	EffectState string         `json:"effectState,omitempty"`
	ExitCode    *int           `json:"exitCode,omitempty"`
	Detail      string         `json:"detail,omitempty"`
	Outputs     []OutputRecord `json:"outputs,omitempty"`
	EKITaskID   string         `json:"ekiTaskId,omitempty"`
	// FanoutItems summarises the aggregate record of a fan-out step, so an
	// operator sees how many items succeeded, failed or never ran before
	// deciding how to resolve the step.
	FanoutItems *FanoutPendingCounts `json:"fanoutItems,omitempty"`
}

// FanoutPendingCounts is the item count summary of one fan-out step's
// aggregate. The aggregate remains the evidence; these are counts for a reader.
type FanoutPendingCounts struct {
	Total     int `json:"total"`
	Executed  int `json:"executed"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
	Unknown   int `json:"unknown"`
	NotRun    int `json:"notRun"`
}

// pendingResolutionDetails maps the pending step names to the recorded fields.
func pendingResolutionDetails(spec Spec, prior RunRecord, options Options) []PendingResolutionDetail {
	ids := pendingResolutionSteps(spec, prior, options)
	if len(ids) == 0 {
		return nil
	}
	records := make(map[string]StepRecord, len(prior.Steps))
	for _, step := range prior.Steps {
		records[step.ID] = step
	}
	details := make([]PendingResolutionDetail, 0, len(ids))
	for _, id := range ids {
		record, ok := records[id]
		if !ok {
			continue
		}
		detail := PendingResolutionDetail{
			StepID:      record.ID,
			Status:      record.Status,
			EffectState: record.EffectState,
			ExitCode:    record.ExitCode,
			Detail:      record.Detail,
			Outputs:     record.Outputs,
		}
		for _, diagnostic := range record.Diagnostics {
			if strings.HasPrefix(diagnostic, "eki-task-id:") {
				detail.EKITaskID = strings.TrimPrefix(diagnostic, "eki-task-id:")
				break
			}
		}
		if record.Kind == KindFanout {
			detail.FanoutItems = fanoutPendingCounts(record)
		}
		details = append(details, detail)
	}
	return details
}

// fanoutPendingCounts reads the aggregate a fan-out step already observed. It
// only summarises what the record carries; an unreadable aggregate returns nil
// and the detail keeps the raw output record for a human.
func fanoutPendingCounts(record StepRecord) *FanoutPendingCounts {
	for _, output := range record.Outputs {
		if output.Name != "items" || output.Path == "" || output.Error != "" {
			continue
		}
		raw, err := os.ReadFile(output.Path)
		if err != nil {
			return nil
		}
		var aggregate FanoutItemsReport
		if err := json.Unmarshal(raw, &aggregate); err != nil {
			return nil
		}
		return &FanoutPendingCounts{
			Total: aggregate.Total, Executed: aggregate.Executed,
			Succeeded: aggregate.Succeeded, Failed: aggregate.Failed,
			Unknown: aggregate.Unknown, NotRun: aggregate.NotRun,
		}
	}
	return nil
}

// PreviewResume computes the resume decision for the recorded attempt. It
// refuses with the same codes a resume would; a refusal is returned as an error
// and also recorded in the report, so a caller reads the code instead of a
// collapsed message.
func PreviewResume(options Options) (ResumePlanReport, error) {
	report := ResumePlanReport{
		SchemaVersion:   ResumePlanSchemaVersion,
		Mode:            "resume-plan",
		AuthorityLimits: authorityLimits,
	}
	fail := func(code, format string, args ...any) (ResumePlanReport, error) {
		err := refused(code, format, args...)
		report.OK = false
		report.Verdict = VerdictRefused
		report.Error = &Failure{Code: code, Message: err.Error()}
		return report, err
	}
	spec, _, specPath, err := loadFrom(options)
	if err != nil {
		return fail("JOB_DEFINITION_INVALID", "%v", err)
	}
	digest, err := spec.Digest()
	if err != nil {
		return fail("JOB_DIGEST_FAILED", "%v", err)
	}
	report.SpecID = spec.ID
	report.SpecRevision = spec.Revision
	report.SpecDigest = digest
	baseDir := baseDirOf(options, specPath)
	// Evidence paths resolve against the same effective base directory the
	// original attempt used, including a relative -spec.
	options.BaseDir = baseDir
	runKey, _, err := resolveRunKey(spec, options)
	if err != nil {
		return fail("RUN_KEY_INVALID", "%v", err)
	}
	report.RunKey = runKey
	if strings.TrimSpace(options.JournalPath) == "" {
		return fail("JOURNAL_REQUIRED", "a resume preview needs the journal the earlier attempt was recorded in")
	}
	prior, found, err := OpenJournal(options.JournalPath).LastForRunKey(runKey)
	if err != nil {
		return fail("JOURNAL_UNREADABLE", "%v", err)
	}
	if !found {
		// Nothing to resume: a run would start as attempt 1. This is a fact,
		// not a refusal, and it is not a reservation.
		report.OK = true
		report.Verdict = "no-prior-attempt"
		report.NextAttempt = 1
		return report, nil
	}
	report.PriorAttempt = prior.Attempt
	report.PriorVerdict = prior.Verdict
	report.Pending = pendingResolutionSteps(spec, prior, options)
	report.PendingDetail = pendingResolutionDetails(spec, prior, options)
	decision, decisionErr := decideResume(spec, digest, prior, options)
	if decisionErr != nil {
		code := "RESUME_REFUSED"
		var typed *TypedError
		if asTyped(decisionErr, &typed) {
			code = typed.Code
		}
		report.OK = false
		report.Verdict = VerdictRefused
		report.Error = &Failure{Code: code, Message: decisionErr.Error()}
		return report, decisionErr
	}
	report.OK = true
	report.Verdict = "would-resume"
	report.NextAttempt = prior.Attempt + 1
	report.Carried = declaredStepIDs(spec, decision.carried)
	report.Restart = declaredStepIDs(spec, decision.restart)
	return report, nil
}

// declaredStepIDs returns the IDs in declaration order so a preview is stable
// and a human can compare it with the definition.
func declaredStepIDs[T any](spec Spec, set map[string]T) []string {
	if len(set) == 0 {
		return nil
	}
	ids := make([]string, 0, len(set))
	for _, step := range spec.Steps {
		if _, ok := set[step.ID]; ok {
			ids = append(ids, step.ID)
		}
	}
	// A carried or restarted ID that is no longer declared cannot happen after
	// a digest check, but sorting the remainder keeps the report total.
	if len(ids) != len(set) {
		seen := make(map[string]bool, len(ids))
		for _, id := range ids {
			seen[id] = true
		}
		var extra []string
		for id := range set {
			if !seen[id] {
				extra = append(extra, id)
			}
		}
		sort.Strings(extra)
		ids = append(ids, extra...)
	}
	return ids
}
