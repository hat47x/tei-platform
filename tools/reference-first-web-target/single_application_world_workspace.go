//go:build !tei_frozen_world && ((tei_order_only && !tei_repair_only) || (tei_repair_only && !tei_order_only))

package main

import (
	"tei/internal/ir"
	"tei/internal/settingstartup"
	"tei/internal/workspace"
)

// Default first-Web reference keeps loading the real Workspace at startup.
func loadSingleApplicationWorld(path, _, _, _ string) (ir.World, error) {
	world, _, err := loadSingleApplicationWorkspace(path, "", "", "")
	return world, err
}

// loadSingleApplicationWorkspace loads the real Workspace and also returns the
// Load result, so the startup settings check reads the same observation the
// World came from. Loading twice would let the two answers disagree.
func loadSingleApplicationWorkspace(path, _, _, _ string) (ir.World, settingstartup.Input, error) {
	loaded, err := workspace.Load(path)
	if err != nil {
		return ir.World{}, settingstartup.Input{}, err
	}
	return loaded.World, loaded.SettingsStartupInput(), nil
}
