package persistence

import (
	"fmt"
	"tei/internal/core"
	"tei/internal/environment"
)

type StorageType string

const (
	StorageInt64      StorageType = "int64"
	StorageVarchar    StorageType = "varchar"
	StorageText       StorageType = "text"
	StorageDateTimeTZ StorageType = "datetime-tz"
	// StorageDate is a calendar day without a time of day: a day the record holds,
	// not a moment. Its physical type is the database's own date type, so the
	// reader takes a day from a day column instead of parsing text (decision
	// section 7).
	StorageDate    StorageType = "date"
	StorageDecimal StorageType = "decimal"
	StorageJSON    StorageType = "json"
	// StorageBoolean is a truth: a value the record holds as yes or no, not as
	// text that spells it. Its physical type is the database's own boolean type,
	// so a rule about truth reads a boolean column instead of parsing `true` /
	// `false` out of a string (decision section 8.4). Without it, a truth could
	// only be stored by spelling it, which left `std.boolean` unable to reach a
	// native boolean column at all.
	StorageBoolean StorageType = "boolean"
)

// StorageTypes lists every accepted storage type in report order. Valid and the
// validation diagnostics read this list, so what is accepted and what a message
// names cannot drift (#2094 round 54).
var StorageTypes = []StorageType{
	StorageInt64, StorageVarchar, StorageText, StorageDateTimeTZ, StorageDate, StorageDecimal, StorageJSON,
	StorageBoolean,
}

func (s StorageType) Valid() bool {
	for _, valid := range StorageTypes {
		if s == valid {
			return true
		}
	}
	return false
}

type Nullability string

const (
	Required Nullability = "required"
	Optional Nullability = "optional"
)

// Nullabilities lists every accepted nullability in report order.
var Nullabilities = []Nullability{Required, Optional}

func (n Nullability) Valid() bool {
	for _, valid := range Nullabilities {
		if n == valid {
			return true
		}
	}
	return false
}

// Mapping is a database-owned persistence realization of one semantic data
// element. It is intentionally separate from the semantic model so the same
// domain meaning can be realized by different databases and physical layouts.
type Mapping struct {
	ID              core.CanonicalID         `json:"id"`
	Database        core.CanonicalID         `json:"database"`
	SemanticData    core.CanonicalID         `json:"semanticData"`
	Table           string                   `json:"table"`
	Columns         []ColumnMapping          `json:"columns"`
	RelationStorage []RelationStorageMapping `json:"relationStorage,omitempty"`
	PrimaryKey      []core.CanonicalID       `json:"primaryKey,omitempty"`
	// VersionAttribute names the one mapped column this Data uses as its
	// business version (the UPDCOUNTER-equivalent). An empty value means the
	// Data uses no version column, so an update must state its compare field
	// through expected state instead. A declared version is owned by the Save
	// Store: it compares the old value and writes the next value in the same
	// statement, and a caller cannot replace it as a normal change field.
	VersionAttribute  core.CanonicalID          `json:"versionAttribute,omitempty"`
	UniqueConstraints []UniqueConstraintMapping `json:"uniqueConstraints,omitempty"`
	Indexes           []IndexMapping            `json:"indexes,omitempty"`
	ForeignKeys       []ForeignKeyMapping       `json:"foreignKeys,omitempty"`
}

// UniqueAttributeSet is one attribute combination a mapping declares unique.
// Kind is "primary-key", "unique-constraint" or "unique-index".
type UniqueAttributeSet struct {
	Kind       string
	Attributes []core.CanonicalID
}

// UniqueAttributeSets returns the declared unique attribute sets, the primary
// key first, then unique constraints, then unique indexes. A partial index does
// not cover every row, and an index with an expression key is not uniqueness of
// its attribute keys alone, so neither is returned. Empty sets are omitted.
func UniqueAttributeSets(m Mapping) []UniqueAttributeSet {
	var out []UniqueAttributeSet
	add := func(kind string, attributes []core.CanonicalID) {
		if len(attributes) > 0 {
			out = append(out, UniqueAttributeSet{Kind: kind, Attributes: attributes})
		}
	}
	add("primary-key", m.PrimaryKey)
	for _, constraint := range m.UniqueConstraints {
		add("unique-constraint", constraint.Attributes)
	}
	for _, index := range m.Indexes {
		if !index.Unique || index.Predicate != nil {
			continue
		}
		if len(index.Keys) == 0 {
			add("unique-index", index.Attributes)
			continue
		}
		if len(index.Attributes) != 0 {
			// Invalid mixed key representations are diagnosed separately.
			continue
		}
		keys := make([]core.CanonicalID, 0, len(index.Keys))
		for _, key := range index.Keys {
			if key.Attribute == "" || key.Expression != nil {
				break
			}
			keys = append(keys, key.Attribute)
		}
		if len(keys) == len(index.Keys) {
			add("unique-index", keys)
		}
	}
	return out
}

