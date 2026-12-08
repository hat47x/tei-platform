package plugin_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/plugin"
)

// verifyPackageFixture materializes one canonical SB-1 package and returns its
// exact bytes beside the plan it was built from. Expected values in these tests
// come from the materializer, not from the verifier, so a verifier that merely
// agrees with itself fails.
func verifyPackageFixture(t *testing.T) ([]byte, plugin.BuildPlan, plugin.Definition) {
	t.Helper()
	source := artifactFreePackageSource()
	plan := pluginPackagePlan(source)
	raw, err := plugin.MaterializePluginPackage(source, plan)
	if err != nil {
		t.Fatalf("materialize package: %v", err)
	}
	return raw, plan, source
}

func findingCodes(v plugin.PackageVerification) []string {
	codes := make([]string, 0, len(v.Findings))
	for _, f := range v.Findings {
		codes = append(codes, f.Code)
	}
	return codes
}

func hasFinding(v plugin.PackageVerification, code string) bool {
	for _, f := range v.Findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

// replaceManifest rewrites one top-level member value of a canonical package and
// returns the changed bytes with the builder's trailing newline. The value is
// given as JSON text so a test can change a number, an identity or a nested
// object without knowing the manifest struct layout.
func replaceManifest(t *testing.T, raw []byte, member, valueJSON string) []byte {
	t.Helper()
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("decode package: %v", err)
	}
	if _, ok := manifest[member]; !ok {
		t.Fatalf("package has no member %q", member)
	}
	manifest[member] = json.RawMessage(valueJSON)
	out, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("encode package: %v", err)
	}
	return append(out, '\n')
}

func TestVerifyPluginPackageAcceptsCanonicalBytesAndMatchingExpectations(t *testing.T) {
	raw, plan, source := verifyPackageFixture(t)
	planFingerprint, err := plugin.BuildPlanFingerprint(plan)
	if err != nil {
		t.Fatalf("plan fingerprint: %v", err)
	}
	got := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{
		Bytes:                         raw,
		ExpectedPlanFingerprint:       planFingerprint,
		ExpectedDefinitionFingerprint: plugin.BuildDefinitionFingerprint(source),
		ExpectedArtifactDigest:        plugin.BuildOutputDigest(raw),
	})
	if !got.Verified {
		t.Fatalf("canonical package refused: %+v", got.Findings)
	}
	if len(got.Findings) != 0 {
		t.Fatalf("verified result carries findings: %+v", got.Findings)
	}
	if got.BytesDigest != plugin.BuildOutputDigest(raw) || got.BytesLength != len(raw) {
		t.Fatalf("bytes digest/length = %q/%d", got.BytesDigest, got.BytesLength)
	}
	wantChecked := "buildPlanFingerprint,pluginDefinitionFingerprint,artifactDigest"
	if strings.Join(got.Checked, ",") != wantChecked {
		t.Fatalf("checked = %v, want %v", got.Checked, wantChecked)
	}
	if len(got.Deferred) != 0 {
		t.Fatalf("deferred = %v, want none when every expectation was checked", got.Deferred)
	}
	if len(got.NotEstablished) == 0 {
		t.Fatal("a verification must always name what it does not establish")
	}
}

func TestVerifyPluginPackageWithoutExpectationsReportsOnlyByteFacts(t *testing.T) {
	raw, _, source := verifyPackageFixture(t)
	got := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !got.Verified {
		t.Fatalf("canonical package refused: %+v", got.Findings)
	}
	if len(got.Checked) != 0 {
		t.Fatalf("checked = %v, want none when no expectation was supplied", got.Checked)
	}
	if got.Plugin == nil || got.Plugin.ID != source.ID || got.Plugin.Version != source.Version {
		t.Fatalf("plugin identity not reported: %+v", got.Plugin)
	}
	want := map[string]bool{"build-execution": true, "publisher-signature": true, "runtime-authority": true}
	for _, claim := range got.NotEstablished {
		delete(want, claim)
	}
	if len(want) != 0 {
		t.Fatalf("notEstablished lost %v: %v", want, got.NotEstablished)
	}
}

