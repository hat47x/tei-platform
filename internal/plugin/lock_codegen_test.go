package plugin_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"

	"tei/internal/core"
	"tei/internal/plugin"
)

func TestCodegenLockKeepsRuntimeFingerprint(t *testing.T) {
	id := core.MustCanonicalID("sample.generator")
	version := "1.0.0"
	source := []byte("transform source")
	raw := []byte(fmt.Sprintf(
		`{"formatVersion":4,"environments":[{"environment":"test","plugins":[]}],"generators":[{"id":"sample.generator","version":"1.0.0","sourceDigest":"sha256:%x"}]}`,
		sha256.Sum256(source)))
	var lock plugin.Lock
	if err := json.Unmarshal(raw, &lock); err != nil {
		t.Fatal(err)
	}
	identity := plugin.Identity{ID: id, Version: version}
	if _, err := plugin.ResolveLockedGenerator(lock, identity, source); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.ResolveLockedGenerator(lock, identity, []byte("other source")); !plugin.IsLockMismatch(err) {
		t.Fatalf("changed bytes: %v", err)
	}
	env := core.MustCanonicalID("test")
	got, err := plugin.EnvironmentLockFingerprint(lock, env)
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []int{plugin.LockFormatVersion, plugin.BuildTraceLockFormatVersion} {
		legacy := plugin.Lock{FormatVersion: version, Environments: lock.Environments}
		want, err := plugin.EnvironmentLockFingerprint(legacy, env)
		if err != nil || got != want {
			t.Fatalf("format %d runtime identity differs: %s, %v", version, want, err)
		}
		if _, err := plugin.ResolveLockedGenerator(legacy, identity, source); !plugin.IsLockMismatch(err) {
			t.Fatalf("format %d supplied a generator without a pin: %v", version, err)
		}
	}
}
