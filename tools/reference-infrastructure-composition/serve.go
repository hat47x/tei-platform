package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
)

// serveRequest is one line of the group's process protocol. The protocol is
// newline-delimited JSON so a process plugin can be driven by any host that can
// write a line and read a line; this slice does not define a binary wire format
// and does not claim one.
type serveRequest struct {
	Op          string          `json:"op"`
	Format      string          `json:"format,omitempty"`
	Target      string          `json:"target,omitempty"`
	Generator   string          `json:"generator,omitempty"`
	Sheet       string          `json:"sheet,omitempty"` // base64 of the sheet bytes
	Plan        json.RawMessage `json:"plan,omitempty"`
	Observation json.RawMessage `json:"observation,omitempty"`
	Bytes       string          `json:"bytes,omitempty"` // base64 of an asset file
	// Capability is the reference dispatch metadata a host may attach. The
	// process echoes it unchanged; it is not an accepted Contract.
	Capability *capabilityDispatch `json:"capability,omitempty"`
}

// serveResponse is one line of the group's process protocol response.
type serveResponse struct {
	OK         bool                `json:"ok"`
	Op         string              `json:"op"`
	Result     any                 `json:"result,omitempty"`
	Error      any                 `json:"error,omitempty"`
	Capability *capabilityDispatch `json:"capability,omitempty"`
}

// serveFile is one generated file in a protocol response.
type serveFile struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Content string `json:"content"`
}

// serveResult is the protocol result for a generate request.
type serveResult struct {
	Record Record      `json:"record"`
	Files  []serveFile `json:"files"`
}

// runServe reads request lines from stdin and writes response lines to stdout.
// It returns the process exit code. A malformed request line is answered with
// one refusal line and does not stop the process: a host that sends one bad
// request should see one refusal, not a dead plugin.
func runServe() int {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	writer := bufio.NewWriter(os.Stdout)
	defer writer.Flush()
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		response := handleServeLine(line)
		raw, err := canonicalJSON(response)
		if err != nil {
			fmt.Fprintf(os.Stderr, "encode the protocol response: %v\n", err)
			return 1
		}
		if _, err := writer.Write(raw); err != nil {
			fmt.Fprintf(os.Stderr, "write the protocol response: %v\n", err)
			return 1
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "read requests: %v\n", err)
		return 1
	}
	return 0
}

// handleServeLine answers exactly one request line.
func handleServeLine(line []byte) serveResponse {
	var req serveRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return serveResponse{OK: false, Error: Refusal{Code: "REQUEST_UNREADABLE", Message: err.Error()}}
	}
	// The dispatch metadata is checked against the bytes this process actually
	// received, then echoed unchanged. The checks are transport integrity only;
	// the echo says nothing about conformance, authority or the effect.
	if err := verifyServeCapability(req, line); err != nil {
		return serveResponse{OK: false, Op: req.Op, Error: asRefusal(err)}
	}
	response := handleServeOperation(req)
	if req.Capability != nil {
		response.Capability = req.Capability
	}
	return response
}

// handleServeOperation answers one decoded request.
func handleServeOperation(req serveRequest) serveResponse {
	switch req.Op {
	case "describe":
		return serveResponse{OK: true, Op: req.Op, Result: DescribeGroup()}
	case "plan":
		raw, err := decodeBase64(req.Sheet)
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: Refusal{Code: "REQUEST_SHEET_INVALID", Message: err.Error()}}
		}
		plan, err := Compose(raw, SourcePin{Path: "request", SHA256: digestBytes(raw)})
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: asRefusal(err)}
		}
		fingerprint, err := PlanFingerprint(plan)
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: Refusal{Code: "PLAN_FINGERPRINT_FAILED", Message: err.Error()}}
		}
		return serveResponse{OK: true, Op: req.Op, Result: planResult{PlanFingerprint: fingerprint, Plan: plan}}
	case "diagram":
		plan, err := decodePlan(req.Plan)
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: asRefusal(err)}
		}
		drawingPlan, err := planForTarget(plan, req.Target)
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: asRefusal(err)}
		}
		text, err := RenderDiagram(drawingPlan, req.Format)
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: asRefusal(err)}
		}
		return serveResponse{OK: true, Op: req.Op, Result: map[string]any{
			"format":  req.Format,
			"target":  req.Target,
			"diagram": text,
			"sha256":  digestBytes([]byte(text)),
		}}
	case "generate":
		plan, err := decodePlan(req.Plan)
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: asRefusal(err)}
		}
		record, files, err := GenerateArtifacts(plan, req.Target, req.Generator)
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: asRefusal(err)}
		}
		result := serveResult{Record: record}
		for _, f := range files {
			result.Files = append(result.Files, serveFile{
				Path: f.Path, SHA256: digestBytes([]byte(f.Content)), Content: string(f.Content),
			})
		}
		return serveResponse{OK: true, Op: req.Op, Result: result}
	case "import":
		raw, err := decodeBase64(req.Bytes)
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: Refusal{Code: "REQUEST_BYTES_INVALID", Message: err.Error()}}
		}
		importer, err := FindImporter(req.Format)
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: asRefusal(err)}
		}
		observation, err := importer.Read(raw)
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: asRefusal(err)}
		}
		observation.Source = SourcePin{Path: "request", SHA256: digestBytes(raw)}
		return serveResponse{OK: true, Op: req.Op, Result: observation}
	case "reconcile":
		result, err := handleServeReconcile(req.Plan, req.Observation, req.Target)
		if err != nil {
			return serveResponse{OK: false, Op: req.Op, Error: asRefusal(err)}
		}
		return serveResponse{OK: true, Op: req.Op, Result: result}
	default:
		return serveResponse{OK: false, Op: req.Op, Error: Refusal{Code: "REQUEST_OP_UNKNOWN", Message: "unknown op " + req.Op}}
	}
}

func decodeBase64(s string) ([]byte, error) {
	if s == "" {
		return nil, fmt.Errorf("field is empty")
	}
	return base64.StdEncoding.DecodeString(s)
}

func decodePlan(raw json.RawMessage) (Plan, error) {
	if len(raw) == 0 {
		return Plan{}, refuse("REQUEST_PLAN_MISSING", "request has no plan")
	}
	var plan Plan
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&plan); err != nil {
		return Plan{}, refuse("REQUEST_PLAN_UNREADABLE", "decode the plan: %v", err)
	}
	if plan.Schema != PlanSchema {
		return Plan{}, refuse("REQUEST_PLAN_SCHEMA_UNKNOWN", "plan schema is %q, want %q", plan.Schema, PlanSchema)
	}
	return plan, nil
}

func asRefusal(err error) any {
	if refusal, ok := err.(*Refusal); ok {
		return refusal
	}
	return Refusal{Code: "INTERNAL_ERROR", Message: err.Error()}
}
