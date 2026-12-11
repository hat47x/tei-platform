package workspace

import (
	"errors"
	"maps"
	"slices"

	"tei/internal/sourceindex"
)

// ErrGenerationInputVersionChanged means a single generation Load observed
// different inputs when two import edges selected the same provider root.
var ErrGenerationInputVersionChanged = errors.New("WORKSPACE_IMPORT_INPUT_VERSION_CHANGED: the same provider was read at different input versions")

// LoadForGeneration loads a Workspace and checks repeated provider reads
// before its caller can lower it. It checks observations within one Load,
// without exporting provider details or authorizing imported inputs for
// publication.
func LoadForGeneration(root string) (Result, error) {
	return loadForGeneration(root, loadHooks{})
}

type generationProviderInputs struct {
	manifest ManifestIdentity
	imports  []ResolvedImport
	parsed   map[string]string
	managed  map[string]string
}

func loadForGeneration(root string, hooks loadHooks) (Result, error) {
	first := make(map[string]generationProviderInputs)
	hooks.checkImportInputs = func(loaded Result) error {
		current := generationProviderInputs{
			manifest: loaded.ManifestIdentity(),
			imports:  slices.Clone(loaded.Imports),
			parsed:   generationSourceFingerprints(loaded.sourceSnapshot),
			managed:  generationSourceFingerprints(loaded.sourceManagedExtra),
		}
		if original, exists := first[loaded.sourceSnapshotRoot]; !exists {
			first[loaded.sourceSnapshotRoot] = current
		} else if original.manifest != current.manifest ||
			!slices.Equal(original.imports, current.imports) ||
			!maps.Equal(original.parsed, current.parsed) ||
			!maps.Equal(original.managed, current.managed) {
			return ErrGenerationInputVersionChanged
		}
		return nil
	}
	loaded, err := loadWithStackHooks(root, make(map[string]bool), hooks)
	if errors.Is(err, ErrGenerationInputVersionChanged) {
		// A nested Load can annotate the error with provider-local import
		// paths. Only the mismatch code should cross the generation boundary.
		return Result{}, ErrGenerationInputVersionChanged
	}
	return loaded, err
}

func generationSourceFingerprints(files map[string][]byte) map[string]string {
	fingerprints := make(map[string]string, len(files))
	for path, raw := range files {
		fingerprints[path] = sourceindex.Fingerprint(raw)
	}
	return fingerprints
}
