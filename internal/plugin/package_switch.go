package plugin

import (
	"fmt"
	"sort"

	"tei/internal/environment"
)

// PackageSwitchSchemaVersion identifies the read-only switch projection produced
// by CheckPackageSwitch.
const PackageSwitchSchemaVersion = "tei.plugin-package.switch/v0"

// Switch findings. Each names one fact about moving from the current package to
// the target package in this environment. None of them performs the switch.
const (
	SwitchTargetRefused        = "SWITCH_TARGET_REFUSED"
	SwitchCurrentRefused       = "SWITCH_CURRENT_REFUSED"
	SwitchIdentityChanged      = "SWITCH_IDENTITY_CHANGED"
	SwitchSameBytes            = "SWITCH_SAME_BYTES"
	SwitchTargetNotAdoptable   = "SWITCH_TARGET_NOT_ADOPTABLE"
	SwitchCapabilityLost       = "SWITCH_CAPABILITY_LOST"
	SwitchPermissionAdded      = "SWITCH_PERMISSION_ADDED"
	SwitchDependencyChanged    = "SWITCH_DEPENDENCY_CHANGED"
	SwitchProviderChanged      = "SWITCH_PROVIDER_CHANGED"
	SwitchRestartRequired      = "SWITCH_RESTART_REQUIRED"
	SwitchRegenerationRequired = "SWITCH_REGENERATION_REQUIRED"
	SwitchDowngrade            = "SWITCH_DOWNGRADE"
)

// SwitchFindings lists every finding code in report order.
var SwitchFindings = []string{
	SwitchTargetRefused,
	SwitchCurrentRefused,
	SwitchIdentityChanged,
	SwitchSameBytes,
	SwitchTargetNotAdoptable,
	SwitchCapabilityLost,
	SwitchPermissionAdded,
	SwitchDependencyChanged,
	SwitchProviderChanged,
	SwitchRestartRequired,
	SwitchRegenerationRequired,
	SwitchDowngrade,
}

// SwitchFinding is one observed fact about the switch. Facts that block the
// switch and facts that merely describe it share one list because they share one
// cause; whether a finding blocks is a separate field, so a caller never has to
// infer it from the code.
type SwitchFinding struct {
	Code     string `json:"code"`
	Blocking bool   `json:"blocking"`
	Subject  string `json:"subject,omitempty"`
	Message  string `json:"message"`
}

// PackageSwitch is the read-only answer to "what changes if this environment
// moves from the current package to the target package".
type PackageSwitch struct {
	SchemaVersion string `json:"schemaVersion"`
	Environment   string `json:"environment"`
	// Current and Target are the two package identities. Which one is in force
	// after the switch is not decided here.
	Current string `json:"current,omitempty"`
	Target  string `json:"target,omitempty"`
	// Switchable reports that no blocking finding was observed. It is a statement
	// about the declarations and the resolver, not about a switch having run.
	Switchable bool `json:"switchable"`
	// CurrentDigest and TargetDigest identify the exact bytes compared. Equal
	// digests mean there is nothing to switch to.
	CurrentDigest string `json:"currentDigest,omitempty"`
	TargetDigest  string `json:"targetDigest,omitempty"`
	// CapabilitiesLost names capability kind/id pairs the current package
	// provides and the target does not. Losing one is blocking, because a caller
	// of that capability would stop resolving.
	CapabilitiesLost []string `json:"capabilitiesLost"`
	// PermissionsAdded names permissions the target requires and the current
	// package did not. They are reported, not granted.
	PermissionsAdded []string `json:"permissionsAdded"`
	// TargetTrust records the trust questions asked about the target package,
	// beside the switch answer rather than inside it: the switch question is
	// "what changes", not "is the target trustworthy", so TargetTrust never
	// moves Switchable. It is absent when no trust material was supplied.
	TargetTrust *PackageTrustFacts `json:"targetTrust,omitempty"`
	// Findings is the ordered list of observations.
	Findings []SwitchFinding `json:"findings"`
	// Rollback names what a return to the current package would still have to
	// face. A switch is not reversible by declaration alone when data or
	// capabilities moved.
	Rollback SwitchRollback `json:"rollback"`
	// Checked and NotChecked name the checks attempted and skipped.
	Checked    []string `json:"checked"`
	NotChecked []string `json:"notChecked"`
	// NotEstablished is the fixed ceiling of this projection.
	NotEstablished []string `json:"notEstablished"`
}

// SwitchRollback is what is known about returning to the current package.
type SwitchRollback struct {
	// DeclarationReversible reports that the current package's own declaration
	// still passes verification, so putting it back is a declaration-level
	// revert.
	DeclarationReversible bool `json:"declarationReversible"`
	// CapabilitiesLostOnRollback names capability kind/id pairs the target adds
	// and the current package does not have; a caller that adopted them would
	// lose them again on rollback.
	CapabilitiesLostOnRollback []string `json:"capabilitiesLostOnRollback"`
	// NotChecked names what would decide a real rollback and is not observable
	// here.
	NotChecked []string `json:"notChecked"`
}

