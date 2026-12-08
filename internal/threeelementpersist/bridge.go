// Package threeelementpersist connects TEI's own persistence declarations to the
// three-element model's persistence mapping.
//
// TEI already has a language for saying where a semantic Data element's rows live:
//
//	persist sales_core.order {
//	    database sales_core
//	    semantic sales.order
//	    table public.xtea_orders
//	    column sales.order.order_id -> order_id storage int64 required
//	}
//
// The three-element model states the same facts as `table` and `column`. Rather than
// making developers write both, this package derives the three-element declarations FROM
// TEI's own persistence mapping. Nothing is invented: a Data element the mapping does not
// name stays unmapped, and a column is used only when the mapping names it.
package threeelementpersist

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/database/persistence"
	"tei/internal/threeelement"
)

// ApplyPersistenceDeclarations returns a copy of the model with the Table and Column
// declarations TEI's own persistence mapping states.
//
// The mapping's SemanticData identifies the Data element; ColumnMapping.Attribute
// identifies the attribute. A mapping that names a semantic data the model does not
// declare is returned in Unmatched so a caller sees the disagreement instead of a silent
// no-op.
func ApplyPersistenceDeclarations(model threeelement.ThreeElementModel,
	mappings []persistence.Mapping) Applied {

	// Build the declarations the mapping states, keyed by Data element identity and then
	// by attribute identity.
	tables := map[string]string{}
	columns := map[string]map[string]DeclaredColumn{}
	primaryKeys := map[string][]string{}
	uniqueConstraints := map[string][][]string{}
	for i := range mappings {
		mapping := mappings[i]
		dataID := strings.TrimSpace(string(mapping.SemanticData))
		table := strings.TrimSpace(mapping.Table)
		if dataID == "" || table == "" {
			continue
		}
		tables[dataID] = table
		byAttribute := map[string]DeclaredColumn{}
		for _, column := range mapping.Columns {
			attributeID := strings.TrimSpace(string(column.Attribute))
			columnName := strings.TrimSpace(column.Column)
			if attributeID == "" || columnName == "" {
				continue
			}
			byAttribute[attributeID] = DeclaredColumn{
				Column:   columnName,
				Nullable: column.Nullability != persistence.Required,
			}
		}
		columns[dataID] = byAttribute
		if len(mapping.UniqueConstraints) > 0 {
			byKey := make([][]string, 0, len(mapping.UniqueConstraints))
			for _, constraint := range mapping.UniqueConstraints {
				attributes := make([]string, 0, len(constraint.Attributes))
				for _, attribute := range constraint.Attributes {
					attributes = append(attributes, strings.TrimSpace(string(attribute)))
				}
				if len(attributes) > 0 {
					byKey = append(byKey, attributes)
				}
			}
			uniqueConstraints[dataID] = byKey
		}
		if len(mapping.PrimaryKey) > 0 {
			key := make([]string, 0, len(mapping.PrimaryKey))
			for _, attribute := range mapping.PrimaryKey {
				key = append(key, strings.TrimSpace(string(attribute)))
			}
			primaryKeys[dataID] = key
		}
	}

	out := model
	out.DataElements = make([]threeelement.DataElement, len(model.DataElements))
	matched := map[string]bool{}
	unmatched := []Unmatched{}
	keyDisagreements := []KeyDisagreement{}

	for i := range model.DataElements {
		element := model.DataElements[i]
		table, ok := tables[element.ID]
		if !ok {
			// The mapping does not name this element, so it stays unmapped. Deriving a
			// table from the identity is exactly what this package must not do.
			out.DataElements[i] = element
			continue
		}
		matched[element.ID] = true
		element.Table = table

		// Copy the attributes so a caller's model is not mutated.
		attributes := make([]threeelement.DataAttribute, len(element.Attributes))
		copy(attributes, element.Attributes)
		byAttribute := columns[element.ID]
		for j := range attributes {
			declared, ok := byAttribute[attributes[j].ID]
			if !ok {
				// No column declared for this attribute: leave it empty, which the reader
				// then takes as the attribute's identity and says so in its answer.
				continue
			}
			attributes[j].Column = declared.Column
			// The persistence declaration's nullability is the model's. A column that is
			// not `required` becomes nullable; one that is stays non-nullable, so the row
			// check can report a null there.
			attributes[j].Nullable = declared.Nullable
		}
		// The declared primary key becomes the model's composite key, so the key
		// obligations come from TEI's declaration rather than from a developer restating
		// them. A key the model already states is NOT overwritten: two statements of the
		// key that disagree are reported, and neither is preferred.
		if declaredKey, ok := primaryKeys[element.ID]; ok && len(declaredKey) > 0 {
			stated := strings.TrimSpace(strings.Join(element.CompositeKey, "\x00"))
			if stated == "" {
				element.CompositeKey = declaredKey
				for j := range attributes {
					for _, keyAttribute := range declaredKey {
						if attributes[j].ID == keyAttribute {
							attributes[j].Key = true
						}
					}
				}
				element.Attributes = attributes
			} else if stated != strings.TrimSpace(strings.Join(declaredKey, "\x00")) {
				keyDisagreements = append(keyDisagreements, KeyDisagreement{
					DataID:    element.ID,
					ModelSays: append([]string(nil), element.CompositeKey...),
					TEISays:   declaredKey,
				})
			}
		}

		// The declared unique constraints become the model's, so the row check judges the
		// uniqueness the declaration states rather than only the key.
		if declared, ok := uniqueConstraints[element.ID]; ok && len(declared) > 0 {
			constraints := make([]threeelement.UniqueConstraint, 0, len(declared))
			for _, attributes := range declared {
				constraints = append(constraints, threeelement.UniqueConstraint{
					Attributes: attributes,
				})
			}
			element.UniqueConstraints = constraints
		}

		element.Attributes = attributes
		out.DataElements[i] = element
	}

	// A mapping that names a semantic data the model does not declare is a disagreement
	// between TEI's declaration and this model, so it is reported rather than dropped.
	for dataID := range tables {
		if !matched[dataID] {
			unmatched = append(unmatched, Unmatched{
				DataID: dataID,
				Table:  tables[dataID],
				Reason: "the model declares no Data element with this identity",
			})
		}
	}
	sort.Slice(unmatched, func(i, j int) bool {
		return unmatched[i].DataID < unmatched[j].DataID
	})
	sort.Slice(keyDisagreements, func(i, j int) bool {
		return keyDisagreements[i].DataID < keyDisagreements[j].DataID
	})

	return Applied{Model: out, Unmatched: unmatched, KeyDisagreements: keyDisagreements}
}

