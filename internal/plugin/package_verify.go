package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"

	"tei/internal/core"
)

// PackageVerifySchemaVersion identifies the read-only package verification
// evidence produced by VerifyPluginPackage.
const PackageVerifySchemaVersion = "tei.plugin-package.verify/v0"

// Package findings are the closed set of refusals a package verification can
// report. A caller decides from a code, not from message text.
const (
	PackageFindingEmpty          = "PACKAGE_EMPTY"
	PackageFindingAmbiguousJSON  = "PACKAGE_AMBIGUOUS_JSON"
	PackageFindingUnknownField   = "PACKAGE_UNKNOWN_FIELD"
	PackageFindingWrongFormat    = "PACKAGE_FORMAT_UNSUPPORTED"
	PackageFindingNonCanonical   = "PACKAGE_BYTES_NOT_CANONICAL"
	PackageFindingIdentity       = "PACKAGE_IDENTITY_INVALID"
	PackageFindingFingerprint    = "PACKAGE_DEFINITION_FINGERPRINT_DIVERGED"
	PackageFindingFingerprintBad = "PACKAGE_FINGERPRINT_MALFORMED"
	PackageFindingArtifactBound  = "PACKAGE_SOURCE_ALREADY_ARTIFACT_BOUND"
	PackageFindingDefinitionBad  = "PACKAGE_DEFINITION_INVALID"
	PackageFindingTrailingBytes  = "PACKAGE_TRAILING_BYTES"
	PackageFindingExpectation    = "PACKAGE_EXPECTATION_MISMATCH"
)

// PackageFindings lists every finding code in report order.
var PackageFindings = []string{
	PackageFindingEmpty,
	PackageFindingAmbiguousJSON,
	PackageFindingUnknownField,
	PackageFindingWrongFormat,
	PackageFindingNonCanonical,
	PackageFindingIdentity,
	PackageFindingFingerprint,
	PackageFindingFingerprintBad,
	PackageFindingArtifactBound,
	PackageFindingDefinitionBad,
	PackageFindingTrailingBytes,
	PackageFindingExpectation,
}

// PackageFinding is one refusal with a stable code. Subject names the object the
// refusal is about (a manifest field name or a plugin id); it never carries a
// data value or a Source line.
type PackageFinding struct {
	Code    string `json:"code"`
	Subject string `json:"subject,omitempty"`
	Message string `json:"message"`
}

// PackageVerifyInput is what a caller observed. Every field is either exact
// bytes the caller read or an expectation the caller already holds; nothing is
// copied out of the package itself, so a self-consistent package cannot vouch
// for the expectations it is checked against.
type PackageVerifyInput struct {
	// Bytes is the exact serialized SB-1 package the caller read.
	Bytes []byte
	// ExpectedPlanFingerprint is the build plan fingerprint the caller already
	// holds for this package. Empty means the caller supplied none.
	ExpectedPlanFingerprint string
	// ExpectedDefinitionFingerprint is the build-definition fingerprint the
	// caller already holds. Empty means the caller supplied none.
	ExpectedDefinitionFingerprint string
	// ExpectedArtifactDigest is the digest of the exact package bytes the
	// caller expects. Empty means the caller supplied none.
	ExpectedArtifactDigest string
}

// PackageVerification is read-only evidence about one exact byte sequence. It
// does not throw a package away on the caller's behalf and it does not install,
// enable or run anything.
type PackageVerification struct {
	SchemaVersion string `json:"schemaVersion"`
	// Verified reports whether every attempted check passed. When no expectation
	// was supplied, it reports only that the bytes are a canonical SB-1 package
	// whose declared fingerprints agree with each other.
	Verified bool `json:"verified"`
	// BytesDigest is the digest of the bytes actually read, reported even when
	// they were refused so a caller can state what it inspected.
	BytesDigest   string    `json:"bytesDigest,omitempty"`
	BytesLength   int       `json:"bytesLength"`
	FormatVersion int       `json:"formatVersion,omitempty"`
	Plugin        *Identity `json:"plugin,omitempty"`
	// BuildPlanFingerprint and DefinitionFingerprint are the values the package
	// declares. They are reported as claims, not as facts about a build that ran.
	BuildPlanFingerprint  string `json:"buildPlanFingerprint,omitempty"`
	DefinitionFingerprint string `json:"definitionFingerprint,omitempty"`
	// Requires lists the packaged runtime dependency declarations. Declarations
	// only: this verification does not resolve them.
	Requires []Requirement `json:"requires,omitempty"`
	// Definition is the exact definition the manifest carries, reported only
	// when the bytes passed verification. Its fingerprint is the one the
	// manifest declares, so a reader never has to re-decode the bytes to get a
	// trusted definition. It is reported as the package's own declaration, not
	// as an accepted meaning.
	Definition *Definition `json:"definition,omitempty"`
	// Findings is the ordered list of refusals; empty means every attempted
	// check passed.
	Findings []PackageFinding `json:"findings"`
	// Signature carries the publisher signature check when the caller supplied a
	// sidecar. Nil means the signature was not checked: the absence is an
	// honest observation, not a pass, and publisher-signature stays in
	// NotEstablished either way.
	Signature *SignatureEvidence `json:"signature,omitempty"`
	// Checked names the expectations that were compared, in a stable order. A
	// supplied expectation that could not be compared (because the package bytes
	// were refused first) is named in Deferred instead.
	Checked  []string `json:"checked"`
	Deferred []string `json:"deferred,omitempty"`
	// NotEstablished names what this verification does not claim. It is not a
	// permission list and grants nothing.
	NotEstablished []string `json:"notEstablished"`
}

