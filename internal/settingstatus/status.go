// Package settingstatus reconciles a Workspace's declared settings with one
// deployment's configuration observation.
//
// The declaration states the structure of environment-owned settings: name,
// type, required and secret. It states no values. This package takes that
// structure and a deployment's observed configuration (name -> stated, with the
// value texts redacted) and answers one operational question: would the startup
// check pass for this deployment, and if not, which declared rules are broken.
//
// It does not re-derive the rules: the same internal/settingstartup check the
// generated application runs is executed. It does not echo a value, does not
// read an environment variable itself, and does not change the deployment or
// the declaration. A difference here is a finding for an operator, not a
// start or a refusal of the deployment.
package settingstatus

import (
	"sort"

	"tei/internal/settingsenv"
	"tei/internal/settingstartup"
)

// FindingKind classifies one declared rule the deployment's configuration
// breaks.
type FindingKind string

const (
	// FindingMissingRequired means the deployment states no value for a setting
	// the declaration marks required. The generated application would refuse to
	// start.
	FindingMissingRequired FindingKind = "missing-required"
	// FindingSecretStatedNonSecretly means the deployment stated a secret while
	// declaring a delivery channel that may not carry one. The generated
	// application would refuse to start.
	FindingSecretStatedNonSecretly FindingKind = "secret-stated-non-secretly"
	// FindingDuplicateDeclaration means one setting or sheet is declared twice.
	// That is a declaration defect, not a deployment one.
	FindingDuplicateDeclaration FindingKind = "duplicate-setting-declaration"
	// FindingCheckUnreadable means the startup check itself could not run
	// against the declaration (for example an operation sheet's cadence could
	// not be read). It is a declaration defect; no deployment rule was checked.
	FindingCheckUnreadable FindingKind = "settings-check-unreadable"
	// FindingUndeclaredValue names a value the deployment states for a name no
	// sheet declares. The startup check ignores these by default; the finding is
	// reachable only when a caller collects them.
	FindingUndeclaredValue FindingKind = "undeclared-value"
)

// Finding is one declared rule the observed deployment configuration breaks.
// It names the sheet and setting, never a value.
type Finding struct {
	Kind    FindingKind `json:"kind"`
	Sheet   string      `json:"sheet,omitempty"`
	Setting string      `json:"setting,omitempty"`
	// Detail states the rule, not the value.
	Detail string `json:"detail,omitempty"`
}

// DeclaredSummary counts the declaration this check read.
type DeclaredSummary struct {
	DesignSheets       int `json:"designSheets"`
	OperationSheets    int `json:"operationSheets"`
	EnvironmentSheets  int `json:"environmentSheets"`
	EnvironmentSetting int `json:"environmentSettings"`
}

// ObservedSummary counts the deployment configuration observation. Values are
// never carried here; only names and counts are.
type ObservedSummary struct {
	// Stated is the number of names the observation states.
	Stated int `json:"stated"`
	// Declared is how many of those names a sheet declares.
	Declared int `json:"declared"`
	// Undeclared names values for which no sheet declares a setting. They are
	// listed, not refused: one deployment commonly carries values for several
	// applications.
	Undeclared []string `json:"undeclared"`
	// UndeclaredNote explains why undeclared values are not a refusal.
	UndeclaredNote string `json:"undeclaredNote"`
}

// Status values for Report.
const (
	// StatusResolved means the startup check passed for the observed
	// configuration: every declared required value is stated and every stated
	// secret may travel through the declared channel.
	StatusResolved = "resolved"
	// StatusRefused means at least one declared rule is broken.
	StatusRefused = "refused"
	// StatusNothingToCheck means the Workspace declares no environment-owned
	// settings, so the deployment has nothing to supply.
	StatusNothingToCheck = "nothing-to-check"
	// StatusUnchecked means no Workspace was observed, so the check did not
	// run. It is not a pass.
	StatusUnchecked = "unchecked"
)

// Input is the observation one check reads.
type Input struct {
	// Startup is the declaration projection the startup check reads.
	Startup settingstartup.Input
	// Values supplies the deployment's stated names. Its texts are redacted by
	// the caller: only presence is read here.
	Values settingsenv.Source
	// SecretDelivery is the channel the deployment declared for secrets. The
	// empty value means none was declared.
	SecretDelivery settingsenv.SecretDelivery
	// ObservedNames is every name the observation states, so undeclared values
	// can be listed without asking the Source to enumerate.
	ObservedNames []string
	// DeclaredNames is every setting name the Workspace declares across all
	// sheets, so an observed name is judged against the whole declaration.
	DeclaredNames map[string]bool
}