// Unmatched is a persistence mapping that names a Data element the model does not
// declare.
type Unmatched struct {
	DataID string `json:"dataId"`
	Table  string `json:"table"`
	Reason string `json:"reason"`
}

// DescribeUnmatched renders one disagreement as a line a caller can print.
func DescribeUnmatched(u Unmatched) string {
	return fmt.Sprintf("%s (table %s): %s", u.DataID, u.Table, u.Reason)
}

// DeclaredColumn is one column as TEI's persistence declaration states it.
type DeclaredColumn struct {
	Column   string
	Nullable bool
}

// Applied is the result of applying TEI's persistence declarations to a model.
type Applied struct {
	// Model is the model with the declared tables, columns and nullability.
	Model threeelement.ThreeElementModel
	// Unmatched names the declarations that identify a Data element the model does not
	// declare.
	Unmatched []Unmatched
	// KeyDisagreements names the elements whose key the model states differently from the
	// declaration. Neither side is preferred.
	KeyDisagreements []KeyDisagreement
}

// KeyDisagreement is a key the model states differently from TEI's declaration.
type KeyDisagreement struct {
	DataID    string   `json:"dataId"`
	ModelSays []string `json:"modelSays"`
	TEISays   []string `json:"teiSays"`
}

// DescribeKeyDisagreement renders one disagreement as a line a caller can print.
func DescribeKeyDisagreement(d KeyDisagreement) string {
	return fmt.Sprintf("%s: the model says %v, the declaration says %v",
		d.DataID, d.ModelSays, d.TEISays)
}
