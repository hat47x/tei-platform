package semantic

import "tei/internal/core"

// Namespace is a coarse-grained semantic dependency unit. It is independent
// from repository paths and may be consumed by Applications and Databases.
type Namespace struct {
	ID core.CanonicalID `json:"id"`
	// FormatVersion is the optional format version declared by the semantic
	// file itself ("formatVersion N"). Zero means the file did not declare one
	// and inherits the Workspace manifest version. It describes the syntax
	// generation, not the content version of a contract.
	FormatVersion int          `json:"formatVersion,omitempty"`
	Types         []Type       `json:"types,omitempty"`
	Data          []Data       `json:"data,omitempty"`
	Capabilities  []Capability `json:"capabilities,omitempty"`
	Validations   []Validation `json:"validations,omitempty"`
	// Operators are the operator contracts this namespace declares. A
	// declaration is data: it names what a rule may write after `is` and what
	// the operator reads. It is not an implementation.
	Operators   []Operator   `json:"operators,omitempty"`
	Periods     []Period     `json:"periods,omitempty"`
	Calendars   []Calendar   `json:"calendars,omitempty"`
	EffectRules []EffectRule `json:"effectRules,omitempty"`
	RunPlans    []RunPlan    `json:"runPlans,omitempty"`
}

// Calendar declares the business calendar a period follows: when the fiscal
// year starts, which weekday begins the week, and which data holds the
// exceptions (holidays). It declares meaning; it does not compute a date.
type Calendar struct {
	ID                   core.CanonicalID `json:"id"`
	FiscalYearStartMonth int              `json:"fiscalYearStartMonth,omitempty"`
	WeekStarts           string           `json:"weekStarts,omitempty"`
	BusinessDayExcludes  core.CanonicalID `json:"businessDayExcludes,omitempty"`
}

// Period binds one data to a business date and to the states a closing period
// passes through. It declares meaning; it does not execute a close.
type Period struct {
	ID            core.CanonicalID `json:"id"`
	Data          core.CanonicalID `json:"data"`
	BusinessDate  core.CanonicalID `json:"businessDate"`
	States        []string         `json:"states,omitempty"`
	CloseRequires core.CanonicalID `json:"closeRequires,omitempty"`
	ClosedRejects []string         `json:"closedRejects,omitempty"`
	Correction    core.CanonicalID `json:"correction,omitempty"`
	// Calendar names the business calendar that decides the period boundary.
	// An empty value means the period does not declare one, and a checker
	// must not assume a default.
	Calendar core.CanonicalID `json:"calendar,omitempty"`
	// ClosingDay splits every month into two segments, 1..28. Zero means the
	// period is the whole month. X-TEA moved a date after a last-day setting into
	// the next month (getMSeqOfDate, D:Session.java L2471–2484); here the month
	// does not move and the segment says which side of the closing the date is on.
	ClosingDay int `json:"closingDay,omitempty"`
}

type TypeKind string

const (
	TypePrimitive TypeKind = "primitive"
	TypeAlias     TypeKind = "alias"
)

// TypeKinds lists every accepted type kind in report order.
var TypeKinds = []TypeKind{TypePrimitive, TypeAlias}

func (k TypeKind) Valid() bool {
	for _, valid := range TypeKinds {
		if k == valid {
			return true
		}
	}
	return false
}

// Type is a semantic type identity. Primitive types are normally supplied by
// the TEI standard library; workspace definitions generally introduce aliases
// that preserve domain meaning while reusing a lower-level representation.
type Type struct {
	ID         core.CanonicalID `json:"id"`
	Symbol     string           `json:"symbol"`
	Kind       TypeKind         `json:"kind"`
	Underlying core.CanonicalID `json:"underlying,omitempty"`
	Values     []string         `json:"values,omitempty"`
}

type Data struct {
	ID                     core.CanonicalID       `json:"id"`
	Symbol                 string                 `json:"symbol"`
	Description            string                 `json:"description,omitempty"`
	Display                string                 `json:"display,omitempty"`
	Script                 string                 `json:"script,omitempty"`
	Attributes             []Attribute            `json:"attributes,omitempty"`
	Relations              []Relation             `json:"relations,omitempty"`
	CandidateKeys          []CandidateKey         `json:"candidateKeys,omitempty"`
	FunctionalDependencies []FunctionalDependency `json:"functionalDependencies,omitempty"`
}

// CandidateKey is an explicitly authored assertion of a logical business
// identity. It is not a physical PK, a generated row ID, or proof that the
// business assertion holds for all possible records.
type CandidateKey struct {
	ID         core.CanonicalID   `json:"id"`
	Symbol     string             `json:"symbol"`
	Attributes []core.CanonicalID `json:"attributes"`
}

