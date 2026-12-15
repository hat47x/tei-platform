package jobflow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"tei/internal/failure"
)

// EKIObservationSchemaVersion is the version of the post-admission
// observation record. It is separate from the admission record on purpose:
// admitting a Task and observing what happened to it are different facts.
const EKIObservationSchemaVersion = "tei.reference.job-workflow.eki-observation/v0"

// EKIObservedArtifact is one entry of an accepted result's artifacts. A
// missing artifact_id is not invented: the contract only supplies it when
// available is true.
type EKIObservedArtifact struct {
	Digest     string `json:"sha256,omitempty"`
	SizeBytes  int64  `json:"sizeBytes,omitempty"`
	Available  bool   `json:"available"`
	ArtifactID string `json:"artifactId,omitempty"`
	MediaType  string `json:"mediaType,omitempty"`
	DataClass  string `json:"dataClass,omitempty"`
}

// EKITaskStatusObservation is the public status answer. It is a projection,
// not a result: terminal_code says how a Task ended, not what it produced.
type EKITaskStatusObservation struct {
	HTTPStatus    int    `json:"httpStatus"`
	State         string `json:"state,omitempty"`
	TerminalCode  string `json:"terminalCode,omitempty"`
	AttemptCount  int    `json:"attemptCount,omitempty"`
	UpdatedAt     string `json:"updatedAt,omitempty"`
	ProblemCode   string `json:"problemCode,omitempty"`
	ProblemDetail string `json:"problemDetail,omitempty"`
}

// EKITaskResultObservation is the result-route answer. A 409 means no
// accepted result exists now (or ever); a 501 means the deployment has no
// result read path. Neither is treated as a successful result.
type EKITaskResultObservation struct {
	HTTPStatus    int                   `json:"httpStatus"`
	Available     bool                  `json:"available"`
	OutputDigest  string                `json:"outputDigest,omitempty"`
	Artifacts     []EKIObservedArtifact `json:"artifacts,omitempty"`
	ProblemCode   string                `json:"problemCode,omitempty"`
	ProblemDetail string                `json:"problemDetail,omitempty"`
}

// EKIObservation is what a caller saw after an admission. The record keeps
// admission and execution apart: externalEffect is always unknown because
// neither a queued status nor a 200 result proves the business effect, and
// acceptancePromotedToExecution is always false.
type EKIObservation struct {
	SchemaVersion                 string                   `json:"schemaVersion"`
	ControlURL                    string                   `json:"controlUrl"`
	TaskID                        string                   `json:"taskId"`
	ObservedAt                    string                   `json:"observedAt"`
	PollCount                     int                      `json:"pollCount"`
	Status                        EKITaskStatusObservation `json:"status"`
	Result                        EKITaskResultObservation `json:"result"`
	ExternalEffect                string                   `json:"externalEffect"`
	RetryPolicy                   string                   `json:"retryPolicy"`
	AcceptancePromotedToExecution bool                     `json:"acceptancePromotedToExecution"`
}

// ObserveEKITask polls the public status until a terminal status or the
// timeout, then asks the result route once. It never retries a submission and
// never promotes either answer to a completed business effect.
func ObserveEKITask(ctx context.Context, controlURL, token, taskID string, timeout, interval time.Duration) (EKIObservation, error) {
	if controlURL == "" {
		return EKIObservation{}, fmt.Errorf("an EKI control URL is required")
	}
	if token == "" {
		return EKIObservation{}, fmt.Errorf("an EKI bearer token is required")
	}
	if taskID == "" {
		return EKIObservation{}, fmt.Errorf("a task id is required")
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	if interval <= 0 {
		interval = time.Second
	}
	observation := EKIObservation{
		SchemaVersion:                 EKIObservationSchemaVersion,
		ControlURL:                    controlURL,
		TaskID:                        taskID,
		ExternalEffect:                "unknown",
		RetryPolicy:                   string(failure.LookupFirst),
		AcceptancePromotedToExecution: false,
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		status, err := GetEKITaskStatus(runCtx, controlURL, token, taskID)
		if err != nil {
			if runCtx.Err() == context.DeadlineExceeded {
				// The status request itself was cut by the deadline. The
				// result route is still worth one observation: RESULT_NOT_READY
				// or a 501 is a fact, while guessing would not be.
				observation.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
				observation.Status.ProblemDetail = "status polling timed out before a terminal state: " + err.Error()
				result, resultErr := GetEKITaskResult(ctx, controlURL, token, taskID)
				observation.Result = result
				return observation, resultErr
			}
			observation.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
			return observation, err
		}
		observation.PollCount++
		observation.Status = status
		if isEKITerminal(status) {
			break
		}
		select {
		case <-runCtx.Done():
			// The status is still not terminal. Asking the result route anyway
			// is how a caller learns RESULT_NOT_READY instead of guessing.
			observation.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
			observation.Status.ProblemDetail = "status polling timed out before a terminal state"
			result, resultErr := GetEKITaskResult(ctx, controlURL, token, taskID)
			observation.Result = result
			return observation, resultErr
		case <-ticker.C:
		}
	}
	observation.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
	result, err := GetEKITaskResult(ctx, controlURL, token, taskID)
	observation.Result = result
	return observation, err
}

func isEKITerminal(status EKITaskStatusObservation) bool {
	if status.TerminalCode != "" {
		return true
	}
	switch status.State {
	case "completed", "cancelled", "failed":
		return true
	}
	return false
}

func ekiRequest(ctx context.Context, method, url, token string) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")
	return request, nil
}

