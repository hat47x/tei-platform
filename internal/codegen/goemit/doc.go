// Package goemit turns selected TEI rules into Go source that builds and runs
// with the Go standard library alone. The emitted package imports nothing
// under tei/, so a team can keep the code after it stops using TEI.
//
// Emit returns the file contents, a binding trace per rule, and diagnostics.
// It writes no files. Each rule gives two functions:
//
//   - a decision function, such as QuantityIsPositive, which receives only a
//     present value and answers true or false;
//   - a check function, such as CheckQuantityIsPositive, for callers outside
//     TEI, which answers Undecided when the value is missing.
//
// The package also receives result.go (Result and its three values) and
// decimal.go (ParseDecimal). Both are standard parts kept as ordinary Go
// files under internal/stdpart, so they are compiled and tested here before
// they are copied into generated code.
//
// Positive names come from the Attribute as described in naming.go.
// A within rule with a resolved built-in operator binds the value and high
// attributes to a typed reader and emits names from the rule ID. Its check
// distinguishes null, unread values, and unknown or inconsistent read
// attempts. It emits the shared numeric comparison as ordinary Go.
//
// An operator rule whose operator takes a presence and is implemented by the
// built-in tei.presence.is-present or tei.presence.is-absent binds its one
// attribute to a reader of PresenceReading. A value that was not read is
// Undecided, never "absent".
//
// The shape a positive rule must have to be emitted is not written here in Go.
// It is the TEI definition in reference/tei-rule-shape/definition, which goemit
// itself lowers into internal/ruleshape (go generate; see shape.go).
package goemit
