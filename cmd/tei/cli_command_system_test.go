package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tei/internal/cliops"
)

// TestCommandSystemCoversTheDispatchSurface is the completeness expectation:
// every word the binary dispatches, and only those, appears once in the
// catalogue, with a declared namespace and a verb (a parent that dispatches
// subcommands may have no verb of its own).
func TestCommandSystemCoversTheDispatchSurface(t *testing.T) {
	catalog := commandSystemCatalog()
	// The literal is named here so tools/repository-plan-check can see that the
	// wire identifier has a test, not only a constant.
	if catalog.SchemaVersion != "tei.cli.command-catalog/v0" ||
		catalog.Scope != cliCommandSystemScope {
		t.Fatalf("unexpected command-system contract: %+v", catalog)
	}
	if len(catalog.Commands) != len(acceptedCommands) {
		t.Fatalf("catalog commands=%d dispatched=%d", len(catalog.Commands), len(acceptedCommands))
	}
	usedNamespaces := map[string]bool{}
	for _, namespace := range catalog.Namespaces {
		if namespace.ID == "" || namespace.Summary == "" {
			t.Fatalf("namespace without id/summary: %+v", namespace)
		}
		usedNamespaces[namespace.ID] = false
	}
	seen := map[string]bool{}
	for index, entry := range catalog.Commands {
		if entry.Name != acceptedCommands[index] {
			t.Fatalf("command %d is %q, dispatch order has %q", index, entry.Name, acceptedCommands[index])
		}
		if seen[entry.Name] {
			t.Fatalf("duplicate command %q", entry.Name)
		}
		seen[entry.Name] = true
		if entry.Namespace == "" {
			t.Errorf("%s has no namespace", entry.Name)
		}
		if _, declared := usedNamespaces[entry.Namespace]; !declared {
			t.Errorf("%s names undeclared namespace %q", entry.Name, entry.Namespace)
		} else {
			usedNamespaces[entry.Namespace] = true
		}
		if entry.Verb == "" && len(entry.Subcommands) == 0 {
			t.Errorf("%s has no verb and no subcommands", entry.Name)
		}
		if entry.Verb != "" && !cliCommonVerbs[entry.Verb] && entry.Namespace != "three-element" {
			t.Errorf("%s uses verb %q outside the shared vocabulary", entry.Name, entry.Verb)
		}
	}
	for _, name := range acceptedCommands {
		if !seen[name] {
			t.Errorf("%q is dispatched but absent from the command system", name)
		}
	}
	for namespace, used := range usedNamespaces {
		if !used {
			t.Errorf("namespace %q has no command", namespace)
		}
	}
}

// TestUnadvertisedCommandGrammarIsExposed fixes the P0-4 adoption: `tei dsl`
// stays outside the v0 JSON contract but its declared grammar is in the command
// catalogue, `commands -all` and the completion answer, so a consumer can
// discover its flags without a second list.
func TestUnadvertisedCommandGrammarIsExposed(t *testing.T) {
	catalog := commandSystemCatalog()
	var entry cliCommandSystemEntry
	for _, candidate := range catalog.Commands {
		if candidate.Name == "dsl" {
			entry = candidate
		}
	}
	if entry.Name == "" {
		t.Fatal("dsl is absent from the command system")
	}
	if entry.Advertised {
		t.Fatal("dsl must stay outside the read-only discovery catalogue")
	}
	if entry.Namespace != "dsl" || entry.Verb != "surface" {
		t.Fatalf("dsl placement = %s/%s", entry.Namespace, entry.Verb)
	}
	for _, want := range []string{"file", "workspace", "script", "decide"} {
		if !sliceContainsString(entry.RequiredFlags, want) && !sliceContainsString(entry.OptionalFlags, want) {
			t.Errorf("dsl grammar omits -%s", want)
		}
	}
	if !sliceContainsString(entry.RepeatableFlags, "-file") {
		t.Errorf("dsl does not declare -file repeatable: %v", entry.RepeatableFlags)
	}
	// The v1 all-commands document carries the same flags.
	var all cliAllCommandRecord
	for _, record := range commandCatalogAll().Commands {
		if record.Name == "dsl" {
			all = record
		}
	}
	if all.Name == "" || !sliceContainsString(all.OptionalFlags, "workspace") {
		t.Fatalf("commands -all dsl record = %+v", all)
	}
	// The shell completion tables include the unadvertised grammar's flags.
	bash := bashCompletion(completionWords())
	if !strings.Contains(bash, "            dsl) flags=\"") {
		t.Fatalf("bash does not complete dsl flags")
	}
	// P0-6's new target flags are declared too, even though target is outside
	// the v0 discovery catalogue.
	var target cliCommandSystemEntry
	for _, candidate := range catalog.Commands {
		if candidate.Name == "target" {
			target = candidate
		}
	}
	if target.Name == "" || target.Advertised {
		t.Fatalf("target entry = %+v", target)
	}
	for _, want := range []string{"workspace", "out"} {
		if !sliceContainsString(target.RequiredFlags, want) {
			t.Errorf("target required flags omit -%s: %v", want, target.RequiredFlags)
		}
	}
	for _, want := range []string{"verify", "verify-examples", "plan", "place", "require-closure"} {
		if !sliceContainsString(target.OptionalFlags, want) {
			t.Errorf("target optional flags omit -%s: %v", want, target.OptionalFlags)
		}
	}
	if !strings.Contains(bash, "            target) flags=\"") {
		t.Fatalf("bash does not complete target flags")
	}
	if got := cliops.Complete(commandSystemCatalog(), []string{"target"}, "-"); !sliceContainsString(got, "-verify") {
		t.Fatalf("cliops.Complete flags for target = %v", got)
	}
}

