package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// A version ID can occur in Source without being a portable directory name.
// Keep the write inside this database unit and claim the file exclusively.
func writeMigrationVersion(workspace, databaseFile, version, declaration string) (string, error) {
	if !filepath.IsLocal(version) || version == "." || strings.ContainsAny(version, `/\:*?"<>|`) || strings.HasSuffix(version, ".") || strings.TrimSpace(version) != version {
		return "", fmt.Errorf("migration version %q must be a single directory name", version)
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return "", err
	}
	defer root.Close()
	dbDir := filepath.Dir(databaseFile)
	db, err := root.OpenRoot(dbDir)
	if err != nil {
		return "", err
	}
	defer db.Close()
	migrations, err := migrationDirectory(db, "migrations")
	if err != nil {
		return "", err
	}
	defer migrations.Close()
	dest, err := migrationDirectory(migrations, version)
	if err != nil {
		return "", err
	}
	defer dest.Close()
	path := filepath.Join(workspace, dbDir, "migrations", version, "migration.tei")
	f, err := dest.OpenFile("migration.tei", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if errors.Is(err, os.ErrExist) {
		return "", fmt.Errorf("version %s already exists at %s; plan-migration never overwrites a version a person may have edited", version, path)
	}
	if err != nil {
		return "", err
	}
	_, writeErr := f.WriteString(declaration)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return "", fmt.Errorf("writing version %s failed; inspect the incomplete file at %s: %w", version, path, err)
	}
	return path, nil
}

// A symlink to a sibling directory would still be inside the root but
// would publish the declaration under a different unit or version.
func migrationDirectory(parent *os.Root, name string) (*os.Root, error) {
	if err := parent.Mkdir(name, 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	before, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() {
		return nil, fmt.Errorf("migration directory %q must be a directory, not a link", name)
	}
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	after, err := dir.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		dir.Close()
		return nil, fmt.Errorf("migration directory %q changed while opening it", name)
	}
	return dir, nil
}
