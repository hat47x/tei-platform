// Package projectionversionprobe is a reference model of one value read by several
// projections, where a projection must declare which version of the value it reads.
//
// The model exists because a reference low-code product let a script transcribe a
// value into the displayed rows, and its manual then had to list, projection by
// projection, whether that transcribed value is visible or whether the value read
// from the query is used instead. In that product the transcribed value reached the
// PDF output, the file output, the spreadsheet report, the argument passed to another
// screen, the cell colour rules, and the input-permission rule, but not the standard
// spreadsheet export and not the button visibility condition. The reader of the
// configuration had no declaration to consult: the difference lived only in the
// manual's table.
//
// In TEI one Application declaration yields several projections (a screen, a report,
// a list file, an argument passed to another Pattern). If each projection silently
// chose a version, the same operation would disagree with itself across outputs.
// This probe therefore makes the choice part of each projection's declaration and
// refuses a projection that declares neither.
//
// The probe is research only. It is not wired into internal/artifact, does not add a
// projection kind to the product, and does not claim that the manual's list is the
// right set of projections for TEI.
package projectionversionprobe

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Version names which version of one value a projection reads.
type Version string

const (
	// Canonical is the value as the meaning's own source holds it.
	Canonical Version = "canonical"
	// Display is the value as the screen's transcription holds it. It exists only
	// for projections that a person is looking at, and it is never the meaning.
	Display Version = "display"
)

// ErrNoVersion is reported for a projection that declares no version. A projection
// whose version is undeclared must not fall back to either version silently.
var ErrNoVersion = errors.New("the projection declares no value version")

// ErrUnknownVersion is reported for a version the vocabulary does not name.
var ErrUnknownVersion = errors.New("unusable value version")

// ErrDisplayNeedsReason is reported for a projection that reads the display version
// without saying why. The default is the canonical value; reading the display version
// is the exception, and an exception without a reason cannot be reviewed.
var ErrDisplayNeedsReason = errors.New("the display version is declared without a reason")

// Projection is one output built from the same Application declaration.
type Projection struct {
	// Name identifies the projection, for example "report" or "standard-export".
	Name string
	// Version is the version of the value this projection reads.
	Version Version
	// Reason is required when Version is Display: a design review has to be able to
	// read why this one projection differs from the others.
	Reason string
}

// Declaration is the set of projections one operation serves, plus the values the
// operation carries.
type Declaration struct {
	// Values names the values a projection can read, so a projection that reads a
	// value the operation does not carry is caught before anything is produced.
	Values []string
	// Projections is one entry per output.
	Projections []Projection
}

// Validate checks the declaration before any projection is produced.
func (d Declaration) Validate() error {
	if len(d.Projections) == 0 {
		return fmt.Errorf("the operation declares no projection")
	}
	seen := map[string]bool{}
	for _, projection := range d.Projections {
		if projection.Name == "" {
			return fmt.Errorf("a projection has no name")
		}
		if seen[projection.Name] {
			return fmt.Errorf("projection %q is declared twice", projection.Name)
		}
		seen[projection.Name] = true
		switch projection.Version {
		case "":
			return fmt.Errorf("%w: %s", ErrNoVersion, projection.Name)
		case Canonical:
		case Display:
			if strings.TrimSpace(projection.Reason) == "" {
				return fmt.Errorf("%w: %s", ErrDisplayNeedsReason, projection.Name)
			}
		default:
			return fmt.Errorf("%w: projection %q says %q", ErrUnknownVersion, projection.Name, projection.Version)
		}
	}
	return nil
}

// Values holds the two versions of the operation's values.
type Values struct {
	// Canonical is what the meaning's source holds.
	Canonical map[string]string
	// Display is what a projection transcribed while serving a person. An entry
	// that is absent means no transcription was made for that value, which is not
	// the same as transcribing an empty value.
	Display map[string]string
}

// Read returns the version of the value the named projection reads.
//
// A projection that reads the display version while no transcription exists for that
// value is refused rather than quietly served the canonical value: "not transcribed"
// and "transcribed from the canonical value" are different facts, and a projection
// that says it reads the display version must not be handed the other one.
func (d Declaration) Read(projectionName string, values Values, value string) (string, error) {
	if err := d.Validate(); err != nil {
		return "", err
	}
	var chosen *Projection
	for index := range d.Projections {
		if d.Projections[index].Name == projectionName {
			chosen = &d.Projections[index]
			break
		}
	}
	if chosen == nil {
		return "", fmt.Errorf("projection %q is not declared", projectionName)
	}
	if !d.carries(value) {
		return "", fmt.Errorf("projection %q reads value %q, which the operation does not carry", projectionName, value)
	}
	switch chosen.Version {
	case Display:
		transcribed, ok := values.Display[value]
		if !ok {
			return "", fmt.Errorf("projection %q reads the display version of %q, but no transcription was made", projectionName, value)
		}
		return transcribed, nil
	case Canonical:
		canonical, ok := values.Canonical[value]
		if !ok {
			return "", fmt.Errorf("the canonical value %q is missing", value)
		}
		return canonical, nil
	}
	return "", fmt.Errorf("%w: projection %q", ErrUnknownVersion, projectionName)
}

func (d Declaration) carries(value string) bool {
	for _, carried := range d.Values {
		if carried == value {
			return true
		}
	}
	return false
}

// Describe renders the declaration as a review list: one line per projection, with
// the version and, for the display version, the reason.
//
// The reference product's manual was the only place such a list existed. Making the
// list derivable from the declaration is the point of the probe.
func (d Declaration) Describe() (string, error) {
	if err := d.Validate(); err != nil {
		return "", err
	}
	ordered := append([]Projection(nil), d.Projections...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
	var builder strings.Builder
	for index, projection := range ordered {
		if index > 0 {
			builder.WriteString("\n")
		}
		builder.WriteString(projection.Name + ": " + string(projection.Version))
		if projection.Version == Display {
			builder.WriteString(" (" + projection.Reason + ")")
		}
	}
	return builder.String(), nil
}

// SameInputs reports whether every projection of the operation read the same
// version of the value.
//
// Two projections that read different versions are not necessarily wrong: that is
// exactly the case the reason field exists for. What this reports is whether a
// design review has to look at the difference at all.
func (d Declaration) SameInputs() (bool, error) {
	if err := d.Validate(); err != nil {
		return false, err
	}
	first := d.Projections[0].Version
	for _, projection := range d.Projections[1:] {
		if projection.Version != first {
			return false, nil
		}
	}
	return true, nil
}
