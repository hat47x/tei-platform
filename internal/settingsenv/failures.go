package settingsenv

import "errors"

// Failures returns the individual rule failures a resolution error carries, or
// nil when the error is not one of this package's refusals.
//
// It exists so a reader can name every failure without matching error text, and
// without re-deriving the rules the resolver already applied. The returned
// failures name no value.
func Failures(err error) []Failure {
	var missing *MissingRequiredError
	if errors.As(err, &missing) {
		return append([]Failure(nil), missing.Failures...)
	}
	var refusal *refusalError
	if errors.As(err, &refusal) {
		return append([]Failure(nil), refusal.Failures...)
	}
	return nil
}
