package detaildigest

import (
	"testing"

	"tei/internal/database/persistence"
)

// TestTakesExactTextStatesTheCanonicalRule pins which declared storages a read
// must ask for as exact text. Two reads deciding this privately is how a
// decimal got cast while a date and a JSON value arrived as their provider
// types and were refused, so the rule is stated once here and both reads ask it.
//
// A moment is deliberately absent: the canonical form takes a time.Time as well
// as the text, so reading the column as its own type is correct and avoids
// baking the session's TimeZone into the text.
func TestTakesExactTextStatesTheCanonicalRule(t *testing.T) {
	text := []persistence.StorageType{
		persistence.StorageDecimal,
		persistence.StorageJSON,
		persistence.StorageBoolean,
	}
	for _, storage := range text {
		if !TakesExactText(storage) {
			t.Fatalf("%s is not read as exact text; its provider type is not a shape the canonical form takes", storage)
		}
	}

	notText := []persistence.StorageType{
		// A moment is taken as a time.Time (canonicalMoment).
		persistence.StorageDateTimeTZ,
		// A calendar day is taken as a time.Time as well (canonicalDay). Reading
		// date::text would follow the connection's DateStyle (ISO vs SQL, DMY).
		persistence.StorageDate,
		// An integer and the string storages arrive as the shapes the canonical
		// form already takes.
		persistence.StorageInt64,
		persistence.StorageVarchar,
		persistence.StorageText,
	}
	for _, storage := range notText {
		if TakesExactText(storage) {
			t.Fatalf("%s is read as exact text; its value already arrives in a shape the canonical form takes", storage)
		}
	}
}
