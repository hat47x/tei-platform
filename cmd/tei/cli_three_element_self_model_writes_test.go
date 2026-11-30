package main

import (
	"strings"
	"testing"
)

// The self-model's `effect` is read-only, and the model-level claim was unqualified:
// a reader could take "read-only" as "this CLI never writes anything". Two rea
// subcommands do write a file when -output is given (rea-intake writes the review
// packet, rea-candidates writes the candidate set). The description of those
// subcommands already said so; the model-level scope did not. These expectations
// keep the qualification in place, in both the machine-readable limit and the prose.

// The model's authorityLimits state the scope of the read-only claim.
func TestSelfModelScopesItsReadOnlyClaim(t *testing.T) {
	model := loadSelfModel(t)

	found := false
	for _, limit := range model.AuthorityLimits {
		if strings.Contains(limit, "rea") && strings.Contains(limit, "output") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the model's authorityLimits do not scope the read-only claim to the rea output paths: %v", model.AuthorityLimits)
	}

	// The prose must say the same: a reader who reads only the description has to
	// learn that two subcommands write.
	description := strings.ToLower(model.Description)
	if !strings.Contains(description, "write") {
		t.Fatalf("the model description claims read-only without saying which paths write: %q", model.Description)
	}
	if !strings.Contains(description, "rea-intake") || !strings.Contains(description, "rea-candidates") {
		t.Fatalf("the model description does not name the writing subcommands: %q", model.Description)
	}
}

// The two writing subcommands are real: each writes its file when -output is given.
// This is a statement about the subcommand descriptions, not about the file system
// (the actual write is covered by the rea tests).
func TestSelfModelNamesEveryWritingSubcommand(t *testing.T) {
	model := loadSelfModel(t)

	writers := map[string]bool{}
	for _, function := range model.FunctionElements {
		lower := strings.ToLower(function.Description)
		if strings.Contains(lower, "writes") {
			writers[function.ID] = true
		}
	}
	for _, want := range []string{"reaIntake", "reaCandidates"} {
		if !writers[want] {
			t.Fatalf("function %q does not say that it writes; the model-level scope names it", want)
		}
	}
	// No other subcommand may claim to write while the model says only these do.
	for id := range writers {
		if id != "reaIntake" && id != "reaCandidates" {
			t.Fatalf("function %q claims to write, which the model-level scope does not allow", id)
		}
	}
}
