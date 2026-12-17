package remotesupply

import (
	"fmt"
	"reflect"
	"testing"
)

func TestPublishedRequestFieldsFollowOperationReference(t *testing.T) {
	// Two plausible Input names are present, but neither is the request type.
	// Only POST /supply/answers and its JSON request reference select it.
	for _, tc := range []struct {
		name, reference string
		ok              bool
	}{
		{"direct component", "#/components/schemas/Inquiry", true},
		{"missing reference", "", false},
		{"missing component", "#/components/schemas/Missing", false},
		{"unsupported nested component", "#/components/schemas/Inquiry/properties/item_code", false},
		{"external reference", "other.json#/components/schemas/Inquiry", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := fmt.Sprintf(`{
			  "paths": {"/supply/answers": {"post": {"requestBody": {"content": {
			    "application/json": {"schema": {"$ref": %q}}
			  }}}}},
			  "components": {"schemas": {
			    "OtherInput": {"required": ["unrelated"], "properties": {"unrelated": {"type": "integer"}}},
			    "AnotherInput": {"properties": {"another": {"type": "string"}}},
			    "Inquiry": {"required": ["item_code"], "properties": {"item_code": {"type": "string"}}}
			  }}
			}`, tc.reference)
			got, err := publishedRequestFields([]byte(document))
			if !tc.ok {
				if err == nil {
					t.Fatalf("accepted unresolved reference: %+v", got)
				}
				return
			}
			want := publishedFields{Required: []string{"item_code"}, Types: map[string]string{"item_code": "string"}}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("fields = %+v, err = %v; want %+v", got, err, want)
			}
		})
	}
}
