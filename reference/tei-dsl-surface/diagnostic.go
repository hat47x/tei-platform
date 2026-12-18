package dslsurface

import (
	"fmt"
	"sort"
	"strings"
)

// Diagnostic is one reader or lowering refusal. It always carries the source
// line and column; nothing is refused without a position in the Source.
type Diagnostic struct {
	File           string `json:"file,omitempty"`
	Code           string `json:"code"`
	Message        string `json:"message"`
	Line           int    `json:"line"`
	Col            int    `json:"col"`
	PositionSource string `json:"positionSource,omitempty"`
	Span           Span   `json:"-"`
}

func (d Diagnostic) Error() string {
	if d.File != "" {
		if d.Line > 0 {
			if d.PositionSource != "" {
				return fmt.Sprintf("%s:%d:%d: %s (%s position): %s", d.File, d.Line, d.Col, d.Code, d.PositionSource, d.Message)
			}
			return fmt.Sprintf("%s:%d:%d: %s: %s", d.File, d.Line, d.Col, d.Code, d.Message)
		}
		return fmt.Sprintf("%s: %s: %s", d.File, d.Code, d.Message)
	}
	if d.Line <= 0 {
		return fmt.Sprintf("%s: %s", d.Code, d.Message)
	}
	if d.PositionSource != "" {
		return fmt.Sprintf("%d:%d: %s (%s position): %s", d.Line, d.Col, d.Code, d.PositionSource, d.Message)
	}
	return fmt.Sprintf("%d:%d: %s: %s", d.Line, d.Col, d.Code, d.Message)
}

// Diagnostics is the error type returned when one or more forms or
// declarations are refused. The first diagnostic is not more important than
// the rest; callers that report a single string still see a stable order.
type Diagnostics struct {
	Items []Diagnostic
}

func (e *Diagnostics) Error() string {
	if len(e.Items) == 0 {
		return "dsl: refused"
	}
	parts := make([]string, 0, len(e.Items))
	for _, d := range e.Items {
		parts = append(parts, d.Error())
	}
	return strings.Join(parts, "; ")
}

// Sorted returns the diagnostics ordered by source position, then by code.
// Reader diagnostics are emitted in walk order already; this helper protects
// callers from depending on that accident.
func (e *Diagnostics) Sorted() []Diagnostic {
	out := make([]Diagnostic, len(e.Items))
	copy(out, e.Items)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		if out[i].Col != out[j].Col {
			return out[i].Col < out[j].Col
		}
		return out[i].Code < out[j].Code
	})
	return out
}

func errAt(f Form, code, format string, args ...any) Diagnostic {
	source := f.SourceRef()
	return Diagnostic{File: source.File, Code: code, Message: fmt.Sprintf(format, args...), Line: source.Line, Col: source.Col, Span: source.Span}
}