type ColumnMapping struct {
	Attribute   core.CanonicalID `json:"attribute"`
	Column      string           `json:"column"`
	Storage     StorageType      `json:"storage"`
	Nullability Nullability      `json:"nullability"`
	// Precision and Scale carry the declared decimal width, for `decimal(12,3)`.
	// They stay nil for every other storage type and for a bare `decimal`, so
	// the JSON of an existing Source does not change.
	Precision *int `json:"precision,omitempty"`
	Scale     *int `json:"scale,omitempty"`
	// MaxLength carries the declared varchar width, for `varchar(20)`. It stays
	// nil for every other storage type and for a bare `varchar`, so the JSON of
	// an existing Source does not change.
	MaxLength *int `json:"maxLength,omitempty"`
}

// VarcharWidth reports the declared maximum length for a varchar column. A bare
// `varchar` has no declared width, so ok is false.
func (c ColumnMapping) VarcharWidth() (maxLength int, ok bool) {
	if c.Storage != StorageVarchar || c.MaxLength == nil {
		return 0, false
	}
	return *c.MaxLength, true
}

// MaxVarcharLength is the widest varchar width this mapping accepts. It is the
// smallest of the limits the supported providers carry (PostgreSQL allows
// 10485760, Oracle 4000), so a declaration is refused rather than silently
// narrowed when a provider could not hold it.
const MaxVarcharLength = 4000

// ValidateVarcharWidth refuses a width that is not a positive whole number or
// that no supported provider can carry.
func (c ColumnMapping) ValidateVarcharWidth() error {
	if c.MaxLength == nil {
		return nil
	}
	if c.Storage != StorageVarchar {
		return fmt.Errorf("storage %q cannot carry a varchar length", c.Storage)
	}
	if *c.MaxLength < 1 || *c.MaxLength > MaxVarcharLength {
		return fmt.Errorf("varchar length %d is outside 1..%d", *c.MaxLength, MaxVarcharLength)
	}
	return nil
}

// DecimalWidth reports the declared precision and scale for a decimal column.
// A bare `decimal` has no declared width, so ok is false.
func (c ColumnMapping) DecimalWidth() (precision, scale int, ok bool) {
	if c.Storage != StorageDecimal || c.Precision == nil || c.Scale == nil {
		return 0, 0, false
	}
	return *c.Precision, *c.Scale, true
}

// MaxDecimalPrecision is the widest decimal this mapping accepts. PostgreSQL
// allows up to 1000, Oracle up to 38; 38 is the value both can represent, so a
// broader declaration is refused instead of being silently narrowed.
const MaxDecimalPrecision = 38

// ValidateDecimalWidth refuses a width that cannot be realized by every
// supported provider, and refuses a width declared on a non-decimal type.
func (c ColumnMapping) ValidateDecimalWidth() error {
	if c.Precision == nil && c.Scale == nil {
		return nil
	}
	if c.Storage != StorageDecimal {
		return fmt.Errorf("storage %q cannot carry decimal precision", c.Storage)
	}
	if c.Precision == nil || c.Scale == nil {
		return fmt.Errorf("decimal precision and scale must be declared together")
	}
	if *c.Precision < 1 || *c.Precision > MaxDecimalPrecision {
		return fmt.Errorf("decimal precision %d is outside 1..%d", *c.Precision, MaxDecimalPrecision)
	}
	if *c.Scale < 0 || *c.Scale > *c.Precision {
		return fmt.Errorf("decimal scale %d is outside 0..%d", *c.Scale, *c.Precision)
	}
	return nil
}

// RelationStorageMappingは、target Semantic Dataへ新しい属性を追加せず、
// Semantic Relationをmanaged-here Databaseのtableへ保存するための補助列群を表す。
// physical column名やForeign KeyをSemantic Relationのidentityとして扱わない。
type RelationStorageMapping struct {
	Relation   core.CanonicalID                  `json:"relation"`
	Components []RelationStorageComponentMapping `json:"components"`
}

// RelationStorageComponentMappingは、Relation source Data上のSemantic attributeを、
// target Mappingのtable内にあるDatabase-ownedな物理support columnへ対応付ける。
// SourceAttributeはtarget Semantic Dataの属性ではないため、通常のColumnMappingとは分離する。
type RelationStorageComponentMapping struct {
	SourceAttribute core.CanonicalID `json:"sourceAttribute"`
	Column          string           `json:"column"`
	Storage         StorageType      `json:"storage"`
	Nullability     Nullability      `json:"nullability"`
}