// Report is the reconciliation one deployment's observation gets.
type Report struct {
	Status   string          `json:"status"`
	Declared DeclaredSummary `json:"declared"`
	Observed ObservedSummary `json:"observed"`
	Findings []Finding       `json:"findings"`
	Note     string          `json:"note"`
	// Unchecked names what this read did not establish.
	Unchecked []string `json:"unchecked"`
}

// Check runs the startup settings check against one deployment observation and
// states the findings. It writes nothing and changes nothing.
func Check(in Input) Report {
	report := Report{
		Declared: DeclaredSummary{
			DesignSheets:      in.Startup.DesignSheets,
			OperationSheets:   in.Startup.OperationSheets,
			EnvironmentSheets: len(in.Startup.EnvironmentSheets),
		},
		Observed: ObservedSummary{
			Stated:         len(in.ObservedNames),
			Undeclared:     []string{},
			UndeclaredNote: "values for names no sheet declares are listed, not refused: one deployment may carry values for several applications",
		},
		Findings: []Finding{},
		Note:     "the startup settings check ran against the configuration this caller observed; it does not read the deployment itself, does not echo a value, and does not decide that a finding is an incident",
		Unchecked: []string{
			"whether the deployment's own environment actually holds these values",
			"whether a stated value has the type the declaration names (this read checks presence and channel, not type)",
			"whether secret values match a secret manager's stored secret",
			"whether the generated application started or served with this configuration",
			"which further rules would also fail when a required value is missing: the startup check reports the missing-required refusal before the other failures",
		},
	}
	for _, sheet := range in.Startup.EnvironmentSheets {
		report.Declared.EnvironmentSetting += len(sheet.Settings)
	}

	// One undeclared listing, from the caller's observation against the whole
	// declaration. This is not part of the startup check: the check judges the
	// values a sheet declares.
	seen := map[string]bool{}
	for _, name := range in.ObservedNames {
		if seen[name] {
			continue
		}
		seen[name] = true
		if in.DeclaredNames[name] {
			report.Observed.Declared++
			continue
		}
		report.Observed.Undeclared = append(report.Observed.Undeclared, name)
	}
	sort.Strings(report.Observed.Undeclared)

	if !in.Startup.Loaded {
		report.Status = StatusUnchecked
		report.Note = "no Workspace was observed, so the startup settings check did not run; this is not a pass"
		return report
	}
	if len(in.Startup.EnvironmentSheets) == 0 {
		report.Status = StatusNothingToCheck
		report.Note = "the Workspace declares no environment-owned setting, so the deployment has nothing to supply"
		return report
	}

	_, err := settingstartup.Run(in.Startup, settingstartup.Options{
		Source:         in.Values,
		SecretDelivery: in.SecretDelivery,
	})
	if err != nil {
		failures := settingsenv.Failures(err)
		for _, failure := range failures {
			report.Findings = append(report.Findings, findingForFailure(failure))
		}
		if len(report.Findings) == 0 {
			// The check could not read the declaration itself. The error text
			// names the declaration, and settings errors carry no value.
			report.Findings = append(report.Findings, Finding{
				Kind:   FindingCheckUnreadable,
				Detail: err.Error(),
			})
		}
		report.Status = StatusRefused
		sortFindings(report.Findings)
		return report
	}
	report.Status = StatusResolved
	return report
}

func findingForFailure(failure settingsenv.Failure) Finding {
	kind := FindingKind(string(failure.Code))
	switch failure.Code {
	case settingsenv.FailureMissingRequired:
		kind = FindingMissingRequired
	case settingsenv.FailureSecretStatedNonSecretly:
		kind = FindingSecretStatedNonSecretly
	case settingsenv.FailureDuplicate:
		kind = FindingDuplicateDeclaration
	case settingsenv.FailureUndeclared:
		kind = FindingUndeclaredValue
	}
	return Finding{
		Kind:    kind,
		Sheet:   string(failure.Sheet),
		Setting: failure.Setting,
		Detail:  failure.Detail,
	}
}

func sortFindings(findings []Finding) {
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Kind != findings[j].Kind {
			return findings[i].Kind < findings[j].Kind
		}
		if findings[i].Sheet != findings[j].Sheet {
			return findings[i].Sheet < findings[j].Sheet
		}
		return findings[i].Setting < findings[j].Setting
	})
}
