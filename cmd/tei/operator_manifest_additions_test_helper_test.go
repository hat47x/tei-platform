package main

import (
	"bytes"
	"testing"
)

// operatorManifestAdditions returns only the manifest bytes that still have to be
// appended to describe a test's change: the authoring language when the manifest
// does not already select one, and the implementation entries the test names.
//
// The tests in this package copy the reference Workspace and then describe one
// change: they select a language and bind an operator to an implementation.
// While the reference Workspace declared neither, a test could append both
// sections and know that the copy differed from the reference by exactly that.
// Once the reference Workspace declares a section itself, appending it again
// produces a manifest with two `languages:` keys, which the loader refuses, and
// the test fails for a reason it did not mean to describe.
//
// So the addition is idempotent: `languages:` is returned only when the manifest
// does not already select one, and implementation entries are returned without
// their header when the section already exists. The test still describes the
// change it makes, and the reference Workspace stays free to declare these
// sections itself.
func operatorManifestAdditions(t *testing.T, content []byte, additions []byte) []byte {
	t.Helper()
	const languageSection = "languages:\n  - tei.authoring/v1\n"
	const implementationsHeader = "implementations:\n"
	rest := additions
	if bytes.HasPrefix(rest, []byte(languageSection)) {
		rest = rest[len(languageSection):]
	} else {
		t.Fatalf("the additions do not start with the authoring language section: %q", additions)
	}
	var out bytes.Buffer
	if !bytes.Contains(content, []byte("languages:")) {
		out.WriteString(languageSection)
	}
	if bytes.HasPrefix(rest, []byte(implementationsHeader)) {
		if bytes.Contains(content, []byte("implementations:")) {
			out.Write(rest[len(implementationsHeader):])
		} else {
			out.Write(rest)
		}
	} else if len(bytes.TrimSpace(rest)) != 0 {
		t.Fatalf("the additions name entries without an implementations section: %q", additions)
	}
	return out.Bytes()
}