// UniqueConstraintMapping records a relational uniqueness constraint as a
// database-owned persistence decision. It is intentionally separate from
// IndexMapping so constraint intent is not collapsed into an access path.
type UniqueConstraintMapping struct {
	Name       string             `json:"name,omitempty"`
	Attributes []core.CanonicalID `json:"attributes"`
}

type IndexOrder string

const (
	IndexOrderDefault IndexOrder = "default"
	IndexOrderAsc     IndexOrder = "asc"
	IndexOrderDesc    IndexOrder = "desc"
)

func (o IndexOrder) Valid() bool {
	return o == "" || o == IndexOrderDefault || o == IndexOrderAsc || o == IndexOrderDesc
}

type IndexNullsOrder string

const (
	IndexNullsOrderDefault IndexNullsOrder = "default"
	IndexNullsOrderFirst   IndexNullsOrder = "first"
	IndexNullsOrderLast    IndexNullsOrder = "last"
)

func (o IndexNullsOrder) Valid() bool {
	return o == "" || o == IndexNullsOrderDefault || o == IndexNullsOrderFirst || o == IndexNullsOrderLast
}

type UniqueNullTreatment string

const (
	UniqueNullTreatmentDistinct    UniqueNullTreatment = "distinct"
	UniqueNullTreatmentNotDistinct UniqueNullTreatment = "not-distinct"
)

func (t UniqueNullTreatment) Valid() bool {
	return t == "" || t == UniqueNullTreatmentDistinct || t == UniqueNullTreatmentNotDistinct
}

// ProviderExpressionMapping is database-owned provider-native authoring. Source
// remains opaque to the persistence parser; Provider and Dialect preserve the
// provenance required to avoid comparing equal text across unrelated DBMSs.
type ProviderExpressionMapping struct {
	Provider environment.DatabaseProvider `json:"provider"`
	Dialect  string                       `json:"dialect"`
	Source   string                       `json:"source"`
}

// IndexKeyMapping is one ordered Advanced Index search key. Attribute and
// Expression are mutually exclusive. Attribute keys are resolved through this
// Mapping's ColumnMapping; expression keys remain provider-native.
type IndexKeyMapping struct {
	Attribute     core.CanonicalID           `json:"attribute,omitempty"`
	Expression    *ProviderExpressionMapping `json:"expression,omitempty"`
	Collation     string                     `json:"collation,omitempty"`
	OperatorClass string                     `json:"operatorClass,omitempty"`
	Order         IndexOrder                 `json:"order,omitempty"`
	NullsOrder    IndexNullsOrder            `json:"nullsOrder,omitempty"`
}

// IndexMapping retains Attributes for the existing simple authoring syntax and
// adds structured fields for Advanced Index authoring. Simple and advanced key
// representations must not be populated at the same time.
type IndexMapping struct {
	Name                string                     `json:"name"`
	Attributes          []core.CanonicalID         `json:"attributes,omitempty"`
	Keys                []IndexKeyMapping          `json:"keys,omitempty"`
	IncludedAttributes  []core.CanonicalID         `json:"includedAttributes,omitempty"`
	Predicate           *ProviderExpressionMapping `json:"predicate,omitempty"`
	Unique              bool                       `json:"unique,omitempty"`
	UniqueNullTreatment UniqueNullTreatment        `json:"uniqueNullTreatment,omitempty"`
	Method              string                     `json:"method,omitempty"`
}

// ForeignKeyMapping records an explicit database-owned decision to realize a
// relational foreign key. It refers to semantic attributes through Mapping
// identities rather than embedding physical target table/column names.
type ForeignKeyMapping struct {
	Name                 string             `json:"name,omitempty"`
	Attributes           []core.CanonicalID `json:"attributes"`
	ReferencedMapping    core.CanonicalID   `json:"referencedMapping"`
	ReferencedAttributes []core.CanonicalID `json:"referencedAttributes"`
	// OnDelete is the on-delete policy this foreign key carries to the database:
	// cascade (deleting the referenced row deletes the rows that reference it) or
	// restrict (deleting the referenced row is refused). Empty states no policy,
	// and the DDL creates no on delete clause. preserve is refused by the
	// realization: an enforcing foreign key cannot preserve the referencing rows,
	// because the reference's existence is exactly what the key enforces.
	OnDelete string `json:"onDelete,omitempty"`
}

func (m Mapping) RelationStorageByRelation(id core.CanonicalID) (RelationStorageMapping, bool) {
	for _, storage := range m.RelationStorage {
		if storage.Relation == id {
			return storage, true
		}
	}
	return RelationStorageMapping{}, false
}
