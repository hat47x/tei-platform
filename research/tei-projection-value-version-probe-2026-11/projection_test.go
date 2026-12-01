package projectionversionprobe_test

import (
	"errors"
	"strings"
	"testing"

	projectionversionprobe "tei/research/tei-projection-value-version-probe-2026-11"
)

// The expectations below come from a reader's question about one value and several
// outputs: which one does this output read? They are not derived from the probe's
// implementation.

func operation() projectionversionprobe.Declaration {
	// The shape the reference product's manual describes: most outputs read the
	// canonical value, two read a value transcribed for the screen, and one of those
	// two is a report a person reads.
	return projectionversionprobe.Declaration{
		Values: []string{"quantity", "customer-name"},
		Projections: []projectionversionprobe.Projection{
			{Name: "screen", Version: projectionversionprobe.Display, Reason: "the operator typed the value and sees it before saving"},
			{Name: "standard-export", Version: projectionversionprobe.Canonical},
			{Name: "report", Version: projectionversionprobe.Display, Reason: "the printed form reproduces what the operator confirmed"},
			{Name: "list-file", Version: projectionversionprobe.Canonical},
		},
	}
}

// TestProjectionsReadTheDeclaredVersion checks that each projection gets the version
// it declared, not whichever version happens to be present.
func TestProjectionsReadTheDeclaredVersion(t *testing.T) {
	values := projectionversionprobe.Values{
		Canonical: map[string]string{"quantity": "10"},
		Display:   map[string]string{"quantity": "12"},
	}
	declaration := operation()
	canonical, err := declaration.Read("standard-export", values, "quantity")
	if err != nil {
		t.Fatal(err)
	}
	if canonical != "10" {
		t.Fatalf("standard-export read %q want the canonical 10", canonical)
	}
	display, err := declaration.Read("report", values, "quantity")
	if err != nil {
		t.Fatal(err)
	}
	if display != "12" {
		t.Fatalf("report read %q want the transcribed 12", display)
	}
}

// TestMissingTranscriptionIsNotTheCanonicalValue checks that a projection declaring
// the display version is refused when no transcription exists, instead of being
// quietly served the canonical value. "Not transcribed" and "transcribed from the
// canonical value" are different facts.
func TestMissingTranscriptionIsNotTheCanonicalValue(t *testing.T) {
	values := projectionversionprobe.Values{
		Canonical: map[string]string{"quantity": "10"},
		Display:   map[string]string{},
	}
	if _, err := operation().Read("report", values, "quantity"); err == nil {
		t.Fatal("a projection that declared the display version was served the canonical value")
	}
}

// TestUndeclaredVersionIsADesignError checks that a projection with no version is
// refused, rather than defaulting to either version.
func TestUndeclaredVersionIsADesignError(t *testing.T) {
	declaration := projectionversionprobe.Declaration{
		Values: []string{"quantity"},
		Projections: []projectionversionprobe.Projection{
			{Name: "screen"},
		},
	}
	if err := declaration.Validate(); !errors.Is(err, projectionversionprobe.ErrNoVersion) {
		t.Fatalf("err=%v", err)
	}
	// The refusal also has to apply on the read path: a design error must not become
	// a silent default when someone asks for a value.
	if _, err := declaration.Read("screen", projectionversionprobe.Values{}, "quantity"); !errors.Is(err, projectionversionprobe.ErrNoVersion) {
		t.Fatalf("a read went ahead with an undeclared version: %v", err)
	}
}

// TestDisplayNeedsAReason checks that reading the display version requires a reason.
// The canonical version is the default; the display version is the exception a
// review has to be able to read.
func TestDisplayNeedsAReason(t *testing.T) {
	declaration := projectionversionprobe.Declaration{
		Values: []string{"quantity"},
		Projections: []projectionversionprobe.Projection{
			{Name: "report", Version: projectionversionprobe.Display},
		},
	}
	if err := declaration.Validate(); !errors.Is(err, projectionversionprobe.ErrDisplayNeedsReason) {
		t.Fatalf("err=%v", err)
	}
}

// TestUnknownVersionIsRefused checks that a misspelt version is a design error.
func TestUnknownVersionIsRefused(t *testing.T) {
	declaration := projectionversionprobe.Declaration{
		Values: []string{"quantity"},
		Projections: []projectionversionprobe.Projection{
			{Name: "report", Version: "latest"},
		},
	}
	if err := declaration.Validate(); !errors.Is(err, projectionversionprobe.ErrUnknownVersion) {
		t.Fatalf("err=%v", err)
	}
}

// TestAValueTheOperationDoesNotCarryIsRefused checks that a projection cannot read a
// value the operation never carries.
func TestAValueTheOperationDoesNotCarryIsRefused(t *testing.T) {
	values := projectionversionprobe.Values{
		Canonical: map[string]string{"quantity": "10"},
		Display:   map[string]string{"quantity": "12"},
	}
	if _, err := operation().Read("report", values, "discount"); err == nil {
		t.Fatal("a projection read a value the operation does not carry")
	}
}

// TestDuplicateProjectionIsRefused checks that two entries cannot claim one name,
// which would leave the version of that output ambiguous.
func TestDuplicateProjectionIsRefused(t *testing.T) {
	declaration := projectionversionprobe.Declaration{
		Values: []string{"quantity"},
		Projections: []projectionversionprobe.Projection{
			{Name: "report", Version: projectionversionprobe.Canonical},
			{Name: "report", Version: projectionversionprobe.Canonical},
		},
	}
	if err := declaration.Validate(); err == nil {
		t.Fatal("a duplicated projection was accepted")
	}
}

// TestSameInputsMakesTheDifferenceVisible checks that the declaration says whether
// all outputs read the same version, so a review knows whether there is a difference
// to examine at all.
func TestSameInputsMakesTheDifferenceVisible(t *testing.T) {
	allCanonical := projectionversionprobe.Declaration{
		Values: []string{"quantity"},
		Projections: []projectionversionprobe.Projection{
			{Name: "screen", Version: projectionversionprobe.Canonical},
			{Name: "report", Version: projectionversionprobe.Canonical},
		},
	}
	same, err := allCanonical.SameInputs()
	if err != nil || !same {
		t.Fatalf("same=%v err=%v; two canonical projections were reported as differing", same, err)
	}
	mixed, err := operation().SameInputs()
	if err != nil {
		t.Fatal(err)
	}
	if mixed {
		t.Fatal("a declaration with both versions was reported as reading the same inputs")
	}
}

// TestDescribeListsEachProjection checks that the review list the reference product
// kept only in its manual can be read from the declaration.
func TestDescribeListsEachProjection(t *testing.T) {
	description, err := operation().Describe()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(description, "list-file: canonical") {
		t.Fatalf("description=%q", description)
	}
	if !strings.Contains(description, "report: display (the printed form reproduces what the operator confirmed)") {
		t.Fatalf("description=%q", description)
	}
}

// TestNoProjectionIsRefused checks that an operation declaring no output is not a
// successful run of nothing.
func TestNoProjectionIsRefused(t *testing.T) {
	if err := (projectionversionprobe.Declaration{Values: []string{"quantity"}}).Validate(); err == nil {
		t.Fatal("an operation with no projection was accepted")
	}
}
