// Package graphdecls reads the declarations the declaration-driven layouts need
// (positions and instants, with the CRS, axis order and clock the caller states)
// from one of two sources: a TSV file, or a real PostgreSQL table.
//
// It exists because the declarations document is the only way a geo or timeline
// layout learns where a subject sits or when it happened, and until now the
// document was always hand-written. A run that draws a map or a timeline from
// real rows has to produce that document from those rows, and the values it writes
// have to be the values the rows carry — never inferred from a column name, a CRS
// or a clock the source did not state.
//
// The package writes the document; it does not draw and it does not read a
// Workspace. Whether the drawn point lands where the document said is the layout's
// and the renderer's question, checked elsewhere.
package graphdecls

import (
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"tei/internal/modelref"
	"tei/internal/subject"
)

// Document is the declarations document: the same shape the CLI's `-declarations`
// flag and the Studio host's GraphDeclarations read.
type Document struct {
	CRS       string     `json:"crs,omitempty"`
	AxisOrder string     `json:"axisOrder,omitempty"`
	Clock     string     `json:"clock,omitempty"`
	Positions []Position `json:"positions,omitempty"`
	Instants  []Instant  `json:"instants,omitempty"`
}

// Position is one subject's declared coordinate.
type Position struct {
	Scope string  `json:"scope"`
	Kind  string  `json:"kind"`
	ID    string  `json:"id"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

// Instant is one subject's declared time.
type Instant struct {
	Scope string  `json:"scope"`
	Kind  string  `json:"kind"`
	ID    string  `json:"id"`
	At    float64 `json:"at"`
}

// Header names the columns a row source must carry. A row source that names a
// different column is refused instead of having its values guessed from position:
// a position table read as (x, y) when it was (y, x) would draw a transposed map
// and nothing downstream could tell.
var (
	PositionHeader = []string{"scope", "kind", "id", "x", "y"}
	InstantHeader  = []string{"scope", "kind", "id", "at"}
)

// ReadPositionsTSV reads a TSV with the PositionHeader columns.
func ReadPositionsTSV(source io.Reader, scope, kind string) ([]Position, error) {
	reader := csv.NewReader(source)
	reader.Comma = '\t'
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("graphdecls: read the header: %w", err)
	}
	if err := requireColumns(header, PositionHeader); err != nil {
		return nil, err
	}
	var positions []Position
	for line := 2; ; line++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("graphdecls: read line %d: %w", line, err)
		}
		if len(record) != len(PositionHeader) {
			return nil, fmt.Errorf("graphdecls: line %d has %d cells, want %d",
				line, len(record), len(PositionHeader))
		}
		x, err := parseFinite(record[3])
		if err != nil {
			return nil, fmt.Errorf("graphdecls: line %d x: %w", line, err)
		}
		y, err := parseFinite(record[4])
		if err != nil {
			return nil, fmt.Errorf("graphdecls: line %d y: %w", line, err)
		}
		positions = append(positions, Position{
			Scope: valueOr(record[0], scope),
			Kind:  valueOr(record[1], kind),
			ID:    record[2],
			X:     x, Y: y,
		})
	}
	return positions, nil
}

// ReadInstantsTSV reads a TSV with the InstantHeader columns.
func ReadInstantsTSV(source io.Reader, scope, kind string) ([]Instant, error) {
	reader := csv.NewReader(source)
	reader.Comma = '\t'
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("graphdecls: read the header: %w", err)
	}
	if err := requireColumns(header, InstantHeader); err != nil {
		return nil, err
	}
	var instants []Instant
	for line := 2; ; line++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("graphdecls: read line %d: %w", line, err)
		}
		if len(record) != len(InstantHeader) {
			return nil, fmt.Errorf("graphdecls: line %d has %d cells, want %d",
				line, len(record), len(InstantHeader))
		}
		at, err := parseFinite(record[3])
		if err != nil {
			return nil, fmt.Errorf("graphdecls: line %d at: %w", line, err)
		}
		instants = append(instants, Instant{
			Scope: valueOr(record[0], scope),
			Kind:  valueOr(record[1], kind),
			ID:    record[2],
			At:    at,
		})
	}
	return instants, nil
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func requireColumns(header []string, want []string) error {
	if len(header) != len(want) {
		return fmt.Errorf("graphdecls: the header names %d columns, want %s",
			len(header), strings.Join(want, ", "))
	}
	for index, name := range want {
		if strings.TrimSpace(header[index]) != name {
			return fmt.Errorf("graphdecls: column %d is %q, want %q (%s)",
				index+1, strings.TrimSpace(header[index]), name, strings.Join(want, ", "))
		}
	}
	return nil
}

func parseFinite(text string) (float64, error) {
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a number", text)
	}
	if value != value || value > 1e308*1.79 || value < -1e308*1.79 {
		return 0, fmt.Errorf("%q is not a finite value", text)
	}
	return value, nil
}

// Key returns the qualified key a declaration addresses. It is what the layout
// matches against the projection's nodes.
func (p Position) Key() modelref.Key {
	return modelref.Key{Scope: p.Scope, Subject: subject.Subject{Kind: p.Kind, ID: p.ID}}
}

// Key returns the qualified key a declaration addresses.
func (i Instant) Key() modelref.Key {
	return modelref.Key{Scope: i.Scope, Subject: subject.Subject{Kind: i.Kind, ID: i.ID}}
}

// Sort orders the declarations by key so two runs that read the same rows write
// the same document. The order is not the drawing order: which point is left is
// the declared coordinate's business, not the file's.
func (d *Document) Sort() {
	sort.Slice(d.Positions, func(a, b int) bool {
		return keyText(d.Positions[a].Key()) < keyText(d.Positions[b].Key())
	})
	sort.Slice(d.Instants, func(a, b int) bool {
		return keyText(d.Instants[a].Key()) < keyText(d.Instants[b].Key())
	})
}

func keyText(key modelref.Key) string {
	return key.Scope + "/" + key.Subject.Kind + "/" + key.Subject.ID
}
