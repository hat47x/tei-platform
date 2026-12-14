package main

import (
	"regexp"
	"strings"
	"testing"
)

// Conditional requirements are the part of a subcommand's grammar the
// required/optional name lists cannot state: "one of these", "this replaces
// those". They are prose, so this file keeps them honest in two ways: every flag
// a sentence names must be a flag the row already advertises, and the subcommands
// whose implementation offers an alternative must say so.

// TestSubcommandConditionalRequirementsNameAdvertisedFlags rejects a conditional
// sentence that names a flag the row does not advertise. A sentence is how a
// caller reads the rule, so a stale flag name there teaches a wrong call even
// when the two name lists are right.
func TestSubcommandConditionalRequirementsNameAdvertisedFlags(t *testing.T) {
	flagPattern := regexp.MustCompile(`-[a-z][a-z0-9-]*`)
	for _, sub := range threeElementSubcommands {
		accepted := map[string]bool{}
		for _, name := range append(append([]string{}, sub.RequiredFlags...), sub.OptionalFlags...) {
			accepted[name] = true
		}
		for _, sentence := range sub.ConditionalRequirements {
			for _, token := range flagPattern.FindAllString(sentence, -1) {
				name := strings.TrimPrefix(token, "-")
				if !accepted[name] {
					t.Errorf("%s conditional requirement names %q, which the row does not advertise: %q",
						sub.Name, token, sentence)
				}
			}
		}
	}
}

// TestThreeElementConditionalRequirementsStateTheAlternatives checks the
// subcommands whose grammar offers a replacement or an at-most-one choice to a
// required-looking flag set. Three-element merge is the case a caller hits first:
// its table names base/ours/theirs as required, while -inputs replaces all three
// (naming -inputs with any of them is refused, #7792). dev-check and check-rows
// read rows from exactly one of three flags (#7826).
func TestThreeElementConditionalRequirementsStateTheAlternatives(t *testing.T) {
	wants := map[string][]string{
		"merge":      {"-inputs", "-base", "-ours", "-theirs"},
		"dev-check":  {"-rows", "-rows-file", "-rows-dsn"},
		"check-rows": {"-rows", "-rows-file", "-rows-dsn"},
	}
	for name, tokens := range wants {
		var record *cliSubcommandRecord
		for i := range threeElementSubcommands {
			if threeElementSubcommands[i].Name == name {
				record = &threeElementSubcommands[i]
				break
			}
		}
		if record == nil {
			t.Fatalf("%s is not advertised as a three-element subcommand", name)
		}
		if len(record.ConditionalRequirements) == 0 {
			t.Errorf("%s advertises no conditional requirement; its alternatives are unreadable from the name lists", name)
			continue
		}
		joined := strings.Join(record.ConditionalRequirements, " ")
		for _, token := range tokens {
			if !strings.Contains(joined, token) {
				t.Errorf("%s conditional requirement does not name %s: %q", name, token, joined)
			}
		}
	}
}