// TestCommandSystemTypedOutputMatchesDiscovery keeps the catalogue's output
// contract on the discovery records: an advertised command cannot claim one
// effect or schemaVersion here and another in `tei commands`.
func TestCommandSystemTypedOutputMatchesDiscovery(t *testing.T) {
	records := map[string]cliCommandRecord{}
	for _, record := range commandCatalog().Commands {
		records[record.Name] = record
	}
	entries := map[string]cliCommandSystemEntry{}
	for _, entry := range commandSystemCatalog().Commands {
		entries[entry.Name] = entry
	}
	for name, record := range records {
		// A nested record (`model catalog`) is published by tei commands under
		// its full two-word name while the command system lists it under its
		// parent's subcommands. TestCommandSystemNestedGrammar compares those
		// records; comparing them here as top-level entries would report a
		// correct nesting as a missing command.
		if strings.Contains(name, " ") {
			continue
		}
		entry, ok := entries[name]
		if !ok {
			t.Errorf("%q is advertised by tei commands but absent from the command system", name)
			continue
		}
		if !entry.Advertised {
			t.Errorf("%q is advertised by tei commands but not marked advertised", name)
		}
		if entry.Effect != record.Effect || entry.JSONContract != record.JSONContract ||
			entry.SchemaVersion != record.SchemaVersion {
			t.Errorf("%q typed output differs: system=%+v discovery=%+v", name, entry, record)
		}
		if !sameStringSlice(entry.RequiredFlags, record.RequiredFlags) ||
			!sameStringSlice(entry.OptionalFlags, record.OptionalFlags) {
			t.Errorf("%q flags differ: system=%v/%v discovery=%v/%v", name,
				entry.RequiredFlags, entry.OptionalFlags, record.RequiredFlags, record.OptionalFlags)
		}
		if entry.ResultShape != record.ResultShape || !sameStringSlice(entry.Modes, record.Modes) ||
			!reflect.DeepEqual(entry.ArgumentValues, record.ArgumentValues) ||
			!reflect.DeepEqual(entry.ArgumentType, record.ArgumentType) ||
			!reflect.DeepEqual(entry.ArgumentDefaults, record.ArgumentDefaults) ||
			!sameStringSlice(entry.RepeatableFlags, record.RepeatableFlags) ||
			!sameStringSlice(entry.WriteFlags, record.WriteFlags) {
			t.Errorf("%q typed surface differs: system=%+v discovery=%+v", name, entry, record)
		}
	}
	for name, entry := range entries {
		if entry.Advertised {
			continue
		}
		if _, ok := records[name]; ok {
			// A model subcommand is advertised under its own name, not the
			// parent; the parent entry is not advertised by design.
			continue
		}
		if len(entry.Subcommands) == 0 && (entry.JSONContract != "" || entry.SchemaVersion != "") {
			t.Errorf("%q is not advertised but claims a JSON contract (%q/%q)", name, entry.JSONContract, entry.SchemaVersion)
		}
	}
}

// TestCommandSystemNestedGrammar pins the two parents that dispatch
// subcommands to the tables dispatch actually reads.
func TestCommandSystemNestedGrammar(t *testing.T) {
	entries := map[string]cliCommandSystemEntry{}
	for _, entry := range commandSystemCatalog().Commands {
		entries[entry.Name] = entry
	}

	model, ok := entries["model"]
	if !ok {
		t.Fatal("model is missing from the command system")
	}
	wantModel := []string{"catalog", "document-draft", "document-reconcile", "locate", "overview", "search"}
	gotModel := subcommandNames(model)
	if !sameStringSlice(gotModel, wantModel) {
		t.Fatalf("model subcommands=%v want %v", gotModel, wantModel)
	}
	for _, sub := range model.Subcommands {
		record, ok := discoveryRecord("model " + sub.Name)
		if !ok {
			t.Fatalf("model %s is not advertised by tei commands", sub.Name)
		}
		if !sameStringSlice(sub.RequiredFlags, record.RequiredFlags) ||
			!sameStringSlice(sub.OptionalFlags, record.OptionalFlags) ||
			sub.SchemaVersion != record.SchemaVersion ||
			sub.Effect != record.Effect || sub.JSONContract != record.JSONContract {
			t.Errorf("model %s grammar differs: system=%+v discovery=%+v", sub.Name, sub, record)
		}
	}

	threeElement, ok := entries["three-element"]
	if !ok {
		t.Fatal("three-element is missing from the command system")
	}
	var wantThreeElement []string
	for _, sub := range threeElementSubcommands {
		wantThreeElement = append(wantThreeElement, sub.Name)
	}
	sort.Strings(wantThreeElement)
	if !sameStringSlice(subcommandNames(threeElement), wantThreeElement) {
		t.Fatalf("three-element subcommands drifted: %v want %v", subcommandNames(threeElement), wantThreeElement)
	}
	for index, sub := range threeElement.Subcommands {
		if sub.SchemaVersion != threeElementSubcommands[index].Output {
			t.Errorf("three-element %s schemaVersion=%q want %q", sub.Name, sub.SchemaVersion, threeElementSubcommands[index].Output)
		}
	}
}

// TestExitCodeTableIsTheSingleLinuxConventionalTable checks the table's shape
// and the codes this package already relies on. The negative answers (not
// found, ambiguous, stale, validation failure) are exit 1 so a shell can
// branch; caller mistakes exit 2; a not-current periodic answer exits 3.
func TestExitCodeTableIsTheSingleLinuxConventionalTable(t *testing.T) {
	seen := map[string]bool{}
	for _, rule := range cliExitCodeRules {
		if rule.Code == "" || rule.Meaning == "" {
			t.Fatalf("empty exit rule: %+v", rule)
		}
		if seen[rule.Code] {
			t.Fatalf("duplicate exit rule for %q", rule.Code)
		}
		seen[rule.Code] = true
		switch rule.Exit {
		case 0, 1, 2, 3:
		default:
			t.Errorf("%s exits %d; only 0, 1, 2 and 3 are conventional here", rule.Code, rule.Exit)
		}
	}
	for _, tc := range []struct {
		code string
		want int
	}{
		{"SUBJECT_NOT_FOUND", 1},
		{"SUBJECT_AMBIGUOUS", 1},
		{"NAMESPACE_NOT_FOUND", 1},
		{"VIEW_EXECUTION_FAILED", 1},
		{"STALE_SNAPSHOT", 2},
		{"STALE_BASE", 2},
		{"UNSUPPORTED_SUBJECT_KIND", 2},
		{"MODEL_LOAD_FAILED", 2},
		{"INSPECTION_FAILED", 2},
		{"INSPECTION_PROVIDER_MISSING", 2},
		{"WORKSPACE_VALIDATION_FAILED", 1},
		{"INVALID_ARGUMENT", 2},
		{"INVALID_DIRECTION", 2},
		{"SUBJECT_REQUIRED", 2},
		{"WORKSPACE_LOAD_FAILED", 2},
		{"NOT_CURRENT", 3},
		{"UNCLASSIFIED_CODE", 2},
	} {
		if got := failureExitCode(tc.code); got != tc.want {
			t.Errorf("failureExitCode(%q)=%d want %d", tc.code, got, tc.want)
		}
		if got := envelopeExitCode(tc.code); got != tc.want {
			t.Errorf("envelopeExitCode(%q)=%d want %d (the two tables disagree)", tc.code, got, tc.want)
		}
	}
}