// switchNotEstablished is reported with every result, including a clean one.
var switchNotEstablished = []string{
	"build-execution",
	"publication-or-origin",
	"publisher-signature",
	"contract-conformance",
	"consumer-adoption",
	"runtime-authority",
	"install-or-enable",
	"in-progress-invocation-version",
	"applied-data-migration-reversal",
}

// switchRollbackNotChecked names what a real rollback would need and this
// projection cannot see.
var switchRollbackNotChecked = []string{
	"data-written-by-the-target",
	"migration-applied-by-the-target",
	"external-effect-performed-by-the-target",
}

// CheckPackageSwitch compares two packages in one environment.
//
// Both packages are verified first. The target is then run through the existing
// adoption check, so "can this environment take the target at all" is answered
// once, by one implementation. What this adds on top is the comparison: which
// capabilities would be lost, which permissions would become newly required, and
// whether the declaration-level revert is still available.
//
// It deliberately does not decide which version an in-progress operation
// completes under (#6075) and does not decide whether an applied migration can
// be reversed (#6076). Both are named in NotEstablished rather than guessed.
func CheckPackageSwitch(current, target PackageVerification, catalog Catalog, env environment.Environment) PackageSwitch {
	out := PackageSwitch{
		SchemaVersion:    PackageSwitchSchemaVersion,
		Environment:      string(env.ID),
		CapabilitiesLost: []string{},
		PermissionsAdded: []string{},
		Findings:         []SwitchFinding{},
		Checked: []string{
			"current-byte-verification", "target-byte-verification",
			"target-adoption", "capability-diff", "permission-diff",
			"dependency-diff", "provider-diff", "rollback-declaration",
		},
		NotChecked: []string{
			"provider-binding-coverage",
			"workspace-declaration",
			"in-progress-invocation-version",
			"applied-data-migration-reversal",
		},
		NotEstablished: append([]string(nil), switchNotEstablished...),
		// The target's trust facts are reported beside the switch answer, read
		// from the target verification the caller completed with the material it
		// supplied. This function answers the switch question and never the trust
		// question.
		TargetTrust: projectTargetTrust(target),
		Rollback: SwitchRollback{
			NotChecked: append([]string(nil), switchRollbackNotChecked...),
		},
	}
	if current.Plugin != nil {
		out.Current = string(current.Plugin.ID) + "@" + current.Plugin.Version
	}
	if target.Plugin != nil {
		out.Target = string(target.Plugin.ID) + "@" + target.Plugin.Version
	}
	out.CurrentDigest = current.BytesDigest
	out.TargetDigest = target.BytesDigest

	// Byte-level refusal is reported for each side independently, because the
	// repair differs: a refused current package means the baseline is unknown, a
	// refused target means there is nothing trustworthy to switch to.
	if !current.Verified || current.Definition == nil {
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchCurrentRefused,
			Blocking: true,
			Subject:  out.Current,
			Message:  "the current package did not pass verification, so the baseline for this comparison is unknown",
		})
	}
	if !target.Verified || target.Definition == nil {
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchTargetRefused,
			Blocking: true,
			Subject:  out.Target,
			Message:  "the target package did not pass verification, so there is nothing trustworthy to switch to",
		})
	}
	if out.CurrentDigest != "" && out.CurrentDigest == out.TargetDigest {
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchSameBytes,
			Blocking: true,
			Subject:  out.Target,
			Message:  "the two packages are the same bytes; there is nothing to switch to",
		})
	}
	if current.Plugin != nil && target.Plugin != nil &&
		current.Plugin.ID != target.Plugin.ID {
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchIdentityChanged,
			Blocking: true,
			Subject:  out.Target,
			Message: fmt.Sprintf(
				"the packages name different plugins (%s and %s), so this is not a version switch",
				current.Plugin.ID, target.Plugin.ID),
		})
	}

	// A blocking byte or identity finding means the rest of the comparison would
	// be about values that are not trustworthy.
	if len(out.Findings) != 0 {
		sortSwitchFindings(out.Findings)
		out.Switchable = false
		out.Rollback.DeclarationReversible = current.Verified && current.Definition != nil
		return out
	}

	// The target must be adoptable in this environment. Reusing the adoption
	// check keeps one implementation of "can this environment take it".
	adoption := CheckPackageAdoption(target, catalog, env)
	for _, blocker := range adoption.Blockers {
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchTargetNotAdoptable,
			Blocking: true,
			Subject:  blocker.Subject,
			Message:  blocker.Code + ": " + blocker.Message,
		})
	}

	// Capabilities the current package provides and the target does not.
	lost := capabilitiesLost(current.Definition.Provides, target.Definition.Provides)
	out.CapabilitiesLost = append(out.CapabilitiesLost, lost...)
	for _, capability := range lost {
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchCapabilityLost,
			Blocking: true,
			Subject:  capability,
			Message:  "the target does not provide this capability, so a caller of it would stop resolving",
		})
	}
	// Capabilities the target adds: reported because a rollback would remove them
	// again.
	for _, added := range capabilitiesLost(target.Definition.Provides, current.Definition.Provides) {
		out.Rollback.CapabilitiesLostOnRollback = append(out.Rollback.CapabilitiesLostOnRollback, added)
	}

	// Permissions the target newly requires.
	for _, added := range permissionsAdded(current.Definition.Provides, target.Definition.Provides) {
		out.PermissionsAdded = append(out.PermissionsAdded, added)
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchPermissionAdded,
			Blocking: false,
			Subject:  added,
			Message:  "the target requires a permission the current package did not; the environment must already grant it",
		})
	}

	if !sameRequires(*current.Definition, *target.Definition) {
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchDependencyChanged,
			Blocking: false,
			Subject:  out.Target,
			Message:  "the target declares different runtime dependencies",
		})
	}
	if !sameProviders(*current.Definition, *target.Definition) {
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchProviderChanged,
			Blocking: false,
			Subject:  out.Target,
			Message:  "the target declares different capability providers",
		})
	}

	// An in-process plugin is not live until the host restarts, so the switch
	// always needs a restart for builtin runtimes.
	if target.Definition.Runtime.Kind == RuntimeBuiltin {
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchRestartRequired,
			Blocking: false,
			Subject:  out.Target,
			Message:  "an in-process plugin is not live until the host restarts; a hot apply is never claimed",
		})
	}
	// A different build plan or artifact means generation must run again.
	if current.BuildPlanFingerprint != "" && target.BuildPlanFingerprint != "" &&
		current.BuildPlanFingerprint != target.BuildPlanFingerprint {
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchRegenerationRequired,
			Blocking: false,
			Subject:  out.Target,
			Message:  "the build inputs moved, so a switch also requires regeneration",
		})
	}

	// A downgrade is a fact worth naming: the direction changes what a reader
	// expects from data written under the newer version.
	if current.Plugin != nil && target.Plugin != nil &&
		CompareVersion(target.Plugin.Version, current.Plugin.Version) < 0 {
		out.Findings = append(out.Findings, SwitchFinding{
			Code:     SwitchDowngrade,
			Blocking: false,
			Subject:  out.Target,
			Message:  "the target is an earlier version than the current package",
		})
	}

	out.Rollback.DeclarationReversible = true
	sortSwitchFindings(out.Findings)
	for _, f := range out.Findings {
		if f.Blocking {
			out.Switchable = false
			return out
		}
	}
	out.Switchable = true
	return out
}

