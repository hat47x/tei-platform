package jobflow

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// EKIDiagnosisSchemaVersion is the envelope version of the contract diagnosis.
const EKIDiagnosisSchemaVersion = "tei.reference.job-workflow.eki-diagnosis/v0"

// EKIFindingLevel separates a condition that stops this version from a
// condition that merely limits what a successful submission proves.
const (
	EKIFindingBlocking    = "blocking"
	EKIFindingUnsupported = "unsupported"
	EKIFindingInfo        = "info"
)

// EKIFinding is one named condition of the delegation.
type EKIFinding struct {
	StepID string `json:"stepId,omitempty"`
	Code   string `json:"code"`
	Level  string `json:"level"`
	Detail string `json:"detail"`
}

// EKIContractFacts is what the pinned external contract says, read from the
// document rather than assumed.
type EKIContractFacts struct {
	Version             string   `json:"version"`
	HasTaskSubmit       bool     `json:"hasTaskSubmit"`
	HasTaskStatus       bool     `json:"hasTaskStatus"`
	HasTaskCancel       bool     `json:"hasTaskCancel"`
	HasTaskResult       bool     `json:"hasTaskResult"`
	ParametersDelivered bool     `json:"parametersDelivered"`
	EffectModes         []string `json:"effectModes"`
	HasBearerAuth       bool     `json:"hasBearerAuth"`
	RequiresIdempotency bool     `json:"requiresIdempotencyKey"`
}

// EKIDiagnosis is the read-only answer to "can this job's EKI steps be carried
// by the pinned contract without losing meaning?".
type EKIDiagnosis struct {
	SchemaVersion   string            `json:"schemaVersion"`
	Mode            string            `json:"mode"`
	OK              bool              `json:"ok"`
	JobID           string            `json:"jobId,omitempty"`
	ContractPath    string            `json:"contractPath,omitempty"`
	Facts           *EKIContractFacts `json:"facts,omitempty"`
	EKISteps        []string          `json:"ekiSteps,omitempty"`
	Findings        []EKIFinding      `json:"findings"`
	AuthorityLimits []string          `json:"authorityLimits"`
	Error           *Failure          `json:"error,omitempty"`
}

// DiagnoseEKI reads the job definition and the EKI external contract and names
// the meaning a submission would lose. It sends nothing and reads no secret.
func DiagnoseEKI(specPath, contractPath string) (EKIDiagnosis, error) {
	report := EKIDiagnosis{
		SchemaVersion:   EKIDiagnosisSchemaVersion,
		Mode:            "eki-diagnose",
		ContractPath:    contractPath,
		AuthorityLimits: authorityLimits,
	}
	if specPath == "" || contractPath == "" {
		err := fmt.Errorf("-spec and -contract are required")
		report.Error = &Failure{Code: "EKI_DIAGNOSE_INPUT_REQUIRED", Message: err.Error()}
		return report, err
	}
	spec, _, _, err := loadFrom(Options{SpecPath: specPath})
	if err != nil {
		report.Error = failureFrom(err)
		return report, err
	}
	report.JobID = spec.ID
	facts, err := ReadEKIContract(contractPath)
	if err != nil {
		report.Error = &Failure{Code: "EKI_CONTRACT_UNREADABLE", Message: err.Error()}
		return report, err
	}
	report.Facts = &facts
	if !facts.HasTaskSubmit {
		report.Findings = append(report.Findings, EKIFinding{Code: "task-submit-missing", Level: EKIFindingBlocking,
			Detail: "the contract has no POST /v1/tasks operation"})
	}
	if !facts.HasBearerAuth {
		report.Findings = append(report.Findings, EKIFinding{Code: "authentication-not-declared", Level: EKIFindingBlocking,
			Detail: "the contract declares no bearer authentication; a missing declaration is not \"no authentication\""})
	}
	if !facts.ParametersDelivered {
		report.Findings = append(report.Findings, EKIFinding{Code: "parameters-not-delivered", Level: EKIFindingBlocking,
			Detail: "TaskRequest.parameters is admitted but not passed to a Worker, so an input-carrying Task would run without its inputs"})
	}
	if len(facts.EffectModes) == 1 && facts.EffectModes[0] == "none" {
		report.Findings = append(report.Findings, EKIFinding{Code: "effect-mode-none-only", Level: EKIFindingBlocking,
			Detail: "reliability.effect_mode admits only \"none\"; a Task that declares a business effect cannot be represented"})
	}
	for _, step := range spec.Steps {
		if step.Kind != KindEKI {
			continue
		}
		report.EKISteps = append(report.EKISteps, step.ID)
		if len(step.EKI.Parameters) > 0 {
			report.Findings = append(report.Findings, EKIFinding{StepID: step.ID, Code: "step-parameters-present", Level: EKIFindingBlocking,
				Detail: "the step declares parameters; this version would drop them"})
		}
		report.Findings = append(report.Findings, EKIFinding{StepID: step.ID, Code: "acceptance-is-not-execution", Level: EKIFindingUnsupported,
			Detail: "the submission can observe a queued Task; the pinned contract's startup route does not accept a result into \"completed\", so this reference reports admitted, not executed"})
	}
	if len(report.EKISteps) == 0 {
		report.Findings = append(report.Findings, EKIFinding{Code: "no-eki-step", Level: EKIFindingInfo,
			Detail: "the job declares no eki step; the contract was read but not used"})
	}
	sort.Slice(report.Findings, func(i, k int) bool {
		if report.Findings[i].StepID == report.Findings[k].StepID {
			return report.Findings[i].Code < report.Findings[k].Code
		}
		return report.Findings[i].StepID < report.Findings[k].StepID
	})
	report.OK = true
	for _, finding := range report.Findings {
		if finding.Level == EKIFindingBlocking {
			report.OK = false
		}
	}
	return report, nil
}