// TestCompletionScriptsComeFromTheCatalogue checks every generated script
// names every dispatched command and every nested subcommand, deterministically,
// and that an unknown shell is refused rather than guessed.
func TestCompletionScriptsComeFromTheCatalogue(t *testing.T) {
	catalog := commandSystemCatalog()
	var subcommands []string
	for _, entry := range catalog.Commands {
		subcommands = append(subcommands, subcommandNames(entry)...)
	}
	for _, shell := range cliCompletionShells {
		shell := shell
		t.Run(shell, func(t *testing.T) {
			first, err := completionScript(shell)
			if err != nil {
				t.Fatalf("completionScript(%q): %v", shell, err)
			}
			second, err := completionScript(shell)
			if err != nil || first != second {
				t.Fatalf("script is not deterministic: %v", err)
			}
			for _, command := range acceptedCommands {
				if !strings.Contains(first, command) {
					t.Errorf("%s script omits command %q", shell, command)
				}
			}
			for _, sub := range subcommands {
				if !strings.Contains(first, sub) {
					t.Errorf("%s script omits subcommand %q", shell, sub)
				}
			}
			if !strings.HasPrefix(strings.TrimSpace(first), "#") {
				t.Errorf("%s script does not start with a generated notice", shell)
			}
		})
	}
	for _, shell := range []string{"", "sh", "cmd", "BASH"} {
		if _, err := completionScript(shell); err == nil || !strings.Contains(err.Error(), "unknown shell") {
			t.Errorf("completionScript(%q) accepted an unknown shell: %v", shell, err)
		}
	}
}

// TestGeneratedCompletionScriptsParse runs each available shell's syntax
// checker on the generated script. A script a user sources with a syntax error
// is a product defect, not a style issue. Shells that are not installed skip.
func TestGeneratedCompletionScriptsParse(t *testing.T) {
	t.Run("bash", func(t *testing.T) {
		checkShellSyntax(t, "bash", "-n")
	})
	t.Run("zsh", func(t *testing.T) {
		checkShellSyntax(t, "zsh", "-n")
	})
	t.Run("fish", func(t *testing.T) {
		checkShellSyntax(t, "fish", "-n")
	})
	t.Run("powershell", func(t *testing.T) {
		interp, err := exec.LookPath("powershell")
		if err != nil {
			interp, err = exec.LookPath("pwsh")
		}
		if err != nil {
			t.Skip("neither powershell nor pwsh is installed")
		}
		script, err := completionScript("powershell")
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		completionPath := filepath.Join(dir, "tei-completion.ps1")
		if err := os.WriteFile(completionPath, []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
		checkerPath := filepath.Join(dir, "check.ps1")
		checker := "param($CompletionPath)\n" +
			"$errors = $null\n$tokens = $null\n" +
			"[System.Management.Automation.Language.Parser]::ParseFile($CompletionPath, [ref]$tokens, [ref]$errors) | Out-Null\n" +
			"if ($errors.Count -gt 0) { $errors | ForEach-Object { $_.Message }; exit 1 }\n"
		if err := os.WriteFile(checkerPath, []byte(checker), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(interp, "-NoProfile", "-File", checkerPath, completionPath).CombinedOutput()
		if err != nil {
			t.Fatalf("%s rejected the completion script: %v\n%s", interp, err, out)
		}
	})
}

// checkShellSyntax asks the shell to parse the generated completion script
// without executing it. The script is fed on standard input rather than by a
// path: on Windows the `bash` that LookPath finds can be a WSL bash that cannot
// open a Windows temporary path.
func checkShellSyntax(t *testing.T, shell, syntaxFlag string) {
	t.Helper()
	interp, err := exec.LookPath(shell)
	if err != nil {
		t.Skipf("%s is not installed", shell)
	}
	script, err := completionScript(shell)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(interp, syntaxFlag)
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %s rejected the script: %v\n%s", shell, syntaxFlag, err, out)
	}
}

// TestCommandSystemAtTheProcessBoundary checks the two new commands through the
// real binary: JSON on stdout with exit 0, a completion script on stdout, and
// argument errors on stderr with exit 2.
func TestCommandSystemAtTheProcessBoundary(t *testing.T) {
	binary := sharedCLIBinary(t)
	run := func(args ...string) (string, string, int) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("argv=%q: %v", args, err)
			}
			code = exit.ExitCode()
		}
		return stdout.String(), stderr.String(), code
	}

	stdout, stderr, code := run("command-catalog")
	if code != 0 || stderr != "" {
		t.Fatalf("command-catalog exit=%d stderr=%q", code, stderr)
	}
	var decoded cliCommandSystem
	if err := json.Unmarshal([]byte(stdout), &decoded); err != nil {
		t.Fatalf("command-catalog is not JSON: %v\n%s", err, stdout)
	}
	if decoded.SchemaVersion != cliCommandSystemSchemaVersion || len(decoded.Commands) != len(acceptedCommands) {
		t.Fatalf("command-catalog decoded %+v", decoded)
	}

	stdout, stderr, code = run("completion", "bash")
	if code != 0 || stderr != "" {
		t.Fatalf("completion bash exit=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "complete -F _tei_complete tei") {
		t.Fatalf("completion bash did not register the function:\n%s", stdout)
	}

	for _, args := range [][]string{
		{"completion"},
		{"completion", "nope"},
		{"completion", "bash", "extra"},
		{"command-catalog", "extra"},
	} {
		_, stderr, code := run(args...)
		if code != 2 {
			t.Fatalf("argv=%q exit=%d want 2", args, code)
		}
		if strings.TrimSpace(stderr) == "" {
			t.Fatalf("argv=%q failed without a diagnostic", args)
		}
	}
}

