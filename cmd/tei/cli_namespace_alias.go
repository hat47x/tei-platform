package main

// P0-2 (#6920, #1158): namespaced spellings for the CLI commands.
//
// The catalogue places every command in a logical namespace (plugin,
// deployment, database, rule, ...), but argv still spells the flat canonical
// name (`plugin-lock`). A DSL Shell, Studio or an external AI that reads the
// catalogue should be able to call the namespace/verb form it sees there, so
// this file accepts an additional spelling: `tei plugin lock` resolves to
// `tei plugin-lock`, and `tei database introspect` to `tei db-introspect`.
//
// The alias layer is a projection of cliCommandPlacements, not a second
// command list:
//
//   - the first word is the namespace id, and it is only used when that word
//     is not itself a dispatched command (model, three-element and operations
//     already dispatch their own subcommands);
//   - the remaining words come from the canonical name with the namespace
//     prefix removed (`plugin-package-verify` -> `plugin package verify`);
//     a command whose name does not carry the namespace prefix keeps its own
//     name as the final word (`rule validate`);
//   - an alias that two commands would share is dropped, so a resolution is
//     always unambiguous. Dropped aliases fall back to the flat name, which
//     never changes.
//
// The canonical flat name stays the wire name in the catalogue, help text and
// completion scripts. The alias is accepted input, not a new spelling to
// advertise as the primary one.

import (
	"sort"
	"strings"
)

// cliNamespaceAlias is one accepted namespaced spelling and the command it
// dispatches to.
type cliNamespaceAlias struct {
	Words   []string
	Command string
}

// cliNamespaceAliases is the resolved alias table, longest spelling first so
// `plugin lock status` is tried before a `plugin lock` prefix.
var cliNamespaceAliases = buildNamespaceAliases()

// aliasExcludedNamespaces are the namespaces whose first word is also a
// dispatched command (model, three-element, operations, dsl). Their existing
// subcommand or command grammar already owns the second word.
var aliasExcludedNamespaces = map[string]bool{
	"dsl":           true,
	"model":         true,
	"operations":    true,
	"three-element": true,
}

func buildNamespaceAliases() []cliNamespaceAlias {
	byWords := map[string][]string{} // key -> commands that asked for it
	keyToWords := map[string][]string{}
	for command, placement := range cliCommandPlacements {
		words, ok := aliasWordsFor(command, placement.Namespace)
		if !ok {
			continue
		}
		key := strings.Join(words, " ")
		byWords[key] = append(byWords[key], command)
		keyToWords[key] = words
	}
	var aliases []cliNamespaceAlias
	for key, commands := range byWords {
		if len(commands) != 1 {
			// Two commands would answer the same namespaced spelling. Keep the
			// flat forms and drop the alias rather than pick a winner.
			continue
		}
		if isAcceptedCommand(keyToWords[key][0]) {
			continue
		}
		aliases = append(aliases, cliNamespaceAlias{Words: keyToWords[key], Command: commands[0]})
	}
	sort.Slice(aliases, func(i, j int) bool {
		if len(aliases[i].Words) != len(aliases[j].Words) {
			return len(aliases[i].Words) > len(aliases[j].Words)
		}
		return strings.Join(aliases[i].Words, " ") < strings.Join(aliases[j].Words, " ")
	})
	return aliases
}

// aliasWordsFor derives the namespaced spelling of one command. It returns
// false when the namespace is excluded, unknown, or when the first word would
// collide with a dispatched command.
func aliasWordsFor(command, namespace string) ([]string, bool) {
	if aliasExcludedNamespaces[namespace] {
		return nil, false
	}
	if _, ok := namespaceID(namespace); !ok {
		return nil, false
	}
	if isAcceptedCommand(namespace) {
		return nil, false
	}
	tokens := strings.Split(command, "-")
	var rest []string
	switch {
	case len(tokens) > 1 && tokens[0] == namespace:
		rest = tokens[1:]
	case namespace == "database" && len(tokens) > 1 && tokens[0] == "db":
		// db-call is spelled database call: the namespace id is the logical
		// family, not the legacy `db` prefix.
		rest = tokens[1:]
	default:
		// The canonical name does not carry the namespace prefix (validate,
		// commands, desired-schema); keep the whole name as the final word.
		rest = []string{command}
	}
	words := append([]string{namespace}, rest...)
	if len(words) < 2 {
		return nil, false
	}
	return words, true
}

// resolveNamespaceAlias matches the start of argv against the alias table.
// It returns the canonical command and the remaining arguments unchanged.
func resolveNamespaceAlias(args []string) (string, []string, bool) {
	for _, alias := range cliNamespaceAliases {
		if len(args) < len(alias.Words) {
			continue
		}
		if !sameAliasWords(args[:len(alias.Words)], alias.Words) {
			continue
		}
		return alias.Command, args[len(alias.Words):], true
	}
	return "", nil, false
}

func sameAliasWords(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// namespaceAliasForCommand returns the accepted namespaced spelling of one
// canonical command, for help text and tests.
func namespaceAliasForCommand(command string) ([]string, bool) {
	for _, alias := range cliNamespaceAliases {
		if alias.Command == command {
			return alias.Words, true
		}
	}
	return nil, false
}

// isDeclaredNamespaceWord reports whether argv's first word is a namespace a
// spelling can start with: declared, and not also a dispatched command.
func isDeclaredNamespaceWord(word string) bool {
	if isAcceptedCommand(word) {
		return false
	}
	_, ok := namespaceID(word)
	return ok
}

// failedNamespaceAliasAttempt names what the caller actually tried when the
// first word was a namespace but no alias matched. The old rejection named only
// the namespace word, so `tei plugin no-such` answered `unknown command
// "plugin"` and hid the part that was wrong.
func failedNamespaceAliasAttempt(args []string) (string, bool) {
	if len(args) == 0 || !isDeclaredNamespaceWord(args[0]) {
		return "", false
	}
	words := []string{args[0]}
	for _, arg := range args[1:] {
		if strings.HasPrefix(arg, "-") {
			break
		}
		words = append(words, arg)
	}
	if len(words) < 2 {
		return "", false
	}
	return strings.Join(words, " "), true
}
