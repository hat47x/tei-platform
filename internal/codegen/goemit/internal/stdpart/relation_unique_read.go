package stdpart

// RelationKeyReading is one row's key as the relation-unique checker reads it.
// State is "present" when the row holds a key, "null" when the key column was
// read and holds no value, and "not-fetched" when the column was not read at
// all. Key holds the key text only in the "present" state.
type RelationKeyReading struct {
	State string
	Key   string
}
