package persistence

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/database/physical"
)

// RealizeDesired projects provider-neutral Persistence Mapping intent into a
// provider-specific Desired Physical Schema using an offline provider policy.
// The mapping remains canonical and the resulting snapshot is deterministic.
//
// When the policy implements ConstraintNamingPolicy, unnamed unique
// constraints and foreign keys receive the policy's deterministic name. If
// generated names collide, RealizeDesired returns a *ConstraintNamingError;
// callers that can report tables one by one use RealizeDesiredWithUnresolved.
func RealizeDesired(mappings []Mapping, databaseID string, policy PhysicalRealizationPolicy) (physical.SchemaSnapshot, error) {
	snapshot, unresolved, err := RealizeDesiredWithUnresolved(mappings, databaseID, policy)
	if err != nil {
		return physical.SchemaSnapshot{}, err
	}
	if len(unresolved) > 0 {
		return physical.SchemaSnapshot{}, &ConstraintNamingError{Unresolved: unresolved}
	}
	return snapshot, nil
}

// RealizeDesiredWithUnresolved is RealizeDesired that keeps going when
// generated constraint names collide. The colliding tables are listed in the
// second result; in the snapshot their generated names are left empty, so a
// renderer that requires names refuses them instead of guessing.
func RealizeDesiredWithUnresolved(mappings []Mapping, databaseID string, policy PhysicalRealizationPolicy) (physical.SchemaSnapshot, []UnresolvedTable, error) {
	snapshot, err := realizeDesiredTables(mappings, databaseID, policy)
	if err != nil {
		return physical.SchemaSnapshot{}, nil, err
	}
	unresolved := assignConstraintNames(snapshot.Tables, policy)
	return snapshot.Normalize(), unresolved, nil
}

// modelPhysicalType asks the policy for the physical type of one column,
// using the declared width when there is one and the plain storage type
// otherwise. The physical type stays derived from the declaration; this
// function adds no second table of types.
func modelPhysicalType(policy PhysicalRealizationPolicy, column ColumnMapping) (string, error) {
	if precision, scale, ok := column.DecimalWidth(); ok {
		return policy.DecimalType(precision, scale)
	}
	if maxLength, ok := column.VarcharWidth(); ok {
		return policy.VarcharType(maxLength)
	}
	return policy.PhysicalType(column.Storage)
}

// ColumnPhysicalType is the one rule that turns a column declaration into a
// physical type: the declared width decides the spelling where the provider
// carries one, and the storage type goes through the policy otherwise.
//
// A snapshot builder or DDL renderer that needs a type asks here instead of
// keeping a second table of types, and a storage word the policy does not know
// is an error rather than a type a database cannot create. The neutral storage
// word itself (int64, varchar, decimal) is not a physical type: it names a
// family of types, one per provider.
func ColumnPhysicalType(policy PhysicalRealizationPolicy, column ColumnMapping) (string, error) {
	return modelPhysicalType(policy, column)
}

