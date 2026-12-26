package submit

// OutcomeMappingSchemaVersion identifies the read-only table that says which
// business outcome a disposition becomes, per declared outcome.
const OutcomeMappingSchemaVersion = "tei.effectcommit.outcome-mapping/v0"

// DispositionMeaning is one disposition's fixed reading, before any target maps it
// to a business outcome.
type DispositionMeaning struct {
	Disposition Disposition `json:"disposition"`
	// Wrote says whether this call performed the write itself.
	Wrote bool `json:"wrote"`
	// EffectKnown says whether the answer establishes what happened to the effect.
	// Uncertain is the only disposition where it does not.
	EffectKnown bool `json:"effectKnown"`
	// Reason is the plain reading a target starts from.
	Reason string `json:"reason"`
}

// OutcomeMapping is one row of the table: a disposition and the business outcome a
// target is allowed to report for it.
type OutcomeMapping struct {
	Disposition Disposition `json:"disposition"`
	Outcome     string      `json:"outcome"`
	// Reason says why this pairing is permitted.
	Reason string `json:"reason"`
}

// OutcomeMappingTable is the whole mapping for one target's declared outcomes.
//
// It is a proposal for the Owner, not an approval. The reference implementation
// reads `replayed` as "did not send again"; whether the product should report that
// to a user as the same outcome, a different one, or an error is a business
// decision the Owner makes (U6, A2). This table states what the code currently
// does so that decision can be made against facts rather than recollection.
type OutcomeMappingTable struct {
	SchemaVersion string               `json:"schemaVersion"`
	Effect        string               `json:"effect"`
	Dispositions  []DispositionMeaning `json:"dispositions"`
	Mappings      []OutcomeMapping     `json:"mappings"`
	// Unmapped lists dispositions this target has no declared outcome for. A
	// disposition with no outcome is not silently dropped: the caller has to
	// decide, and the table says so.
	Unmapped        []Disposition `json:"unmapped,omitempty"`
	AuthorityLimits []string      `json:"authorityLimits"`
}

// DispositionMeanings lists the fixed reading of every disposition.
var DispositionMeanings = []DispositionMeaning{
	{Disposition: Committed, Wrote: true, EffectKnown: true,
		Reason: "this call performed the write and the commit was acknowledged"},
	{Disposition: Replayed, Wrote: false, EffectKnown: true,
		Reason: "a matching receipt already existed; this call performed no write"},
	{Disposition: NotCommitted, Wrote: false, EffectKnown: true,
		Reason: "the runner refused the effect; the status says why, and nothing was written"},
	{Disposition: Uncertain, Wrote: false, EffectKnown: false,
		Reason: "the commit answer was lost; the effect may or may not have been applied"},
	{Disposition: Failed, Wrote: false, EffectKnown: false,
		Reason: "the call failed outside the runner's business vocabulary; do not read it as an outcome"},
	{Disposition: NotRecorded, Wrote: false, EffectKnown: false,
		Reason: "a lookup found no receipt in this database"},
}
