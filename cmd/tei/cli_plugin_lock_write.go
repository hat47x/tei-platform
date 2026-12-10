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
	world, identity, err := loadWorldWithIdentity("", workspacePath)
	if err != nil {
		return resultLoadFailure(out, command, err)
	}
	if diagnostics := validation.Validate(world); validation.HasErrors(diagnostics) {
		return resultValidationFailure(out, command, diagnostics)
	}
	catalog := plugin.Catalog{Plugins: world.Plugins, Bundles: world.Bundles}
	lock, err := writeWorkspacePluginLock(workspacePath, catalog, world.Environments)
	if err != nil {
		code := resultCodePluginLockFailed
		if plugin.IsInvalidLock(err) {
			code = resultCodeInvalidPluginLock
		}
		return emitResult(out, resultFailure(command, code, err), 2)
	}
	return emitResult(out, resultEnvelopeWithWorkspace(command, "", lock, identity), 0)
}

func writeWorkspacePluginLock(workspacePath string, catalog plugin.Catalog, environments []environment.Environment) (plugin.Lock, error) {
	root, err := os.OpenRoot(workspacePath)
	if err != nil {
		return plugin.Lock{}, err
	}
	defer root.Close()
	if err := root.Mkdir(".tei", 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return plugin.Lock{}, err
	}
	if info, err := root.Lstat(".tei"); err != nil || !info.IsDir() {
		return plugin.Lock{}, fmt.Errorf("Workspace .tei must be a directory")
	}
	// All CLI writers reserve the same directory before reading the previous
	// file and keep the reservation until the replacement has been published.
	const reservation = ".tei/.plugin-lock-update"
	if err := root.Mkdir(reservation, 0o700); err != nil {
		return plugin.Lock{}, fmt.Errorf("reserve Workspace plugin lock update: %w", err)
	}
	defer root.Remove(reservation)

	previous, err := readWorkspacePluginLock(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return plugin.Lock{}, err
	}
	var updated plugin.Lock
	if errors.Is(err, fs.ErrNotExist) {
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
	const staged = reservation + "/plugin-lock.json"
	defer root.Remove(staged)
	if !bytes.Equal(raw, previous) {
		if err := root.WriteFile(staged, raw, 0o644); err != nil {
			return plugin.Lock{}, err
		}
	}
	current, err := readWorkspacePluginLock(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return plugin.Lock{}, err
	}
	if !bytes.Equal(previous, current) || (previous == nil) != (current == nil) {
		return plugin.Lock{}, fmt.Errorf("Workspace plugin lock changed during the update")
	}
	if bytes.Equal(raw, current) {
		return updated, nil
	}
	if err := root.Rename(staged, defaultWorkspaceLockPath); err != nil {
		return plugin.Lock{}, err
	}
	return updated, nil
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