// TestCompletionScriptsSuggestFlagsFromTheCatalogue checks the flag half of
// completion: the script must suggest the flags the advertised command record
// names, on the command's own line, so a flag of another verb is not offered.
func TestCompletionScriptsSuggestFlagsFromTheCatalogue(t *testing.T) {
	var flags = map[string][]string{}
	for _, entry := range commandSystemCatalog().Commands {
		if !entry.Advertised {
			continue
		}
		var tokens []string
		for _, name := range entry.RequiredFlags {
			tokens = append(tokens, "-"+name)
		}
		for _, name := range entry.OptionalFlags {
			tokens = append(tokens, "-"+name)
		}
		if len(tokens) > 0 {
			flags[entry.Name] = tokens
		}
	}
	if len(flags) == 0 {
		t.Fatal("no advertised command carries flags; the check would be vacuous")
	}
	shells := map[string]func(command string, tokens []string) bool{
		"bash": func(command string, tokens []string) bool {
			line := "            " + command + ") flags=\""
			return lineHasAllTokens(bashCompletion(completionWords()), line, tokens)
		},
		"zsh": func(command string, tokens []string) bool {
			line := "            " + command + ") flags+=("
			return lineHasAllTokens(zshCompletion(completionWords()), line, tokens)
		},
	}
	for shell, associated := range shells {
		shell, associated := shell, associated
		t.Run(shell, func(t *testing.T) {
			for command, tokens := range flags {
				if !associated(command, tokens) {
					t.Errorf("%s completion does not associate %v with %q", shell, tokens, command)
				}
			}
		})
	}
	for command, tokens := range flags {
		fish := fishCompletion(completionWords())
		powershell := powershellCompletion(completionWords())
		for _, token := range tokens {
			if !strings.Contains(fish, "\"__fish_seen_subcommand_from "+command+"\" -a \""+token+"\"") {
				t.Errorf("fish completion does not suggest %s for %q", token, command)
			}
			if !strings.Contains(powershell, "'"+command+"' { $flags += @(") ||
				!strings.Contains(powershell, "'"+token+"'") {
				t.Errorf("PowerShell completion does not suggest %s for %q", token, command)
			}
		}
	}
}

// TestCompletionScriptsSuggestNamespaceAliases checks that the namespaced
// spellings the dispatcher accepts are also completable: the namespace word is
// suggested at the first position, its second word next, and a two-word
// spelling carries the canonical command's flags.
func TestCompletionScriptsSuggestNamespaceAliases(t *testing.T) {
	words := completionWords()
	bash := bashCompletion(words)
	zsh := zshCompletion(words)
	fish := fishCompletion(words)
	powershell := powershellCompletion(words)
	if len(cliNamespaceAliases) == 0 {
		t.Fatal("no namespace aliases; the check would be vacuous")
	}
	for _, alias := range cliNamespaceAliases {
		first, second := alias.Words[0], alias.Words[1]
		if !sliceContainsString(words.Commands, first) {
			t.Errorf("first word %q of alias %q is not suggested at position 1", first, strings.Join(alias.Words, " "))
		}
		if !sliceContainsString(words.Subcommands[first], second) {
			t.Errorf("second word %q of alias %q is not suggested", second, strings.Join(alias.Words, " "))
		}
		if !strings.Contains(bash, "        "+first+")") || !strings.Contains(zsh, "        "+first+")") {
			t.Errorf("bash/zsh have no parent case for alias namespace %q", first)
		}
		if !strings.Contains(fish, "\"__fish_seen_subcommand_from "+first+"\" -a \""+second+"\"") {
			t.Errorf("fish does not suggest %q after %q", second, first)
		}
		if !strings.Contains(powershell, "'"+first+"' {") {
			t.Errorf("PowerShell has no parent case for alias namespace %q", first)
		}
	}
	// A two-word spelling carries flags: `plugin lock -<TAB>` must offer the
	// plugin-lock flags, derived from the canonical command.
	catalog := commandSystemCatalog()
	var tokens []string
	for _, entry := range catalog.Commands {
		if entry.Name != "plugin-lock" {
			continue
		}
		for _, name := range entry.RequiredFlags {
			tokens = append(tokens, "-"+name)
		}
		for _, name := range entry.OptionalFlags {
			tokens = append(tokens, "-"+name)
		}
	}
	if len(tokens) == 0 {
		t.Fatal("plugin-lock has no flags")
	}
	if !lineHasAllTokens(bash, "                        lock) flags=", tokens) {
		t.Errorf("bash does not offer plugin-lock flags after `plugin lock`: %v", tokens)
	}
	if !lineHasAllTokens(zsh, "                        lock) subflags+=(", tokens) {
		t.Errorf("zsh does not offer plugin-lock flags after `plugin lock`: %v", tokens)
	}
	for _, token := range tokens {
		if !strings.Contains(fish, "\"__fish_seen_subcommand_from plugin; and __fish_seen_subcommand_from lock\" -a \""+token+"\"") {
			t.Errorf("fish does not offer %s after `plugin lock`", token)
		}
	}
}

// TestCompletionScriptsSuggestClosedValues checks the value half of completion:
// when the previous word is a flag with an advertised closed value set, the
// script must offer exactly those values for that command.
func TestCompletionScriptsSuggestClosedValues(t *testing.T) {
	values := map[string]map[string][]string{}
	for _, entry := range commandSystemCatalog().Commands {
		if entry.Advertised && len(entry.ArgumentValues) > 0 {
			values[entry.Name] = entry.ArgumentValues
		}
	}
	if len(values) == 0 {
		t.Fatal("no advertised command carries argumentValues; the check would be vacuous")
	}
	for command, flagSets := range values {
		bash := bashCompletion(completionWords())
		zsh := zshCompletion(completionWords())
		fish := fishCompletion(completionWords())
		powershell := powershellCompletion(completionWords())
		for flag, set := range flagSets {
			bashLine := "            " + command + ":-" + flag + ") COMPREPLY=("
			if !lineHasAllTokens(bash, bashLine, set) {
				t.Errorf("bash does not associate %v with %s -%s", set, command, flag)
			}
			zshLine := "            " + command + ":-" + flag + ") values=("
			if !lineHasAllTokens(zsh, zshLine, set) {
				t.Errorf("zsh does not associate %v with %s -%s", set, command, flag)
			}
			joined := completionWordsList(set)
			if !strings.Contains(fish, "\"__fish_seen_subcommand_from "+command+"; and __fish_prev_arg_in -"+flag+"\" -a \""+joined+"\"") {
				t.Errorf("fish does not associate %v with %s -%s", set, command, flag)
			}
			if !strings.Contains(powershell, "'"+command+":-"+flag+"' { $values = @(") {
				t.Errorf("PowerShell does not associate values with %s -%s", command, flag)
			}
			for _, value := range set {
				if !strings.Contains(powershell, "'"+value+"'") {
					t.Errorf("PowerShell omits value %q for %s -%s", value, command, flag)
				}
			}
		}
	}
}

