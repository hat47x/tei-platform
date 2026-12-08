package typemapping_test

import (
	"testing"

	"tei/internal/typemapping"
)

// measuredExactPairs is the ledger of `exact` claims this table is allowed to
// make, each with the measurement that backs it. A pair that claims `exact` and
// is not listed here fails the test: that is the whole point of the ledger.
//
// The reason this exists: five `exact` claims in this table turned out to be
// over-claims, and every one of them was found by measuring the real database
// rather than by reading the code — int64 (#7274), decimal (#7300), money
// (#7332), json (#7425), char and citext (#7441, #7467). A claim added without
// a measurement behind it is how those went wrong, so adding one now requires
// writing the measurement into this ledger first.
var measuredExactPairs = map[string]string{
	"std.date|date":            "written 2026-03-31 comes back as 2026-03-31 (PostgreSQL 17.12)",
	"std.datetime|datetime-tz": "the same timestamptz prints as 03:34:56.789+00 under a UTC session and 12:34:56.789+09 under Asia/Tokyo, and both are the same instant (PostgreSQL 17.12)",
	"std.text|text":            "10000 characters written come back as 10000 characters (PostgreSQL 17.12)",
	"std.identifier|varchar":   "A-001 written comes back as A-001 (PostgreSQL 17.12)",
	"std.identifier|text":      "USR-42 written comes back as USR-42 with length 6, and usr-42 and USR-42 stay two distinct values (PostgreSQL 17.12)",
	"std.code|varchar":         "A-001 written comes back as A-001 (PostgreSQL 17.12)",
	"std.code|text":            "A-001 written comes back as A-001 with its case intact ('A-001' = 'a-001' is false) and a code padded with spaces keeps length 7 (PostgreSQL 17.12)",
	"std.boolean|boolean":      "true written comes back as t (PostgreSQL 17.12)",
}

// TestEveryExactClaimIsInTheLedger fails when the table claims `exact` for a
// pair nobody measured. The candidate list comes from the table itself, so a
// new pair is covered without editing this test.
func TestEveryExactClaimIsInTheLedger(t *testing.T) {
	for _, pair := range typemapping.Correspondence().Pairs {
		if pair.Meaning != typemapping.MeaningExact {
			continue
		}
		key := string(pair.StdType) + "|" + string(pair.Storage)
		if _, measured := measuredExactPairs[key]; !measured {
			t.Errorf("%s claims exact but no measurement is recorded for it; "+
				"measure the real database and add the result to measuredExactPairs", key)
		}
	}
}

// TestTheLedgerHasNoClaimTheTableStoppedMaking keeps the ledger from outliving
// the claims it describes: a record left behind after the pair stopped being
// `exact` would tell a reader the pair is still measured-exact.
func TestTheLedgerHasNoClaimTheTableStoppedMaking(t *testing.T) {
	claimed := map[string]bool{}
	for _, pair := range typemapping.Correspondence().Pairs {
		if pair.Meaning != typemapping.MeaningExact {
			continue
		}
		claimed[string(pair.StdType)+"|"+string(pair.Storage)] = true
	}
	for key := range measuredExactPairs {
		if !claimed[key] {
			t.Errorf("the ledger records %q as measured-exact but the table no longer claims exact for it; "+
				"remove the record or restore the claim", key)
		}
	}
}

// TestTheLedgerRecordASaysWhy keeps a record from becoming a bare key: each
// entry must state the measurement, because "measured" without what was measured
// is the same unverifiable claim the ledger exists to prevent.
func TestTheLedgerRecordSaysWhy(t *testing.T) {
	for key, record := range measuredExactPairs {
		if len(record) < 40 {
			t.Errorf("the ledger record for %q does not state the measurement: %q", key, record)
		}
	}
}
