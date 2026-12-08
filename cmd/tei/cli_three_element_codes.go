package main

// The three-element subcommands write their failure codes through
// failThreeElement. The values here are the same strings the command emitted
// before they were collected; only the spelling moved (#6961 C4 step 3).
// Keeping them in one place lets the exit-code table (C4) name a code instead
// of scanning a call site, and keeps the contract tests able to see every
// code the subcommands can emit.
const (
	threeElementCodeClaimCheckFailed             = "CLAIM_CHECK_FAILED"
	threeElementCodeCrudCellAmbiguous            = "CRUD_CELL_AMBIGUOUS"
	threeElementCodeCrudCellNotFound             = "CRUD_CELL_NOT_FOUND"
	threeElementCodeCurrentnessCheckFailed       = "CURRENTNESS_CHECK_FAILED"
	threeElementCodeImpactSubjectKindUnsupported = "IMPACT_SUBJECT_KIND_UNSUPPORTED"
	threeElementCodeImpactSubjectNotFound        = "IMPACT_SUBJECT_NOT_FOUND"
	threeElementCodeInputResolutionFailed        = "INPUT_RESOLUTION_FAILED"
	threeElementCodeMergeFailed                  = "MERGE_FAILED"
	threeElementCodeMergeLoadFailed              = "MERGE_LOAD_FAILED"
	threeElementCodeModelLoadFailed              = "MODEL_LOAD_FAILED"
	threeElementCodePersistenceUnmapped          = "PERSISTENCE_UNMAPPED"
	threeElementCodePersistDeclarationFailed     = "PERSIST_DECLARATION_FAILED"
	threeElementCodeProposalLoadFailed           = "PROPOSAL_LOAD_FAILED"
	threeElementCodeReviewAggregationFailed      = "REVIEW_AGGREGATION_FAILED"
	threeElementCodeReviewLoadFailed             = "REVIEW_LOAD_FAILED"
	threeElementCodeReviewResolutionFailed       = "REVIEW_RESOLUTION_FAILED"
	threeElementCodeRowsLoadFailed               = "ROWS_LOAD_FAILED"
	threeElementCodeScopeLoadFailed              = "SCOPE_LOAD_FAILED"
	threeElementCodeSnapshotRequired             = "SNAPSHOT_REQUIRED"
	threeElementCodeStaleBase                    = "STALE_BASE"
	threeElementCodeStaleSnapshot                = "STALE_SNAPSHOT"
)
