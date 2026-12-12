package plugin

import (
	"sort"

	"tei/internal/environment"
)

// PackageConformanceSchemaVersion identifies the read-only conformance report
// produced by CheckPackageConformance.
const PackageConformanceSchemaVersion = "tei.plugin-package.conformance/v0"

// Conformance stages. The order is the order a caller should act in: fix the
// bytes, then the declaration, then the environment fit.
const (
	ConformanceStageBytes       = "bytes"
	ConformanceStageSignature   = "signature"
	ConformanceStageDeclaration = "declaration"
	ConformanceStageEnvironment = "environment"
	ConformanceStageComparison  = "comparison"
)

// Conformance verdicts. A stage that was not attempted reports StageNotAttempted
// rather than passing by default.
const (
	ConformancePassed        = "passed"
	ConformanceFailed        = "failed"
	ConformanceNotAttempted  = "not-attempted"
	ConformanceNotApplicable = "not-applicable"
)

// ConformanceCheck is one stage of the report. It carries the finding codes from
// the projection it reuses, never a new vocabulary, so a caller who already
// reads PACKAGE_*, ADOPTION_* or SWITCH_* does not learn a second one.
type ConformanceCheck struct {
	Stage   string `json:"stage"`
	Verdict string `json:"verdict"`
	// Codes are the refusal codes the underlying projection reported for this
	// stage, in its own vocabulary.
	Codes []string `json:"codes"`
	// Summary is one line a reader can act on.
	Summary string `json:"summary"`
}

// PackageConformance is the single read-only answer to "is this package, as
// declared, fit for this environment".
//
// It is a *composition* of the four projections that already exist. It adds no
// new refusal vocabulary and no new rule: each stage delegates to the projection
// that owns that question, and the report only orders the stages and states the
// ceiling once. That is deliberate — a fifth checker with its own codes would be
// a fifth thing to keep in agreement.
type PackageConformance struct {
	SchemaVersion string `json:"schemaVersion"`
	Environment   string `json:"environment"`
	Plugin        string `json:"plugin,omitempty"`
	Version       string `json:"version,omitempty"`
	// Conformant reports that every attempted stage passed. It is a statement
	// about bytes, declarations and resolver fit, not about publication,
	// signature, meaning or runtime.
	Conformant bool `json:"conformant"`
	// Stages is the ordered list of stage results. A caller reads it top-down:
	// the first failed stage is the one to fix.
	Stages []ConformanceCheck `json:"stages"`
	// FirstFailure names the stage that must be fixed first, or is empty when
	// every attempted stage passed.
	FirstFailure string `json:"firstFailure,omitempty"`
	// Checked and NotChecked name the stages attempted and skipped.
	Checked    []string `json:"checked"`
	NotChecked []string `json:"notChecked"`
	// NotEstablished is the fixed ceiling of this report. It is the union of the
	// ceilings of the projections it composes, deduplicated and sorted.
	NotEstablished []string `json:"notEstablished"`
}

