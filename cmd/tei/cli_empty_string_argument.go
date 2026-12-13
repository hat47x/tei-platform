package main

import (
	"flag"
	"fmt"
)

// emptyStringFlagsNotAllowed is the self-parsed commands' view of the same
// declaration field: EmptyStringGuards names the string flags whose empty value
// is a mistake rather than "the caller omitted the flag". It is derived from
// the single command declarations (C5); the shared parser's view
// (emptyStringGuardedFlags) is derived from the same field.
var emptyStringFlagsNotAllowed = declaredEmptyStringFlagsNotAllowed()

func declaredEmptyStringFlagsNotAllowed() map[string][]string {
	out := map[string][]string{}
	for _, declaration := range declaredCommandDecls() {
		if len(declaration.EmptyStringGuards) == 0 {
			continue
		}
		out[declaration.Name] = append([]string(nil), declaration.EmptyStringGuards...)
	}
	return out
}

// emptyStringFlag returns the first flag in names that the caller passed with
// an empty value, or "" when every one of them carries a value. A flag the
// caller left out keeps its declared default and is never reported.
func emptyStringFlag(fs *flag.FlagSet, names []string) string {
	passed := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { passed[f.Name] = true })
	for _, name := range names {
		if !passed[name] {
			continue
		}
		f := fs.Lookup(name)
		if f == nil {
			continue
		}
		getter, ok := f.Value.(flag.Getter)
		if !ok {
			continue
		}
		if value, ok := getter.Get().(string); ok && value == "" {
			return name
		}
	}
	return ""
}

// invalidEmptyStringArgument rejects an explicitly empty value for the flags
// this command cannot interpret. Returning nil means the caller either omitted
// the flag or gave it a value.
func invalidEmptyStringArgument(fs *flag.FlagSet, command string) error {
	name := emptyStringFlag(fs, emptyStringFlagsNotAllowed[command])
	if name == "" {
		return nil
	}
	return fmt.Errorf("%s: -%s must not be an empty string; omit the flag to use its default", command, name)
}