// FunctionalDependency is an explicitly authored Data-scoped determinant
// assertion. It is distinct from relation join keys and physical constraints.
type FunctionalDependency struct {
	ID           core.CanonicalID   `json:"id"`
	Symbol       string             `json:"symbol"`
	Determinants []core.CanonicalID `json:"determinants"`
	Dependents   []core.CanonicalID `json:"dependents"`
}

type Attribute struct {
	ID          core.CanonicalID `json:"id"`
	Symbol      string           `json:"symbol"`
	Description string           `json:"description,omitempty"`
	Display     string           `json:"display,omitempty"`
	TypeRef     core.CanonicalID `json:"type"`
	Required    bool             `json:"required,omitempty"`
	Immutable   bool             `json:"immutable,omitempty"`
	Role        string           `json:"role,omitempty"`
	// Value is the optional declared value written as `value "..."`. A nil
	// pointer means the attribute has no value clause (Absent), a pointer to an
	// empty string means an explicitly empty value (Empty), and any other
	// pointer is a value (Value). This is the format-level tri-state, separate
	// from whether the attribute is required at runtime.
	Value *string `json:"value,omitempty"`
	// MaxLength is the declared upper bound on the number of characters a text
	// value may hold, written as `max-length <n>`. A nil pointer means the
	// attribute declares none, and a reader must not invent a default: a
	// silently assumed width is a constraint the Source never stated.
	//
	// It is a declaration about the meaning, not the physical column. A storage
	// type may be narrower or wider; when both are declared the physical one is
	// the provider's decision and a mismatch is a diagnostic, not a silent
	// narrowing.
	MaxLength *int `json:"maxLength,omitempty"`
}

type Cardinality string

const (
	CardinalityOne  Cardinality = "one"
	CardinalityMany Cardinality = "many"
)

// Cardinalities lists every accepted cardinality in report order.
var Cardinalities = []Cardinality{CardinalityOne, CardinalityMany}

func (c Cardinality) Valid() bool {
	for _, valid := range Cardinalities {
		if c == valid {
			return true
		}
	}
	return false
}

// RelationKeyは、Relationを実データのinstance間で辿るために、
// source側とtarget側のどのSemantic attributeを対応付けるかを表す。
// 物理columnやDatabase Foreign Keyではなく、Semantic attributeのidentityだけを保持する。
type RelationKey struct {
	SourceAttribute core.CanonicalID `json:"sourceAttribute"`
	TargetAttribute core.CanonicalID `json:"targetAttribute"`
}

type Relation struct {
	ID          core.CanonicalID `json:"id"`
	Symbol      string           `json:"symbol"`
	Target      core.CanonicalID `json:"target"`
	Cardinality Cardinality      `json:"cardinality"`
	// Keysは複合keyを含むRelationも表現できるよう、対応関係を順序付きで保持する。
	// key対応をまだ定義していない概念Relationでは空のままとし、既存Canonical表現を変えない。
	Keys []RelationKey `json:"keys,omitempty"`
	// OnDeleteは、参照先の削除に対する振る舞いの宣言である。
	// restrict・cascade・preserveを持ち、実行時の強制はProviderに置く。
	OnDelete string `json:"onDelete,omitempty"`
	// JoinTableは多対多Relationでの中間表を指定する。
	// 空の場合は直接Relation、値がある場合はJoinTableを経由する。
	JoinTable string `json:"joinTable,omitempty"`
}

// ValidationKindは、業務上の不変条件として実Referenceで確認できた
// 最小のrule種別だけを表す。汎用式言語やrule engineを先回りして導入しない。
type ValidationKind string

const (
	ValidationPositive       ValidationKind = "positive"
	ValidationRelationUnique ValidationKind = "relation-unique"
	// ValidationOperator states that the rule is decided by a declared
	// Operator. The kind never changes when an operator is added: the
	// operator's identity is data in Validation.Operator.
	ValidationOperator ValidationKind = "operator"
	// ValidationNotAfter states that one calendar date of a record is not
	// after another calendar date of the same record. The second date is
	// Validation.Compared.
	ValidationNotAfter ValidationKind = "not-after"
	// ValidationNoOverlap states that the periods of the rows of a relation
	// do not overlap. A period runs from the date of Attribute to the date
	// of Compared, both days included. With GroupBy, only rows that share
	// that attribute's value are compared with each other.
	ValidationNoOverlap ValidationKind = "no-overlap"
	// ValidationRequiredIf states that Attribute holds a value whenever the
	// attribute of Compared holds one. It constrains presence, not the value:
	// a record whose trigger attribute has no value satisfies the rule
	// whatever Attribute holds, because the rule speaks only about records
	// that have the trigger. Whether Attribute is required in every record is
	// the attribute definition's business, not this rule's.
	ValidationRequiredIf ValidationKind = "required-if"
)

