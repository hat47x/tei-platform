package migration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"tei/internal/environment"

	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
)

// ObservationFingerprint names the schema structure one observation saw, so a
// version that carries `based-on` can be checked against the database just
// before it runs.
//
// The hash covers the normalized structure without the capture time, without
// the snapshot's own Fingerprint field, and without the database name: two
// observations of the same schema give the same value even though they were
// taken at different moments, a fresh observation may not carry a fingerprint
// at all, and the database the observation reached is identity — checked by
// the connection guards — not structure. Planning and applying both call this
// one function: a plan's `based-on` and the apply's pre-run observation are
// only comparable when the value comes from the same reading.
func ObservationFingerprint(snapshot physical.SchemaSnapshot) (string, error) {
	normalized := snapshot.Normalize()
	normalized.Database = ""
	normalized.CapturedAt, normalized.Fingerprint = "", ""
	raw, err := json.Marshal(normalized)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// ObservationFingerprintFromDatabase observes the database the connection
// reaches and returns its structure fingerprint.
//
// The observation happens through the product's own introspection, so the
// value a version's `based-on` carries — written from a db-introspect
// snapshot — and the value the apply reads just before running come from the
// same reading.
func ObservationFingerprintFromDatabase(ctx context.Context, conn postgres.Queryer, instance environment.DatabaseInstance) (string, error) {
	probe := postgres.Provider{Catalog: postgres.SQLCatalogReader{DB: conn}}
	observation, err := probe.ObserveSchema(ctx, instance)
	if err != nil {
		return "", fmt.Errorf("observe the database before applying: %w", err)
	}
	return ObservationFingerprint(observation.Snapshot)
}