func TestVerifyPluginPackageRefusesMismatchedExpectation(t *testing.T) {
	raw, _, _ := verifyPackageFixture(t)
	cases := map[string]plugin.PackageVerifyInput{
		"buildPlanFingerprint": {
			Bytes:                   raw,
			ExpectedPlanFingerprint: strings.Repeat("0", 64),
		},
		"pluginDefinitionFingerprint": {
			Bytes:                         raw,
			ExpectedDefinitionFingerprint: strings.Repeat("a", 64),
		},
		"artifactDigest": {
			Bytes:                  raw,
			ExpectedArtifactDigest: "sha256:" + strings.Repeat("b", 64),
		},
	}
	for subject, in := range cases {
		got := plugin.VerifyPluginPackage(in)
		if got.Verified {
			t.Fatalf("%s: a mismatched expectation must not verify", subject)
		}
		named := false
		for _, f := range got.Findings {
			if f.Code == plugin.PackageFindingExpectation && f.Subject == subject {
				named = true
			}
		}
		if !named {
			t.Fatalf("%s: the finding must name the failed expectation: %+v", subject, got.Findings)
		}
	}
}

func TestVerifyPluginPackageRefusesNonCanonicalBytes(t *testing.T) {
	raw, _, _ := verifyPackageFixture(t)
	variants := map[string][]byte{
		"leading whitespace": append([]byte(" "), raw...),
		"no trailing LF":     bytes.TrimSuffix(raw, []byte("\n")),
		"double LF":          append(append([]byte(nil), raw...), '\n'),
		"indented": func() []byte {
			var pretty bytes.Buffer
			if err := json.Indent(&pretty, bytes.TrimSuffix(raw, []byte("\n")), "", "  "); err != nil {
				t.Fatalf("indent fixture: %v", err)
			}
			return append(pretty.Bytes(), '\n')
		}(),
	}
	for name, variant := range variants {
		if bytes.Equal(variant, raw) {
			t.Fatalf("%s: fixture did not change the bytes", name)
		}
		got := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: variant})
		if got.Verified {
			t.Fatalf("%s: noncanonical bytes must not verify", name)
		}
		if !hasFinding(got, plugin.PackageFindingNonCanonical) && !hasFinding(got, plugin.PackageFindingTrailingBytes) {
			t.Fatalf("%s: want a canonicity finding, got %v", name, findingCodes(got))
		}
	}
}

func TestVerifyPluginPackageRefusesUnknownAndDuplicateMembers(t *testing.T) {
	raw, _, _ := verifyPackageFixture(t)
	base := strings.TrimSuffix(string(raw), "\n")

	unknown := append([]byte(base[:len(base)-1]), []byte(",\"manifestHint\":\"official\"}\n")...)
	duplicated := append([]byte(strings.Replace(base, `"formatVersion":1`, `"formatVersion":1,"formatVersion":1`, 1)), '\n')

	cases := map[string][]byte{"unknown member": unknown, "duplicate member": duplicated}
	for name, payload := range cases {
		got := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: payload})
		if got.Verified {
			t.Fatalf("%s: must not verify", name)
		}
	}
	got := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: unknown})
	if !hasFinding(got, plugin.PackageFindingUnknownField) {
		t.Fatalf("unknown member: want %s, got %v", plugin.PackageFindingUnknownField, findingCodes(got))
	}
}

func TestVerifyPluginPackageRefusesSelfInconsistentFingerprint(t *testing.T) {
	raw, _, _ := verifyPackageFixture(t)
	mutated := replaceManifest(t, raw, "pluginDefinitionFingerprint", `"`+strings.Repeat("c", 64)+`"`)
	got := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: mutated})
	if got.Verified {
		t.Fatal("a package whose definition does not match its fingerprint must not verify")
	}
	if !hasFinding(got, plugin.PackageFindingFingerprint) {
		t.Fatalf("want %s, got %v", plugin.PackageFindingFingerprint, findingCodes(got))
	}
}