// ValidationKinds lists every kind once. Valid() and the diagnostics that quote
// the vocabulary read this list, so a kind added here is accepted and named
// without a second place to update.
var ValidationKinds = []ValidationKind{
	ValidationPositive,
	ValidationRelationUnique,
	ValidationOperator,
	ValidationNotAfter,
	ValidationNoOverlap,
	ValidationRequiredIf,
}

func (k ValidationKind) Valid() bool {
	for _, valid := range ValidationKinds {
		if k == valid {
			return true
		}
	}
	return false
}

// OperatorInput states what an operator reads. It fixes the read demand of
// every rule that uses the operator, independent of the implementation.
type OperatorInput string

const (
	// OperatorInputNumber is one numeric value of the constrained attribute.
	OperatorInputNumber OperatorInput = "number"
	// OperatorInputDate is one calendar day, read and written as YYYY-MM-DD.
	// Section 7 fixes what a reader accepts as a date; a value that is not one
	// is refused, not read as a nearby date.
	OperatorInputDate OperatorInput = "date"
	// OperatorInputText is one string. It is written with quotes in an example
	// table so it is never read as a number (section 8.3). An empty string is
	// a value; a cell the author left empty states that the row holds no
	// value, which is a different state.
	OperatorInputText OperatorInput = "text"
	// OperatorInputTruth is one of the two truth values, written true/false.
	OperatorInputTruth OperatorInput = "truth"
	// OperatorInputAny is a value of any of the kinds above. Which kind was
	// read travels with the value, so a number and a quoted text are two
	// values (section 8.3 and 8.4).
	OperatorInputAny OperatorInput = "any"
	// OperatorInputPresence is whether an attribute holds a value, not the
	// value itself.
	OperatorInputPresence OperatorInput = "presence"
)

// Valid reports whether this is a known operator input kind. Only the kinds
// something in this program actually reads are valid: a word accepted at
// authoring time that no reader handles would build a contract nothing can
// decide.
func (i OperatorInput) Valid() bool {
	switch i {
	case OperatorInputNumber, OperatorInputPresence, OperatorInputDate,
		OperatorInputText, OperatorInputTruth, OperatorInputAny:
		return true
	}
	return false
}

// ReadsValue reports whether this input reads a value of some type, as opposed
// to whether an attribute holds one. Presence reads the latter, so an
// implementation that receives values is never asked about it.
func (i OperatorInput) ReadsValue() bool {
	switch i {
	case OperatorInputPresence:
		return false
	}
	return i.Valid()
}

// OperatorInputDeclaration is one input of an operator signature: its name,
// type, whether it reads every row, and how an absent value is read.
type OperatorInputDeclaration struct {
	// Name is how a rule assigns a value to this input.
	Name string `json:"name"`
	// Type is the kind of value this input reads.
	Type OperatorInput `json:"type"`
	// OfEachRow is true when the input reads every row of the relation.
	OfEachRow bool `json:"ofEachRow,omitempty"`
	// AbsentAs is the name an absent value is read as. Empty means no mapping.
	AbsentAs string `json:"absentAs,omitempty"`
}