// ReadEKIContract extracts the facts this runner relies on. It reads the
// document's own words (the parameters description and the effect_mode enum)
// instead of encoding a copy of EKI's semantics.
func ReadEKIContract(path string) (EKIContractFacts, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return EKIContractFacts{}, fmt.Errorf("read the EKI contract: %w", err)
	}
	var document struct {
		OpenAPI string `json:"openapi"`
		Info    struct {
			Version string `json:"version"`
		} `json:"info"`
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas         map[string]json.RawMessage `json:"schemas"`
			SecuritySchemes map[string]json.RawMessage `json:"securitySchemes"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return EKIContractFacts{}, fmt.Errorf("decode the EKI contract: %w", err)
	}
	facts := EKIContractFacts{Version: document.OpenAPI}
	if document.Info.Version != "" {
		facts.Version = document.Info.Version
	}
	if operations, ok := document.Paths["/v1/tasks"]; ok {
		_, facts.HasTaskSubmit = operations["post"]
	}
	if operations, ok := document.Paths["/v1/tasks/{task_id}"]; ok {
		_, facts.HasTaskStatus = operations["get"]
	}
	if operations, ok := document.Paths["/v1/tasks/{task_id}/cancel"]; ok {
		_, facts.HasTaskCancel = operations["post"]
	}
	if operations, ok := document.Paths["/v1/tasks/{task_id}/result"]; ok {
		_, facts.HasTaskResult = operations["get"]
	}
	if rawRequest, ok := document.Components.Schemas["TaskRequest"]; ok {
		var request struct {
			Properties struct {
				Parameters struct {
					Description string `json:"description"`
				} `json:"parameters"`
			} `json:"properties"`
			Required []string `json:"required"`
		}
		if err := json.Unmarshal(rawRequest, &request); err == nil {
			description := strings.ToLower(request.Properties.Parameters.Description)
			// Absence or paraphrasing is not evidence that parameters reach a
			// Worker. Only an explicit statement counts, and "not passed" wins.
			facts.ParametersDelivered = strings.Contains(description, "passed to workers") &&
				!strings.Contains(description, "not passed")
		}
	}
	if rawReliability, ok := document.Components.Schemas["ReliabilityRequest"]; ok {
		var reliability struct {
			Properties struct {
				EffectMode struct {
					Enum []string `json:"enum"`
				} `json:"effect_mode"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(rawReliability, &reliability); err == nil {
			facts.EffectModes = reliability.Properties.EffectMode.Enum
		}
	}
	if rawSubmit, ok := document.Paths["/v1/tasks"]["post"]; ok {
		var operation struct {
			Parameters []struct {
				Name     string `json:"name"`
				Required bool   `json:"required"`
			} `json:"parameters"`
		}
		if err := json.Unmarshal(rawSubmit, &operation); err == nil {
			for _, parameter := range operation.Parameters {
				if parameter.Name == "Idempotency-Key" && parameter.Required {
					facts.RequiresIdempotency = true
				}
			}
		}
	}
	if _, ok := document.Components.SecuritySchemes["bearerAuth"]; ok {
		facts.HasBearerAuth = true
	}
	return facts, nil
}

