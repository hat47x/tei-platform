package operations

import (
	"encoding/json"

	"tei/internal/realization"
	"tei/internal/sourceindex"
)

// DBSQLDeclarationFingerprint identifies the exact typed SQL declaration,
// including source and mappings. It is not a semantic equivalence hash.
func DBSQLDeclarationFingerprint(r realization.ContractQuerySQLRealization) string {
	return dbDeclarationFingerprint("native-sql", r)
}

// DBCallableDeclarationFingerprint identifies the typed callable declaration,
// not the live database object body. It includes argument and result mapping
// order and the declared (not observed) asset revision.
func DBCallableDeclarationFingerprint(r realization.ContractQueryCallableRealization) string {
	return dbDeclarationFingerprint("callable", r)
}

func dbDeclarationFingerprint(kind string, declaration any) string {
	payload, err := json.Marshal(struct {
		Kind        string `json:"kind"`
		Declaration any    `json:"declaration"`
	}{Kind: "db-realization-declaration/v1/" + kind, Declaration: declaration})
	if err != nil {
		return ""
	}
	return sourceindex.Fingerprint(payload)
}

func dbMeasurementDeclarationMatch(record DBRealizationMeasurement, candidate DBRealizationCandidate) string {
	if record.SchemaVersion != DBRealizationRevisionMeasurementSchemaVersion ||
		!validMeasurementFingerprint(record.ContractSignature) ||
		!validMeasurementFingerprint(record.DeclarationFingerprint) ||
		candidate.ContractSignature == "" || candidate.DeclarationFingerprint == "" {
		return "unverified-declaration"
	}
	if record.ContractSignature != candidate.ContractSignature {
		return "contract-signature-mismatch"
	}
	if record.DeclarationFingerprint != candidate.DeclarationFingerprint {
		return "declaration-fingerprint-mismatch"
	}
	return "matched-declaration"
}