func realizeDesiredTables(mappings []Mapping, databaseID string, policy PhysicalRealizationPolicy) (physical.SchemaSnapshot, error) {
	if policy == nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("physical realization policy is nil")
	}
	out := physical.SchemaSnapshot{Database: mustDatabaseID(databaseID)}
	mappingByID := make(map[core.CanonicalID]Mapping, len(mappings))
	for _, m := range mappings {
		mappingByID[m.ID] = m
	}

	// The namespace is resolved once for the whole database, because a provider
	// that holds one namespace resolves every table of that database into it.
	// Resolving per table would let two tables of the same mapping set land in
	// two different namespaces of a provider that has only one.
	var databaseMappings []Mapping
	for _, m := range mappings {
		if string(m.Database) == databaseID {
			databaseMappings = append(databaseMappings, m)
		}
	}
	resolver, err := namespaceResolver(policy, databaseMappings)
	if err != nil {
		return physical.SchemaSnapshot{}, err
	}

	for _, m := range databaseMappings {
		declaredSchema, table := splitQualified(m.Table)
		schema, err := resolver(declaredSchema)
		if err != nil {
			return physical.SchemaSnapshot{}, fmt.Errorf("mapping %s table %s: %w", m.ID, m.Table, err)
		}
		t := physical.Table{Schema: schema, Name: table, Kind: physical.TableKindTable}
		columnByAttribute := columnNamesByAttribute(m)
		constraintColumnByAttribute := ConstraintColumnsByAttribute(m)
		for i, c := range m.Columns {
			if err := c.ValidateDecimalWidth(); err != nil {
				return physical.SchemaSnapshot{}, fmt.Errorf("mapping %s column %s: %w", m.ID, c.Column, err)
			}
			pt, err := modelPhysicalType(policy, c)
			if err != nil {
				return physical.SchemaSnapshot{}, fmt.Errorf("mapping %s attribute %s: %w", m.ID, c.Attribute, err)
			}
			t.Columns = append(t.Columns, physical.Column{Name: c.Column, PhysicalType: pt, Nullable: c.Nullability == Optional, Ordinal: i + 1})
		}
		relationColumns, err := realizeRelationStorageColumns(m, len(t.Columns), policy)
		if err != nil {
			return physical.SchemaSnapshot{}, fmt.Errorf("mapping %s relation storage: %w", m.ID, err)
		}
		t.Columns = append(t.Columns, relationColumns...)
		for _, attr := range m.PrimaryKey {
			name, ok := columnByAttribute[attr]
			if !ok {
				return physical.SchemaSnapshot{}, fmt.Errorf("mapping %s primary key attribute %s has no column mapping", m.ID, attr)
			}
			t.PrimaryKey = append(t.PrimaryKey, name)
		}
		for _, constraint := range m.UniqueConstraints {
			uc, err := realizeUniqueConstraint(m, constraint, constraintColumnByAttribute)
			if err != nil {
				return physical.SchemaSnapshot{}, err
			}
			t.UniqueConstraints = append(t.UniqueConstraints, uc)
		}
		seenIndexNames := make(map[string]struct{}, len(m.Indexes))
		for _, idx := range m.Indexes {
			name := strings.TrimSpace(idx.Name)
			if _, exists := seenIndexNames[name]; exists {
				return physical.SchemaSnapshot{}, fmt.Errorf("mapping %s declares duplicate index name %q", m.ID, idx.Name)
			}
			seenIndexNames[name] = struct{}{}
			pi, err := realizeIndex(m, idx, constraintColumnByAttribute, policy)
			if err != nil {
				return physical.SchemaSnapshot{}, err
			}
			t.Indexes = append(t.Indexes, pi)
		}
		for _, fk := range m.ForeignKeys {
			pfk, err := realizeForeignKey(m, fk, mappingByID, columnByAttribute, resolver)
			if err != nil {
				return physical.SchemaSnapshot{}, err
			}
			t.ForeignKeys = append(t.ForeignKeys, pfk)
		}
		out.Tables = append(out.Tables, t)
	}
	return out.Normalize(), nil
}

func realizeUniqueConstraint(source Mapping, constraint UniqueConstraintMapping, columns map[core.CanonicalID]string) (physical.UniqueConstraint, error) {
	if len(constraint.Attributes) == 0 {
		return physical.UniqueConstraint{}, fmt.Errorf("mapping %s unique constraint %s has no attributes", source.ID, constraint.Name)
	}
	out := physical.UniqueConstraint{Name: constraint.Name}
	for _, attr := range constraint.Attributes {
		name, ok := columns[attr]
		if !ok {
			return physical.UniqueConstraint{}, fmt.Errorf("mapping %s unique constraint %s attribute %s has no column mapping", source.ID, constraint.Name, attr)
		}
		out.Columns = append(out.Columns, name)
	}
	return out, nil
}

