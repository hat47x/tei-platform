package query

import (
	"sort"
	"strings"
)

// VirtualEntity is the read-only column surface one query scope exposes.
//
// It answers "what does this CTE or subquery look like to its consumer" without
// claiming that anything was materialized. SQL remains the authoring source of
// truth; a virtual entity is a reproducible observation of the analyzed scope,
// not a table, not a view, and not a second semantic Data.
//
// The three states of a column are deliberately separate:
//   - a column whose lineage resolved to a physical or upstream logical field
//   - a column that is declared by the scope but whose lineage did not resolve
//   - a column the analyzer could not describe at all (opaque scope)
//
// A clean virtual entity is not "the scope's meaning was accepted", not "the
// CTE was materialized", and not "these rows are the business identity".
type VirtualEntity struct {
	// ScopeID is the query scope this surface belongs to.
	ScopeID string `json:"scopeId"`
	// Kind is the scope kind (root, cte, subquery), copied from the scope.
	Kind string `json:"kind"`
	// Name is the CTE name or alias the scope declares, when it has one.
	Name string `json:"name,omitempty"`
	// ParentScopeID is the enclosing scope, if any.
	ParentScopeID string `json:"parentScopeId,omitempty"`

	// Columns are the scope's exposed columns, in declaration order, then by
	// name. They are sorted so two readings of the same revision agree.
	Columns []VirtualColumn `json:"columns"`
	// ColumnCount is the number of exposed columns, so a reader never counts
	// a truncated view.
	ColumnCount int `json:"columnCount"`

	// Stats counts the column states so a reader does not have to filter.
	Stats VirtualEntityStats `json:"stats"`

	// Materialized is always false. It is present so a reader that looks for
	// the field sees the explicit refusal instead of inferring one: the
	// analyzer's scope is not evidence that a CTE was written to a temporary
	// table, and TEI does not claim that.
	Materialized bool `json:"materialized"`

	// Order is what the analysis supports about row order. A query without a
	// declared sort is "not-guaranteed", never "insertion order".
	Order string `json:"order"`
	// Identity is what the analysis supports about row identity. A scope's
	// aggregate key, a CTE column named id, and a physical primary key are
	// different claims, so this stays "not-asserted" unless the analysis
	// carries an explicit key (it does not).
	Identity string `json:"identity"`

	// Coverage copies the analysis coverage the entity was derived under.
	Coverage AnalysisCoverage `json:"coverage"`
	// Unresolved names what this entity cannot answer, so a green column set
	// is not read as a complete explanation.
	Unresolved []string `json:"unresolved,omitempty"`

	// Source records the revisions this surface was derived from, so a reader
	// can compare them with the current ones (#2387 QX-05). A nil value means
	// the caller supplied none, which is "unchecked" and not "current".
	Source *Source `json:"source,omitempty"`
}

// VirtualColumn is one exposed column of a virtual entity.
type VirtualColumn struct {
	Name string `json:"name"`
	// Scope the column was observed in. A correlated reference names the outer
	// scope, so this is not always the entity's own ScopeID.
	ScopeID string `json:"scopeId,omitempty"`
	// Source is the qualifier the SQL wrote, when it wrote one.
	Source string `json:"source,omitempty"`
	// PhysicalSource is the resolved physical field, when resolution reached
	// the schema snapshot.
	PhysicalSource string `json:"physicalSource,omitempty"`
	// LogicalSource is the upstream scope's output field, when this column is
	// carried through a CTE or subquery.
	LogicalSource FieldID `json:"logicalSource,omitempty"`
	// Expression is the authored expression for an output column, if any.
	Expression string `json:"expression,omitempty"`
	// Resolution is resolveColumn's own vocabulary.
	Resolution string `json:"resolution"`
	// State is the column's three-way state: resolved, unresolved, or opaque.
	State string `json:"state"`
	// Correlated marks a reference to the enclosing scope.
	Correlated bool `json:"correlated,omitempty"`
}

// VirtualEntityStats counts column states.
type VirtualEntityStats struct {
	Resolved   int `json:"resolved"`
	Unresolved int `json:"unresolved"`
	Opaque     int `json:"opaque"`
}