func TestVerifyPluginPackageDefersExpectationsWhenBytesAreRefused(t *testing.T) {
	raw, _, _ := verifyPackageFixture(t)
	got := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{
		Bytes:                         bytes.TrimSuffix(raw, []byte("\n")),
		ExpectedArtifactDigest:        plugin.BuildOutputDigest(raw),
		ExpectedPlanFingerprint:       strings.Repeat("d", 64),
		ExpectedDefinitionFingerprint: strings.Repeat("e", 64),
	})
	if got.Verified {
		t.Fatal("noncanonical bytes must not verify")
	}
	if len(got.Checked) != 0 {
		t.Fatalf("checked = %v; a refused package cannot have had its expectations compared", got.Checked)
	}
	if len(got.Deferred) != 3 {
		t.Fatalf("deferred = %v, want the three supplied expectations named", got.Deferred)
	}
}

func TestVerifyPluginPackageRefusesEmptyBytes(t *testing.T) {
	got := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{})
	if got.Verified || !hasFinding(got, plugin.PackageFindingEmpty) {
		t.Fatalf("empty bytes: %+v", got)
	}
}

func TestVerifyPluginPackageReportsDeclaredRequiresWithoutResolving(t *testing.T) {
	source := artifactFreePackageSource()
	source.Requires = []plugin.Requirement{{Plugin: cid("tei.runtime.seed"), CompatibleMajor: 2}}
	raw, err := plugin.MaterializePluginPackage(source, pluginPackagePlan(source))
	if err != nil {
		t.Fatalf("materialize package: %v", err)
	}
	got := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !got.Verified {
		t.Fatalf("package refused: %+v", got.Findings)
	}
	if len(got.Requires) != 1 || got.Requires[0].CompatibleMajor != 2 {
		t.Fatalf("requires = %+v, want the declared requirement reported without resolving it", got.Requires)
	}
}

