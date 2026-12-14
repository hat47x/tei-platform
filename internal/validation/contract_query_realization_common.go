package validation

import (
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
	"tei/internal/semantic"
	"tei/internal/subject"
)

// contractQueryRealizationView is one declared realization, normalized across
// execution forms so the reference, signature and result checks run once.
type contractQueryRealizationView struct {
	Identity      string
	Target        realization.ContractQueryTarget
	ResultColumns []query.ResultColumnMapping
	// DeclaredContractRevision is the Contract signature digest the declaration
	// says it was authored against. Empty means "not declared": the drift of
	// that realization cannot be decided from it.
	DeclaredContractRevision string
	// ValidateContract applies the form's own mapping validation against the
	// resolved Query signature.
	ValidateContract func(database.QueryContract) error
}

// contractQueryRealizationCodes names the diagnostics of one execution form.
//
// Every code is a whole literal here rather than a prefix plus a suffix
// assembled at the call site: the coverage ratchet reads codes statically, and a
// partial literal such as "UNKNOWN_" would be counted as an untested contract.
type contractQueryRealizationCodes struct {
	SubjectKind string
	DisplayName string

	DuplicateCode         string
	AmbiguousDatabaseCode string
	UnknownDatabaseCode   string
	AmbiguousContractCode string
	UnknownContractCode   string
	AmbiguousQueryCode    string
	UnknownQueryCode      string
	InvalidCode           string

	AttributeOutsideResultDataCode string
	ColumnNotPersistedCode         string
	ContractRevisionStaleCode      string
}