// Operator is a declared operator contract. A rule refers to it by ID. The
// result is a truth value: the rule is satisfied or not satisfied. The
// contract carries no implementation and grants no execution authority.
type Operator struct {
	ID     core.CanonicalID `json:"id"`
	Symbol string           `json:"symbol"`
	// Input is the first input's type, kept for backward compatibility with
	// single-input operators. The full signature is in Inputs.
	Input OperatorInput `json:"input"`
	// InputName is the name the author gave the first input, as in `takes low: number`.
	// The single-input form `takes number` names it "value".
	InputName string `json:"inputName,omitempty"`
	// AbsentAs is the name the first input's absent value is read as.
	AbsentAs string `json:"absentAs,omitempty"`
	// Inputs is the full list of inputs the operator declares, in signature
	// order. The first input is also represented by Input/InputName/AbsentAs
	// for backward compatibility.
	Inputs []OperatorInputDeclaration `json:"inputs,omitempty"`
	// RefutesOnSomeRows states that a witnessed counterexample among the rows
	// read is enough to say the rule does not hold, written
	// `refutes on some rows`. Without it, a relation that was only partly read
	// cannot be answered not-satisfied.
	//
	// It is the `every row holds` half of the partial-read policy: it settles
	// the rule on a refutation, never on a witness. Its dual is
	// ConfirmsOnSomeRows, and a declaration may state at most one of the two.
	RefutesOnSomeRows bool `json:"refutesOnSomeRows,omitempty"`
	// ConfirmsOnSomeRows states that a witnessed row that satisfies the rule
	// among the rows read is enough to say the rule holds, written
	// `confirms on some rows`. It is the `some row holds` half of the
	// partial-read policy: a witness that was seen settles the rule whatever
	// else is unknown, exactly as a refutation does for `refutes on some rows`.
	//
	// Without either statement, a relation that was only partly read can only
	// be answered undecided.
	ConfirmsOnSomeRows bool `json:"confirmsOnSomeRows,omitempty"`
	// RowCases are the examples of an operator whose input reads every row of
	// a relation: one table of rows and the answer the contract states for
	// them (section 8, 8.1: one table is one example).
	RowCases []OperatorRowCase `json:"rowCases,omitempty"`
	// Cases are the examples the contract states.
	Cases []OperatorCase `json:"cases,omitempty"`
}

// PartialWrite values name what an operator states about a relation that was
// only partly read. They are the two quantifiers over a relation's rows.
const (
	PartialWriteNone       = "none"
	PartialWriteRefutation = "refutes-on-some-rows"
	PartialWriteWitness    = "confirms-on-some-rows"
)

// PartialWrite names the operator's partial-read policy: the statement that
// lets a witnessed answer settle a rule whose relation was only partly read.
//
// The two statements are duals. `every row holds` is settled by a refutation
// (one counterexample that was seen settles it, and unread rows can only add
// counterexamples); `some row holds` is settled by a witness, for the mirror
// reason. Stating both is a contradiction, so a declaration that does is
// refused where it is read rather than resolved here.
//
// A contract that states neither reports PartialWriteNone.
func (o Operator) PartialWrite() string {
	switch {
	case o.RefutesOnSomeRows && o.ConfirmsOnSomeRows:
		// A contract that reached here states both, which the declaration
		// reader refuses. Reporting "none" would silently drop both
		// statements; naming the contradiction keeps it visible to the
		// caller that built the contract without going through the reader.
		return "refutes-and-confirms-on-some-rows"
	case o.RefutesOnSomeRows:
		return PartialWriteRefutation
	case o.ConfirmsOnSomeRows:
		return PartialWriteWitness
	default:
		return PartialWriteNone
	}
}

// ValidationInputAssignment is one resolved input assignment of a rule: the
// input name, the value assigned (a canonical attribute id or a constant), and
// the absent-value mapping or conditional application if the rule stated one.
type ValidationInputAssignment struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	AbsentAs  string `json:"absentAs,omitempty"`
	IfPresent bool   `json:"ifPresent,omitempty"`
}

// Validationは、Semantic上の業務ruleを機械可読な形で保持する。
// positiveはAttributeだけを、relation-uniqueはRelationとそのtarget側Attributeを参照する。
// 評価結果のsatisfied / not-satisfiedと、評価自体を完了できなかったerrorは実行境界で分離する。
type Validation struct {
	ID        core.CanonicalID `json:"id"`
	Symbol    string           `json:"symbol"`
	Kind      ValidationKind   `json:"kind"`
	Attribute core.CanonicalID `json:"attribute"`
	Relation  core.CanonicalID `json:"relation,omitempty"`
	// Operator is set only for ValidationOperator and names a declared Operator.
	Operator core.CanonicalID `json:"operator,omitempty"`
	// Compared names a second attribute. For ValidationNotAfter it is the
	// attribute Attribute is compared with. For ValidationNoOverlap it is
	// the last day of the period that starts at Attribute. For
	// ValidationRequiredIf it is the attribute whose value makes Attribute
	// required.
	Compared core.CanonicalID `json:"compared,omitempty"`
	// IfPresent is set only for ValidationNotAfter. It states that a record
	// that holds no value for Compared satisfies the rule: the rule speaks
	// only about records that have that value. Without it, such a record is
	// not decided.
	IfPresent bool `json:"ifPresent,omitempty"`
	// GroupBy is set only for ValidationNoOverlap. Rows are compared only
	// with rows that hold the same value for it. When empty, every row of
	// the relation is compared with every other.
	GroupBy core.CanonicalID `json:"groupBy,omitempty"`
	// OpenEnded is set only for ValidationNoOverlap. It states that a row
	// without a Compared date is a period with no last day. Without it, such
	// a row is not decided.
	OpenEnded bool `json:"openEnded,omitempty"`
	// Inputs is set only for ValidationOperator. It carries the input
	// assignments the rule stated, in the operator's signature order.
	Inputs []ValidationInputAssignment `json:"inputs,omitempty"`
}

