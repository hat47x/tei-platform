package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"tei/internal/studiohost"
)

// The declarations document is read by two shapes: the CLI's
// `graphDeclarationsFile` (from a `-declarations` file) and the Studio host's
// `studiohost.GraphDeclarations` (from a Wails call). They are deliberately
// separate types in separate packages, so nothing makes them agree except their
// JSON tags — and a field added to one alone would be silently ignored by the
// other.
//
// The document round-trip below cannot see a field that one shape merely *gained*
// and no document sets: both parses would serialize identically. So the primary
// check compares the two shapes' JSON tag sets by reflection, which sees an
// addition or a rename in either direction at once.

const declarationsContractDocument = `{
  "crs": "EPSG:4326",
  "axisOrder": "lat-lon",
  "clock": "unix-seconds-utc",
  "positions": [
    {"scope": "default", "kind": "application", "id": "order_entry", "x": 1.5, "y": -2.25}
  ],
  "instants": [
    {"scope": "default", "kind": "application", "id": "order_entry", "at": 1767225600}
  ]
}`

// jsonFieldNames walks a struct type, including nested structs inside slices, and
// returns every JSON name it carries.
func declarationJSONFieldNames(t *testing.T, typ reflect.Type) []string {
	t.Helper()
	names := []string{}
	var walk func(structType reflect.Type, prefix string)
	walk = func(structType reflect.Type, prefix string) {
		for i := 0; i < structType.NumField(); i++ {
			field := structType.Field(i)
			tag := field.Tag.Get("json")
			if tag == "" || tag == "-" {
				continue
			}
			name := tag
			for _, part := range []string{",omitempty", ",string"} {
				name = trimSuffix(name, part)
			}
			names = append(names, prefix+name)
			nested := field.Type
			if nested.Kind() == reflect.Slice {
				nested = nested.Elem()
			}
			if nested.Kind() == reflect.Struct {
				walk(nested, prefix+name+".")
			}
		}
	}
	walk(typ, "")
	sort.Strings(names)
	return names
}

func trimSuffix(value, suffix string) string {
	if len(value) >= len(suffix) && value[len(value)-len(suffix):] == suffix {
		return value[:len(value)-len(suffix)]
	}
	return value
}

// TestTheTwoDeclarationShapesCarryTheSameFields is the contract check.
func TestTheTwoDeclarationShapesCarryTheSameFields(t *testing.T) {
	cli := declarationJSONFieldNames(t, reflect.TypeOf(graphDeclarationsFile{}))
	host := declarationJSONFieldNames(t, reflect.TypeOf(studiohost.GraphDeclarations{}))
	if len(cli) != len(host) {
		t.Fatalf("the two declaration shapes carry %d and %d fields:\nCLI:  %v\nhost: %v",
			len(cli), len(host), cli, host)
	}
	for i := range cli {
		if cli[i] != host[i] {
			t.Fatalf("the two declaration shapes disagree at field %d:\nCLI:  %v\nhost: %v",
				i, cli, host)
		}
	}
	// The comparison is only meaningful if it saw the document's own fields.
	if len(cli) == 0 {
		t.Fatal("the field walk found nothing; the check would pass without reading any field")
	}
}

// TestTheTwoDeclarationShapesReadTheSameDocument is the behavioural half: one
// document through both shapes serializes to the same bytes.
func TestTheTwoDeclarationShapesReadTheSameDocument(t *testing.T) {
	path := filepath.Join(t.TempDir(), "declarations.json")
	if err := os.WriteFile(path, []byte(declarationsContractDocument), 0o600); err != nil {
		t.Fatalf("write the declarations document: %v", err)
	}
	fromCLI, err := readGraphDeclarations(path)
	if err != nil {
		t.Fatalf("the CLI shape could not read the document: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the document again: %v", err)
	}
	var fromHost studiohost.GraphDeclarations
	if err := json.Unmarshal(raw, &fromHost); err != nil {
		t.Fatalf("the host shape could not read the document: %v", err)
	}

	cliJSON, err := json.Marshal(fromCLI)
	if err != nil {
		t.Fatalf("marshal the CLI parse: %v", err)
	}
	hostJSON, err := json.Marshal(fromHost)
	if err != nil {
		t.Fatalf("marshal the host parse: %v", err)
	}
	if string(cliJSON) != string(hostJSON) {
		t.Fatalf("the two declaration shapes read the same document differently:\nCLI:  %s\nhost: %s",
			cliJSON, hostJSON)
	}
	// The comparison is only meaningful if it read the values rather than two
	// zero values, so one field from each part is checked as well.
	if fromCLI.CRS != "EPSG:4326" || fromCLI.AxisOrder != "lat-lon" || fromCLI.Clock != "unix-seconds-utc" {
		t.Fatalf("the document's declarations were not read: %+v", fromCLI)
	}
	if len(fromCLI.Positions) != 1 || len(fromCLI.Instants) != 1 {
		t.Fatalf("the document's positions and instants were not read: %d and %d",
			len(fromCLI.Positions), len(fromCLI.Instants))
	}
}
