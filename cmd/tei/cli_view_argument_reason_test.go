package main

import (
	"strings"
	"testing"
)

type writerFunc func(string)

func (f writerFunc) Write(p []byte) (int, error) {
	f(string(p))
	return len(p), nil
}

// The argument guard is a chain of many conditions. One shared message over it
// told a caller who had passed exactly one selector that they had passed more
// than one, which is the opposite of their argv. Each refusal now names the
// flag that is wrong.
func TestViewRefusalsNameTheFlagThatIsWrong(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"-workspace", "w", "-application", "a", "-pattern", "p", "-execute"}, "-execute requires -command"},
		{[]string{"-workspace", "w", "-application", "a", "-pattern", "p", "-period-state", "x"}, "-period-state requires -execute"},
		{[]string{"-workspace", "w", "-application", "a", "-allow-capability", "c"}, "-allow-capability requires -execute"},
		{[]string{"-workspace", "w", "-application", "a", "-operation-log", "f"}, "-operation-log requires -execute"},
		{[]string{"-workspace", "w", "-application", "a", "stray"}, "does not take positional arguments"},
		{[]string{"-application", "a"}, "requires -workspace and -application"},
		{[]string{"-workspace", "w", "-application", "a", "-command", "c"}, "-command requires -pattern"},
		// The message lists the set the command accepts. It is built from the
		// same list the catalogue advertises, so adding a medium cannot leave
		// this refusal naming the old set.
		{[]string{"-workspace", "w", "-application", "a", "-pattern", "p", "-format", "xml"}, "view -format must be one of text, json, html, print, xlsx, pdf"},
		// #7043: -application alone accepts only text and json, so naming the
		// wide set here told a caller that html worked. The refusal must name
		// the set this shape accepts, not the set any view shape accepts.
		{[]string{"-workspace", "w", "-application", "a", "-format", "xml"}, "view -format must be one of text, json"},
		{[]string{"-workspace", "w", "-application", "a", "-package", "p", "-format", "xml"}, "view -format must be one of text, json"},
		{[]string{"-workspace", "w", "-application", "a", "-pattern", "p", "-environment", "e", "-format", "xml"}, "view -format must be one of text, json, html, xlsx, pdf"},
	}
	for _, tc := range cases {
		var message string
		code, err := runViewCommand(tc.args, writerFunc(func(text string) { message = text }))
		if err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		if code == 0 {
			t.Errorf("%v was accepted", tc.args)
			continue
		}
		// A Contains check passes when the refusal names MORE than the shape
		// accepts, which is the defect #7043 is about: naming html for a shape
		// that refuses it still "contains" the shorter set. For -format refusals
		// compare the refusal text itself (the writer may receive the whole JSON
		// envelope), so naming one extra medium fails.
		if strings.Contains(tc.want, "-format must be one of") {
			got := message
			if i := strings.Index(got, "\"message\":\""); i >= 0 {
				rest := got[i+len("\"message\":\""):]
				if j := strings.Index(rest, "\""); j >= 0 {
					got = rest[:j]
				}
			}
			if got != tc.want {
				t.Errorf("%v: refusal is %q, want exactly %q", tc.args, got, tc.want)
			}
			continue
		}
		if !strings.Contains(message, tc.want) {
			t.Errorf("%v: message does not say %q: %s", tc.args, tc.want, message)
		}
	}
}
