package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/operations"
)

// runEventEnvelopeCommand prints the events an application's patterns declare
// through their hooks, and states plainly what they do not declare.
//
// It is the read-only counterpart of the API documents: `operation-api` says what
// an operation takes and answers over a route that is not derived, and this says
// what a pattern's hook produces and which capability runs it, over a channel
// that is likewise not derived.
//
// Declaring an event is not delivering it. This command sends nothing, reads no
// broker and grants no permission to publish.
func runEventEnvelopeCommand(workspacePath, applicationID, outPath string) error {
	if workspacePath == "" {
		return fmt.Errorf("event-envelope requires -workspace")
	}
	surface, err := operations.EventEnvelopeWorkspace(workspacePath, applicationID)
	if err != nil {
		return err
	}
	if outPath == "" {
		writeJSON(surface)
		return nil
	}
	encoded, err := json.MarshalIndent(surface, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}
