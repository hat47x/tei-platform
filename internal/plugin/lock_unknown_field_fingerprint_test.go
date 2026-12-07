package plugin_test

import (
	"encoding/json"
	"testing"

	"tei/internal/core"
	"tei/internal/plugin"
)

// What an environment fingerprint covers, and what it must not cover, is a
// decision that silently changes what execution pins mean. This states the
// boundary main draws today.
//
// EnvironmentLockFingerprint marshals EnvironmentLock (the environment id and
// its plugins), not the whole Lock, so an unknown optional top-level field is
// outside it. Measured on 2026-12-07 against reference/workspace: adding a
// "futureField" to .tei/plugin-lock.json kept plugin-lock ok and left every
// plugin fingerprint identical.
//
// This is stated because a change that starts refusing unknown fields (#5774's
// opposite requirement) is about acceptance, not about the fingerprint, and the
// two should not be conflated: an unknown field changing a fingerprint would
// make a lock's identity depend on a field nobody defined.
func TestTheEnvironmentFingerprintDoesNotCoverUnknownTopLevelFields(t *testing.T) {
	const env = core.CanonicalID("test")

	base := []byte(`{"formatVersion":4,"environments":[{"environment":"test","plugins":[{"id":"tei.sample.plugin","version":"1.0.0","fingerprint":"aaaa"}]}]}`)
	var withoutUnknown plugin.Lock
	if err := json.Unmarshal(base, &withoutUnknown); err != nil {
		t.Fatalf("the base lock was refused: %v", err)
	}

	withUnknown := []byte(`{"formatVersion":4,"environments":[{"environment":"test","plugins":[{"id":"tei.sample.plugin","version":"1.0.0","fingerprint":"aaaa"}]}],"futureField":{"note":"undefined by any format"}}`)
	var withUnknownField plugin.Lock
	if err := json.Unmarshal(withUnknown, &withUnknownField); err != nil {
		t.Fatalf("a lock with an unknown optional field was refused: %v", err)
	}

	gotBase, err := plugin.EnvironmentLockFingerprint(withoutUnknown, env)
	if err != nil {
		t.Fatal(err)
	}
	gotUnknown, err := plugin.EnvironmentLockFingerprint(withUnknownField, env)
	if err != nil {
		t.Fatal(err)
	}

	if gotBase != gotUnknown {
		t.Fatalf("an unknown top-level field changed the environment fingerprint (%s vs %s); the fingerprint would then depend on a field no format defines", gotBase, gotUnknown)
	}
}