// validateContractQueryRealizations checks the shared target reference,
// signature mapping and result Data agreement of every declared realization.
// The execution form decides the codes and the display name; the rules
// themselves are one copy so native SQL and callable forms cannot drift into
// different meanings.
func validateContractQueryRealizations(w ir.World, codes contractQueryRealizationCodes, views []contractQueryRealizationView) []Diagnostic {
	dataByID := map[core.CanonicalID]semantic.Data{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			dataByID[data.ID] = data
		}
	}

	seen := map[string]struct{}{}
	var out []Diagnostic
	for _, view := range views {
		identity := view.Identity
		realizationSubject := subject.Subject{Kind: codes.SubjectKind, ID: identity}
		if _, duplicate := seen[identity]; duplicate {
			out = append(out, errFor(
				realizationSubject,
				codes.DuplicateCode,
				"%s %s is defined more than once",
				codes.DisplayName,
				identity,
			))
			continue
		}
		seen[identity] = struct{}{}

		db, ok, ambiguous := databaseForContractQueryRealization(w, view.Target.Database)
		if ambiguous {
			out = append(out, errFor(
				realizationSubject,
				codes.AmbiguousDatabaseCode,
				"%s %s refers to Database %s, which is defined more than once",
				codes.DisplayName,
				identity,
				view.Target.Database,
			))
			continue
		}
		if !ok {
			out = append(out, errFor(
				realizationSubject,
				codes.UnknownDatabaseCode,
				"%s %s refers to Database %s, which does not exist",
				codes.DisplayName,
				identity,
				view.Target.Database,
			))
			continue
		}

		contract, ok, ambiguous := contractForSQLRealization(db, view.Target.Contract)
		if ambiguous {
			out = append(out, errFor(
				realizationSubject,
				codes.AmbiguousContractCode,
				"%s %s refers to Contract %s, which is defined more than once in Database %s",
				codes.DisplayName,
				identity,
				view.Target.Contract,
				db.ID,
			))
			continue
		}
		if !ok {
			out = append(out, errFor(
				realizationSubject,
				codes.UnknownContractCode,
				"%s %s refers to Contract %s, which does not exist in Database %s",
				codes.DisplayName,
				identity,
				view.Target.Contract,
				db.ID,
			))
			continue
		}

		queryContract, ok, ambiguous := queryForSQLRealization(contract, view.Target.Query)
		if ambiguous {
			out = append(out, errFor(
				realizationSubject,
				codes.AmbiguousQueryCode,
				"%s %s refers to Query %s, which is defined more than once in Contract %s",
				codes.DisplayName,
				identity,
				view.Target.Query,
				contract.ID,
			))
			continue
		}
		if !ok {
			out = append(out, errFor(
				realizationSubject,
				codes.UnknownQueryCode,
				"%s %s refers to Query %s, which does not exist in Contract %s",
				codes.DisplayName,
				identity,
				view.Target.Query,
				contract.ID,
			))
			continue
		}

		if err := view.ValidateContract(queryContract); err != nil {
			out = append(out, errFor(
				realizationSubject,
				codes.InvalidCode,
				"%s %s does not agree with the Query signature: %v",
				codes.DisplayName,
				identity,
				err,
			))
			continue
		}
		// A realization may declare which Contract signature it was authored
		// against. When the declaration carries one and it no longer matches, the
		// mapping may still validate structurally while describing a different
		// Query; that is a warning with a name, not a silent current. An empty
		// declaration is unbound, and one unbound realization is not a drift.
		if view.DeclaredContractRevision != "" {
			current := realization.ContractSignature(queryContract)
			if view.DeclaredContractRevision != current {
				out = append(out, warnd(
					codes.ContractRevisionStaleCode,
					"%s %s declares contract revision %q, which does not match the current Contract signature %q; the realization was authored against a different Query signature",
					codes.DisplayName,
					identity,
					view.DeclaredContractRevision,
					current,
				))
			}
		}

		resultData, exists := dataByID[queryContract.Result]
		if !exists {
			// result Data自体の欠如はDatabase Contract Query signature Validationへ委ね、
			// ここでは派生した二次診断を増やさない。
			continue
		}
		attributes := map[core.CanonicalID]struct{}{}
		for _, attribute := range resultData.Attributes {
			attributes[attribute.ID] = struct{}{}
		}
		for _, mapping := range view.ResultColumns {
			if _, exists := attributes[mapping.Attribute]; exists {
				continue
			}
			out = append(out, errFor(
				realizationSubject,
				codes.AttributeOutsideResultDataCode,
				"%s %s maps raw column %q to Semantic attribute %s, which is not part of Query result Data %s",
				codes.DisplayName,
				identity,
				mapping.Column,
				queryContract.Result,
				mapping.Attribute,
			))
		}
		// A raw column the realization returns that is not the column the Desired
		// Schema creates under that attribute is a contradiction: the read names
		// a column the schema does not create, and it cannot succeed. Measured
		// before this check, such a Workspace validated and the read then failed
		// with VIEW_EXECUTION_FAILED, which names neither the column nor the
		// Source (#4359). A column the persistence mapping stores nowhere is
		// only a warning: the Query's projection may name a column the Data does
		// not persist, and the attribute then arrives as not read, which a
		// Workspace is allowed to do -- the real-DB fixtures of the typed
		// absence mapping rely on exactly that.
		persistedFor := persistedColumnsFor(w, db.ID, queryContract.Result)
		if persistedFor == nil {
			continue
		}
		for _, mapping := range view.ResultColumns {
			column, stored := persistedFor[mapping.Attribute]
			if !stored {
				// A warning, not an error: the columns a Query returns are the
				// Query's own projection, and a Data whose persistence mapping
				// omits a column it otherwise stores is a Workspace the product
				// still reads (the attribute arrives not-fetched). The refusal
				// below is for the case the schema contradicts the read: a
				// column the persistence mapping stores under another name.
				out = append(out, warnd(
					codes.ColumnNotPersistedCode,
					"%s %s returns raw column %q as Semantic attribute %s, which the persistence mapping of %s does not store; the attribute arrives as not read",
					codes.DisplayName,
					identity,
					mapping.Column,
					mapping.Attribute,
					queryContract.Result,
				))
				continue
			}
			if column != mapping.Column {
				out = append(out, errFor(
					realizationSubject,
					codes.ColumnNotPersistedCode,
					"%s %s returns raw column %q as Semantic attribute %s, which the persistence mapping of %s stores in column %q; the read names a column the Desired Schema does not create",
					codes.DisplayName,
					identity,
					mapping.Column,
					mapping.Attribute,
					queryContract.Result,
					column,
				))
			}
		}
	}
	return out
}
