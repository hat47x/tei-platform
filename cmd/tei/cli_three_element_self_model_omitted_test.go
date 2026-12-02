package main

import (
	"reflect"
	"strings"
	"testing"
)

// A boolean tagged `json:"...,omitempty"` is OMITTED when false. The self-model
// describes response shapes, so an element that declares such a field WITHOUT
// `nullable: true` tells a consumer the field is always there. It is not:
//
//	probe: a relation with no "directed" key
//	cross-reference -> key set has no "directed" at all
//
// The consumer then has to guess whether "absent" means false or unknown, which is
// exactly the Presence ambiguity §34.2 records as unrepresentable. The minimal fix
// is for the fixture to mark such fields nullable; this expectation keeps a
// declared-as-present field from being omitted in fact.
//
// It reads both sides mechanically: the Go struct tag for "omitempty", and the
// fixture's `nullable` attribute. Neither list is restated by hand.
//
// The check is deliberately ONE-DIRECTIONAL. It reports a field the fixture says is
// always present but the encoder can omit. It does NOT report the reverse — a
// fixture that says "may be absent" for a field the encoder always writes — because
// that is a weaker claim than the implementation, and a consumer that treats a
// present value as optional loses nothing. Over-permission is not a lie; under-
// permission is. (Verified by mutation: removing omitempty while the fixture still
// says nullable leaves this test passing, which is the intended asymmetry.)

// omitemptyBooleanFields returns the JSON names of struct fields that are bool AND
// tagged omitempty. Only those are omitted when false; a non-empty string, slice,
// map or pointer is omitted when nil, which the fixture already marks nullable in
// the cases where that matters.
func omitemptyBooleanFields(value any) []string {
	typ := reflect.TypeOf(value)
	if typ == nil || typ.Kind() != reflect.Struct {
		return nil
	}
	var out []string
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if !field.IsExported() {
			continue
		}
		tag := field.Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		parts := strings.Split(tag, ",")
		name := parts[0]
		if name == "" {
			name = field.Name
		}
		if field.Type.Kind() != reflect.Bool && field.Type.Kind() != reflect.Pointer {
			continue
		}
		omitted := false
		for _, part := range parts[1:] {
			if part == "omitempty" {
				omitted = true
			}
		}
		if omitted {
			out = append(out, name)
		}
	}
	return out
}

// A field the self-model declares is never omitted by the encoder, unless the
// fixture says it may be absent.
func TestSelfModelDoesNotDeclareOmittedBooleansAsAlwaysPresent(t *testing.T) {
	model := loadSelfModel(t)

	for _, data := range model.DataElements {
		typeName := describedType(data.Description)
		if typeName == "" {
			continue
		}
		value, ok := selfModelTypes[typeName]
		if !ok {
			continue // another test reports an unknown type
		}

		omitted := omitemptyBooleanFields(value)
		if len(omitted) == 0 {
			continue
		}

		nullable := map[string]bool{}
		for _, attr := range data.Attributes {
			if attr.Nullable {
				nullable[attr.ID] = true
			}
		}

		for _, field := range omitted {
			// Only report a field the element actually describes.
			described := false
			for _, attr := range data.Attributes {
				if attr.ID == field {
					described = true
					break
				}
			}
			if !described {
				continue
			}
			if !nullable[field] {
				t.Errorf("%s declares %q without nullable:true, but the Go field is a bool tagged omitempty, so a false value is omitted from the response and a consumer cannot tell false from unknown",
					data.ID, field)
			}
		}
	}
}