// TestCompletionScriptsSuggestSubcommandGrammar checks the third word of a
// parent command: `tei model catalog -<TAB>` must offer the flags of catalog,
// not the flags of the model parent, and `tei model locate -subject-kind <TAB>`
// must offer that flag's values.
func TestCompletionScriptsSuggestSubcommandGrammar(t *testing.T) {
	var parents []cliCommandSystemEntry
	for _, entry := range commandSystemCatalog().Commands {
		if len(entry.Subcommands) > 0 {
			parents = append(parents, entry)
		}
	}
	if len(parents) == 0 {
		t.Fatal("no parent command carries subcommands; the check would be vacuous")
	}
	bash := bashCompletion(completionWords())
	zsh := zshCompletion(completionWords())
	fish := fishCompletion(completionWords())
	powershell := powershellCompletion(completionWords())
	for _, parent := range parents {
		if !strings.Contains(bash, "case \"${COMP_WORDS[1]}\" in") {
			t.Fatal("bash lost the parent dispatch case")
		}
		for _, sub := range parent.Subcommands {
			var flags []string
			for _, name := range sub.RequiredFlags {
				flags = append(flags, "-"+name)
			}
			for _, name := range sub.OptionalFlags {
				flags = append(flags, "-"+name)
			}
			if len(flags) > 0 {
				bashLine := "                        " + sub.Name + ") flags="
				if !lineHasAllTokens(bash, bashLine, flags) {
					t.Errorf("bash does not associate %s %s flags %v", parent.Name, sub.Name, flags)
				}
				zshLine := "                        " + sub.Name + ") subflags+=("
				if !lineHasAllTokens(zsh, zshLine, flags) {
					t.Errorf("zsh does not associate %s %s flags %v", parent.Name, sub.Name, flags)
				}
				if !strings.Contains(powershell, "'"+parent.Name+":"+sub.Name+"' { $flags += @(") {
					t.Errorf("PowerShell does not associate %s %s flags", parent.Name, sub.Name)
				}
				for _, flag := range flags {
					if !strings.Contains(fish, "\"__fish_seen_subcommand_from "+parent.Name+"; and __fish_seen_subcommand_from "+sub.Name+"\" -a \""+flag+"\"") {
						t.Errorf("fish does not suggest %s for %s %s", flag, parent.Name, sub.Name)
					}
				}
			}
			for flag, values := range sub.ArgumentValues {
				bashLine := "                        " + sub.Name + ":-" + flag + ") COMPREPLY=("
				if !lineHasAllTokens(bash, bashLine, values) {
					t.Errorf("bash does not associate %v with %s %s -%s", values, parent.Name, sub.Name, flag)
				}
				zshLine := "                        " + sub.Name + ":-" + flag + ") subvalues=("
				if !lineHasAllTokens(zsh, zshLine, values) {
					t.Errorf("zsh does not associate %v with %s %s -%s", values, parent.Name, sub.Name, flag)
				}
				if !strings.Contains(powershell, "'"+parent.Name+":"+sub.Name+":-"+flag+"' { $values = @(") {
					t.Errorf("PowerShell does not associate %s %s -%s values", parent.Name, sub.Name, flag)
				}
				for _, value := range values {
					if !strings.Contains(fish, "__fish_seen_subcommand_from "+sub.Name+"; and __fish_prev_arg_in -"+flag+"\" -a \"") ||
						!strings.Contains(fish, value) {
						t.Errorf("fish does not suggest %q for %s %s -%s", value, parent.Name, sub.Name, flag)
					}
				}
			}
		}
	}
}

// TestInProcessCompletionAgreesWithGeneratedScripts ties the shared
// cliops.Complete answer to the data the static shell scripts are generated
// from: the two derivations must name the same candidates, so a DSL Shell or a
// Studio palette cannot suggest a different word than the shell script.
func TestInProcessCompletionAgreesWithGeneratedScripts(t *testing.T) {
	catalog := commandSystemCatalog()
	words := completionWords()

	root := cliops.Complete(catalog, nil, "")
	if !sameStringSlice(root, words.Commands) {
		t.Fatalf("root completion differs:\ncomplete=%v\nscripts=%v", root, words.Commands)
	}
	for parent, subcommands := range words.Subcommands {
		got := cliops.Complete(catalog, []string{parent}, "")
		if !sameStringSet(got, subcommands) {
			t.Fatalf("completion after %q differs:\ncomplete=%v\nscripts=%v", parent, got, subcommands)
		}
	}
	// A namespaced spelling resolves to the canonical command's flags.
	for _, alias := range cliNamespaceAliases {
		if len(alias.Words) != 2 {
			continue
		}
		canonical, ok := cliops.LookupCommand(catalog, alias.Command)
		if !ok {
			t.Errorf("alias %q targets unknown command %q", strings.Join(alias.Words, " "), alias.Command)
			continue
		}
		var want []string
		for _, name := range canonical.RequiredFlags {
			want = append(want, "-"+name)
		}
		for _, name := range canonical.OptionalFlags {
			want = append(want, "-"+name)
		}
		want = append(want, "-h", "-help")
		got := cliops.Complete(catalog, alias.Words, "-")
		if !sameStringSet(got, want) {
			t.Errorf("flags after %q differ:\ncomplete=%v\nscripts=%v", strings.Join(alias.Words, " "), got, want)
		}
	}
	// A closed value set is the same in both answers.
	view, ok := cliops.LookupCommand(catalog, "view")
	if !ok {
		t.Fatal("view is missing from the catalogue")
	}
	values := view.ArgumentValues["format"]
	got := cliops.Complete(catalog, []string{"view", "-format"}, "")
	if !sameStringSet(got, values) {
		t.Fatalf("values after view -format differ: complete=%v scripts=%v", got, values)
	}
}

func sameStringSet(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	sortedLeft := append([]string(nil), left...)
	sortedRight := append([]string(nil), right...)
	sort.Strings(sortedLeft)
	sort.Strings(sortedRight)
	return sameStringSlice(sortedLeft, sortedRight)
}

