package remotesupply

import (
	"fmt"
	"reflect"
	"testing"
)

func TestPublishedRequestFieldsFollowOperationReference(t *testing.T) {
	const ref = "#/components/schemas/Inquiry"
	const required = `"inquiry_id", "item_code", "requested_quantity"`
	// Neither of the Input-suffixed components is linked to the operation.
	for _, tc := range []struct {
		name, reference, quantityType, required, extra string
		ok                                             bool
	}{
		{"direct component", ref, "integer", required, "", true},
		{"missing reference", "", "integer", required, "", false},
		{"missing component", "#/components/schemas/Missing", "integer", required, "", false},
		{"nested reference", ref + "/properties/item_code", "integer", required, "", false},
		{"external reference", "other.json" + ref, "integer", required, "", false},
		{"changed quantity type", ref, "string", required, "", false},
		{"uninterpreted field", ref, "integer", required, `, "unit": {"type": "string"}`, false},
		{"optional quantity", ref, "integer", `"inquiry_id", "item_code"`, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := fmt.Sprintf(`{
			  "paths": {"/supply/answers": {"post": {"requestBody": {"content": {
			    "application/json": {"schema": {"$ref": %q}}
			  }}}}},
			  "components": {"schemas": {
			    "OtherInput": {"properties": {"unrelated": {"type": "integer"}}},
			    "AnotherInput": {"properties": {"another": {"type": "string"}}},
			    "Inquiry": {"required": [%s], "properties": {
			      "inquiry_id": {"type": "string"}, "item_code": {"type": "string"},
			      "requested_quantity": {"type": %q}%s
			    }}
			  }}
			}`, tc.reference, tc.required, tc.quantityType, tc.extra)
			got, err := publishedRequestFields([]byte(document))
			if !tc.ok {
				if err == nil {
					t.Fatalf("accepted unsupported request shape: %+v", got)
				}
				// Explicitly configured hosts refuse this document before they
				// can start serving; they do not fall back to the repository copy.
				if host, err := newServerFromDisclosure("fixture-credential", nil, []byte(document)); host != nil || err == nil {
					t.Fatal("host started with an unsupported disclosure")
				}
				return
			}
			want := publishedFields{
				Required: []string{"inquiry_id", "item_code", "requested_quantity"},
				Types:    map[string]string{"inquiry_id": "string", "item_code": "string", "requested_quantity": "integer"},
			}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("fields = %+v, err = %v; want %+v", got, err, want)
			}
		})
	}
}
