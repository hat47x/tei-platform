package plugin_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tei/internal/environment"
	"tei/internal/plugin"
)

// pinSources answers from fixed byte maps, as a caller that read the actual
// Generator Source and generation inputs would.
type pinSources struct {
	generators map[plugin.Identity][]byte
	inputs     map[string][]byte
}

func (s pinSources) GeneratorSource(identity plugin.Identity) ([]byte, error) {
	if raw, ok := s.generators[identity]; ok {
		return raw, nil
	}
	return nil, errors.New("no such Generator Source")
}

func (s pinSources) GenerationInput(kind plugin.GenerationInputKind, id, version string) ([]byte, error) {
	if raw, ok := s.inputs[string(kind)+"/"+id+"@"+version]; ok {
		return raw, nil
	}
	return nil, errors.New("no such generation input")
}

func TestReissueLockKeepsGenerationPinsOnlyWhenTheirSourcesMatch(t *testing.T) {
	env := environment.Environment{ID: cid("prod")}
	env.Plugins = []environment.ExtensionRequirement{{ID: cid("tei.a"), CompatibleMajor: 1}}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{{ID: cid("tei.a"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}}}}
	runtimeLock, err := plugin.BuildLock(catalog, []environment.Environment{env})
	if err != nil {
		t.Fatal(err)
	}

	generatorSource := []byte("generator source bytes")
	contract := []byte("target contract bytes")
	generator := plugin.Identity{ID: cid("sample.generator"), Version: "1.0.0"}
	// The pins are the SHA-256 of the bytes above, written independently of
	// the code under test.
	previous := runtimeLock
	previous.FormatVersion = plugin.CodegenLockFormatVersion
	previous.Generators = []plugin.LockedGenerator{{Identity: generator, SourceDigest: fmt.Sprintf("sha256:%x", sha256.Sum256(generatorSource))}}
	previous.GenerationInputs = []plugin.LockedGenerationInput{{Kind: plugin.GenerationInputTargetContract, ID: "sample", Version: "1", Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(contract))}}
	actual := pinSources{
		generators: map[plugin.Identity][]byte{generator: generatorSource},
		inputs:     map[string][]byte{"target-contract/sample@1": contract},
	}

	got, err := plugin.ReissueLock(catalog, []environment.Environment{env}, previous, actual)
	if err != nil || !reflect.DeepEqual(got, previous) {
		t.Fatalf("verified pins were not kept: %v\n%+v", err, got)
	}

	dummyGenerator := previous
	dummyGenerator.Generators = []plugin.LockedGenerator{{Identity: generator, SourceDigest: "sha256:" + strings.Repeat("0", 63) + "1"}}
	dummyInput := previous
	dummyInput.GenerationInputs = []plugin.LockedGenerationInput{{Kind: plugin.GenerationInputTargetContract, ID: "sample", Version: "1", Digest: "sha256:" + strings.Repeat("0", 63) + "2"}}
	missing := pinSources{generators: actual.generators}
	for _, tc := range []struct {
		name    string
		lock    plugin.Lock
		sources plugin.GenerationPinSource
		want    string
	}{
		{"dummy generator digest", dummyGenerator, actual, "Generator Source digest differs"},
		{"dummy input digest", dummyInput, actual, "digest differs from the lock"},
		{"no sources", previous, nil, "cannot be verified without their Sources"},
		{"unreadable input", previous, missing, "read target-contract input sample@1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := plugin.ReissueLock(catalog, []environment.Environment{env}, tc.lock, tc.sources)
			if !plugin.IsLockMismatch(err) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want a mismatch naming %q", err, tc.want)
			}
			if !reflect.DeepEqual(got, plugin.Lock{}) {
				t.Fatalf("refused reissue returned a lock: %+v", got)
			}
		})
	}

	// A lock without generation pins needs no sources.
	if got, err := plugin.ReissueLock(catalog, []environment.Environment{env}, runtimeLock, nil); err != nil || !reflect.DeepEqual(got, runtimeLock) {
		t.Fatalf("Runtime-only lock: %v", err)
	}
}
