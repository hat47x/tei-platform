package command

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// A detail row reaches the Store without the input check of a header input, so
// its key is held to one spelling here (#8563).
func TestADetailRowKeyHasOneSpelling(t *testing.T) {
	const rate = core.CanonicalID("orders.line.rate")
	for _, trial := range []struct {
		storage     persistence.StorageType
		given, want string // an empty want is a refusal
	}{
		{persistence.StorageInt64, " 07", "7"},
		{persistence.StorageDecimal, "1.00", "1"},
		{persistence.StorageDate, "2026-12-01", "2026-12-01"},
		{persistence.StorageDate, "20261201", ""},
		{persistence.StorageDateTimeTZ, "2026-12-01T09:00:00+09:00", "2026-12-01T00:00:00.000000Z"},
		{persistence.StorageBoolean, "yes", ""},
		{persistence.StorageVarchar, " 07", " 07"},
	} {
		mapping := persistence.Mapping{Columns: []persistence.ColumnMapping{{Attribute: rate, Column: "rate", Storage: trial.storage}}}
		change, err := postgresRowToChange("orders.line", mapping, map[core.CanonicalID]semantic.Attribute{rate: {ID: rate, Symbol: "rate"}},
			[]core.CanonicalID{rate}, map[string]string{PostgresRowKindReserved: "create", "rate": trial.given})
		if trial.want == "" {
			if err == nil {
				t.Errorf("%s %q was accepted", trial.storage, trial.given)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		field := change.Fields[string(rate)].Value
		if change.Key != saveunit.EncodeKey(saveunit.KeyValue{Attribute: rate, Value: trial.want}) || field == nil || *field != trial.want {
			t.Errorf("%s %q: key %s, field %v, want %q in both", trial.storage, trial.given, change.Key, field, trial.want)
		}
	}
}