const (
	// VirtualColumnResolved means the column's lineage reached a physical field
	// or an upstream logical field.
	VirtualColumnResolved = "resolved"
	// VirtualColumnUnresolved means the scope declares the column but its
	// lineage stopped at a name.
	VirtualColumnUnresolved = "unresolved"
	// VirtualColumnOpaque means the analysis could not describe the scope at
	// all, so no column is invented for it.
	VirtualColumnOpaque = "opaque"

	// VirtualOrderNotGuaranteed names a scope with no declared sort.
	VirtualOrderNotGuaranteed = "not-guaranteed"
	// VirtualOrderDeclared names a scope whose operations include a sort or a
	// limit over one, which is the only order the analysis supports.
	VirtualOrderDeclared = "declared-by-sort"
	// VirtualIdentityNotAsserted is the only identity value this reads. A
	// column named id, an aggregate GROUP BY key and a physical primary key are
	// three different claims and the analysis carries none of them as identity.
	VirtualIdentityNotAsserted = "not-asserted"
)

// VirtualEntities derives one read-only surface per query scope.
//
// The derivation uses only what the analysis already produced: scopes, output
// fields, column references and relational nodes. It invents no column, no
// key and no materialization. An empty result means the analysis had no scope
// to describe, which is different from "the scope has no columns".
func VirtualEntities(ir DerivedIR) []VirtualEntity {
	if len(ir.Scopes) == 0 {
		return nil
	}
	// Each scope's columns are the output fields it declares. A root scope
	// usually declares none (its columns are the selected references), so
	// references observed in that scope are used instead.
	outputsByScope := map[string][]OutputField{}
	for _, output := range ir.OutputFields {
		outputsByScope[output.ScopeID] = append(outputsByScope[output.ScopeID], output)
	}
	fieldsByScope := map[string][]FieldRef{}
	for _, field := range ir.Fields {
		fieldsByScope[field.ScopeID] = append(fieldsByScope[field.ScopeID], field)
	}
	opaqueScopes := map[string]bool{}
	for _, node := range ir.Relational.Nodes {
		if node.Kind == RelOpaque && node.ScopeID != "" {
			opaqueScopes[node.ScopeID] = true
		}
	}
	sortedScopes := map[string]bool{}
	for _, node := range ir.Relational.Nodes {
		if node.Kind == RelSort && node.ScopeID != "" {
			sortedScopes[node.ScopeID] = true
		}
	}

	entities := make([]VirtualEntity, 0, len(ir.Scopes))
	for _, scope := range ir.Scopes {
		entity := VirtualEntity{
			ScopeID:       scope.ID,
			Kind:          scope.Kind,
			Name:          scope.Name,
			ParentScopeID: scope.ParentID,
			Materialized:  false,
			Identity:      VirtualIdentityNotAsserted,
			Coverage:      ir.Coverage,
		}
		if opaqueScopes[scope.ID] {
			// An opaque operation means the analysis did not describe this
			// scope's columns. Inventing them, or reporting an empty surface as
			// "no columns", would both be false.
			entity.Columns = []VirtualColumn{}
			entity.ColumnCount = 0
			entity.Order = VirtualOrderNotGuaranteed
			entity.Unresolved = []string{"opaque-scope: the analysis did not describe this scope's columns"}
			entity.Stats.Opaque = 1
			entities = append(entities, entity)
			continue
		}
		entity.Columns = scopeColumns(outputsByScope[scope.ID], fieldsByScope[scope.ID])
		entity.ColumnCount = len(entity.Columns)
		for _, column := range entity.Columns {
			switch column.State {
			case VirtualColumnResolved:
				entity.Stats.Resolved++
			case VirtualColumnUnresolved:
				entity.Stats.Unresolved++
			default:
				entity.Stats.Opaque++
			}
		}
		if sortedScopes[scope.ID] {
			entity.Order = VirtualOrderDeclared
		} else {
			entity.Order = VirtualOrderNotGuaranteed
		}
		if scope.Kind == "cte" || scope.Kind == "subquery" {
			// A CTE/subquery surface is what its consumer may read. Whether the
			// provider materializes it is a physical execution question the
			// analysis does not answer.
			entity.Unresolved = append(entity.Unresolved, "materialization-not-observed")
		}
		entity.Unresolved = append(entity.Unresolved, "business-identity-not-asserted", "row-duplicates-not-excluded")
		entities = append(entities, entity)
	}
	sort.SliceStable(entities, func(i, j int) bool { return entities[i].ScopeID < entities[j].ScopeID })
	return entities
}

