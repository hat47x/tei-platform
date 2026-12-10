package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/environment"
	"tei/internal/plugin"
	"tei/internal/validation"
)

const defaultWorkspaceLockPath = ".tei/plugin-lock.json"

func writePluginLockCommand(out io.Writer, workspacePath, worldPath, outputPath string, environmentSpecified bool, extraArgs int) (int, error) {
	const command = "plugin-lock"
	if workspacePath == "" || worldPath != "" || environmentSpecified || extraArgs != 0 || strings.TrimSpace(outputPath) == "" {
		return resultInvalidArgument(out, command, "-out requires -workspace and does not accept -world, -environment or positional arguments")
	}
	lockPath := filepath.FromSlash(defaultWorkspaceLockPath)
	expected, expectedErr := filepath.Abs(filepath.Join(workspacePath, lockPath))
	actual, actualErr := filepath.Abs(outputPath)
	if expectedErr != nil || actualErr != nil || (filepath.Clean(outputPath) != lockPath && actual != expected) {
		return resultInvalidArgument(out, command, "-out must name the Workspace lock "+defaultWorkspaceLockPath)
	}
	root, err := os.OpenRoot(workspacePath)
	if err != nil {
		return resultLoadFailure(out, command, err)
	}
	defer root.Close()
	// Snapshot the lock before resolving Source. A newer writer may complete
	// while this caller is still reading and validating its Workspace.
	previous, err := readWorkspacePluginLock(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return emitResult(out, resultFailure(command, resultCodeInvalidPluginLock, err), 2)
	}
	world, identity, err := loadWorldWithIdentity("", workspacePath)
	if err != nil {
		return resultLoadFailure(out, command, err)
	}
	if diagnostics := validation.Validate(world); validation.HasErrors(diagnostics) {
		return resultValidationFailure(out, command, diagnostics)
	}
	catalog := plugin.Catalog{Plugins: world.Plugins, Bundles: world.Bundles}
	lock, err := writeWorkspacePluginLock(root, previous, catalog, world.Environments)
	if err != nil {
		code := resultCodePluginLockFailed
		if plugin.IsInvalidLock(err) {
			code = resultCodeInvalidPluginLock
		}
		return emitResult(out, resultFailure(command, code, err), 2)
	}
	return emitResult(out, resultEnvelopeWithWorkspace(command, "", lock, identity), 0)
}

const pluginLockUpdateReservation = ".tei/.plugin-lock-update"

func writeWorkspacePluginLock(root *os.Root, previous []byte, catalog plugin.Catalog, environments []environment.Environment) (plugin.Lock, error) {
	if err := root.Mkdir(".tei", 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return plugin.Lock{}, err
	}
	if info, err := root.Lstat(".tei"); err != nil || !info.IsDir() {
		return plugin.Lock{}, fmt.Errorf("Workspace .tei must be a directory")
	}
	// The reservation serializes CLI writers through the comparison and
	// replacement. Callers that resolved from a stale snapshot must retry.
	if err := root.Mkdir(pluginLockUpdateReservation, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return plugin.Lock{}, fmt.Errorf("Workspace plugin lock update is reserved at %s; retry after active updates finish. After an interrupted update, confirm no writer is active before removing the reservation and its staged file", pluginLockUpdateReservation)
		}
		return plugin.Lock{}, fmt.Errorf("reserve Workspace plugin lock update: %w", err)
	}
	defer root.Remove(pluginLockUpdateReservation)

	if err := verifyWorkspacePluginLock(root, previous); err != nil {
		return plugin.Lock{}, err
	}
	var updated plugin.Lock
	var err error
	if previous == nil {
		updated, err = catalog.BuildLockScoped(environments)
	} else {
		var existing plugin.Lock
		existing, err = decodePluginLockBytes(defaultWorkspaceLockPath, previous)
		if err != nil {
			return plugin.Lock{}, &plugin.InvalidLockError{Message: err.Error()}
		}
		updated, err = catalog.UpdateRuntimeLockScoped(environments, existing)
	}
	if err != nil {
		return plugin.Lock{}, err
	}
	raw, err := json.MarshalIndent(updated, "", "  ")
	if err != nil {
		return plugin.Lock{}, err
	}
	raw = append(raw, '\n')
	const staged = pluginLockUpdateReservation + "/plugin-lock.json"
	defer root.Remove(staged)
	if !bytes.Equal(raw, previous) {
		if err := root.WriteFile(staged, raw, 0o644); err != nil {
			return plugin.Lock{}, err
		}
	}
	if err := verifyWorkspacePluginLock(root, previous); err != nil {
		return plugin.Lock{}, err
	}
	if bytes.Equal(raw, previous) {
		return updated, nil
	}
	if err := root.Rename(staged, defaultWorkspaceLockPath); err != nil {
		return plugin.Lock{}, err
	}
	return updated, nil
}

func verifyWorkspacePluginLock(root *os.Root, expected []byte) error {
	current, err := readWorkspacePluginLock(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if !bytes.Equal(expected, current) || (expected == nil) != (current == nil) {
		return fmt.Errorf("Workspace plugin lock changed during the update")
	}
	return nil
}

func readWorkspacePluginLock(root *os.Root) ([]byte, error) {
	info, err := root.Lstat(defaultWorkspaceLockPath)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Workspace plugin lock must be a regular file")
	}
	return root.ReadFile(defaultWorkspaceLockPath)
}