// EKISubmission is the admission this runner observed. It is not an execution
// result: the pinned contract's admission answer is a queued Task.
type EKISubmission struct {
	SchemaVersion      string `json:"schemaVersion"`
	ControlURL         string `json:"controlUrl"`
	TaskID             string `json:"taskId,omitempty"`
	Status             string `json:"status,omitempty"`
	RequestFingerprint string `json:"requestFingerprint,omitempty"`
	Replayed           bool   `json:"replayed,omitempty"`
	SubmittedAt        string `json:"submittedAt,omitempty"`
	HTTPStatus         int    `json:"httpStatus"`
	ProblemCode        string `json:"problemCode,omitempty"`
	ProblemDetail      string `json:"problemDetail,omitempty"`
	// AcceptanceIsNotExecution is stated in the record itself so a reader of
	// the file does not promote it.
	AcceptanceIsNotExecution bool `json:"acceptanceIsNotExecution"`
}

// SubmitEKITask sends one TaskRequest and returns what the Control Plane
// answered. It does not poll for execution and does not claim a result.
func SubmitEKITask(ctx context.Context, controlURL, token string, request EKIRequest, idempotencyKey string) (EKISubmission, error) {
	if controlURL == "" {
		return EKISubmission{}, fmt.Errorf("an EKI control URL is required")
	}
	if token == "" {
		return EKISubmission{}, fmt.Errorf("an EKI bearer token is required")
	}
	if idempotencyKey == "" {
		return EKISubmission{}, fmt.Errorf("an Idempotency-Key is required by the pinned contract")
	}
	body, err := json.Marshal(request)
	if err != nil {
		return EKISubmission{}, fmt.Errorf("encode the TaskRequest: %w", err)
	}
	url := strings.TrimRight(controlURL, "/") + "/v1/tasks"
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return EKISubmission{}, fmt.Errorf("build the TaskRequest: %w", err)
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Authorization", "Bearer "+token)
	httpRequest.Header.Set("Idempotency-Key", idempotencyKey)
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(httpRequest)
	if err != nil {
		return EKISubmission{}, fmt.Errorf("send the TaskRequest: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return EKISubmission{}, fmt.Errorf("read the admission answer: %w", err)
	}
	submission := EKISubmission{
		SchemaVersion:            "tei.reference.job-workflow.eki-submission/v0",
		ControlURL:               controlURL,
		HTTPStatus:               response.StatusCode,
		AcceptanceIsNotExecution: true,
	}
	if response.StatusCode == http.StatusAccepted {
		var accepted struct {
			TaskID             string `json:"task_id"`
			Status             string `json:"status"`
			RequestFingerprint string `json:"request_fingerprint"`
			Replayed           bool   `json:"replayed"`
			SubmittedAt        string `json:"submitted_at"`
		}
		if err := json.Unmarshal(raw, &accepted); err != nil {
			return submission, fmt.Errorf("decode TaskAccepted: %w", err)
		}
		if accepted.TaskID == "" || accepted.Status != "queued" {
			return submission, fmt.Errorf("EKI answered 202 without the required task_id and queued status")
		}
		submission.TaskID = accepted.TaskID
		submission.Status = accepted.Status
		submission.RequestFingerprint = accepted.RequestFingerprint
		submission.Replayed = accepted.Replayed
		submission.SubmittedAt = accepted.SubmittedAt
		return submission, nil
	}
	var problem struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(raw, &problem); err == nil {
		submission.ProblemCode = problem.Code
		submission.ProblemDetail = problem.Detail
	}
	return submission, fmt.Errorf("EKI answered %d: %s %s", response.StatusCode, submission.ProblemCode, submission.ProblemDetail)
}

// EKIRequest is the subset of TaskRequest this runner builds. Fields the
// runner does not decide are omitted rather than guessed.
type EKIRequest struct {
	Schema      string            `json:"schema"`
	Executor    EKIExecutor       `json:"executor"`
	Inputs      []EKIInput        `json:"inputs"`
	Parameters  map[string]string `json:"parameters"`
	Resources   EKIResources      `json:"resources"`
	Reliability EKIReliability    `json:"reliability"`
	Deadline    string            `json:"deadline,omitempty"`
	Priority    string            `json:"priority,omitempty"`
}

type EKIExecutor struct {
	ID                string `json:"id"`
	VersionConstraint string `json:"version_constraint,omitempty"`
}

type EKIInput struct {
	Name       string `json:"name"`
	ArtifactID string `json:"artifact_id"`
}

type EKIResources struct {
	CPUMillis       int   `json:"cpu_millis"`
	MemoryBytes     int64 `json:"memory_bytes"`
	WallTimeSeconds int   `json:"wall_time_seconds"`
	OutputBytesMax  int64 `json:"output_bytes_max"`
	NetworkBytesMax int64 `json:"network_bytes_max"`
}

type EKIReliability struct {
	Retryable      bool   `json:"retryable"`
	Preemptible    bool   `json:"preemptible"`
	Checkpointable bool   `json:"checkpointable"`
	Deterministic  bool   `json:"deterministic"`
	MaxAttempts    int    `json:"max_attempts"`
	EffectMode     string `json:"effect_mode"`
}

// EKIRequestFromStep builds the request for one eki step. Values the step does
// not declare are left at the contract-required defaults rather than invented.
func EKIRequestFromStep(step Step) EKIRequest {
	retryable, preemptible := true, true
	if step.EKI.Retryable != nil {
		retryable = *step.EKI.Retryable
	}
	if step.EKI.Preemptible != nil {
		preemptible = *step.EKI.Preemptible
	}
	maxAttempts := step.EKI.MaxAttempts
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	request := EKIRequest{
		Schema:     "eki.task-request/v1",
		Executor:   EKIExecutor{ID: step.EKI.Executor, VersionConstraint: step.EKI.ExecutorVersionConstraint},
		Inputs:     []EKIInput{},
		Parameters: map[string]string{},
		Resources: EKIResources{
			CPUMillis: step.EKI.CPUMS, MemoryBytes: step.EKI.MemoryBytes,
			WallTimeSeconds: step.EKI.WallSeconds, OutputBytesMax: step.EKI.OutputMax,
			NetworkBytesMax: step.EKI.NetworkMax,
		},
		Reliability: EKIReliability{
			Retryable: retryable, Preemptible: preemptible, MaxAttempts: maxAttempts, EffectMode: "none",
		},
		Deadline: step.EKI.Deadline, Priority: step.EKI.Priority,
	}
	return request
}

// executeEKIStep submits the step's Task and records the admission. The step's
// status is "delegated", not "succeeded": acceptance is not execution.
func (e *runExecution) executeEKIStep(ctx context.Context, step Step) stepOutcome {
	outcome := stepOutcome{status: StepFailed, effectState: "not-applied"}
	controlURL := e.options.EKIURL
	if controlURL == "" {
		controlURL = os.Getenv("EKI_CONTROL_URL")
	}
	token := ""
	if e.options.EKITokenEnv != "" {
		token = os.Getenv(e.options.EKITokenEnv)
	} else {
		token = os.Getenv("EKI_CONTROL_TOKEN")
	}
	if controlURL == "" {
		return outcome.failed("no EKI control URL: pass -eki-url or set EKI_CONTROL_URL")
	}
	if token == "" {
		return outcome.failed("no EKI bearer token: set EKI_CONTROL_TOKEN or the variable named by -eki-token-env")
	}
	if len(step.EKI.Parameters) > 0 {
		return outcome.failed("the step declares parameters the pinned EKI contract does not deliver to a Worker")
	}
	// A digest keeps the key unique when concatenated identifiers could be
	// ambiguous ("a"+"b-c" versus "a-b"+"c") and inside the 128-character
	// limit. The key is stable across attempts: a retry must converge on the
	// same admitted Task rather than submit a second one.
	idempotencyKey := "jobflow-" + digestOfBytes([]byte(e.spec.ID + "\x00" + e.spec.Revision + "\x00" + step.ID + "\x00" + e.runKey))[7:39]
	submission, err := SubmitEKITask(ctx, controlURL, token, EKIRequestFromStep(step), idempotencyKey)
	if err != nil {
		outcome.effectState = "unknown"
		return outcome.failed(err.Error())
	}
	// The Task is admitted from here on. A later local write failure is a
	// recording failure, not "no effect".
	outcome.effectState = "accepted"
	stepDir := filepath.Join(e.runDir, "steps", step.ID)
	if mkErr := os.MkdirAll(stepDir, 0o755); mkErr != nil {
		return outcome.failed(fmt.Sprintf("create the step directory: %v", mkErr))
	}
	path := filepath.Join(stepDir, "eki-submission.json")
	if writeErr := writeJSON(path, submission); writeErr != nil {
		return outcome.failed(fmt.Sprintf("record the EKI admission: %v", writeErr))
	}
	record, observeErr := observeOutput("eki-submission", path)
	if observeErr != nil {
		return outcome.failed(fmt.Sprintf("observe the EKI admission record: %v", observeErr))
	}
	outcome.outputs = []OutputRecord{record}
	outcome.diagnostics = []string{
		"eki-task-id:" + submission.TaskID,
		"eki-task-status:" + submission.Status,
		"eki-request-fingerprint:" + submission.RequestFingerprint,
		"acceptance-is-not-execution:true",
	}
	outcome.detail = fmt.Sprintf("EKI accepted Task %s (status %s); acceptance is not execution", submission.TaskID, submission.Status)
	if step.EKI.Observe != nil {
		timeout := parsedDurationOrDefault(step.EKI.Observe.Timeout, 30*time.Second)
		interval := parsedDurationOrDefault(step.EKI.Observe.Interval, time.Second)
		observation, observationErr := ObserveEKITask(ctx, controlURL, token, submission.TaskID, timeout, interval)
		observationPath := filepath.Join(stepDir, "eki-observation.json")
		if writeErr := writeJSON(observationPath, observation); writeErr != nil {
			outcome.diagnostics = append(outcome.diagnostics, "eki-observation-record-failed:"+writeErr.Error())
		} else if observationRecord, observeOutputErr := observeOutput("eki-observation", observationPath); observeOutputErr == nil {
			outcome.outputs = append(outcome.outputs, observationRecord)
		}
		outcome.diagnostics = append(outcome.diagnostics,
			"eki-observation-poll-count:"+fmt.Sprint(observation.PollCount),
			"eki-observation-state:"+observation.Status.State,
			"eki-observation-terminal-code:"+observation.Status.TerminalCode,
			"eki-observation-result-http:"+fmt.Sprint(observation.Result.HTTPStatus),
			"eki-observation-result-code:"+observation.Result.ProblemCode,
			"eki-observation-external-effect:"+observation.ExternalEffect,
			"eki-observation-retry-policy:"+observation.RetryPolicy,
			"eki-observation-promoted-to-execution:false",
		)
		if observationErr != nil {
			outcome.diagnostics = append(outcome.diagnostics, "eki-observation-error:"+observationErr.Error())
		}
		outcome.detail = fmt.Sprintf("EKI accepted Task %s (status %s); observation: state=%s terminal=%s result=%s; acceptance is not execution",
			submission.TaskID, submission.Status, observation.Status.State, observation.Status.TerminalCode, describeEKIResult(observation.Result))
	}
	outcome.status = StepDelegated
	outcome.effectState = "accepted"
	return outcome
}

func parsedDurationOrDefault(text string, fallback time.Duration) time.Duration {
	if text == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(text)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func describeEKIResult(result EKITaskResultObservation) string {
	if result.Available {
		return "accepted-result-observed"
	}
	if result.ProblemCode != "" {
		return result.ProblemCode
	}
	return fmt.Sprintf("http-%d", result.HTTPStatus)
}
