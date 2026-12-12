package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"

	"tei/internal/codegen/record"
	"tei/internal/plugin"
)

func platformGeneratorPinID(generatorID string) string {
	return generatorID + "/" + runtime.GOOS + "/" + runtime.GOARCH
}

// verifyWorkspaceGeneratorExecutable verifies only the optional executable
// pin used by this target. Runtime ownership and other generation inputs
// remain the responsibility of their respective readers.
func verifyWorkspaceGeneratorExecutable(workspacePath string, generator record.GeneratorPin, useLegacyLock bool) (*record.ExternalInput, error) {
	root, err := os.OpenRoot(workspacePath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	raw, err := readWorkspacePluginLock(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lock, err := decodePluginLockBytes(defaultWorkspaceLockPath, raw)
	if err != nil {
		return nil, err
	}
	id := platformGeneratorPinID(generator.ID)
	pin, found, err := plugin.LookupLockedGeneratorExecutable(lock, id, generator.Version)
	if err != nil {
		return nil, err
	}
	if !found {
		for _, pin := range lock.GenerationInputs {
			if !useLegacyLock && pin.Kind == plugin.GenerationInputGeneratorExecutable && pin.ID == generator.ID {
				return nil, fmt.Errorf("generator executable pin %s has no platform; migrate it to %s before using the shared lock", pin.ID, id)
			}
		}
		return nil, nil
	}
	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("generator executable verification requires Linux procfs")
	}
	image, err := readRunningGeneratorImage()
	if err != nil {
		return nil, err
	}
	if record.Fingerprint(image) != pin.Digest {
		return nil, fmt.Errorf("generator executable digest differs from the lock for %s", id)
	}
	return &record.ExternalInput{
		ID:      string(pin.Kind) + ":" + pin.ID,
		Version: pin.Version,
		Digest:  pin.Digest,
	}, nil
}
