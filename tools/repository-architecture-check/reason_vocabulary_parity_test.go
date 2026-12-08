package architecturecheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The undecided reasons exist twice: once as wire strings in the Go evaluator
// (`validationeval.reading.go`) and once as the `tei_reason` enum in the code the
// constrained adapter emits (`cemit/internal/stdpart/api.h`). Both paths answer
// rules, so they must name the same set of reasons.
//
// Measured need: no test in the repository names both vocabularies. A reason
// added to the evaluator therefore leaves the embedded enum without it, and an
// enum member left behind after a reason is removed names a reason no Go path
// reports. Either way the two paths disagree about why a rule stopped, and
// nothing says so.
//
// The orders differ on purpose and must not be compared: the Go constants are
// declared in one order and the C enum in another (`read-attempt-unknown` is
// last in Go and third in C). Only the sets are compared.
//
// This check reads text. It cannot tell whether the two paths report the reason
// under the same *condition* — the expectation tables and the adapter tests
// measure that — only that both name the same reasons.

const (
	embeddedReasonEnumPath = "../../internal/codegen/cemit/internal/stdpart/api.h"
	embeddedStdpartDir     = "../../internal/codegen/cemit/internal/stdpart"
)

// reasonEnumBlockRe captures the body of `typedef enum { ... } tei_reason;`.
var reasonEnumBlockRe = regexp.MustCompile(`typedef enum \{([^}]*)\} tei_reason;`)

// reasonEnumMemberRe matches one `TEI_REASON_...` member name.
var reasonEnumMemberRe = regexp.MustCompile(`TEI_REASON_[A-Z0-9_]+`)

// reasonPrefix is the enum's prefix; what follows is the wire string in upper
// snake case.
const reasonPrefix = "TEI_REASON_"

// TestTheUndecidedReasonsMatchTheEmbeddedReasonEnum fixes that the evaluator's
// undecided reasons and the emitted `tei_reason` enum name the same set.
func TestTheUndecidedReasonsMatchTheEmbeddedReasonEnum(t *testing.T) {
	goReasons := goUndecidedReasons(t)
	enumReasons := embeddedReasonNames(t)

	for reason := range goReasons {
		if _, ok := enumReasons[reason]; !ok {
			t.Errorf("the evaluator reports %q but the emitted tei_reason enum has no member for it; the embedded path cannot report that reason", reason)
		}
	}
	for reason := range enumReasons {
		if !goReasons[reason] {
			t.Errorf("the emitted tei_reason enum names %q, which the evaluator no longer reports; the embedded path names a reason no rule can stop at", reason)
		}
	}
}

// TestEveryEmbeddedReasonIsSetBySomeEmbeddedSource fixes that no enum member is
// dead: a declared reason that no emitted source assigns can never be reported.
func TestEveryEmbeddedReasonIsSetBySomeEmbeddedSource(t *testing.T) {
	enumReasons := embeddedReasonNames(t)

	var body strings.Builder
	for _, name := range embeddedSources(t) {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		body.WriteString(string(raw))
		body.WriteString("\n")
	}
	assigned := body.String()

	for reason, member := range enumReasons {
		_ = reason
		// The enum block itself contains every member name, so presence in the
		// concatenated sources is not proof; the source must *assign* it. api.h
		// declares the enum and is excluded from the sources read here, so any
		// occurrence below is an assignment or a comparison inside a .c file.
		if !strings.Contains(assigned, member) {
			t.Errorf("the emitted tei_reason enum declares %s but no emitted source assigns it; the reason can never be reported", member)
		}
	}
}

// goUndecidedReasons returns the evaluator's undecided reason strings.
func goUndecidedReasons(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(undecidedSourcePath))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, match := range undecidedReasonRe.FindAllStringSubmatch(string(raw), -1) {
		out[match[1]] = true
	}
	if len(out) == 0 {
		t.Fatal("no undecided reasons found in the evaluator")
	}
	return out
}

// embeddedReasonNames returns the enum's members keyed by their wire spelling,
// with the member name as the value.
func embeddedReasonNames(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(embeddedReasonEnumPath))
	if err != nil {
		t.Fatal(err)
	}
	block := reasonEnumBlockRe.FindStringSubmatch(string(raw))
	if block == nil {
		t.Fatalf("%s has no `typedef enum { ... } tei_reason;` block", embeddedReasonEnumPath)
	}
	out := map[string]string{}
	for _, member := range reasonEnumMemberRe.FindAllString(block[1], -1) {
		rest := strings.TrimPrefix(member, reasonPrefix)
		if rest == "NONE" {
			// NONE is the "no reason" value, not one of the reasons.
			continue
		}
		out[strings.ReplaceAll(strings.ToLower(rest), "_", "-")] = member
	}
	if len(out) == 0 {
		t.Fatalf("no TEI_REASON members found in %s", embeddedReasonEnumPath)
	}
	return out
}

// embeddedSources lists the C files that assign reasons. api.h declares the
// enum, so it is excluded: its own text must not count as an assignment.
func embeddedSources(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.FromSlash(embeddedStdpartDir))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".c") {
			continue
		}
		out = append(out, filepath.Join(filepath.FromSlash(embeddedStdpartDir), entry.Name()))
	}
	if len(out) == 0 {
		t.Fatalf("no C sources under %s", embeddedStdpartDir)
	}
	return out
}
