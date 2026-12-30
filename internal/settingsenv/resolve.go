// Package settingsenv reads the values a generated application needs from its
// deployment's own configuration.
//
// A Workspace declares a settings sheet with `owner=environment` (see
// internal/syntax and internal/workspace). That declaration states the
// *structure*: each setting's name, type, whether it is required, and whether it
// is secret. It states no values, and it must not: the values differ per
// deployment and belong to whoever deploys.
//
// This package is the other half. It takes the declared structure and one
// deployment's configuration, and answers two questions:
//
//  1. Is every required setting present, and does every stated value have the
//     type the design declares?
//  2. What is each setting's value, for the caller that will use it?
//
// It is a resolver, not a store and not a secret manager. It does not read
// environment variables itself unless the caller builds a Source for them, it
// does not write a value anywhere, and it never puts a secret's value into an
// error, a diagnostic, or a returned status. A caller that needs a secret's
// value asks for it by name and is responsible for not logging it.
package settingsenv

import (
	"fmt"
	"sort"
	"strings"

	"tei/core/identity"
)

// Value is one deployment-supplied value.
//
// Text is the value as the deployment states it, before any type checking. The
// reading of a text as a value of a declared type is deliberately not performed
// here: the type belongs to the semantic model, and this package must not carry
// a second type system. What it does check is absence: a setting the deployment
// does not state is different from one it states as empty.
type Value struct {
	// Text is the value as written.
	Text string
	// Stated is false when the deployment states no value at all. It is the
	// difference between "nobody supplied it" and "somebody supplied the empty
	// string", which a required setting must be able to tell apart.
	Stated bool
}

// Source supplies one deployment's values by setting name.
//
// Implementations decide where the values come from: an environment variable
// map, a file, a secret manager. Two things an implementation must not do are
// represented by the shape: it cannot invent a value for a name it does not
// have (it returns Stated=false), and it cannot be asked for the values of a
// sheet it does not know (the caller passes the names).
type Source interface {
	// Lookup returns the value the deployment states for name. found is false
	// when the deployment states nothing.
	Lookup(name string) (value Value, found bool)
}

// SourceFunc adapts a function to Source.
type SourceFunc func(name string) (Value, bool)

// Lookup implements Source.
func (f SourceFunc) Lookup(name string) (Value, bool) { return f(name) }

// MapSource is a Source over a fixed map. It exists for tests and for a caller
// that has already collected the values, not as a configuration parser.
type MapSource map[string]string

// Lookup implements Source. A name absent from the map is stated as absent, and
// a name present with an empty value is stated as empty: the two are different
// and both are representable.
func (m MapSource) Lookup(name string) (Value, bool) {
	text, ok := m[name]
	return Value{Text: text, Stated: ok}, ok
}

// Setting is one declared setting this package resolves. It is the projection
// of the design's declaration that the runtime needs, and nothing more: a
// runtime that also wanted the design's note or the source position would be
// reading the design file, which is not this package's job.
type Setting struct {
	Name string
	// Type is the declared semantic type, for the caller to report and for the
	// type check the caller performs with its own reader. An alias is already
	// followed to the type it stands for.
	Type identity.CanonicalID
	// Values is the closed list of values the declared type allows, if any.
	Values []string
	// Required means the deployment must state a value.
	Required bool
	// Secret means the value must never be written to a log, a diagnostic, or
	// a returned status. This package guarantees it does not.
	Secret bool
}

// Sheet is one settings sheet whose values come from the deployment.
type Sheet struct {
	Sheet    identity.CanonicalID
	Settings []Setting
}

// FailureCode classifies why resolution refused a deployment.
type FailureCode string

const (
	// FailureMissingRequired is a required setting the deployment does not
	// state. The deployment cannot start.
	FailureMissingRequired FailureCode = "missing-required"
	// FailureSecretStatedNonSecretly is a secret the deployment states in a
	// way this resolver was told to accept, but the declaration says must not
	// be stated. A caller that builds a Source from a plain file or a plain
	// environment variable cannot satisfy a secret's delivery requirement.
	FailureSecretStatedNonSecretly FailureCode = "secret-stated-non-secretly"
	// FailureDuplicate is one setting name declared twice in the same sheet.
	FailureDuplicate FailureCode = "duplicate"
	// FailureUndeclared is a value the deployment states for a name the sheet
	// does not declare. It is a finding, not an error: a deployment may carry
	// values for several applications.
	FailureUndeclared FailureCode = "undeclared"
)

// Failure is one reason a deployment did not resolve. It names the setting and
// never a value, so a secret's text cannot leak through it.
type Failure struct {
	Code    FailureCode
	Sheet   identity.CanonicalID
	Setting string
	// Detail describes the problem without the value.
	Detail string
}