// lineHasAllTokens finds a generated line that names the command's flags and
// checks every token appears on it. The prefix is anchored at the line start.
// Several parents can carry a subcommand with the same name (three-element
// validate, rule validate), so any line matching the prefix with all tokens is
// accepted: the caller checks the parent association separately.
func lineHasAllTokens(script, prefix string, tokens []string) bool {
	for _, line := range strings.Split(script, "\n") {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		all := true
		for _, token := range tokens {
			if !strings.Contains(line, token) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// TestNamespaceHelpListsExactlyItsCommands pins `tei help <namespace>` to the
// catalogue: every command placed in the namespace is named, and a command of
// another namespace is not printed under this one.
func TestNamespaceHelpListsExactlyItsCommands(t *testing.T) {
	catalog := commandSystemCatalog()
	for _, namespace := range catalog.Namespaces {
		text := namespaceHelpText(namespace)
		if !strings.Contains(text, "usage: tei help "+namespace.ID) ||
			!strings.Contains(text, namespace.Summary) {
			t.Errorf("namespace %s help omits its id or summary:\n%s", namespace.ID, text)
		}
		for _, entry := range catalog.Commands {
			listed := strings.Contains(text, "\n  "+entry.Name+" ") || strings.Contains(text, "\n  "+entry.Name+"\n")
			if entry.Namespace == namespace.ID && !listed {
				t.Errorf("namespace %s help omits %q", namespace.ID, entry.Name)
			}
			if entry.Namespace != namespace.ID && listed {
				t.Errorf("namespace %s help lists foreign command %q", namespace.ID, entry.Name)
			}
		}
	}
}

// TestNamespaceHelpRejectsUnknownNames checks the negative path: an unknown
// namespace exits 2 and names the closed set, rather than printing nothing.
func TestNamespaceHelpRejectsUnknownNames(t *testing.T) {
	for _, id := range []string{"", "nope", "Model", "model catalog"} {
		var out, errOut bytes.Buffer
		code, err := runNamespaceHelpCommand(id, &out, &errOut)
		if err != nil || code != 2 {
			t.Fatalf("namespace %q: code=%d err=%v", id, code, err)
		}
		if out.Len() != 0 {
			t.Fatalf("namespace %q wrote stdout: %s", id, out.String())
		}
		stderr := errOut.String()
		if !strings.Contains(stderr, "unknown namespace") {
			t.Fatalf("namespace %q diagnostic=%q", id, stderr)
		}
		for _, declared := range namespaceIDs() {
			if !strings.Contains(stderr, declared) {
				t.Errorf("namespace %q diagnostic omits %q", id, declared)
			}
		}
	}
}

// TestNamespaceHelpAtTheProcessBoundary runs `tei help <namespace>` through the
// real binary, including the contrast with the entry help and an unknown name.
func TestNamespaceHelpAtTheProcessBoundary(t *testing.T) {
	binary := sharedCLIBinary(t)
	run := func(args ...string) (string, string, int) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("argv=%q: %v", args, err)
			}
			code = exit.ExitCode()
		}
		return stdout.String(), stderr.String(), code
	}
	stdout, stderr, code := run("help", "plugin")
	if code != 0 || stderr != "" {
		t.Fatalf("help plugin exit=%d stderr=%q", code, stderr)
	}
	for _, want := range []string{"usage: tei help plugin", "plugin-lock", "plugin-package-verify"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help plugin omits %q:\n%s", want, stdout)
		}
	}
	_, stderr, code = run("help", "nope")
	if code != 2 || !strings.Contains(stderr, "unknown namespace") {
		t.Fatalf("help nope exit=%d stderr=%q", code, stderr)
	}
	// The bare entry help is not namespace help.
	stdout, _, code = run("help")
	if code != 0 || !strings.HasPrefix(stdout, "usage: tei <") {
		t.Fatalf("bare help changed: exit=%d stdout=%.60s", code, stdout)
	}
}

// TestCommandSystemExposesAcceptedAliases keeps the catalogue and the alias
// layer one projection: every accepted spelling is advertised, targets a
// listed command, and the filter narrows aliases with the commands.
func TestCommandSystemExposesAcceptedAliases(t *testing.T) {
	catalog := commandSystemCatalog()
	if len(catalog.Aliases) != len(cliNamespaceAliases) {
		t.Fatalf("catalog aliases=%d alias table=%d", len(catalog.Aliases), len(cliNamespaceAliases))
	}
	commands := map[string]bool{}
	for _, entry := range catalog.Commands {
		commands[entry.Name] = true
		for _, sub := range entry.Subcommands {
			commands[entry.Name+" "+sub.Name] = true
		}
	}
	for _, alias := range catalog.Aliases {
		if len(alias.Words) < 2 || !commands[alias.Command] {
			t.Errorf("catalog alias %q targets %q, which is not listed", strings.Join(alias.Words, " "), alias.Command)
		}
	}
	for _, namespace := range catalog.Namespaces {
		filtered := filterCommandSystem(catalog, cliCommandSystemFilter{Namespace: namespace.ID})
		for _, alias := range filtered.Aliases {
			if alias.Words[0] != namespace.ID {
				t.Errorf("namespace filter %q kept alias %q", namespace.ID, strings.Join(alias.Words, " "))
			}
		}
	}
	advertised := filterCommandSystem(catalog, cliCommandSystemFilter{AdvertisedOnly: true})
	for _, alias := range advertised.Aliases {
		if !commandSystemAdvertised(catalog, alias.Command) {
			t.Errorf("advertised filter kept unadvertised alias %q", strings.Join(alias.Words, " "))
		}
	}
}

