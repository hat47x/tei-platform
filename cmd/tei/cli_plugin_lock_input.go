package main

import (
	"fmt"
	"os"

	"tei/internal/plugin"
)

// decodePluginLockFile reads a Plugin Lock file through plugin.DecodeLock,
// which accepts both the bare lock object and the `tei.cli.plugin-lock/v0`
// envelope that `tei plugin-lock` writes.
//
// The CLI writes the envelope, so a pipeline must be able to feed that file
// straight back into -plugin-lock without an external `jq`/`python3` step
// (#3183). Errors name the file rather than a JSON offset inside it.
func decodePluginLockFile(path string) (plugin.Lock, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return plugin.Lock{}, err
	}
	lock, err := plugin.DecodeLock(raw)
	if err != nil {
		return plugin.Lock{}, fmt.Errorf("%s: %w", path, err)
	}
	return lock, nil
}