// Error renders one failure. The value is never part of the text.
func (f Failure) Error() string {
	if f.Setting == "" {
		return fmt.Sprintf("%s: settings sheet %s: %s", f.Code, f.Sheet, f.Detail)
	}
	return fmt.Sprintf("%s: settings sheet %s, setting %s: %s", f.Code, f.Sheet, f.Setting, f.Detail)
}

// MissingRequiredError is the refusal a deployment that lacks a required value
// receives. It is one error rather than a list so a caller cannot accidentally
// read a partial success as a start.
type MissingRequiredError struct {
	Failures []Failure
}

// Error renders every missing setting. No value is included.
func (e *MissingRequiredError) Error() string {
	parts := make([]string, 0, len(e.Failures))
	for _, failure := range e.Failures {
		parts = append(parts, failure.Error())
	}
	return "the deployment cannot start: " + strings.Join(parts, "; ")
}

// Resolved is one setting's value, for a caller that has passed the checks.
//
// Secret values are carried because the application needs them. The caller
// alone decides where they may go; this type has no String or Marshal method
// so an accidental print of a whole Resolved does not silently include a
// secret's text.
type Resolved struct {
	Name   string
	Type   identity.CanonicalID
	Values []string
	Secret bool
	// Value is the stated text. For a secret it is the secret.
	Value string
}

// Result is what a deployment resolves to.
type Result struct {
	Sheets []ResolvedSheet
}

// ResolvedSheet is one sheet's resolved values in declaration order.
type ResolvedSheet struct {
	Sheet    identity.CanonicalID
	Settings []Resolved
}

// Options control resolution.
type Options struct {
	// SecretDelivery names the channel through which the caller's Source
	// delivers secrets. It is the same vocabulary the environment's resource
	// bindings use, so a deployment says "this secret arrives as a handle" or
	// "as an environment variable" once, and the settings check reads that
	// answer rather than a separate yes/no.
	//
	// The empty value means no secret may be collected. A Source built from a
	// plain environment variable map must leave it empty: the design says the
	// value is a secret, so collecting it from a plain variable would put it in
	// a process listing.
	SecretDelivery SecretDelivery
	// CollectUndeclared turns a value stated for an undeclared name into a
	// failure. It is off by default because one deployment commonly carries
	// values for several applications.
	CollectUndeclared bool
	// DeclaredNames are every setting name the application declares across its
	// sheets. Undeclared values are judged against this set, not against one
	// sheet, so a value for another sheet is not reported twice.
	DeclaredNames map[string]bool
}

// SecretDelivery names the channel a secret arrives through.
//
// The three words are the ones an environment's resource bindings already use
// (handle, environment, file). Reusing them here means a deployment does not
// have to state the channel twice in two vocabularies, and a reviewer can
// check one declaration instead of two.
type SecretDelivery string

const (
	// SecretDeliveryHandle is an opaque handle the host resolves. The value
	// never appears in the process's own address space.
	SecretDeliveryHandle SecretDelivery = "handle"
	// SecretDeliveryEnvironment is a process environment variable. A value
	// delivered this way is visible in a process listing, so a design that
	// names a setting secret should not accept it.
	SecretDeliveryEnvironment SecretDelivery = "environment"
	// SecretDeliveryFile is a file the host mounts for the application.
	SecretDeliveryFile SecretDelivery = "file"
)

// Valid reports whether d is one of the three delivery channels.
func (d SecretDelivery) Valid() bool {
	switch d {
	case SecretDeliveryHandle, SecretDeliveryEnvironment, SecretDeliveryFile:
		return true
	}
	return false
}

// PermitsSecret reports whether a secret may be collected through this channel.
//
// The environment channel is refused: a value in the process environment is
// visible to anything that can list processes, so collecting a secret that way
// contradicts the declaration that made it a secret. A handle and a mounted
// file are the two channels a host can control.
func (d SecretDelivery) PermitsSecret() bool {
	return d == SecretDeliveryHandle || d == SecretDeliveryFile
}

// secretDeliveryDetail names the channel that refused a secret. The diagnostic
// names the channel so a deployment can tell "no channel was declared" from
// "the declared channel may not carry a secret".
func secretDeliveryDetail(delivery SecretDelivery) string {
	switch {
	case delivery == "":
		return "the design declares this value secret, but the deployment declared no channel for delivering secrets"
	case delivery == SecretDeliveryEnvironment:
		return "the design declares this value secret, but the deployment delivers secrets through the process environment, where they are visible in a process listing"
	case !delivery.Valid():
		return "the design declares this value secret, but the deployment declared an unknown secret delivery channel"
	default:
		return "the design declares this value secret, but the deployment's secret delivery channel may not carry it"
	}
}

