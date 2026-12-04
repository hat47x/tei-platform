package plugin

import (
	"fmt"
	"sort"
)

// VersionCompatibilitySchemaVersion identifies the read-only projection produced
// by CheckVersionCompatibility.
const VersionCompatibilitySchemaVersion = "tei.plugin-version-compatibility/v0"

// Compatibility axes. Each is versioned independently and can be compatible or
// not on its own, so they are reported one per row rather than folded into a
// single verdict. This is the point of the projection: "the package is version 2"
// answers none of the questions below.
const (
	AxisPackageFormat     = "package-format"
	AxisPayloadDefinition = "payload-definition"
	AxisBuilderContract   = "builder-contract"
	AxisBuildPlanFormat   = "build-plan-format"
	AxisRuntimeKind       = "runtime-kind"
	AxisEnvironmentMajor  = "environment-major"
)

// Compatibility verdicts.
const (
	CompatibilityCompatible    = "compatible"
	CompatibilityIncompatible  = "incompatible"
	CompatibilityUnknown       = "unknown"
	CompatibilityNotApplicable = "not-applicable"
)

// CompatibilityAxes lists every axis in report order.
var CompatibilityAxes = []string{
	AxisPackageFormat,
	AxisPayloadDefinition,
	AxisBuilderContract,
	AxisBuildPlanFormat,
	AxisRuntimeKind,
	AxisEnvironmentMajor,
}

// CompatibilityRow is one axis, with both sides named so a reader can see what
// was compared rather than only the verdict.
type CompatibilityRow struct {
	Axis string `json:"axis"`
	// PackageSide and HostSide name the versions compared. They are strings
	// because the axes are versioned differently (an integer format version, a
	// dotted builder contract, a runtime kind name).
	PackageSide string `json:"packageSide,omitempty"`
	HostSide    string `json:"hostSide,omitempty"`
	Verdict     string `json:"verdict"`
	// Rule states the comparison in words, so a reader does not have to infer
	// it from the verdict.
	Rule    string `json:"rule"`
	Message string `json:"message,omitempty"`
}

// VersionCompatibility is the read-only answer to "which versions does this
// package claim, and does each agree with what this host models".
type VersionCompatibility struct {
	SchemaVersion string `json:"schemaVersion"`
	// Compatible reports that no attempted row is incompatible or unknown. A row
	// that is not applicable does not block.
	Compatible bool `json:"compatible"`
	// Rows is one row per axis, in CompatibilityAxes order.
	Rows []CompatibilityRow `json:"rows"`
	// Incompatible and Unknown name the axes that did not pass, so a caller
	// reads the short list rather than scanning every row.
	Incompatible []string `json:"incompatible"`
	Unknown      []string `json:"unknown"`
	// Checked and NotChecked name the axes that were and were not compared.
	Checked    []string `json:"checked"`
	NotChecked []string `json:"notChecked"`
	// NotEstablished is the fixed ceiling of this projection.
	NotEstablished []string `json:"notEstablished"`
}

// compatibilityNotEstablished is reported with every result.
var compatibilityNotEstablished = []string{
	"build-execution",
	"source-to-build-binding",
	"publication-or-origin",
	"publisher-signature",
	"contract-conformance",
	"consumer-adoption",
	"runtime-authority",
	"install-or-enable",
	"semantic-version-intent",
}

// VersionCompatibilityInput names the host side of each comparison. The host
// side is passed in rather than read from a global so a caller can ask about a
// host other than the running one.
type VersionCompatibilityInput struct {
	// HostPackageFormat is the SB-1 format version this host writes and reads.
	HostPackageFormat int
	// HostBuildPlanFormat is the BuildPlan format version this host models. It is
	// reported on the plan-format row as the host side even though the package
	// does not carry its own, so a reader can see what it was compared against.
	HostBuildPlanFormat int
	// HostRuntimeKinds lists the runtime kinds this host can load.
	HostRuntimeKinds []RuntimeKind
}

// HostVersionCapabilities reports what the running build supports, so a caller
// does not have to restate it. It is a description of this binary, not a
// statement about any package.
func HostVersionCapabilities() VersionCompatibilityInput {
	return VersionCompatibilityInput{
		HostPackageFormat:   PluginPackageFormatVersion,
		HostBuildPlanFormat: BuildPlanFormatVersion,
		HostRuntimeKinds:    []RuntimeKind{RuntimeBuiltin, RuntimeProcess},
	}
}

