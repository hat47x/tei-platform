package externalcall

import "fmt"

// Error is a refusal with the stable code the CLI maps onto its failure
// envelope. A code is part of the public answer: a caller fixes the argument the
// code names, not the message text.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// Code returns the stable refusal code, or the empty string for a non-Error.
func Code(err error) string {
	if err == nil {
		return ""
	}
	if refusal, ok := err.(*Error); ok {
		return refusal.Code
	}
	return ""
}

func newError(code, format string, args ...any) error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}