// Resolve reads every sheet's values from the deployment and checks the design's
// required and secret rules.
//
// The checks are deliberately about presence and permission, not about a
// value's type. A value that is present with the wrong type is a finding the
// caller reports with its own type reader; this package must not grow a second
// one. What it must never do is let a deployment start with a required value
// absent or with a secret collected through a channel the design forbids.
func Resolve(sheets []Sheet, source Source, options Options) (Result, error) {
	if source == nil {
		return Result{}, fmt.Errorf("settings environment: no source supplied")
	}
	var failures []Failure
	var missing []Failure
	result := Result{}

	seenSheet := map[identity.CanonicalID]bool{}
	for _, sheet := range sheets {
		if seenSheet[sheet.Sheet] {
			failures = append(failures, Failure{
				Code: FailureDuplicate, Sheet: sheet.Sheet,
				Detail: "the same settings sheet is declared twice",
			})
			continue
		}
		seenSheet[sheet.Sheet] = true

		seenSetting := map[string]bool{}
		resolved := ResolvedSheet{Sheet: sheet.Sheet}
		for _, setting := range sheet.Settings {
			if seenSetting[setting.Name] {
				failures = append(failures, Failure{
					Code: FailureDuplicate, Sheet: sheet.Sheet, Setting: setting.Name,
					Detail: "the same setting is declared twice",
				})
				continue
			}
			seenSetting[setting.Name] = true

			value, found := source.Lookup(setting.Name)
			stated := found && value.Stated
			if !stated {
				if setting.Required {
					missing = append(missing, Failure{
						Code: FailureMissingRequired, Sheet: sheet.Sheet, Setting: setting.Name,
						Detail: "the deployment states no value, and the setting is required",
					})
				}
				continue
			}
			// A secret collected through a channel that may not carry one is
			// refused rather than used. The design said the value is a secret;
			// accepting it from a channel the design forbids would put it
			// where the design says it must not be.
			if setting.Secret && !options.SecretDelivery.PermitsSecret() {
				failures = append(failures, Failure{
					Code: FailureSecretStatedNonSecretly, Sheet: sheet.Sheet, Setting: setting.Name,
					Detail: secretDeliveryDetail(options.SecretDelivery),
				})
				continue
			}
			resolved.Settings = append(resolved.Settings, Resolved{
				Name: setting.Name, Type: setting.Type, Values: setting.Values, Secret: setting.Secret, Value: value.Text,
			})
		}
		result.Sheets = append(result.Sheets, resolved)
	}

	if options.CollectUndeclared && options.DeclaredNames != nil {
		failures = append(failures, undeclaredFailures(options.DeclaredNames, source, sheets)...)
	}

	// A missing required value is reported as one refusal: the deployment
	// cannot start, and a caller that received a partial Result must not read
	// it as a startable configuration.
	if len(missing) > 0 {
		return Result{}, &MissingRequiredError{Failures: missing}
	}
	if len(failures) > 0 {
		return Result{}, &refusalError{Failures: failures}
	}
	return result, nil
}

// refusalError is the other refusal: the deployment stated values, but one of
// the rules about how they may be stated was broken.
type refusalError struct {
	Failures []Failure
}

// Error renders every refusal. No value is included.
func (e *refusalError) Error() string {
	parts := make([]string, 0, len(e.Failures))
	for _, failure := range e.Failures {
		parts = append(parts, failure.Error())
	}
	return "the deployment cannot start: " + strings.Join(parts, "; ")
}

// undeclaredFailures reports every value a Source supplies for a name the
// application does not declare. The Source interface cannot enumerate its
// names, so this walks the declared names plus whatever the caller's Source
// additionally exposes through an optional Enumerator.
func undeclaredFailures(declared map[string]bool, source Source, sheets []Sheet) []Failure {
	enumerator, ok := source.(interface{ Names() []string })
	if !ok {
		return nil
	}
	// A name is declared by one of these sheets if any of them declares it;
	// checking against the caller's map alone would miss a sheet the caller
	// built after the map.
	known := map[string]bool{}
	for name := range declared {
		known[name] = true
	}
	for _, sheet := range sheets {
		for _, setting := range sheet.Settings {
			known[setting.Name] = true
		}
	}
	names := enumerator.Names()
	sort.Strings(names)
	var failures []Failure
	for _, name := range names {
		if known[name] {
			continue
		}
		failures = append(failures, Failure{
			Code: FailureUndeclared, Setting: name,
			Detail: "the deployment states a value for a setting no sheet declares",
		})
	}
	return failures
}

// Lookup returns one resolved setting by name. It is the accessor a caller uses
// after Resolve succeeded; it returns false rather than an empty value for a
// setting that resolved to no value, so "absent" and "empty" stay apart.
func (r Result) Lookup(name string) (Resolved, bool) {
	for _, sheet := range r.Sheets {
		for _, setting := range sheet.Settings {
			if setting.Name == name {
				return setting, true
			}
		}
	}
	return Resolved{}, false
}
