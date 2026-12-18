package main

import (
	"strings"
	"testing"

	"tei/internal/cliops"
)

// TestGeneratedCompletionScriptsConsultTheQueryAPI pins the cross-shell
// fallback: the static tables answer the first two words, but a three-word
// namespace spelling (`plugin package verify`) and its flag positions are not
// in those tables. Every generated script must ask the same binary's
// `completion -complete` query instead of returning an empty answer.
//
// The query itself is checked through the shared in-process function, so the
// shell scripts and a Studio/DSL consumer are held to one answer.
func TestGeneratedCompletionScriptsConsultTheQueryAPI(t *testing.T) {
	for _, shell := range cliCompletionShells {
		script, err := completionScript(shell)
		if err != nil {
			t.Fatalf("completionScript(%q): %v", shell, err)
		}
		if !strings.Contains(script, "-complete") {
			t.Errorf("%s script has no fallback to the completion query", shell)
		}
	}
	// Each shell must resolve the program the user typed rather than assume a
	// PATH entry named `tei`.
	for shell, want := range map[string]string{
		"bash":       `"${COMP_WORDS[0]}" completion -complete`,
		"zsh":        `"${words[1]}" completion -complete`,
		"fish":       `command $program completion -complete`,
		"powershell": `& $program completion "-complete=`,
	} {
		script, err := completionScript(shell)
		if err != nil {
			t.Fatalf("completionScript(%q): %v", shell, err)
		}
		if !strings.Contains(script, want) {
			t.Errorf("%s script does not invoke the typed program's query (%q)", shell, want)
		}
	}
}

// TestCompletionQueryAnswersDeepNamespaceSpellings checks the answer the
// fallbacks delegate to: the third word of a namespace spelling and the flags
// after the full spelling are resolved from the catalogue, not guessed.
func TestCompletionQueryAnswersDeepNamespaceSpellings(t *testing.T) {
	catalog := commandSystemCatalog()
	if got := cliops.Complete(catalog, []string{"plugin", "package"}, "s"); !containsValue(got, "sign") {
		t.Errorf("completion after `plugin package` = %v, want sign among the alias continuations", got)
	}
	entry, ok := cliops.LookupCommand(catalog, "plugin-package-verify")
	if !ok {
		t.Fatal("plugin-package-verify is not in the catalogue")
	}
	flags := cliops.Complete(catalog, []string{"plugin", "package", "verify"}, "-")
	for _, flag := range entry.RequiredFlags {
		if !containsValue(flags, "-"+flag) {
			t.Errorf("flags after `plugin package verify` = %v, want -%s", flags, flag)
		}
	}
}

func containsValue(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
