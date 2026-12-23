package operations

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// TestCreateDoesNotExposeTheMappedVersionAttribute fixes the server-owned
// first version: a create never takes the mapped version column as an input,
// in any projection, while update keeps expectedVersion as its read precondition.
func TestCreateDoesNotExposeTheMappedVersionAttribute(t *testing.T) {
	world := outcomeNamedActionVersionedWorld()
	const createOp = "order_entry.create.sales.order"

	contract, err := BuildOperationContract(world, "order_entry", createOp)
	if err != nil {
		t.Fatalf("create contract: %v", err)
	}
	for _, field := range contract.Inputs {
		if field.Attribute == "sales.order.row_version" {
			t.Fatalf("create contract exposes the mapped version attribute as an input: %+v", field)
		}
	}
	if contract.AttributeContract != nil {
		for _, facet := range contract.AttributeContract.Attributes {
			if facet.Attribute == "sales.order.row_version" {
				t.Fatalf("create attribute contract offers the mapped version attribute: %+v", facet)
			}
		}
	}
	form, err := BuildOperationForm(world, "order_entry", createOp)
	if err != nil {
		t.Fatalf("create form: %v", err)
	}
	for _, field := range form.Fields {
		if field.Name == "row_version" || field.Attribute == "sales.order.row_version" {
			t.Fatalf("create form asks for the mapped version attribute: %+v", field)
		}
	}
	if len(form.ReadPreconditions) != 0 {
		t.Fatalf("create form acquired read preconditions: %+v", form.ReadPreconditions)
	}
	channel, err := BuildDialogueChannel(world, "order_entry", createOp)
	if err != nil {
		t.Fatalf("create dialogue: %v", err)
	}
	for _, slot := range channel.Slots {
		if slot.Name == "row_version" || slot.Type == "std.integer" && slot.Name == "row_version" {
			t.Fatalf("create dialogue asks for the mapped version attribute: %+v", slot)
		}
	}
	api, err := BuildOperationAPI(world, "order_entry", createOp)
	if err != nil {
		t.Fatalf("create api: %v", err)
	}
	props := schemaProperties(t, api, createOp+"Input")
	if _, exists := props["row_version"]; exists {
		t.Fatalf("create API publishes the mapped version as a request property: %+v", props["row_version"])
	}
	required, _ := schemaObject(t, api, createOp+"Input")["required"].([]string)
	for _, name := range required {
		if name == "row_version" {
			t.Fatalf("create API requires the mapped version attribute: %v", required)
		}
	}

	updateForm, err := BuildOperationForm(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("update form: %v", err)
	}
	foundVersion := false
	for _, precondition := range updateForm.ReadPreconditions {
		if precondition.Role == "read-version" && precondition.Required && precondition.Attribute == "sales.order.row_version" {
			foundVersion = true
		}
	}
	if !foundVersion {
		t.Fatalf("update lost its read-version precondition: %+v", updateForm.ReadPreconditions)
	}
	updateAPI, err := BuildOperationAPI(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("update api: %v", err)
	}
	required, _ = schemaObject(t, updateAPI, "order_entry.update.sales.orderInput")["required"].([]string)
	if !containsString(required, "expectedVersion") {
		t.Fatalf("update API no longer requires expectedVersion: %v", required)
	}
}

func worldWithMutableAttributeNamed(t *testing.T, name string) ir.World {
	t.Helper()
	world := outcomeNamedActionMixedWorld()
	attribute := core.CanonicalID("sales.order." + name)
	world.Semantics[0].Data[0].Attributes = append(world.Semantics[0].Data[0].Attributes,
		semantic.Attribute{ID: attribute, Symbol: name, TypeRef: "std.code"})
	world.Persistence[0].Columns = append(world.Persistence[0].Columns, persistence.ColumnMapping{
		Attribute: attribute, Column: name, Storage: persistence.StorageVarchar,
		Nullability: persistence.Optional,
	})
	world.Databases[0].Contracts[0].Writes = append(world.Databases[0].Contracts[0].Writes, attribute)
	return world
}

// TestUpdateRefusesAttributeNamesReservedForTheRequest fixes the reserved-name
// collision: an attribute named expected, expectedVersion or workspaceRevision
// would be overwritten silently by the declared update request field.
func TestUpdateRefusesAttributeNamesReservedForTheRequest(t *testing.T) {
	for _, name := range []string{"expected", "expectedVersion", "workspaceRevision"} {
		t.Run(name, func(t *testing.T) {
			world := worldWithMutableAttributeNamed(t, name)
			cases := map[string]func() error{
				"contract": func() error {
					_, err := BuildOperationContract(world, "order_entry", "order_entry.update.sales.order")
					return err
				},
				"form": func() error {
					_, err := BuildOperationForm(world, "order_entry", "order_entry.update.sales.order")
					return err
				},
				"api": func() error {
					_, err := BuildOperationAPI(world, "order_entry", "order_entry.update.sales.order")
					return err
				},
				"dialogue": func() error {
					_, err := BuildDialogueChannel(world, "order_entry", "order_entry.update.sales.order")
					return err
				},
			}
			for projection, call := range cases {
				err := call()
				if err == nil || !strings.Contains(err.Error(), "reserved") || !strings.Contains(err.Error(), name) {
					t.Fatalf("%s did not refuse reserved input %s: %v", projection, name, err)
				}
			}
		})
	}
}
