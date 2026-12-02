package main

import (
	"encoding/json"
	"errors"
	"io"
	"strings"

	"tei/internal/core"
	"tei/internal/inspectoradapter"
	"tei/internal/operations"
	"tei/internal/semantic"
)

const cliRuleDependencySchema = "tei.cli.inspect-rule-dependencies/v0"
const ruleDependencySubjectKind = "semantic-validation"

// This is a local CLI projection, not an authorization decision. Do not serialize the internal Inspector
// response (including Canonical, OperatorDeclaration and Host observations).
type cliRuleDependencyResult struct {
	Effect              string                   `json:"effect"`
	Reads               semantic.RuleDirectReads `json:"reads"`
	SourcePath          string                   `json:"sourcePath"`
	SourceLine          int                      `json:"sourceLine"`
	ModelRevision       string                   `json:"modelRevision"`
	SnapshotFingerprint string                   `json:"snapshotFingerprint"`
	DependencyScope     string                   `json:"dependencyScope"`
	TransitiveStatus    string                   `json:"transitiveStatus"`
	AuthorityLimits     []string                 `json:"authorityLimits"`
}

type cliRuleDependencyReport struct {
	SchemaVersion string                   `json:"schemaVersion"`
	OK            bool                     `json:"ok"`
	Result        *cliRuleDependencyResult `json:"result,omitempty"`
	Error         *cliInspectionFailure    `json:"error,omitempty"`
}

type cliRuleDependencyService interface {
	Read(core.CanonicalID, string) (operations.RuleDependencyInspection, error)
}

var _ cliRuleDependencyService = (*inspectoradapter.SelectedRuleDependencies)(nil)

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
	service cliRuleDependencyService,
) (int, error) {
	report := cliRuleDependencyReport{SchemaVersion: cliRuleDependencySchema}
	fail := func(code, message string, exit int) (int, error) {
		report.Error = &cliInspectionFailure{Code: code, Message: message}
		return writeRuleDependencyReport(out, report, exit)
	}
	if !validRuleDependencyArguments(root, world, kind, id, positional) {
		return fail(resultCodeInvalidArgument, "rule dependencies require a workspace and exact semantic-validation subject", 2)
	}
	if service == nil {
		return fail("INSPECTION_PROVIDER_UNAVAILABLE", "the selected rule dependency service is unavailable", 2)
	}
	ruleID := core.CanonicalID(id)
	value, err := service.Read(ruleID, expected)
	if err != nil {
		// Even a classified Provider error can contain private text. Never
		// forward its message, underlying error, or an unrecognized code.
		var inspection *operations.InspectionError
		if errors.As(err, &inspection) && inspection != nil {
			switch inspection.Code {
			case operations.InspectionNotFound, operations.InspectionAmbiguous:
				return fail(inspection.Code, "rule dependency inspection reported "+inspection.Code, 1)
			case operations.InspectionInvalidSubject, operations.InspectionStaleSnapshot, operations.InspectionSnapshotUnsupported:
				return fail(inspection.Code, "rule dependency inspection reported "+inspection.Code, 2)
			}
		}
		return fail("INSPECTION_FAILED", "rule dependency inspection failed", 2)
	}
	if err := operations.ValidateRuleDependencyProjection(ruleID, value); err != nil {
		return fail("INSPECTION_PROVIDER_INVALID", "rule dependency service returned an inconsistent projection", 2)
	}
	if err := operations.CheckInspectionSnapshot(value.Inspection.WorldFingerprint, value.Inspection.SourceIndexFingerprint, expected); err != nil {
		return fail(operations.InspectionStaleSnapshot, "rule dependency inspection reported STALE_SNAPSHOT", 2)
	}
	report.OK = true
	report.Result = &cliRuleDependencyResult{
		Effect:              "read-only",
		Reads:               value.Direct.Reads,
		SourcePath:          value.Direct.Declaration.ArtifactPath,
		SourceLine:          value.Direct.Declaration.Range.Start.Line,
		ModelRevision:       value.ModelRevision,
		SnapshotFingerprint: value.Inspection.SnapshotFingerprint,
		DependencyScope:     value.DependencyScope,
		TransitiveStatus:    value.TransitiveStatus,
		AuthorityLimits:     operations.InspectionAuthorityLimits(),
	}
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