func realizeIndex(source Mapping, idx IndexMapping, columns map[core.CanonicalID]string, policy PhysicalRealizationPolicy) (physical.Index, error) {
	if strings.TrimSpace(idx.Name) == "" {
		return physical.Index{}, fmt.Errorf("mapping %s index name is empty", source.ID)
	}
	if len(idx.Attributes) > 0 && len(idx.Keys) > 0 {
		return physical.Index{}, fmt.Errorf("mapping %s index %s mixes simple attributes and advanced keys", source.ID, idx.Name)
	}
	if len(idx.Attributes) == 0 && len(idx.Keys) == 0 {
		return physical.Index{}, fmt.Errorf("mapping %s index %s has no keys", source.ID, idx.Name)
	}
	if !idx.UniqueNullTreatment.Valid() {
		return physical.Index{}, fmt.Errorf("mapping %s index %s has unknown unique NULL treatment %q", source.ID, idx.Name, idx.UniqueNullTreatment)
	}
	if !idx.Unique && idx.UniqueNullTreatment != "" {
		return physical.Index{}, fmt.Errorf("mapping %s non-unique index %s cannot declare NULL treatment", source.ID, idx.Name)
	}

	defaults := policy.IndexDefaults()
	method := strings.TrimSpace(idx.Method)
	if method == "" {
		method = defaults.Method
	}
	out := physical.Index{Name: idx.Name, Unique: idx.Unique, Method: method}
	if idx.Unique {
		out.UniqueNullTreatment = defaults.UniqueNullTreatment
		if idx.UniqueNullTreatment != "" {
			out.UniqueNullTreatment = physical.UniqueNullTreatment(idx.UniqueNullTreatment)
		}
	}

	if len(idx.Attributes) > 0 {
		for _, attr := range idx.Attributes {
			name, ok := columns[attr]
			if !ok {
				return physical.Index{}, fmt.Errorf("mapping %s index %s attribute %s has no column mapping", source.ID, idx.Name, attr)
			}
			out.Keys = append(out.Keys, physical.ColumnIndexKey(name))
		}
	} else {
		for position, key := range idx.Keys {
			physicalKey, err := realizeIndexKey(source, idx.Name, position, key, columns, policy, method)
			if err != nil {
				return physical.Index{}, err
			}
			out.Keys = append(out.Keys, physicalKey)
		}
	}

	for _, attr := range idx.IncludedAttributes {
		name, ok := columns[attr]
		if !ok {
			return physical.Index{}, fmt.Errorf("mapping %s index %s INCLUDE attribute %s has no column mapping", source.ID, idx.Name, attr)
		}
		out.IncludedColumns = append(out.IncludedColumns, name)
	}
	if idx.Predicate != nil {
		expression, err := realizeProviderExpression(source, idx.Name, "predicate", *idx.Predicate, policy)
		if err != nil {
			return physical.Index{}, err
		}
		out.Predicate = expression
	}
	return out, nil
}

func realizeIndexKey(source Mapping, indexName string, position int, key IndexKeyMapping, columns map[core.CanonicalID]string, policy PhysicalRealizationPolicy, method string) (physical.IndexKey, error) {
	hasAttribute := key.Attribute != ""
	hasExpression := key.Expression != nil
	if hasAttribute == hasExpression {
		return physical.IndexKey{}, fmt.Errorf("mapping %s index %s key %d must declare exactly one attribute or expression", source.ID, indexName, position+1)
	}
	if !key.Order.Valid() {
		return physical.IndexKey{}, fmt.Errorf("mapping %s index %s key %d has unknown order %q", source.ID, indexName, position+1, key.Order)
	}
	if !key.NullsOrder.Valid() {
		return physical.IndexKey{}, fmt.Errorf("mapping %s index %s key %d has unknown NULL ordering %q", source.ID, indexName, position+1, key.NullsOrder)
	}

	order := physical.IndexOrderDefault
	if key.Order != "" {
		order = physical.IndexOrder(key.Order)
	}
	nullsOrder := physical.IndexNullsOrderDefault
	if key.NullsOrder != "" {
		nullsOrder = physical.IndexNullsOrder(key.NullsOrder)
	}
	out := physical.IndexKey{
		Collation:     strings.TrimSpace(key.Collation),
		OperatorClass: strings.TrimSpace(key.OperatorClass),
		Order:         order,
		NullsOrder:    nullsOrder,
	}
	if hasAttribute {
		column, ok := columns[key.Attribute]
		if !ok {
			return physical.IndexKey{}, fmt.Errorf("mapping %s index %s key %d attribute %s has no column mapping", source.ID, indexName, position+1, key.Attribute)
		}
		out.Column = column
		return policy.NormalizeIndexKey(out, method), nil
	}

	expression, err := realizeProviderExpression(source, indexName, fmt.Sprintf("key %d expression", position+1), *key.Expression, policy)
	if err != nil {
		return physical.IndexKey{}, err
	}
	out.Expression = expression
	return policy.NormalizeIndexKey(out, method), nil
}

