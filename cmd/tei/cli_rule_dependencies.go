package main

import (
	"encoding/json"
	"io"
	"strings"

	"tei/internal/core"
	"tei/internal/inspectoradapter"
	"tei/internal/operations"
)

const cliRuleDependencySchema = "tei.cli.inspect-rule-dependencies/v0"
const ruleDependencySubjectKind = "semantic-validation"

type cliRuleDependencyReport struct {
	SchemaVersion string                                     `json:"schemaVersion"`
	OK            bool                                       `json:"ok"`
	Result        *inspectoradapter.RuleDependencyProjection `json:"result,omitempty"`
	Error         *cliInspectionFailure                      `json:"error,omitempty"`
}

func ruleDependenciesJSONSelected(out io.Writer, root, world, kind, id, expected string, positional int) (int, error) {
	return ruleDependenciesJSONFromHost(out, inspectoradapter.NewLocalInspectorHost, root, world, kind, id, expected, positional)
}

func ruleDependenciesJSONFromHost(
	out io.Writer, compose func() (*inspectoradapter.LocalInspectorHost, error),
	root, world, kind, id, expected string, positional int,
) (int, error) {
	if !validRuleDependencyArguments(root, world, kind, id, positional) {
		return ruleDependenciesJSONWithService(out, root, world, kind, id, expected, positional, nil)
	}
	host, err := compose()
	if err != nil || host == nil {
		return ruleDependenciesJSONWithService(out, root, world, kind, id, expected, positional, nil)
	}
	selected, err := host.BindRuleDependencies(root)
	if err != nil {
		return ruleDependenciesJSONWithService(out, root, world, kind, id, expected, positional, nil)
	}
	return ruleDependenciesJSONWithService(out, root, world, kind, id, expected, positional, selected)
}

func validRuleDependencyArguments(root, world, kind, id string, positional int) bool {
	return root != "" && world == "" && kind == ruleDependencySubjectKind &&
		id != "" && strings.TrimSpace(id) == id && positional == 0
}

func ruleDependenciesJSONWithService(
	out io.Writer, root, world, kind, id, expected string, positional int,
	service inspectoradapter.RuleDependencyReader,
) (int, error) {
	report := cliRuleDependencyReport{SchemaVersion: cliRuleDependencySchema}
	fail := func(code, message string, exit int) (int, error) {
		report.Error = &cliInspectionFailure{Code: code, Message: message}
		return writeRuleDependencyReport(out, report, exit)
	}
	if !validRuleDependencyArguments(root, world, kind, id, positional) {
		return fail(resultCodeInvalidArgument, "rule dependencies require a workspace and exact semantic-validation subject", 2)
	}
	value, failure := inspectoradapter.ReadRuleDependencyProjection(service, core.CanonicalID(id), expected)
	if failure != nil {
		exit := 2
		switch failure.Code {
		case operations.InspectionNotFound, operations.InspectionAmbiguous:
			exit = 1
		}
		return fail(failure.Code, failure.Message, exit)
	}
	report.OK = true
	report.Result = value
	return writeRuleDependencyReport(out, report, 0)
}

func writeRuleDependencyReport(out io.Writer, report cliRuleDependencyReport, exitCode int) (int, error) {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(report); err != nil {
		return 2, err
	}
	return exitCode, nil
}
