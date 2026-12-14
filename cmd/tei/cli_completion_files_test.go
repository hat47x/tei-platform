package main

import (
	"strings"
	"testing"
)

// TestGeneratedCompletionScriptsSupportFileArguments pins the shell-level half
// of file-argument completion. The catalogue carries command words, flags and
// closed value sets; it does not enumerate files, so each generated script must
// let its own shell complete a path when the catalogue has no answer. The
// in-process cliops.Complete stays data-only because it has no working directory
// of its own.
func TestGeneratedCompletionScriptsSupportFileArguments(t *testing.T) {
	cases := []struct {
		shell  string
		want   []string
		absent []string
	}{
		{
			shell: "bash",
			want:  []string{`compgen -f`},
		},
		{
			shell: "zsh",
			want:  []string{`_files`},
		},
		{
			shell: "fish",
			want:  []string{`complete -c tei -n "__tei_needs_dynamic"`},
			// The dynamic catch-all used to suppress fish's file completion;
			// a path argument never reaches a catalogue answer.
			absent: []string{`complete -c tei -f -n "__tei_needs_dynamic"`},
		},
		{
			shell: "powershell",
			want: []string{
				`CompletionCompleters]::CompleteFilename`,
				`if ($candidates.Count -gt 0) {`,
				`$dynamic = $true`,
			},
		},
	}
	for _, tc := range cases {
		script, err := completionScript(tc.shell)
		if err != nil {
			t.Fatalf("completionScript(%q): %v", tc.shell, err)
		}
		for _, want := range tc.want {
			if !strings.Contains(script, want) {
				t.Errorf("%s script has no file-argument fallback %q", tc.shell, want)
			}
		}
		for _, absent := range tc.absent {
			if strings.Contains(script, absent) {
				t.Errorf("%s script still suppresses file completion with %q", tc.shell, absent)
			}
		}
	}
}
