package main

import (
	"path/filepath"
	"testing"

	dispatch "tei/tools/reference-external-role-dispatcher/internal"
)

// The shipped config.example.json is the README's first step, so it must load
// through the same path the CLI uses and resolve every role it declares.
//
// No test read that file before: a broken example would only surface when a user
// copied it. This pins the file, its schema, and that each declared role names a
// model -- the failure mode a structure check cannot see.
func TestShippedExampleConfigLoadsAndResolves(t *testing.T) {
	path := filepath.Join("..", "..", "config.example.json")
	cfg, err := dispatch.LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig(%s): %v", path, err)
	}

	if len(cfg.Roles) == 0 {
		t.Fatal("the example declares no roles")
	}
	for _, role := range cfg.Roles {
		resolved, err := dispatch.ResolveRoleModel(cfg, role.Name)
		if err != nil {
			t.Errorf("role %q does not resolve: %v", role.Name, err)
			continue
		}
		if resolved.ID == "" {
			t.Errorf("role %q resolved to a model with no id", role.Name)
		}
		// A resolved model must be one the file actually declares.
		declared := false
		for _, m := range cfg.Models {
			if m.ID == resolved.ID {
				declared = true
				break
			}
		}
		if !declared {
			t.Errorf("role %q resolved to %q, which the file does not declare", role.Name, resolved.ID)
		}
	}
}