// GetEKITaskStatus reads the public status projection.
func GetEKITaskStatus(ctx context.Context, controlURL, token, taskID string) (EKITaskStatusObservation, error) {
	url := strings.TrimRight(controlURL, "/") + "/v1/tasks/" + taskID
	request, err := ekiRequest(ctx, http.MethodGet, url, token)
	if err != nil {
		return EKITaskStatusObservation{}, err
	}
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return EKITaskStatusObservation{}, fmt.Errorf("read the task status: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return EKITaskStatusObservation{}, fmt.Errorf("read the task status body: %w", err)
	}
	observation := EKITaskStatusObservation{HTTPStatus: response.StatusCode}
	if response.StatusCode != http.StatusOK {
		var problem struct {
			Code   string `json:"code"`
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(raw, &problem)
		observation.ProblemCode = problem.Code
		observation.ProblemDetail = problem.Detail
		return observation, fmt.Errorf("EKI answered %d for the task status: %s %s", response.StatusCode, problem.Code, problem.Detail)
	}
	var status struct {
		Status       string `json:"status"`
		TerminalCode string `json:"terminal_code"`
		AttemptCount int    `json:"attempt_count"`
		UpdatedAt    string `json:"updated_at"`
	}
	if err := json.Unmarshal(raw, &status); err != nil {
		return observation, fmt.Errorf("decode the task status: %w", err)
	}
	observation.State = status.Status
	observation.TerminalCode = status.TerminalCode
	observation.AttemptCount = status.AttemptCount
	observation.UpdatedAt = status.UpdatedAt
	if status.Status == "" {
		return observation, fmt.Errorf("the task status answer carries no status")
	}
	return observation, nil
}

// GetEKITaskResult reads the result route once. A 409 is a real answer about
// the absence of an accepted result; it is recorded, not treated as success.
func GetEKITaskResult(ctx context.Context, controlURL, token, taskID string) (EKITaskResultObservation, error) {
	url := strings.TrimRight(controlURL, "/") + "/v1/tasks/" + taskID + "/result"
	request, err := ekiRequest(ctx, http.MethodGet, url, token)
	if err != nil {
		return EKITaskResultObservation{}, err
	}
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return EKITaskResultObservation{}, fmt.Errorf("read the task result: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return EKITaskResultObservation{}, fmt.Errorf("read the task result body: %w", err)
	}
	observation := EKITaskResultObservation{HTTPStatus: response.StatusCode}
	if response.StatusCode == http.StatusOK {
		var result struct {
			OutputDigest string `json:"output_digest"`
			Artifacts    []struct {
				SHA256     string `json:"sha256"`
				SizeBytes  int64  `json:"size_bytes"`
				Available  bool   `json:"available"`
				ArtifactID string `json:"artifact_id"`
				MediaType  string `json:"media_type"`
				DataClass  string `json:"data_class"`
			} `json:"artifacts"`
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return observation, fmt.Errorf("decode the task result: %w", err)
		}
		observation.Available = true
		observation.OutputDigest = result.OutputDigest
		for _, artifact := range result.Artifacts {
			observation.Artifacts = append(observation.Artifacts, EKIObservedArtifact{
				Digest: artifact.SHA256, SizeBytes: artifact.SizeBytes, Available: artifact.Available,
				ArtifactID: artifact.ArtifactID, MediaType: artifact.MediaType, DataClass: artifact.DataClass,
			})
		}
		return observation, nil
	}
	var problem struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal(raw, &problem)
	observation.ProblemCode = problem.Code
	observation.ProblemDetail = problem.Detail
	if response.StatusCode == http.StatusConflict {
		if observation.ProblemCode == "" {
			observation.ProblemCode = "RESULT_NOT_READY"
		}
		// A 409 is a well-formed "no accepted result"; the caller records it.
		return observation, nil
	}
	if response.StatusCode == http.StatusNotImplemented {
		if observation.ProblemCode == "" {
			observation.ProblemCode = "RESULT_PATH_NOT_IMPLEMENTED"
		}
		return observation, nil
	}
	return observation, fmt.Errorf("EKI answered %d for the task result: %s %s", response.StatusCode, problem.Code, problem.Detail)
}