func realizeProviderExpression(source Mapping, indexName, field string, expression ProviderExpressionMapping, policy PhysicalRealizationPolicy) (*physical.ProviderExpression, error) {
	if !expression.Provider.Known() {
		return nil, fmt.Errorf("mapping %s index %s %s uses unknown provider %q", source.ID, indexName, field, expression.Provider)
	}
	provider := policy.Provider()
	if expression.Provider != provider {
		return nil, fmt.Errorf("mapping %s index %s %s provider %q does not match desired provider %q", source.ID, indexName, field, expression.Provider, provider)
	}
	dialect := strings.TrimSpace(expression.Dialect)
	if dialect == "" {
		return nil, fmt.Errorf("mapping %s index %s %s dialect is empty", source.ID, indexName, field)
	}
	text := strings.TrimSpace(expression.Source)
	if text == "" {
		return nil, fmt.Errorf("mapping %s index %s %s source is empty", source.ID, indexName, field)
	}
	return &physical.ProviderExpression{
		Provider:       string(expression.Provider),
		Dialect:        dialect,
		Representation: physical.ProviderExpressionAuthored,
		Source:         text,
	}, nil
}

func realizeForeignKey(source Mapping, fk ForeignKeyMapping, mappings map[core.CanonicalID]Mapping, sourceColumns map[core.CanonicalID]string, resolver namespaceResolverFunc) (physical.ForeignKey, error) {
	if len(fk.Attributes) == 0 {
		return physical.ForeignKey{}, fmt.Errorf("mapping %s foreign key %s has no source attributes", source.ID, fk.Name)
	}
	if len(fk.Attributes) != len(fk.ReferencedAttributes) {
		return physical.ForeignKey{}, fmt.Errorf("mapping %s foreign key %s source/target attribute count mismatch: %d != %d", source.ID, fk.Name, len(fk.Attributes), len(fk.ReferencedAttributes))
	}
	target, ok := mappings[fk.ReferencedMapping]
	if !ok {
		return physical.ForeignKey{}, fmt.Errorf("mapping %s foreign key %s references unknown mapping %s", source.ID, fk.Name, fk.ReferencedMapping)
	}
	if target.Database != source.Database {
		return physical.ForeignKey{}, fmt.Errorf("mapping %s foreign key %s crosses database boundary from %s to %s", source.ID, fk.Name, source.Database, target.Database)
	}
	targetColumns := columnNamesByAttribute(target)
	refDeclaredSchema, refTable := splitQualified(target.Table)
	refSchema, err := resolver(refDeclaredSchema)
	if err != nil {
		return physical.ForeignKey{}, fmt.Errorf("mapping %s foreign key %s references %s: %w", source.ID, fk.Name, target.Table, err)
	}
	out := physical.ForeignKey{Name: fk.Name, ReferencedSchema: refSchema, ReferencedTable: refTable, OnDelete: fk.OnDelete}
	for i, attr := range fk.Attributes {
		name, ok := sourceColumns[attr]
		if !ok {
			return physical.ForeignKey{}, fmt.Errorf("mapping %s foreign key %s source attribute %s has no column mapping", source.ID, fk.Name, attr)
		}
		refAttr := fk.ReferencedAttributes[i]
		refName, ok := targetColumns[refAttr]
		if !ok {
			return physical.ForeignKey{}, fmt.Errorf("mapping %s foreign key %s target attribute %s has no column mapping in %s", source.ID, fk.Name, refAttr, target.ID)
		}
		out.Columns = append(out.Columns, name)
		out.ReferencedColumns = append(out.ReferencedColumns, refName)
	}
	return out, nil
}