// TestCommandCatalogFilters checks the query surface a DSL Shell or an external
// AI uses: narrowing commands[] by namespace, verb or advertised subset, while
// the policy sections stay whole.
func TestCommandCatalogFilters(t *testing.T) {
	full := commandSystemCatalog()
	if len(full.Namespaces) == 0 || len(full.ExitCodes) == 0 {
		t.Fatal("full catalogue has no namespaces or exit codes")
	}
	for _, namespace := range full.Namespaces {
		filtered := filterCommandSystem(full, cliCommandSystemFilter{Namespace: namespace.ID})
		if len(filtered.Commands) == 0 {
			t.Errorf("namespace %q filtered to no commands", namespace.ID)
		}
		for _, entry := range filtered.Commands {
			if entry.Namespace != namespace.ID {
				t.Errorf("namespace filter %q kept %q", namespace.ID, entry.Name)
			}
		}
		if filtered.Filters == nil || filtered.Filters.Namespace != namespace.ID {
			t.Errorf("namespace filter %q is not echoed", namespace.ID)
		}
		if len(filtered.Namespaces) != len(full.Namespaces) || len(filtered.ExitCodes) != len(full.ExitCodes) {
			t.Errorf("namespace filter %q narrowed the policy sections", namespace.ID)
		}
	}
	byVerb := filterCommandSystem(full, cliCommandSystemFilter{Verb: "plan"})
	if len(byVerb.Commands) == 0 {
		t.Error("verb filter plan matched no command")
	}
	for _, entry := range byVerb.Commands {
		if entry.Verb != "plan" && !subcommandHasVerb(entry, "plan") {
			t.Errorf("verb filter plan kept %q (verb %q)", entry.Name, entry.Verb)
		}
	}
	advertised := filterCommandSystem(full, cliCommandSystemFilter{AdvertisedOnly: true})
	if len(advertised.Commands) == 0 {
		t.Error("advertised filter matched no command")
	}
	for _, entry := range advertised.Commands {
		if !entry.Advertised && len(entry.Subcommands) == 0 {
			t.Errorf("advertised filter kept unadvertised %q", entry.Name)
		}
	}
	combined := filterCommandSystem(full, cliCommandSystemFilter{Namespace: "plugin", AdvertisedOnly: true})
	if len(combined.Commands) == 0 {
		t.Error("combined filter matched no command")
	}
	for _, entry := range combined.Commands {
		if entry.Namespace != "plugin" || (!entry.Advertised && len(entry.Subcommands) == 0) {
			t.Errorf("combined filter kept %q", entry.Name)
		}
	}
	// -command narrows to exactly one command, by canonical or namespaced name.
	one := filterCommandSystem(full, cliCommandSystemFilter{Command: "plugin lock"})
	if len(one.Commands) != 1 || one.Commands[0].Name != "plugin-lock" {
		t.Fatalf("-command plugin lock = %+v", one.Commands)
	}
	if len(one.Aliases) != 1 || one.Aliases[0].Command != "plugin-lock" {
		t.Fatalf("-command aliases = %+v", one.Aliases)
	}
	nested := filterCommandSystem(full, cliCommandSystemFilter{Command: "model catalog"})
	if len(nested.Commands) != 1 || nested.Commands[0].Name != "model" ||
		len(nested.Commands[0].Subcommands) != 1 || nested.Commands[0].Subcommands[0].Name != "catalog" {
		t.Fatalf("-command model catalog = %+v", nested.Commands)
	}
	if one.Filters == nil || one.Filters.Command != "plugin lock" {
		t.Errorf("-command filter is not echoed: %+v", one.Filters)
	}
	if filterCommandSystem(full, cliCommandSystemFilter{}).Filters != nil {
		t.Error("an empty filter was echoed")
	}
}

// TestCommandCatalogFiltersAtTheProcessBoundary runs the filters through the
// real binary and checks the error paths.
func TestCommandCatalogFiltersAtTheProcessBoundary(t *testing.T) {
	binary := sharedCLIBinary(t)
	run := func(args ...string) (string, string, int) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("argv=%q: %v", args, err)
			}
			code = exit.ExitCode()
		}
		return stdout.String(), stderr.String(), code
	}
	decode := func(t *testing.T, stdout string) cliCommandSystem {
		t.Helper()
		var catalog cliCommandSystem
		if err := json.Unmarshal([]byte(stdout), &catalog); err != nil {
			t.Fatalf("not JSON: %v\n%s", err, stdout)
		}
		return catalog
	}

	stdout, stderr, code := run("command-catalog", "-namespace", "plugin")
	if code != 0 || stderr != "" {
		t.Fatalf("namespace filter exit=%d stderr=%q", code, stderr)
	}
	catalog := decode(t, stdout)
	if catalog.Filters == nil || catalog.Filters.Namespace != "plugin" || len(catalog.Commands) == 0 {
		t.Fatalf("namespace filter document = %+v", catalog.Filters)
	}
	for _, entry := range catalog.Commands {
		if entry.Namespace != "plugin" {
			t.Errorf("namespace filter kept %q", entry.Name)
		}
	}
	if len(catalog.Namespaces) == 0 || len(catalog.ExitCodes) == 0 {
		t.Fatal("namespace filter dropped the policy sections")
	}

	stdout, _, code = run("command-catalog", "-verb", "plan")
	if code != 0 || len(decode(t, stdout).Commands) == 0 {
		t.Fatalf("verb filter exit=%d", code)
	}
	stdout, _, code = run("command-catalog", "-advertised")
	if code != 0 || len(decode(t, stdout).Commands) == 0 {
		t.Fatalf("advertised filter exit=%d", code)
	}

	stdout, stderr, code = run("command-catalog", "-command", "plugin lock")
	if code != 0 || stderr != "" {
		t.Fatalf("command filter exit=%d stderr=%q", code, stderr)
	}
	catalog = decode(t, stdout)
	if catalog.Filters == nil || catalog.Filters.Command != "plugin lock" ||
		len(catalog.Commands) != 1 || catalog.Commands[0].Name != "plugin-lock" {
		t.Fatalf("command filter document = %+v", catalog)
	}
	stdout, stderr, code = run("command-catalog", "-command", "model catalog")
	if code != 0 || stderr != "" {
		t.Fatalf("nested command filter exit=%d stderr=%q", code, stderr)
	}
	catalog = decode(t, stdout)
	if len(catalog.Commands) != 1 || len(catalog.Commands[0].Subcommands) != 1 ||
		catalog.Commands[0].Subcommands[0].Name != "catalog" {
		t.Fatalf("nested command filter document = %+v", catalog.Commands)
	}

	for _, args := range [][]string{
		{"command-catalog", "-namespace", "nope"},
		{"command-catalog", "-namespace"},
		{"command-catalog", "-not-a-flag"},
		{"command-catalog", "extra"},
		{"command-catalog", "-command", "nope"},
		{"command-catalog", "-command", "plugin nope"},
	} {
		_, stderr, code := run(args...)
		if code != 2 {
			t.Fatalf("argv=%q exit=%d want 2", args, code)
		}
		if strings.TrimSpace(stderr) == "" {
			t.Fatalf("argv=%q failed without a diagnostic", args)
		}
	}
	stdout, stderr, code = run("command-catalog", "-h")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "[-namespace") {
		t.Fatalf("command-catalog -h exit=%d stderr=%q stdout=%.80s", code, stderr, stdout)
	}
}

