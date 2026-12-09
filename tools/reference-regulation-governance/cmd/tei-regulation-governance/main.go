// Command tei-regulation-governance runs the read-only regulation-governance
// reference: it reads a TEI Workspace and one JSON packet and answers one of
// evaluate, impact, preflight or lifecycle. It writes nothing.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	reggov "tei/tools/reference-regulation-governance"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type envelope struct {
	SchemaVersion string   `json:"schemaVersion"`
	OK            bool     `json:"ok"`
	Mode          string   `json:"mode,omitempty"`
	Result        any      `json:"result,omitempty"`
	Error         *failure `json:"error,omitempty"`
}

func emit(out io.Writer, mode string, result any) int {
	response := envelope{SchemaVersion: reggov.Version, OK: true, Mode: mode, Result: result}
	if err := writeJSON(out, response); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return 0
}

func emitFailure(out io.Writer, mode, code, message string) int {
	response := envelope{SchemaVersion: reggov.Version, OK: false, Mode: mode, Error: &failure{Code: code, Message: message}}
	if err := writeJSON(out, response); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return 2
}

func writeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func run(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("tei-regulation-governance", flag.ContinueOnError)
	fs.SetOutput(errOut)
	workspacePath := fs.String("workspace", "", "the TEI Workspace that states the governance model")
	inputPath := fs.String("input", "", "the JSON packet to read")
	mode := fs.String("mode", "evaluate", "evaluate, impact, preflight or lifecycle")
	if err := fs.Parse(args); err != nil {
		return emitFailure(out, "", "INVALID_ARGUMENT", err.Error())
	}
	if fs.NArg() != 0 {
		return emitFailure(out, "", "INVALID_ARGUMENT", fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	switch *mode {
	case "evaluate", "impact", "preflight", "lifecycle":
	default:
		return emitFailure(out, *mode, "MODE_UNKNOWN", fmt.Sprintf("mode %q is not evaluate, impact, preflight or lifecycle", *mode))
	}
	if *inputPath == "" {
		return emitFailure(out, *mode, "INPUT_MISSING", "-input states no packet to read")
	}
	packet, err := readPacket(*inputPath)
	if err != nil {
		return emitFailure(out, *mode, "PACKET_UNREADABLE", err.Error())
	}
	if problems := reggov.CheckPacket(packet); len(problems) > 0 {
		return emitFailure(out, *mode, problems[0].Code, problems[0].Message)
	}

	if *mode == "lifecycle" {
		report, err := reggov.Lifecycle(packet)
		if err != nil {
			return emitModeError(out, *mode, err)
		}
		return emit(out, *mode, report)
	}

	if *workspacePath == "" {
		return emitFailure(out, *mode, "WORKSPACE_MISSING", fmt.Sprintf("%s requires -workspace: the model states the decision tables the run asks", *mode))
	}
	model, err := reggov.LoadModel(*workspacePath)
	if err != nil {
		return emitModeError(out, *mode, err)
	}
	switch *mode {
	case "evaluate":
		report, err := reggov.Evaluate(model, packet)
		if err != nil {
			return emitModeError(out, *mode, err)
		}
		return emit(out, *mode, report)
	case "impact", "preflight":
		if packet.Change == nil {
			return emitFailure(out, *mode, "CHANGE_MISSING", "the packet states no change to analyse")
		}
		if *mode == "impact" {
			report, err := reggov.Impact(model, packet, *packet.Change)
			if err != nil {
				return emitModeError(out, *mode, err)
			}
			return emit(out, *mode, report)
		}
		report, err := reggov.Preflight(model, packet, *packet.Change)
		if err != nil {
			return emitModeError(out, *mode, err)
		}
		return emit(out, *mode, report)
	}
	return emitFailure(out, *mode, "MODE_UNKNOWN", "mode "+*mode+" is not implemented")
}

func emitModeError(out io.Writer, mode string, err error) int {
	var problem reggov.Problem
	if errors.As(err, &problem) {
		return emitFailure(out, mode, problem.Code, problem.Message)
	}
	return emitFailure(out, mode, "MODE_FAILED", err.Error())
}

func readPacket(path string) (reggov.Packet, error) {
	encoded, err := os.ReadFile(path)
	if err != nil {
		return reggov.Packet{}, err
	}
	var packet reggov.Packet
	if err := json.Unmarshal(encoded, &packet); err != nil {
		return reggov.Packet{}, fmt.Errorf("%s is not a regulation-governance packet: %w", path, err)
	}
	return packet, nil
}
