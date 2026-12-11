package main

import (
	"errors"
	"strings"
)

// errEmptyDestructiveNaming is returned when -allow-destructive carries no
// version name.
var errEmptyDestructiveNaming = errors.New("-allow-destructive needs a version ID; an unnamed consent would cover every version")

// destructiveAllowedFor reports whether the caller named this version with
// -allow-destructive. The naming is per execution: it expires with the command
// and is recorded nowhere, so a later execution must read the version again.
func destructiveAllowedFor(names versionFlags, versionID string) bool {
	for _, named := range names {
		if named == versionID {
			return true
		}
	}
	return false
}

// versionFlags collects the versions a caller named with -allow-destructive.
// The flag is repeatable, one version per occurrence, because naming several
// versions in one value would make a typo read as another version's ID.
type versionFlags []string

// String renders the named versions for the flag package's usage output.
func (v versionFlags) String() string {
	return strings.Join(v, ", ")
}

// Set appends one named version, rejecting an empty naming: a caller that
// passes -allow-destructive with no version has not said which version it
// read, and an unnamed consent would cover every version.
func (v *versionFlags) Set(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return errEmptyDestructiveNaming
	}
	*v = append(*v, trimmed)
	return nil
}
