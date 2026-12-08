package threeelement

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// This file resolves the three merge inputs from a directory of model
// documents, which the parallel-editing design names as the still-missing
// automatic input path (§5: 実Sourceからの`-base`／`-ours`／`-theirs`の自動解決).
//
// The convention this file implements is minimal and on the disk it serves:
// within one directory,
//
//	base.json    -- the common ancestor
//	ours.json    -- our side's edit
//	theirs.json  -- their side's edit
//
// The names are fixed on purpose. A caller that wants different names states
// the paths itself with -base/-ours/-theirs; automatic resolution only earns
// its existence if it removes *all* naming decisions from the caller, and
// guessing "maybe invoice.json is theirs" would put the guess between two
// humans and the version they each hold.
//
// What resolution reports, and what it must never do:
//
//   - it reports the three resolved paths, so the caller can see exactly which
//     files the merge will read;
//   - it refuses when a side is missing, when a side is a directory, when the
//     directory itself is not readable, or when the same file is resolved for
//     two sides -- two sides reading one file cannot be a three-way merge,
//     because the two edits would be one edit;
//   - it never writes and never guesses a side that is not on disk.
func ResolveMergeInputs(dir string) (MergeInputs, error) {
	if strings.TrimSpace(dir) == "" {
		return MergeInputs{}, errors.New("a model directory is required")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return MergeInputs{}, fmt.Errorf("the model directory cannot be read: %w", err)
	}
	if !info.IsDir() {
		return MergeInputs{}, errors.New("the model path is not a directory")
	}

	var inputs MergeInputs
	sides := []struct {
		side string
		name string
	}{
		{MergeProposalSideBase, "base.json"},
		{MergeProposalSideOurs, "ours.json"},
		{MergeProposalSideTheirs, "theirs.json"},
	}
	// The identity comparison is by file, not by path: a hard link or a symlink
	// gives two sides different paths while they read the same bytes, and two
	// sides that are one file cannot be a three-way merge -- the two edits
	// would be one edit.
	identities := []struct {
		side string
		info os.FileInfo
	}{}
	for _, side := range sides {
		path := filepath.Join(dir, side.name)
		entry, err := os.Stat(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return MergeInputs{}, errors.New(
					"the " + side.side + " side is missing: expected " + side.name + " in " + dir)
			}
			return MergeInputs{}, fmt.Errorf("the %s side cannot be read: %w", side.side, err)
		}
		if entry.IsDir() {
			return MergeInputs{}, errors.New(
				"the " + side.side + " side is a directory, not a model document: " + path)
		}
		for _, prior := range identities {
			if os.SameFile(prior.info, entry) {
				return MergeInputs{}, errors.New(
					"two sides resolve to the same file (" + prior.side + " and " + side.side + "): " + path +
						"; a three-way merge needs three distinct documents")
			}
		}
		identities = append(identities, struct {
			side string
			info os.FileInfo
		}{side.side, entry})
	}
	inputs.Base = filepath.Join(dir, "base.json")
	inputs.Ours = filepath.Join(dir, "ours.json")
	inputs.Theirs = filepath.Join(dir, "theirs.json")
	inputs.Directory = dir
	return inputs, nil
}

// MergeInputs is the result of resolving the three merge inputs from one
// directory.
type MergeInputs struct {
	// Directory is the directory the inputs were resolved from, as given.
	Directory string `json:"directory"`
	// Base, Ours and Theirs are the resolved absolute-or-given paths, in the
	// fixed side order a caller can read positionally.
	Base   string `json:"base"`
	Ours   string `json:"ours"`
	Theirs string `json:"theirs"`
}