type Parameter struct {
	Name core.LocalName   `json:"name"`
	Type core.CanonicalID `json:"type"`
}

// Outcomeは、Capabilityを正常に実行した結果として得られる業務上の結末を表す。
// 実行そのものを完了できなかった状態はOutcomeへ変換せず、Invocation境界のerrorとして扱う。
type Outcome struct {
	Name    core.LocalName   `json:"name"`
	Payload core.CanonicalID `json:"payload"`
}

// DataEffectKind describes the business intent of one Capability. It does
// not authorize execution or assert that a Provider has changed durable data.
type DataEffectKind string

const (
	DataEffectCreate DataEffectKind = "create"
	DataEffectUpdate DataEffectKind = "update"
	DataEffectDelete DataEffectKind = "delete"
)

func (k DataEffectKind) Valid() bool {
	return k == DataEffectCreate || k == DataEffectUpdate || k == DataEffectDelete
}

type DataEffect struct {
	Kind DataEffectKind   `json:"kind"`
	Data core.CanonicalID `json:"data"`
}

type Capability struct {
	ID       core.CanonicalID `json:"id"`
	Symbol   string           `json:"symbol"`
	Inputs   []Parameter      `json:"inputs,omitempty"`
	Output   core.CanonicalID `json:"output,omitempty"`
	Outcomes []Outcome        `json:"outcomes,omitempty"`
	Effect   *DataEffect      `json:"effect,omitempty"`
	// DetailGuard states how a multi-level save detects a concurrent change to
	// its detail set. Empty means no guard is declared; it does not mean last
	// write wins is acceptable. The declaration is a requirement on the binding,
	// not proof that the binding implements it.
	DetailGuard DetailGuardKind `json:"detailGuard,omitempty"`
	// Receipt declares that an execution of this capability must carry an
	// operation identity and a confirmed-result record. Like DetailGuard, it is a
	// requirement on the binding, not proof that the binding records one.
	Receipt ReceiptKind `json:"receipt,omitempty"`
	// EmptyPolicy is the Owner-declared handling of an empty target set for
	// this business action. Empty means "not declared; use the business-type
	// default" (see EffectiveEmptyPolicy).
	EmptyPolicy EmptyPolicy `json:"emptyPolicy,omitempty"`
}

// DetailGuardKind names a declared guard for the detail set of a collection save
// or of an update of the header alone.
type DetailGuardKind string

const (
	// DetailGuardDigest requires the caller to state the digest of the detail
	// set it read; the save applies only if the set read in its transaction has
	// the same digest. Changes after that comparison are not covered (see
	// internal/saveunit/README.md).
	DetailGuardDigest DetailGuardKind = "digest"
)

func (k DetailGuardKind) Valid() bool { return k == DetailGuardDigest }

// ReceiptKind names a declared requirement that an execution carries an
// operation identity and a confirmed-result record.
type ReceiptKind string

const (
	// ReceiptRequired requires the binding to carry an OperationID and a
	// confirmed-result record that a later retry or lookup can consult.
	ReceiptRequired ReceiptKind = "required"
)

func (k ReceiptKind) Valid() bool { return k == ReceiptRequired }

// EffectRule declares a side effect that runs around a capability, and where it
// runs. It does not change what the capability returns.
type EffectRule struct {
	ID            core.CanonicalID `json:"id"`
	OnCapability  core.CanonicalID `json:"onCapability"`
	Stage         string           `json:"stage"`
	EffectKind    DataEffectKind   `json:"effectKind"`
	EffectData    core.CanonicalID `json:"effectData"`
	ViaCapability core.CanonicalID `json:"viaCapability,omitempty"`
	OnFailure     string           `json:"onFailure,omitempty"`
}

// RunPlan declares an ordered execution inside one application: which
// capabilities run, what identifies a run, and whether it may run unattended.
// The calendar, the scheduler, and credentials are deliberately absent.
type RunPlan struct {
	ID          core.CanonicalID   `json:"id"`
	Operations  []core.CanonicalID `json:"operations"`
	Key         []core.CanonicalID `json:"key,omitempty"`
	Concurrency string             `json:"concurrency,omitempty"`
	Resume      string             `json:"resume,omitempty"`
	Outputs     []core.CanonicalID `json:"outputs,omitempty"`
	Autonomy    string             `json:"autonomy,omitempty"`
}