// TestBashCompletionFallsBackToTheSharedAPI checks that the static bash script
// does not silently stop at two words: namespace flag positions and positions
// the static cases do not answer ask `tei completion -complete`, which serves
// the same cliops.Complete answer as the query API.
func TestBashCompletionFallsBackToTheSharedAPI(t *testing.T) {
	script := bashCompletion(completionWords())
	if !strings.Contains(script, "_tei_complete_dynamic") {
		t.Fatal("bash script has no dynamic fallback helper")
	}
	if !strings.Contains(script, "completion -complete \"$cur\" --") {
		t.Fatal("dynamic fallback does not call the query API")
	}
	// Every namespace spelling is routed to the dynamic helper at flag
	// positions, where the static per-command table has no entry.
	// Pin the original namespaces and the newly added analysis namespace
	// independently of the alias projection, while allowing further additions.
	// Check the actual branch that invokes the dynamic helper, not just the
	// presence of the namespace name elsewhere in the script.
	parents := map[string]bool{}
	lines := strings.Split(script, "\n")
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "_tei_complete_dynamic \"$cur\"; return 0;;" {
			continue
		}
		pattern := strings.TrimSpace(lines[i-1])
		if !strings.HasSuffix(pattern, ")") {
			continue
		}
		for _, parent := range strings.Split(strings.TrimSuffix(pattern, ")"), "|") {
			parents[parent] = true
		}
	}
	for _, parent := range []string{"adoption", "analysis", "application", "build", "cli", "database", "deployment", "external", "governance", "knowledge", "operation", "plugin", "rule", "workspace"} {
		if !parents[parent] {
			t.Errorf("alias namespace %q has no dynamic flag branch", parent)
		}
	}
	for _, alias := range cliNamespaceAliases {
		if !parents[alias.Words[0]] {
			t.Errorf("alias %q has no dynamic flag branch", strings.Join(alias.Words, " "))
		}
	}
	if !strings.Contains(script, "if _tei_complete_dynamic \"$cur\"; then return 0; fi") {
		t.Fatal("script does not fall back before an empty completion")
	}
}

// TestCompletionQueryMode checks the process-boundary completion a DSL Shell or
// an external tool can call: one candidate per line, from the same shared API
// the static scripts are generated from.
func TestCompletionQueryMode(t *testing.T) {
	binary := sharedCLIBinary(t)
	run := func(args ...string) (string, string, int) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("argv=%q: %v", args, err)
			}
			code = exit.ExitCode()
		}
		return stdout.String(), stderr.String(), code
	}
	lines := func(stdout string) []string {
		var out []string
		for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
			if strings.TrimSpace(line) != "" {
				out = append(out, strings.TrimSpace(line))
			}
		}
		return out
	}

	stdout, stderr, code := run("completion", "-complete", "pl")
	if code != 0 || stderr != "" {
		t.Fatalf("root query exit=%d stderr=%q", code, stderr)
	}
	candidates := lines(stdout)
	if !sliceContainsString(candidates, "plugin") || sliceContainsString(candidates, "validate") {
		t.Fatalf("root query = %v", candidates)
	}
	for _, candidate := range candidates {
		if !strings.HasPrefix(candidate, "pl") {
			t.Fatalf("root query returned %q which does not extend pl", candidate)
		}
	}

	stdout, stderr, code = run("completion", "-complete", "", "--", "plugin")
	if code != 0 || stderr != "" {
		t.Fatalf("second word query exit=%d stderr=%q", code, stderr)
	}
	if !sliceContainsString(lines(stdout), "lock") {
		t.Fatalf("after plugin = %v", lines(stdout))
	}

	// A deep namespaced spelling completes past its second word.
	stdout, stderr, code = run("completion", "-complete", "", "--", "knowledge", "data", "design")
	if code != 0 || stderr != "" {
		t.Fatalf("deep alias query exit=%d stderr=%q", code, stderr)
	}
	if !sliceContainsString(lines(stdout), "candidate") {
		t.Fatalf("deep alias query = %v", lines(stdout))
	}

	// A dash asks for the resolved command's flags, aliases included.
	stdout, stderr, code = run("completion", "-complete", "-", "--", "plugin", "lock")
	if code != 0 || stderr != "" {
		t.Fatalf("flag query exit=%d stderr=%q", code, stderr)
	}
	if !sliceContainsString(lines(stdout), "-environment") {
		t.Fatalf("flags after plugin lock = %v", lines(stdout))
	}

	// A preceding flag asks for its advertised values.
	stdout, stderr, code = run("completion", "-complete", "j", "--", "view", "-format")
	if code != 0 || stderr != "" {
		t.Fatalf("value query exit=%d stderr=%q", code, stderr)
	}
	if !sliceContainsString(lines(stdout), "json") {
		t.Fatalf("values after view -format = %v", lines(stdout))
	}

	for _, args := range [][]string{
		{"completion", "-complete"},
		{"completion", "-not-a-flag"},
		{"completion", "nope"},
		{"completion", "bash", "extra"},
	} {
		_, stderr, code := run(args...)
		if code != 2 || strings.TrimSpace(stderr) == "" {
			t.Fatalf("argv=%q exit=%d stderr=%q", args, code, stderr)
		}
	}
	stdout, stderr, code = run("completion", "-h")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "-complete <word>") {
		t.Fatalf("completion -h exit=%d stderr=%q stdout=%.80s", code, stderr, stdout)
	}
	// Script mode still answers a known shell.
	stdout, stderr, code = run("completion", "bash")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "complete -F _tei_complete tei") {
		t.Fatalf("script mode changed: exit=%d stderr=%q", code, stderr)
	}
}

func subcommandNames(entry cliCommandSystemEntry) []string {
	names := make([]string, 0, len(entry.Subcommands))
	for _, sub := range entry.Subcommands {
		names = append(names, sub.Name)
	}
	sort.Strings(names)
	return names
}

func sameStringSlice(left, right []string) bool {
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
