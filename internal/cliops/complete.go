package cliops

// Completion as a shared function (P0-2): the CLI generates static scripts for
// bash/zsh/fish/PowerShell, but a DSL Shell or a Studio command palette needs
// the same answer in process. Complete takes the catalogue and the words already
// typed and returns the next candidates, using the same rules the static
// scripts encode:
//
//   - at the start, every dispatched command and every namespace alias;
//   - after a parent command or an alias prefix, its next word;
//   - after a flag, the advertised closed value set;
//   - after a complete command, its flags (and `-h`/`-help`);
//   - a word starting with `-` asks for flags, never for command words.
//
// Unknown prefixes return no candidates instead of guessing.

import (
	"sort"
	"strings"
)

// Complete returns the completion candidates for `typed` words already entered
// and the `current` partial word. `typed` excludes the program name and the
// current word.
func Complete(catalog Catalog, typed []string, current string) []string {
	if strings.HasPrefix(current, "-") {
		// `-flag=value` is one argv token for Go's flag package. The closed
		// value set belongs after the `=`, not in the flag list.
		if flag, ok := flagEqualsName(current); ok {
			values, found := commandFlagValues(catalog, typed, flag)
			if !found {
				return nil
			}
			candidates := make([]string, 0, len(values))
			for _, value := range values {
				candidates = append(candidates, flag+"="+value)
			}
			return filterByPrefix(candidates, current)
		}
		return filterByPrefix(commandFlags(catalog, typed), current)
	}
	if len(typed) > 0 {
		previous := typed[len(typed)-1]
		if strings.HasPrefix(previous, "-") {
			if values, ok := commandFlagValues(catalog, typed[:len(typed)-1], previous); ok {
				return filterByPrefix(values, current)
			}
			// A flag with no advertised value set completes nothing here; a
			// path flag is left to the shell's file completion.
			return nil
		}
	}
	return filterByPrefix(nextWords(catalog, typed), current)
}

// filterByPrefix keeps the candidates that extend the partial word. The static
// shell scripts leave this to compgen; a DSL Shell or Studio calling the
// function gets the same answer either way.
func filterByPrefix(candidates []string, prefix string) []string {
	if prefix == "" {
		return candidates
	}
	out := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if strings.HasPrefix(candidate, prefix) {
			out = append(out, candidate)
		}
	}
	return out
}

// commandFlags resolves the command at typed and returns its flags plus help.
func commandFlags(catalog Catalog, typed []string) []string {
	canonical, ok := resolvePath(catalog, typed)
	if !ok {
		return []string{"-h", "-help"}
	}
	command, ok := LookupCommand(catalog, canonical)
	if !ok {
		return []string{"-h", "-help"}
	}
	flags := []string{"-h", "-help"}
	for _, name := range command.RequiredFlags {
		flags = append(flags, "-"+name)
	}
	for _, name := range command.OptionalFlags {
		flags = append(flags, "-"+name)
	}
	return dedupeSorted(flags)
}

// commandFlagValues returns the advertised values of the flag that follows the
// command at typed.
func commandFlagValues(catalog Catalog, typed []string, flag string) ([]string, bool) {
	canonical, ok := resolvePath(catalog, typed)
	if !ok {
		return nil, false
	}
	command, ok := LookupCommand(catalog, canonical)
	if !ok {
		return nil, false
	}
	values, ok := command.ArgumentValues[strings.TrimPrefix(flag, "-")]
	if !ok || len(values) == 0 {
		return nil, false
	}
	return append([]string(nil), values...), true
}

// nextWords returns the next command word after typed: a subcommand of a
// parent, the next word of a longer alias, or the root dispatch surface.
func nextWords(catalog Catalog, typed []string) []string {
	var out []string
	if len(typed) == 0 {
		for _, command := range catalog.Commands {
			out = append(out, command.Name)
		}
		for _, alias := range catalog.Aliases {
			if len(alias.Words) > 0 {
				out = append(out, alias.Words[0])
			}
		}
		return dedupeSorted(out)
	}
	if !pathIsKnown(catalog, typed) {
		return nil
	}
	// Parent command subcommands: `model` and `three-element`.
	for _, command := range catalog.Commands {
		if command.Name != typed[0] || len(typed) != 1 {
			continue
		}
		for _, sub := range command.Subcommands {
			out = append(out, sub.Name)
		}
	}
	// Alias continuations: a longer spelling that starts with the typed words.
	for _, alias := range catalog.Aliases {
		if len(alias.Words) <= len(typed) {
			continue
		}
		if !sameWords(typed, alias.Words[:len(typed)]) {
			continue
		}
		out = append(out, alias.Words[len(typed)])
	}
	return dedupeSorted(out)
}

// resolvePath turns typed words into the canonical command they name, if any.
func resolvePath(catalog Catalog, typed []string) (string, bool) {
	if len(typed) == 0 {
		return "", false
	}
	return ResolveCommandName(catalog, strings.Join(typed, " "))
}

// pathIsKnown reports whether typed is a prefix the catalogue knows: a root
// command, a parent plus its subcommand, or an alias prefix.
func pathIsKnown(catalog Catalog, typed []string) bool {
	if _, ok := resolvePath(catalog, typed); ok {
		return true
	}
	if len(typed) == 1 {
		for _, command := range catalog.Commands {
			if command.Name == typed[0] && len(command.Subcommands) > 0 {
				return true
			}
		}
	}
	for _, alias := range catalog.Aliases {
		if len(alias.Words) >= len(typed) && sameWords(typed, alias.Words[:len(typed)]) {
			return true
		}
	}
	return false
}

// flagEqualsName returns the flag name of a `-flag=value` word, or false for a
// plain `-flag` or a word whose `=` is not after a single-dash flag. The CLI
// advertises single-dash flags, so `--flag=value` is not rewritten here.
func flagEqualsName(current string) (string, bool) {
	index := strings.Index(current, "=")
	if index <= 1 || !strings.HasPrefix(current, "-") || strings.HasPrefix(current, "--") {
		return "", false
	}
	return current[:index], true
}

func sameWords(left, right []string) bool {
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

func dedupeSorted(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}
