package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
)

// runReconcile compares a plan's target with one or more saved observations. It
// reads the files, writes nothing to them, and returns the
// candidate/absent/unmapped report. Nothing in this command changes the plan or
// the existing asset.
func runReconcile(args []string) envelope {
	fs := flag.NewFlagSet("reconcile", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	planPath := fs.String("plan", "", "path to the plan JSON file")
	var observationPaths []string
	fs.Func("observation", "path to an observation JSON file a previous import wrote (repeatable)", func(value string) error {
		observationPaths = append(observationPaths, value)
		return nil
	})
	target := fs.String("target", "", "target profile to compare: aws, gcp or onprem")
	outPath := fs.String("out", "", "write the report here instead of stdout")
	workspaceRoot := fs.String("workspace", "", "optional TEI workspace whose environment must select the group")
	environmentID := fs.String("environment", "", "environment of -workspace whose selection is checked")
	if err := fs.Parse(args); err != nil {
		return failEnvelope("reconcile", refuse("INVALID_ARGUMENT", "%v", err))
	}
	if *planPath == "" || len(observationPaths) == 0 || *target == "" {
		return failEnvelope("reconcile", refuse("INVALID_ARGUMENT", "reconcile needs -plan, at least one -observation and -target"))
	}
	selection, err := selectionFor(*workspaceRoot, *environmentID, groupTargets, groupImporters)
	if err != nil {
		return failEnvelope("reconcile", err)
	}
	plan, err := readPlanFile(*planPath)
	if err != nil {
		return failEnvelope("reconcile", err)
	}
	observations := make([]Observation, 0, len(observationPaths))
	for _, path := range observationPaths {
		observation, err := readObservationFile(path)
		if err != nil {
			return failEnvelope("reconcile", err)
		}
		observations = append(observations, observation)
	}
	report, err := Reconcile(plan, observations, *target)
	if err != nil {
		return failEnvelope("reconcile", err)
	}
	result := reconcileResult{Report: report, OutPath: *outPath, Selection: selectionString(selection)}
	if *outPath != "" {
		rawReport, encodeErr := canonicalJSON(report)
		if encodeErr != nil {
			return failEnvelope("reconcile", refuse("RECONCILE_ENCODE_FAILED", "%v", encodeErr))
		}
		if err := writeText(*outPath, string(rawReport)); err != nil {
			return failEnvelope("reconcile", err)
		}
	}
	return envelope{SchemaVersion: cliSchemaVersion, OK: true, Command: "reconcile", Result: result}
}

// reconcileResult wraps the report for the CLI envelope.
type reconcileResult struct {
	OutPath   string          `json:"outPath,omitempty"`
	Selection string          `json:"selection,omitempty"`
	Report    ReconcileReport `json:"report"`
}

// handleServeReconcile answers one protocol reconcile request. It decodes both
// documents from the request so a host can compose, import and compare in one
// session without writing files.
func handleServeReconcile(planRaw, observationRaw json.RawMessage, target string) (any, error) {
	plan, err := decodePlan(planRaw)
	if err != nil {
		return nil, err
	}
	if len(observationRaw) == 0 {
		return nil, refuse("REQUEST_OBSERVATION_MISSING", "request has no observation")
	}
	var observation Observation
	dec := json.NewDecoder(bytes.NewReader(observationRaw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&observation); err != nil {
		return nil, refuse("REQUEST_OBSERVATION_UNREADABLE", "decode the observation: %v", err)
	}
	if observation.Schema != ObservationSchema {
		return nil, refuse("REQUEST_OBSERVATION_SCHEMA_UNKNOWN", "observation schema is %q", observation.Schema)
	}
	return Reconcile(plan, []Observation{observation}, target)
}