// packageVerifyNotEstablished is the fixed ceiling of this evidence. It is
// reported with every result, including a clean one, so a byte-level check
// cannot be mistaken for a build, publication or runtime fact.
var packageVerifyNotEstablished = []string{
	"build-execution",
	"source-to-build-binding",
	"publication-or-origin",
	"publisher-signature",
	"contract-conformance",
	"consumer-adoption",
	"runtime-authority",
	"install-or-enable",
}

// VerifyPluginPackage checks one exact SB-1 package byte sequence.
//
// It answers four questions from the bytes and from the caller's own
// expectations:
//
//  1. Are these bytes exactly the canonical SB-1 serialization of the manifest
//     they decode to, with no unknown or duplicated member?
//  2. Do the manifest's declared fingerprints agree with the definition it
//     carries?
//  3. Do the caller's supplied expectations agree with the manifest and bytes?
//  4. Does the packaged definition pass the declaration validations the build
//     path already applies?
//
// It never resolves dependencies, never selects a provider, never writes a file
// and never starts a plugin. Requires is reported as a declaration; resolution
// stays with plugin.Catalog.ResolveEnvironment.
func VerifyPluginPackage(in PackageVerifyInput) (evidence PackageVerification) {
	out := &evidence
	out.SchemaVersion = PackageVerifySchemaVersion
	out.BytesLength = len(in.Bytes)
	out.Findings = []PackageFinding{}
	out.Checked = []string{}
	out.NotEstablished = append([]string(nil), packageVerifyNotEstablished...)
	// deferUncheckedExpectations names every supplied expectation that could not
	// be compared, so a refusal never silently drops the question the caller
	// asked. It runs from a defer so an early return cannot forget it.
	expectationNames := []string{"buildPlanFingerprint", "pluginDefinitionFingerprint", "artifactDigest"}
	supplied := map[string]bool{
		"buildPlanFingerprint":        in.ExpectedPlanFingerprint != "",
		"pluginDefinitionFingerprint": in.ExpectedDefinitionFingerprint != "",
		"artifactDigest":              in.ExpectedArtifactDigest != "",
	}
	defer func() {
		if len(out.Findings) == 0 {
			return
		}
		checked := map[string]bool{}
		for _, name := range out.Checked {
			checked[name] = true
		}
		for _, name := range expectationNames {
			if supplied[name] && !checked[name] {
				out.Deferred = append(out.Deferred, name)
			}
		}
	}()
	if len(in.Bytes) == 0 {
		out.Findings = append(out.Findings, packageFinding(PackageFindingEmpty, "", "package bytes are empty"))
		return
	}
	out.BytesDigest = BuildOutputDigest(in.Bytes)

	// A canonical SB-1 package ends with exactly one LF (MaterializePluginPackage
	// appends it), and the canonical form never contains the two-byte run "\n\n"
	// in its encoding, so a double newline is a distinct refusal rather than a
	// generic mismatch.
	if !bytes.HasSuffix(in.Bytes, []byte("\n")) {
		out.Findings = append(out.Findings, packageFinding(PackageFindingTrailingBytes, "",
			"package bytes must end with exactly one newline"))
		return
	}
	if bytes.HasSuffix(in.Bytes, []byte("\n\n")) {
		out.Findings = append(out.Findings, packageFinding(PackageFindingTrailingBytes, "",
			"package bytes must end with exactly one newline"))
		return
	}

	members, objErr := packageManifestMembers(in.Bytes)
	if objErr != nil {
		out.Findings = append(out.Findings, packageFinding(PackageFindingAmbiguousJSON, "", objErr.Error()))
		return
	}
	allowed := packageManifestFields()
	for _, name := range members {
		if !allowed[name] {
			out.Findings = append(out.Findings, packageFinding(PackageFindingUnknownField, name,
				fmt.Sprintf("package manifest has unknown field %q", name)))
		}
	}
	for _, name := range duplicatedMembers(members) {
		out.Findings = append(out.Findings, packageFinding(PackageFindingAmbiguousJSON, name,
			fmt.Sprintf("package manifest repeats member %q", name)))
	}

	var manifest PluginPackageManifest
	if err := json.Unmarshal(in.Bytes, &manifest); err != nil {
		out.Findings = append(out.Findings, packageFinding(PackageFindingAmbiguousJSON, "",
			"package manifest cannot be decoded: "+err.Error()))
		return
	}
	out.FormatVersion = manifest.FormatVersion
	identity := manifest.Plugin
	out.Plugin = &identity
	out.BuildPlanFingerprint = manifest.BuildPlanFingerprint
	out.DefinitionFingerprint = manifest.PluginDefinitionFingerprint
	out.Requires = append([]Requirement(nil), manifest.Definition.Requires...)

	if manifest.FormatVersion != PluginPackageFormatVersion {
		out.Findings = append(out.Findings, packageFinding(PackageFindingWrongFormat, "formatVersion",
			fmt.Sprintf("package format %d is not the supported format %d", manifest.FormatVersion, PluginPackageFormatVersion)))
	}
	if err := validatePackageIdentity(manifest.Plugin); err != nil {
		out.Findings = append(out.Findings, packageFinding(PackageFindingIdentity, "plugin", err.Error()))
	}
	if err := validateHexFingerprint("package build plan fingerprint", manifest.BuildPlanFingerprint); err != nil {
		out.Findings = append(out.Findings, packageFinding(PackageFindingFingerprintBad, "buildPlanFingerprint", err.Error()))
	}
	if err := validateHexFingerprint("package definition fingerprint", manifest.PluginDefinitionFingerprint); err != nil {
		out.Findings = append(out.Findings, packageFinding(PackageFindingFingerprintBad, "pluginDefinitionFingerprint", err.Error()))
	}

	// The manifest binds the normalized, artifact-free definition to a build plan
	// fingerprint. Each check below is a separate fact and is reported whether or
	// not an earlier one failed, so a caller sees every defect in one read
	// instead of fixing them one at a time.
	if got := BuildDefinitionFingerprint(manifest.Definition); got != manifest.PluginDefinitionFingerprint {
		out.Findings = append(out.Findings, packageFinding(PackageFindingFingerprint, "pluginDefinitionFingerprint",
			"package definition does not have the fingerprint the manifest declares"))
	}
	if manifest.Definition.ID != manifest.Plugin.ID || manifest.Definition.Version != manifest.Plugin.Version {
		out.Findings = append(out.Findings, packageFinding(PackageFindingIdentity, "plugin",
			"package definition identity does not match the manifest identity"))
	}
	if manifest.Definition.Artifact.Digest != "" ||
		manifest.Definition.Artifact.SignatureRef != "" ||
		manifest.Definition.Artifact.Provenance != "" {
		out.Findings = append(out.Findings, packageFinding(PackageFindingArtifactBound, "definition",
			"SB-1 package definition must be artifact-free"))
	}
	if err := validatePackagedDefinition(manifest.Definition); err != nil {
		out.Findings = append(out.Findings, packageFinding(PackageFindingDefinitionBad, "definition", err.Error()))
	}

	// Canonicity is compared against exactly the bytes the builder would produce
	// for this manifest, which makes the evidence about these bytes rather than
	// about any JSON document that happens to decode to the same values.
	canonical, err := json.Marshal(manifest)
	if err != nil {
		out.Findings = append(out.Findings, packageFinding(PackageFindingAmbiguousJSON, "",
			"package manifest cannot be re-encoded: "+err.Error()))
		return
	}
	canonical = append(canonical, '\n')
	if !bytes.Equal(in.Bytes, canonical) {
		out.Findings = append(out.Findings, packageFinding(PackageFindingNonCanonical, "",
			"package bytes are not the canonical SB-1 serialization of their own manifest"))
	}

	// Caller expectations are compared last. A supplied expectation is never
	// skipped silently: the deferred block above names any that could not be
	// compared.
	expectations := []struct {
		name  string
		want  string
		got   string
		label string
	}{
		{"buildPlanFingerprint", in.ExpectedPlanFingerprint, manifest.BuildPlanFingerprint, "build plan fingerprint"},
		{"pluginDefinitionFingerprint", in.ExpectedDefinitionFingerprint, manifest.PluginDefinitionFingerprint, "definition fingerprint"},
		{"artifactDigest", in.ExpectedArtifactDigest, out.BytesDigest, "artifact digest"},
	}
	if len(out.Findings) == 0 {
		for _, e := range expectations {
			if e.want == "" {
				continue
			}
			out.Checked = append(out.Checked, e.name)
			if e.want != e.got {
				out.Findings = append(out.Findings, packageFinding(PackageFindingExpectation, e.name,
					fmt.Sprintf("package %s does not match the expected value", e.label)))
			}
		}
	}
	out.Verified = len(out.Findings) == 0
	if out.Verified {
		// Only a verified package hands out a definition a caller may act on.
		// Copy it so a caller that mutates the report cannot change the
		// definition the fingerprint was checked against.
		definition := manifest.Definition
		out.Definition = &definition
	}
	return
}

