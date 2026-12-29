package operations

import (
	"regexp"
	"slices"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
)

// The document and the entrance state the same values: a request schema admits
// a spelling exactly when CheckInputValue stores it.
func TestTheRequestSchemaAdmitsWhatTheEntranceTakes(t *testing.T) {
	const app, create, update = "app", "app.create.sales.customer", "app.update.sales.customer"
	samples := []string{"", "0", "12", "+1", "-1", "1.5", ".5", "5.", ".", "+", "1e3", " 1", "1_0", "true", "false", "TRUE", "yes", "9:05", "23:59", "24:00", "9:5", "09:05:00", "x"}
	for _, c := range []struct {
		primitive core.CanonicalID
		storage   persistence.StorageType
	}{
		{"std.integer", persistence.StorageInt64},
		{"std.identifier", persistence.StorageInt64},
		{"std.decimal", persistence.StorageDecimal},
		{"std.money", persistence.StorageDecimal},
		{"std.boolean", persistence.StorageBoolean},
		{"std.time", persistence.StorageVarchar},
	} {
		for _, required := range []bool{false, true} {
			column := persistence.ColumnMapping{Attribute: "sales.customer.extra", Column: "extra", Storage: c.storage, Nullability: persistence.Optional}
			world := attributeContractWorld()
			contract := &world.Databases[0].Contracts[0]
			contract.Writes = append(contract.Writes, column.Attribute)
			world.Semantics[0].Types = append(world.Semantics[0].Types,
				semantic.Type{ID: c.primitive, Kind: semantic.TypePrimitive},
				semantic.Type{ID: "sales.extra", Kind: semantic.TypeAlias, Underlying: c.primitive})
			data := &world.Semantics[0].Data[0]
			data.Attributes = append(data.Attributes, semantic.Attribute{ID: column.Attribute, Symbol: "extra", TypeRef: "sales.extra", Required: required})
			world.Persistence[0].Columns = append(world.Persistence[0].Columns, column)
			for _, operation := range []core.CanonicalID{create, update} {
				api, err := BuildOperationAPI(world, app, operation)
				if err != nil {
					t.Fatal(err)
				}
				extra := schemaProperties(t, api, string(operation)+"Input")["extra"]
				if extra == nil && operation == update {
					t.Fatal("the update does not offer the attribute")
				}
				pattern := regexp.MustCompile(patternOf(extra))
				for _, value := range samples {
					stored, refusal := CheckInputValue(c.primitive, &column, required, value)
					// An update refuses to clear a value.
					takes := refusal == nil && (operation == create || stored != nil)
					if jsonTypeOf(extra) != "string" || pattern.MatchString(value) != takes {
						t.Errorf("%s %s required=%v %q: schema %v, entrance takes=%v", operation, c.primitive, required, value, extra, takes)
					}
				}
			}
		}
	}
}

// A date keeps its format where it must hold a value, and a closed value set
// admits "" where a create may leave it empty.
func TestACreateMayLeaveADateAndAChoiceEmpty(t *testing.T) {
	for _, required := range []bool{false, true} {
		world := contractWorld()
		world.Semantics[0].Types = append(world.Semantics[0].Types,
			semantic.Type{ID: "std.date", Kind: semantic.TypePrimitive},
			semantic.Type{ID: "std.text", Kind: semantic.TypePrimitive},
			semantic.Type{ID: "sales.color", Kind: semantic.TypeAlias, Underlying: "std.text", Values: []string{"red"}})
		data := &world.Semantics[0].Data[0]
		data.Attributes = append(data.Attributes,
			semantic.Attribute{ID: "sales.customer.due", Symbol: "due", TypeRef: "std.date", Required: required},
			semantic.Attribute{ID: "sales.customer.color", Symbol: "color", TypeRef: "sales.color", Required: required})
		world.Persistence[0].Columns = append(world.Persistence[0].Columns,
			persistence.ColumnMapping{Attribute: "sales.customer.due", Column: "due", Storage: persistence.StorageDate, Nullability: persistence.Optional},
			persistence.ColumnMapping{Attribute: "sales.customer.color", Column: "color", Storage: persistence.StorageVarchar, Nullability: persistence.Optional})
		api, err := BuildOperationAPI(world, "app", "app.create.sales.customer")
		if err != nil {
			t.Fatal(err)
		}
		properties := schemaProperties(t, api, "app.create.sales.customerInput")
		due, color := properties["due"].(map[string]any), properties["color"].(map[string]any)
		if (due["format"] == "date") != required || (due["anyOf"] == nil) != required {
			t.Errorf("required=%v: the date is %v", required, due)
		}
		if values, _ := color["enum"].([]any); !slices.Contains(values, any("red")) || slices.Contains(values, any("")) == required {
			t.Errorf("required=%v: the choice is %v", required, color)
		}
	}
}