// scopeColumns builds one scope's exposed column set.
//
// A virtual entity is what the scope *returns to its consumer*, so its columns
// are the scope's output fields. References the scope read are deliberately not
// added: `qty` and `unit_price` are inputs to a line_amount CTE, not columns of
// it, and an entity that listed them would answer "what does this CTE look
// like" with "what did it touch". The inputs stay where they belong -- in the
// field list and the lineage -- so both questions keep their own answer.
//
// When a scope declares no output field (the root scope usually does not), the
// references observed in that scope are the only surface the analysis carries,
// and they are used. That fallback is recorded in Unresolved by the caller.
func scopeColumns(outputs []OutputField, fields []FieldRef) []VirtualColumn {
	byName := map[string]int{}
	columns := make([]VirtualColumn, 0, len(outputs))
	add := func(column VirtualColumn) {
		if index, exists := byName[column.Name]; exists {
			// Two outputs with one name are two positions of the same surface;
			// keep the first and merge what the second adds. Collapsing them
			// would hide a duplicate the analysis does not resolve.
			if columns[index].Resolution == "" || columns[index].Resolution == "name-only" {
				columns[index].Resolution = column.Resolution
				columns[index].State = column.State
			}
			if columns[index].PhysicalSource == "" {
				columns[index].PhysicalSource = column.PhysicalSource
			}
			if columns[index].LogicalSource == "" {
				columns[index].LogicalSource = column.LogicalSource
			}
			if columns[index].Source == "" {
				columns[index].Source = column.Source
			}
			return
		}
		byName[column.Name] = len(columns)
		columns = append(columns, column)
	}

	for _, output := range outputs {
		column := VirtualColumn{
			Name:       output.Name,
			ScopeID:    output.ScopeID,
			Expression: output.Expression,
			Resolution: "name-only",
			State:      VirtualColumnUnresolved,
		}
		if column.Name == "" {
			// An unnamed output is still a column of the surface; naming it by
			// its expression keeps it visible without inventing an identifier.
			column.Name = output.Expression
		}
		add(column)
	}
	if len(outputs) == 0 {
		for _, field := range fields {
			column := VirtualColumn{
				Name:           field.Name,
				ScopeID:        field.ScopeID,
				Source:         field.Source,
				PhysicalSource: field.PhysicalSource,
				LogicalSource:  field.LogicalSourceField,
				Resolution:     field.Resolution,
				Correlated:     field.Correlated,
				State:          VirtualColumnUnresolved,
			}
			if field.Resolution == "schema-resolved" || field.Resolution == "logical-resolved" {
				column.State = VirtualColumnResolved
			}
			add(column)
		}
	}
	sort.SliceStable(columns, func(i, j int) bool {
		if columns[i].Name != columns[j].Name {
			return columns[i].Name < columns[j].Name
		}
		return columns[i].ScopeID < columns[j].ScopeID
	})
	return columns
}

// State is the entity's own three-way state, derived from its columns. It is
// empty for an entity with no columns, because "no columns" is not "opaque".
func (e VirtualEntity) State() string {
	switch {
	case e.Stats.Opaque > 0:
		return VirtualColumnOpaque
	case e.ColumnCount == 0:
		return ""
	case e.Stats.Unresolved > 0:
		return VirtualColumnUnresolved
	default:
		return VirtualColumnResolved
	}
}

// Describe renders one line a reviewer can read without opening the JSON, so
// the "C2=400 came from here" question has a starting point. It states only
// what the analysis supports.
func (e VirtualEntity) Describe() string {
	var builder strings.Builder
	builder.WriteString(e.Kind)
	if e.Name != "" {
		builder.WriteString(" " + e.Name)
	}
	builder.WriteString(" (" + e.ScopeID + "): ")
	if e.ColumnCount == 0 {
		builder.WriteString("no columns observed")
	} else {
		names := make([]string, 0, len(e.Columns))
		for _, column := range e.Columns {
			names = append(names, column.Name)
		}
		builder.WriteString(strings.Join(names, ", "))
	}
	builder.WriteString("; order=" + e.Order + "; identity=" + e.Identity)
	if e.Materialized {
		builder.WriteString("; materialized")
	}
	return builder.String()
}