func packageFinding(code, subject, message string) PackageFinding {
	return PackageFinding{Code: code, Subject: subject, Message: message}
}

func packageManifestFields() map[string]bool {
	return map[string]bool{
		"formatVersion":               true,
		"plugin":                      true,
		"buildPlanFingerprint":        true,
		"pluginDefinitionFingerprint": true,
		"definition":                  true,
	}
}

// packageManifestMembers returns the member names of the single top-level JSON
// object in stream order, refusing a payload that is not exactly one object.
// encoding/json accepts duplicate keys and ignores unknown members, so this
// walk is what lets the verification name either defect.
func packageManifestMembers(raw []byte) ([]string, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	token, err := decoder.Token()
	if err != nil {
		return nil, fmt.Errorf("package bytes are not valid JSON: %w", err)
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return nil, fmt.Errorf("package bytes are not one JSON object")
	}
	var members []string
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("package bytes are not valid JSON: %w", err)
		}
		name, ok := key.(string)
		if !ok {
			return nil, fmt.Errorf("package member name is not a string")
		}
		members = append(members, name)
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, fmt.Errorf("package bytes are not valid JSON: %w", err)
		}
	}
	if _, err := decoder.Token(); err != nil {
		return nil, fmt.Errorf("package bytes are not valid JSON: %w", err)
	}
	if _, err := decoder.Token(); err == nil {
		return nil, fmt.Errorf("package bytes contain more than one JSON value")
	}
	return members, nil
}

