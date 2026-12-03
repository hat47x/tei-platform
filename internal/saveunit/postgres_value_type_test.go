package saveunit

// SAVE_PG_VALUE_TYPE is raised by postgresValue, which decides from the column
// mapping and the value alone whether the declared storage can carry the value.
// It never opens a connection, so both of its answers are reachable with a
// hand-built mapping: a value the declared type cannot carry, and a storage type
// this implementation does not know.
//
// The expectation comes from the rule the mapping states, not from a run: an
// int64 column can only carry a base-10 integer, and any other storage is
// unknown to this converter.

import (
	"testing"

	"tei/internal/database/persistence"
)

func TestAValueTheDeclaredTypeCannotCarryIsRefused(t *testing.T) {
	column := persistence.ColumnMapping{
		Attribute: "test.thing.quantity",
		Column:    "quantity",
		Storage:   persistence.StorageInt64,
	}

	_, err := postgresValue(column, "two")
	if err == nil {
		t.Fatal("an int64 column accepted a value that is not an integer")
	}
	saveErr, ok := err.(*SaveError)
	if !ok {
		t.Fatalf("the refusal is %T, not a SaveError", err)
	}
	if saveErr.Code != "SAVE_PG_VALUE_TYPE" {
		t.Fatalf("code=%q, want SAVE_PG_VALUE_TYPE", saveErr.Code)
	}
	// The message has to name the column and the value: a reader needs to know
	// which field carried the wrong value.
	if !contains(saveErr.Message, "quantity") {
		t.Errorf("the message does not name the column: %s", saveErr.Message)
	}
	if !contains(saveErr.Message, `"two"`) {
		t.Errorf("the message does not name the value: %s", saveErr.Message)
	}
}

// An int64 column carries an integer; the conversion is the declared type's,
// so a numeric string is accepted and becomes a number rather than staying text.
func TestAnIntegerValueIsCarriedAsAnInteger(t *testing.T) {
	column := persistence.ColumnMapping{
		Attribute: "test.thing.quantity",
		Column:    "quantity",
		Storage:   persistence.StorageInt64,
	}

	value, err := postgresValue(column, "-42")
	if err != nil {
		t.Fatalf("an integer was refused: %v", err)
	}
	if number, ok := value.(int64); !ok || number != -42 {
		t.Fatalf("value=%v (%T), want int64(-42)", value, value)
	}
}

// A storage type this converter does not know is refused instead of being sent
// to the database to fail there. The mapping is model-owned, but it is still
// text, so the converter checks it.
func TestAnUnknownStorageTypeIsRefused(t *testing.T) {
	column := persistence.ColumnMapping{
		Attribute: "test.thing.quantity",
		Column:    "quantity",
		Storage:   persistence.StorageType("uuid"),
	}

	_, err := postgresValue(column, "anything")
	if err == nil {
		t.Fatal("an unknown storage type was passed through to the database")
	}
	saveErr, ok := err.(*SaveError)
	if !ok {
		t.Fatalf("the refusal is %T, not a SaveError", err)
	}
	if saveErr.Code != "SAVE_PG_VALUE_TYPE" {
		t.Fatalf("code=%q, want SAVE_PG_VALUE_TYPE", saveErr.Code)
	}
	if !contains(saveErr.Message, "uuid") {
		t.Errorf("the message does not name the storage type: %s", saveErr.Message)
	}
}

// A text-like storage carries its value unchanged: the declared type says the
// column holds text, so the converter does not reinterpret it.
func TestATextLikeStorageCarriesTheValueUnchanged(t *testing.T) {
	for _, storage := range []persistence.StorageType{
		persistence.StorageVarchar,
		persistence.StorageText,
		persistence.StorageJSON,
	} {
		column := persistence.ColumnMapping{Column: "value", Storage: storage}
		value, err := postgresValue(column, "as written")
		if err != nil {
			t.Fatalf("%s refused a value: %v", storage, err)
		}
		if text, ok := value.(string); !ok || text != "as written" {
			t.Fatalf("%s value=%v (%T), want the unchanged string", storage, value, value)
		}
	}
}