// CheckPackageConformance composes the existing projections into one ordered
// report.
//
// current may be nil: the declaration and environment stages are what a
// first-time adopter needs, and the comparison stage is not applicable without a
// baseline. Passing a current package adds the switch comparison stage.
func CheckPackageConformance(
	verification PackageVerification,
	current *PackageVerification,
	catalog Catalog,
	env environment.Environment,
) PackageConformance {
	out := PackageConformance{
		SchemaVersion: PackageConformanceSchemaVersion,
		Environment:   string(env.ID),
		Stages:        []ConformanceCheck{},
	}
	if verification.Plugin != nil {
		out.Plugin = string(verification.Plugin.ID)
		out.Version = verification.Plugin.Version
	}

	// Stage 1: the bytes. Reuses the verification's own findings.
	bytesStage := ConformanceCheck{Stage: ConformanceStageBytes, Codes: []string{}}
	for _, finding := range verification.Findings {
		bytesStage.Codes = append(bytesStage.Codes, finding.Code)
	}
	if verification.Verified {
		bytesStage.Verdict = ConformancePassed
		bytesStage.Summary = "the bytes are a canonical SB-1 package whose declared fingerprints agree"
	} else {
		bytesStage.Verdict = ConformanceFailed
		bytesStage.Summary = "the package bytes were refused; nothing below can be trusted until this passes"
	}
	out.Stages = append(out.Stages, bytesStage)
	out.Checked = append(out.Checked, ConformanceStageBytes)

	// Stage 1.5: the publisher signature. It sits after the bytes and before the
	// declaration: a signature over non-canonical bytes means nothing, and a
	// package whose key is unusable must not have its declaration read as fit
	// first. The stage reuses the signature evidence's own refusal codes, so the
	// report adds no vocabulary.
	signatureStage := ConformanceCheck{Stage: ConformanceStageSignature, Codes: []string{}}
	if !verification.Verified {
		signatureStage.Verdict = ConformanceNotAttempted
		signatureStage.Summary = "not checked, because the bytes were refused"
		out.NotChecked = append(out.NotChecked, ConformanceStageSignature)
	} else if verification.Signature == nil {
		signatureStage.Verdict = ConformanceNotAttempted
		signatureStage.Summary = "the signature question was not asked; publisher-signature stays not established"
		out.NotChecked = append(out.NotChecked, ConformanceStageSignature)
	} else {
		out.Checked = append(out.Checked, ConformanceStageSignature)
		for _, finding := range verification.Signature.Findings {
			signatureStage.Codes = append(signatureStage.Codes, finding.Code)
		}
		if verification.Signature.Status == SignatureVerified {
			signatureStage.Verdict = ConformancePassed
			facts := ProjectPackageTrustFacts(verification.Signature)
			signatureStage.Summary = "the signature verified for publisher " + facts.Publisher
			if facts.KeyBinding != "" {
				signatureStage.Summary += " and the key binding is " + facts.KeyBinding
			}
		} else {
			signatureStage.Verdict = ConformanceFailed
			signatureStage.Summary = "the signature was checked and refused; the package is unusable regardless of its declaration"
		}
	}
	out.Stages = append(out.Stages, signatureStage)

	// Stage 2: the declaration, as read by the environment's resolver.
	declarationStage := ConformanceCheck{Stage: ConformanceStageDeclaration, Codes: []string{}}
	adoption := CheckPackageAdoption(verification, catalog, env)
	if !verification.Verified {
		declarationStage.Verdict = ConformanceNotAttempted
		declarationStage.Summary = "not read, because the bytes were refused"
		out.NotChecked = append(out.NotChecked, ConformanceStageDeclaration)
	} else {
		out.Checked = append(out.Checked, ConformanceStageDeclaration)
		// Only the blockers that describe the declaration or resolution belong to
		// this stage; selection and permission facts belong to the environment.
		for _, blocker := range adoption.Blockers {
			if !conformanceDeclarationCode(blocker.Code) {
				continue
			}
			declarationStage.Codes = append(declarationStage.Codes, blocker.Code)
		}
		if len(declarationStage.Codes) == 0 {
			declarationStage.Verdict = ConformancePassed
			declarationStage.Summary = "the declaration resolves with this catalog"
		} else {
			declarationStage.Verdict = ConformanceFailed
			declarationStage.Summary = "the declaration or its dependencies were refused"
		}
	}
	out.Stages = append(out.Stages, declarationStage)

	// Stage 3: the environment fit.
	environmentStage := ConformanceCheck{Stage: ConformanceStageEnvironment, Codes: []string{}}
	if !verification.Verified {
		environmentStage.Verdict = ConformanceNotAttempted
		environmentStage.Summary = "not evaluated, because the bytes were refused"
		out.NotChecked = append(out.NotChecked, ConformanceStageEnvironment)
	} else {
		out.Checked = append(out.Checked, ConformanceStageEnvironment)
		for _, blocker := range adoption.Blockers {
			if conformanceDeclarationCode(blocker.Code) {
				continue
			}
			environmentStage.Codes = append(environmentStage.Codes, blocker.Code)
		}
		if len(environmentStage.Codes) == 0 {
			environmentStage.Verdict = ConformancePassed
			environmentStage.Summary = "this environment selects the package and already grants its permissions"
		} else {
			environmentStage.Verdict = ConformanceFailed
			environmentStage.Summary = "this environment is not ready for the package as declared"
		}
	}
	out.Stages = append(out.Stages, environmentStage)

	// Stage 4: the comparison against a current package, when one is given.
	comparisonStage := ConformanceCheck{Stage: ConformanceStageComparison, Codes: []string{}}
	switch {
	case current == nil:
		comparisonStage.Verdict = ConformanceNotApplicable
		comparisonStage.Summary = "no current package was given, so there is nothing to compare"
		out.NotChecked = append(out.NotChecked, ConformanceStageComparison)
	case !verification.Verified || !current.Verified:
		comparisonStage.Verdict = ConformanceNotAttempted
		comparisonStage.Summary = "not compared, because one of the two packages was refused"
		out.NotChecked = append(out.NotChecked, ConformanceStageComparison)
	default:
		out.Checked = append(out.Checked, ConformanceStageComparison)
		comparison := CheckPackageSwitch(*current, verification, catalog, env)
		for _, finding := range comparison.Findings {
			if !finding.Blocking {
				continue
			}
			comparisonStage.Codes = append(comparisonStage.Codes, finding.Code)
		}
		if len(comparisonStage.Codes) == 0 {
			comparisonStage.Verdict = ConformancePassed
			comparisonStage.Summary = "switching from the current package removes no capability"
		} else {
			comparisonStage.Verdict = ConformanceFailed
			comparisonStage.Summary = "the switch from the current package is blocked"
		}
	}
	out.Stages = append(out.Stages, comparisonStage)

	for _, stage := range out.Stages {
		if stage.Verdict == ConformanceFailed && out.FirstFailure == "" {
			out.FirstFailure = stage.Stage
		}
	}
	out.Conformant = out.FirstFailure == ""

	// The ceiling is the union of the projections this report composes. Dedupe
	// and sort so the same inputs yield the same list.
	ceiling := map[string]bool{}
	for _, value := range packageVerifyNotEstablished {
		ceiling[value] = true
	}
	// The signature stage is always present (as not-attempted when unasked), so
	// the signature projection's fixed ceiling is always part of the union. A
	// ceiling that moved with the envelope's composition would stop being
	// something a reader can learn from the report alone.
	for _, value := range signatureNotEstablished {
		ceiling[value] = true
	}
	for _, value := range adoptionNotEstablished {
		ceiling[value] = true
	}
	for _, value := range switchNotEstablished {
		ceiling[value] = true
	}
	for value := range ceiling {
		out.NotEstablished = append(out.NotEstablished, value)
	}
	sort.Strings(out.NotEstablished)
	sort.Strings(out.Checked)
	sort.Strings(out.NotChecked)
	return out
}

// conformanceDeclarationCode reports whether an adoption blocker is about the
// declaration and its resolution, rather than about the environment's selection
// or grants. Keeping this split lets a reader see which half to fix.
func conformanceDeclarationCode(code string) bool {
	switch code {
	case AdoptionDependencyUnresolved, AdoptionDependencyCycle,
		AdoptionTransitiveIncompatible, AdoptionRequirementInvalid,
		AdoptionRuntimeUnsupported:
		return true
	default:
		return false
	}
}