func columnNamesByAttribute(m Mapping) map[core.CanonicalID]string {
	out := make(map[core.CanonicalID]string, len(m.Columns))
	for _, c := range m.Columns {
		out[c.Attribute] = c.Column
	}
	return out
}

// ConstraintColumnsByAttribute resolves the attributes a unique constraint or an
// index may name. It holds every mapped column and, in addition, each Relation
// Storage component whose source attribute names exactly one physical column of
// this table. The second part lets a constraint be scoped to the parent of a
// relation: `(warehouse_id, sku)` names the parent key that Relation Storage
// owns, not a column of the target Data.
//
// A source attribute that is also a mapped column, or that two components store
// in different columns, is left out: choosing one would be a guess, so the
// constraint stays unresolved and realization reports it.
func ConstraintColumnsByAttribute(m Mapping) map[core.CanonicalID]string {
	out := columnNamesByAttribute(m)
	componentColumns := map[core.CanonicalID]map[string]bool{}
	for _, storage := range m.RelationStorage {
		for _, component := range storage.Components {
			if componentColumns[component.SourceAttribute] == nil {
				componentColumns[component.SourceAttribute] = map[string]bool{}
			}
			componentColumns[component.SourceAttribute][component.Column] = true
		}
	}
	for attribute, columns := range componentColumns {
		if _, mapped := out[attribute]; mapped || len(columns) != 1 {
			continue
		}
		for column := range columns {
			out[attribute] = column
		}
	}
	return out
}

func mustDatabaseID(s string) core.CanonicalID { return core.MustCanonicalID(s) }

// namespaceResolverFunc resolves the namespace a mapping declared into the
// namespace this provider stores it in.
type namespaceResolverFunc func(declared string) (string, error)

// namespaceResolver builds the resolver for one database.
//
// A provider that implements NamespaceResolutionPolicy resolves the namespace
// itself, and every table of the database lands in the one namespace it names.
// A provider that does not keeps each declared namespace verbatim, which is what
// PostgreSQL and Oracle do: their mappings are schema-qualified and their
// catalogs report the same schema.
func namespaceResolver(policy PhysicalRealizationPolicy, databaseMappings []Mapping) (namespaceResolverFunc, error) {
	resolving, ok := policy.(NamespaceResolutionPolicy)
	if !ok {
		return func(declared string) (string, error) { return declared, nil }, nil
	}
	declared := declaredNamespaces(databaseMappings)
	resolved, err := resolving.ResolveNamespace(declared)
	if err != nil {
		return nil, err
	}
	return func(string) (string, error) { return resolved, nil }, nil
}

// declaredNamespaces lists the distinct namespaces the database's mappings
// named, in the order they were first seen.
//
// A mapping that named no namespace is left out: an unqualified table name says
// "the provider's default namespace", so it does not ask for a namespace of its
// own and must not be counted as one that conflicts with a declared name.
func declaredNamespaces(databaseMappings []Mapping) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range databaseMappings {
		declared, _ := splitQualified(m.Table)
		if declared == "" || seen[declared] {
			continue
		}
		seen[declared] = true
		out = append(out, declared)
	}
	return out
}

func splitQualified(name string) (string, string) {
	parts := strings.Split(name, ".")
	if len(parts) == 1 {
		return "", parts[0]
	}
	return strings.Join(parts[:len(parts)-1], "."), parts[len(parts)-1]
}