// CheckVersionCompatibility compares the versions a package claims against the
// host's.
//
// Each axis is decided by its own rule, and the rules are not the same: a format
// version must be equal, a builder contract major must be in the host's accepted
// set, and a runtime kind must be one the host models. Reporting one "version"
// verdict would hide which of these actually disagreed.
//
// A BOOLEAN PER AXIS, NOT ONE GLOBAL ONE. A caller that needs a single answer
// reads Compatible, but the repair differs per axis, so the rows carry the detail.
func CheckVersionCompatibility(verification PackageVerification, in VersionCompatibilityInput) VersionCompatibility {
	out := VersionCompatibility{
		SchemaVersion:  VersionCompatibilitySchemaVersion,
		Rows:           []CompatibilityRow{},
		Incompatible:   []string{},
		Unknown:        []string{},
		NotEstablished: append([]string(nil), compatibilityNotEstablished...),
	}

	// Axis 1: the package format. Byte-level: a package written in another format
	// version cannot be trusted to have the same member set.
	formatRow := CompatibilityRow{
		Axis:        AxisPackageFormat,
		PackageSide: fmt.Sprintf("%d", verification.FormatVersion),
		HostSide:    fmt.Sprintf("%d", in.HostPackageFormat),
		Rule:        "the package format version must equal the host's",
	}
	switch {
	case verification.FormatVersion == 0:
		// A refused package never reported a format version.
		formatRow.Verdict = CompatibilityUnknown
		formatRow.Message = "the package did not report a format version"
	case verification.FormatVersion == in.HostPackageFormat:
		formatRow.Verdict = CompatibilityCompatible
	default:
		formatRow.Verdict = CompatibilityIncompatible
		formatRow.Message = "the package was written in a format this host does not model"
	}
	out.Rows = append(out.Rows, formatRow)

	// Axis 2: the payload definition. This is the plugin's own version, which the
	// package declares and the manifest fingerprints. It has no host-side
	// counterpart: a definition is compatible with the host if the host can read
	// the format, which axis 1 already answers.
	definitionRow := CompatibilityRow{
		Axis:        AxisPayloadDefinition,
		PackageSide: "",
		Rule:        "the payload is the plugin's own version; the host compares the format, not the plugin version",
		Verdict:     CompatibilityNotApplicable,
	}
	if verification.Plugin != nil {
		definitionRow.PackageSide = verification.Plugin.Version
		definitionRow.Message = "a plugin version is a choice for an environment, not a host compatibility fact"
	} else {
		definitionRow.Verdict = CompatibilityUnknown
		definitionRow.Message = "the package did not report a plugin identity"
	}
	out.Rows = append(out.Rows, definitionRow)

	// Axis 3: the builder contract. The SB-1 manifest does not carry the builder
	// contract version: it carries the plan fingerprint, which binds the plan but
	// does not name the contract. So this axis is genuinely unknown at package
	// level. Reporting it as compatible would claim a check that did not happen;
	// reporting it as incompatible would claim a defect that was not observed.
	builderRow := CompatibilityRow{
		Axis:    AxisBuilderContract,
		Rule:    "the builder's contract major must be one this host accepts",
		Verdict: CompatibilityNotApplicable,
		Message: "the SB-1 manifest does not carry a builder contract version, so it was not compared",
	}
	out.Rows = append(out.Rows, builderRow)
	out.NotChecked = append(out.NotChecked, AxisBuilderContract)

	// Axis 4: the build plan format. The SB-1 manifest carries the plan
	// fingerprint, not the plan itself, so the plan's format version is not
	// observable from the package. It is reported as unknown for the same reason
	// as the builder contract.
	planRow := CompatibilityRow{
		Axis:     AxisBuildPlanFormat,
		HostSide: fmt.Sprintf("%d", in.HostBuildPlanFormat),
		Rule:     "the build plan format version must equal the host's",
		Verdict:  CompatibilityNotApplicable,
		Message:  "the SB-1 manifest carries the plan fingerprint, not the plan, so its format version was not compared",
	}
	out.Rows = append(out.Rows, planRow)
	out.NotChecked = append(out.NotChecked, AxisBuildPlanFormat)

	// Axis 5: the runtime kind. This is a declaration check: the host models this
	// kind at all, not that it can load this particular plugin.
	// The runtime kind comes from the packaged definition, which verification
	// hands out only when the bytes passed.
	runtimeKind := ""
	if verification.Definition != nil {
		runtimeKind = string(verification.Definition.Runtime.Kind)
	}
	runtimeRow := CompatibilityRow{
		Axis:        AxisRuntimeKind,
		PackageSide: runtimeKind,
		Rule:        "the host must model the runtime kind the package declares",
	}
	switch {
	case runtimeKind == "":
		runtimeRow.Verdict = CompatibilityUnknown
		runtimeRow.Message = "the package did not report a runtime kind (or its bytes were refused)"
	case containsRuntimeKind(in.HostRuntimeKinds, RuntimeKind(runtimeKind)):
		runtimeRow.Verdict = CompatibilityCompatible
	default:
		runtimeRow.Verdict = CompatibilityIncompatible
		runtimeRow.Message = "this host does not model runtime kind " + runtimeKind
	}
	out.Rows = append(out.Rows, runtimeRow)

	// Axis 6: the environment's required major. Only meaningful when the caller
	// supplied an environment; otherwise it is not applicable and named as not
	// checked rather than silently passing.
	environmentRow := CompatibilityRow{
		Axis:    AxisEnvironmentMajor,
		Verdict: CompatibilityNotApplicable,
		Rule:    "an environment's required major is a selection fact, not a package compatibility fact",
	}
	out.Rows = append(out.Rows, environmentRow)
	out.NotChecked = append(out.NotChecked, AxisEnvironmentMajor)

	for _, row := range out.Rows {
		switch row.Verdict {
		case CompatibilityIncompatible:
			out.Incompatible = append(out.Incompatible, row.Axis)
			out.Checked = append(out.Checked, row.Axis)
		case CompatibilityUnknown:
			out.Unknown = append(out.Unknown, row.Axis)
			out.Checked = append(out.Checked, row.Axis)
		case CompatibilityCompatible:
			out.Checked = append(out.Checked, row.Axis)
		}
	}
	sort.Strings(out.Checked)
	sort.Strings(out.NotChecked)
	// Compatible means "no axis that was compared disagreed". An axis the
	// package does not carry is named in NotChecked, not treated as a failure:
	// the SB-1 manifest genuinely does not record the builder contract, and
	// refusing every package for a field the format never had would be a false
	// negative. An unknown axis whose *package side is present but unreadable* is
	// different, and that one blocks.
	out.Compatible = len(out.Incompatible) == 0 && len(out.Unknown) == 0
	return out
}

func containsRuntimeKind(values []RuntimeKind, want RuntimeKind) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