// TestEveryPackageFindingCodeHasAProducer keeps the published vocabulary tied
// to refusals that actually happen: a code nobody can trigger is a contract a
// caller cannot test (#4032).
func TestEveryPackageFindingCodeHasAProducer(t *testing.T) {
	raw, _, _ := verifyPackageFixture(t)
	var definition map[string]json.RawMessage
	if err := json.Unmarshal(raw, &definition); err != nil {
		t.Fatalf("decode package: %v", err)
	}
	var definitionValue map[string]json.RawMessage
	if err := json.Unmarshal(definition["definition"], &definitionValue); err != nil {
		t.Fatalf("decode definition: %v", err)
	}

	// Each entry is one payload that must produce its named finding. The payloads
	// are independent of each other, so one code's fixture cannot satisfy another.
	payloads := map[string][]byte{
		plugin.PackageFindingEmpty:         {},
		plugin.PackageFindingAmbiguousJSON: []byte(`{"formatVersion":1,"formatVersion":1}` + "\n"),
		plugin.PackageFindingUnknownField: append(
			[]byte(strings.TrimSuffix(string(raw), "\n")[:len(strings.TrimSuffix(string(raw), "\n"))-1]),
			[]byte(",\"manifestHint\":\"x\"}\n")...),
		plugin.PackageFindingWrongFormat: replaceManifest(t, raw, "formatVersion", "2"),
		plugin.PackageFindingNonCanonical: func() []byte {
			var pretty bytes.Buffer
			if err := json.Indent(&pretty, bytes.TrimSuffix(raw, []byte("\n")), "", "  "); err != nil {
				t.Fatalf("indent: %v", err)
			}
			return append(pretty.Bytes(), '\n')
		}(),
		plugin.PackageFindingTrailingBytes:  bytes.TrimSuffix(raw, []byte("\n")),
		plugin.PackageFindingIdentity:       replaceManifest(t, raw, "plugin", `{"id":"Not Canonical","version":"1.0.0"}`),
		plugin.PackageFindingFingerprintBad: replaceManifest(t, raw, "buildPlanFingerprint", `"not-a-fingerprint"`),
		plugin.PackageFindingArtifactBound: func() []byte {
			bound := make(map[string]json.RawMessage, len(definitionValue))
			for key, value := range definitionValue {
				bound[key] = value
			}
			bound["artifact"] = json.RawMessage(`{"digest":"sha256:` + strings.Repeat("0", 64) + `"}`)
			encoded, err := json.Marshal(bound)
			if err != nil {
				t.Fatalf("encode definition: %v", err)
			}
			return replaceManifest(t, raw, "definition", string(encoded))
		}(),
		plugin.PackageFindingDefinitionBad: func() []byte {
			invalid := make(map[string]json.RawMessage, len(definitionValue))
			for key, value := range definitionValue {
				invalid[key] = value
			}
			// A nonpositive compatible major is a declaration defect the build
			// path itself refuses (ValidateRequirementValues).
			invalid["requires"] = json.RawMessage(`[{"plugin":"tei.runtime.seed","compatibleMajor":0}]`)
			encoded, err := json.Marshal(invalid)
			if err != nil {
				t.Fatalf("encode definition: %v", err)
			}
			return replaceManifest(t, raw, "definition", string(encoded))
		}(),
		plugin.PackageFindingFingerprint: replaceManifest(t, raw, "pluginDefinitionFingerprint", `"`+strings.Repeat("c", 64)+`"`),
	}
	// The expectation finding needs matching bytes and a wrong supplied value,
	// which is a different input shape from the rest.
	payloads[plugin.PackageFindingExpectation] = raw

	var missing []string
	for _, code := range plugin.PackageFindings {
		payload, ok := payloads[code]
		if !ok {
			missing = append(missing, code+" (no fixture)")
			continue
		}
		in := plugin.PackageVerifyInput{Bytes: payload}
		if code == plugin.PackageFindingExpectation {
			in.ExpectedPlanFingerprint = strings.Repeat("1", 64)
		}
		got := plugin.VerifyPluginPackage(in)
		if !hasFinding(got, code) {
			missing = append(missing, code+" (fixture produced "+strings.Join(findingCodes(got), ",")+")")
		}
	}
	if len(missing) != 0 {
		t.Fatalf("package finding codes with no producing payload:\n%s", strings.Join(missing, "\n"))
	}
}

// TestPackageVerifySchemaVersionIsPinned keeps the response identifier named by
// a test. Changing the literal changes the external contract, so it is compared
// against the exact string rather than against the constant alone.
func TestPackageVerifySchemaVersionIsPinned(t *testing.T) {
	if plugin.PackageVerifySchemaVersion != "tei.plugin-package.verify/v0" {
		t.Fatalf("PackageVerifySchemaVersion = %q; changing it changes the external contract", plugin.PackageVerifySchemaVersion)
	}
	raw, _, _ := verifyPackageFixture(t)
	got := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if got.SchemaVersion != "tei.plugin-package.verify/v0" {
		t.Fatalf("result schemaVersion = %q", got.SchemaVersion)
	}
}

func TestPackageFindingVocabularyIsStable(t *testing.T) {
	seen := map[string]bool{}
	for _, code := range plugin.PackageFindings {
		if seen[code] {
			t.Fatalf("duplicate finding code %q", code)
		}
		seen[code] = true
		if !strings.HasPrefix(code, "PACKAGE_") {
			t.Fatalf("finding code %q does not carry the PACKAGE_ prefix", code)
		}
	}
	if len(plugin.PackageFindings) != 12 {
		t.Fatalf("finding vocabulary contains %d codes; changing it changes the external contract", len(plugin.PackageFindings))
	}
}