func duplicatedMembers(members []string) []string {
	seen := make(map[string]bool, len(members))
	var duplicated []string
	for _, name := range members {
		if seen[name] {
			if len(duplicated) == 0 || duplicated[len(duplicated)-1] != name {
				duplicated = append(duplicated, name)
			}
			continue
		}
		seen[name] = true
	}
	return duplicated
}

func validatePackageIdentity(identity Identity) error {
	if identity.ID == "" {
		return fmt.Errorf("package plugin id is required")
	}
	if _, err := core.ParseCanonicalID(string(identity.ID)); err != nil {
		return fmt.Errorf("package plugin id: %w", err)
	}
	if !core.ValidNumericVersion(identity.Version) {
		return fmt.Errorf("package plugin version %q must be major.minor.patch", identity.Version)
	}
	return nil
}

// validatePackagedDefinition reuses the declaration validations the build path
// already applies, so a package cannot smuggle in a definition the build path
// would have refused. It deliberately does not resolve Requires: resolution
// needs a catalog and belongs to the resolver.
func validatePackagedDefinition(d Definition) error {
	if err := ValidateRequirements(d.Requires); err != nil {
		return err
	}
	if err := ValidateUniqueCapabilities(d.Provides); err != nil {
		return err
	}
	if err := ValidateCapabilityStructure(d.Provides); err != nil {
		return err
	}
	if err := ValidateUniqueExternalRequirements(d.External); err != nil {
		return err
	}
	if err := ValidateExternalRequirements(d.External); err != nil {
		return err
	}
	if err := d.Artifact.Validate(); err != nil {
		return err
	}
	return nil
}
