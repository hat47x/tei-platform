package main

import (
	"strings"
	"testing"

	"tei/internal/adoption"
)

// TestAdoptionOwnerCommandsExistInTheCatalogue closes the gap the adoption
// package cannot close itself: it names the existing surfaces a next step is
// handed to, but it cannot see the CLI catalogue. A handoff to a command that
// was renamed or never existed is worse than no handoff, because a caller
// follows it and fails.
//
// The check runs against acceptedCommands, the same list dispatch uses, so a
// rename in one place fails here instead of being found by a reader.
func TestAdoptionOwnerCommandsExistInTheCatalogue(t *testing.T) {
	// acceptedCommands holds command words, while a handoff names a full
	// invocation ("tei db-introspect"). The first word after "tei" is the
	// command; a two-word command such as "three-element rea-intake" is matched
	// on its first word because that is what dispatch keys on.
	accepted := map[string]bool{}
	for _, name := range acceptedCommands {
		accepted[name] = true
	}

	commands := adoption.OwnerCommands()
	if len(commands) == 0 {
		t.Fatal("adoption.OwnerCommands is empty; the report names nothing to check")
	}
	for _, command := range commands {
		if !strings.HasPrefix(command, "tei ") {
			t.Fatalf("handoff %q does not name an invocation that starts with `tei`", command)
		}
		words := strings.Fields(strings.TrimPrefix(command, "tei "))
		if len(words) == 0 {
			t.Fatalf("handoff %q names no command", command)
		}
		head := words[0]
		if !accepted[head] {
			t.Fatalf("handoff %q names `%s`, which is not in acceptedCommands", command, head)
		}
		// A second word that is a flag is not a subcommand: it selects one
		// report shape of the command the handoff names, and the value that
		// follows it must be one the catalogue advertises. `tei adoption-plan
		// -aspect model-candidate` dispatches adoption-plan; the aspect value
		// is checked against the catalogue's own value set below.
		if len(words) > 1 && !strings.HasPrefix(words[1], "-") {
			if !isKnownSubcommand(head, words[1]) {
				t.Fatalf("handoff %q names subcommand `%s %s`, which this CLI does not dispatch",
					command, head, words[1])
			}
		}
		if len(words) > 2 && words[1] == "-aspect" {
			assertAspectIsAdvertised(t, command, head, words[2])
		}
	}
}

// assertAspectIsAdvertised refuses a handoff whose `-aspect` value the
// catalogue does not advertise: naming a report shape the command refuses
// would send the caller to an INVALID_ARGUMENT instead of a report.
func assertAspectIsAdvertised(t *testing.T, command, head, aspect string) {
	t.Helper()
	sets, _ := argumentValueSets(head)
	advertised := map[string]bool{}
	for _, value := range sets["aspect"] {
		advertised[value] = true
	}
	if len(advertised) == 0 {
		t.Fatalf("the catalogue advertises no -aspect values for %s; the handoff %q cannot be checked", head, command)
	}
	if !advertised[aspect] {
		t.Fatalf("handoff %q names aspect %q, which the catalogue does not advertise for %s (%v)",
			command, aspect, head, sets["aspect"])
	}
}

// isKnownSubcommand reports whether `head sub` is a dispatched pair. It covers
// only the two-word families a handoff may name; anything else is reported by
// the caller as unknown rather than silently allowed.
func isKnownSubcommand(head, sub string) bool {
	switch head {
	case "three-element":
		for _, name := range threeElementSubcommandNames() {
			if name == sub {
				return true
			}
		}
		return false
	}
	// A family this helper does not know would let an unchecked second word
	// through, so answer false and let the caller see the mismatch.
	return false
}