func sortSwitchFindings(findings []SwitchFinding) {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Code != findings[j].Code {
			return findings[i].Code < findings[j].Code
		}
		return findings[i].Subject < findings[j].Subject
	})
}

// sameRequires reports whether two definitions declare the same runtime
// dependencies. It compares the normalized form so declaration order never
// makes two equal sets look different.
func sameRequires(a, b Definition) bool {
	left := NormalizeDefinition(a).Requires
	right := NormalizeDefinition(b).Requires
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

// sameProviders reports whether two definitions provide the same capability
// slots, ignoring the permissions attached to them (those are compared
// separately as a permission diff).
func sameProviders(a, b Definition) bool {
	return equalCapabilityKeys(a.Provides, b.Provides)
}

// equalCapabilityKeys compares two capability lists by kind and id only.
func equalCapabilityKeys(left, right []Capability) bool {
	leftKeys := capabilityKeys(left)
	rightKeys := capabilityKeys(right)
	if len(leftKeys) != len(rightKeys) {
		return false
	}
	for i := range leftKeys {
		if leftKeys[i] != rightKeys[i] {
			return false
		}
	}
	return true
}

// capabilityKeys returns the sorted capability keys of a list.
func capabilityKeys(capabilities []Capability) []string {
	out := make([]string, 0, len(capabilities))
	for _, c := range capabilities {
		out = append(out, capabilityKey(c))
	}
	sort.Strings(out)
	return out
}

// capabilitiesLost returns the capability keys present in from and absent from
// to, in a stable order.
func capabilitiesLost(from, to []Capability) []string {
	present := map[string]bool{}
	for _, c := range to {
		present[capabilityKey(c)] = true
	}
	var out []string
	seen := map[string]bool{}
	for _, c := range from {
		key := capabilityKey(c)
		if present[key] || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func capabilityKey(c Capability) string {
	return string(c.Kind) + " " + string(c.ID)
}

// permissionsAdded returns the permission keys the target requires and the
// current package did not require for the same capability.
func permissionsAdded(from, to []Capability) []string {
	required := map[string]bool{}
	for _, c := range from {
		key := capabilityKey(c)
		for _, p := range c.Permissions {
			required[key+" "+p.Key()] = true
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, c := range to {
		key := capabilityKey(c)
		for _, p := range c.Permissions {
			full := key + " " + p.Key()
			if required[full] || seen[full] {
				continue
			}
			seen[full] = true
			out = append(out, full)
		}
	}
	sort.Strings(out)
	return out
}

// projectTargetTrust reports the target's trust facts, or nil when the caller
// asked nothing: a trust question nobody asked is not answered here.
func projectTargetTrust(target PackageVerification) *PackageTrustFacts {
	if target.Signature == nil {
		return nil
	}
	facts := ProjectPackageTrustFacts(target.Signature)
	return &facts
}
