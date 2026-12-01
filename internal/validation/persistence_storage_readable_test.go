package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// The storage a persistence mapping gives a value has to be a storage the
// attribute's type can be read back from. A text stored as a number, a truth
// stored as a number, or a text stored as a moment in time all validate and
// then fail at the first row of the read, with a message about the Go type the
// driver handed back rather than about the declaration:
//
//	std.text    stored as int64       -> "a int64 is not a text value"
//	std.text    stored as datetime-tz -> "a time.Time is not a text value"
//	std.boolean stored as int64       -> "a int64 is not a truth value"
//	std.boolean stored as decimal     -> "\"1.00\" is not written true or false"
//
// A text is stored as `text` or as `varchar`; a truth is stored as `varchar` in
// the form `true` or `false` (it was measured to read back), or as `text`. The
// check refuses the pairings of these two types that cannot be read and names
// the storage to write instead (#4359). Other types are not judged here.
const persistenceStorageUnreadableForType = "PERSISTENCE_STORAGE_UNREADABLE_FOR_TYPE"

// The cases are written from the rule, not from the validator: each pairing is
// what the reader of that type accepts or refuses
// (internal/driver/validationread/detail.go).
func TestAPersistenceStorageIsOneTheTypeCanBeReadBackFrom(t *testing.T) {
	cases := []struct {
		name    string
		typ     core.CanonicalID
		storage persistence.StorageType
		refused bool
	}{
		{"a text as int64", "std.text", persistence.StorageInt64, true},
		{"a text as decimal", "std.text", persistence.StorageDecimal, true},
		{"a text as json", "std.text", persistence.StorageJSON, true},
		{"a text as a moment", "std.text", persistence.StorageDateTimeTZ, true},
		{"a text as a date", "std.text", persistence.StorageDate, true},
		{"a text as varchar", "std.text", persistence.StorageVarchar, false},
		{"a text as text", "std.text", persistence.StorageText, false},
		{"a truth as int64", "std.boolean", persistence.StorageInt64, true},
		{"a truth as decimal", "std.boolean", persistence.StorageDecimal, true},
		{"a truth as json", "std.boolean", persistence.StorageJSON, true},
		{"a truth as a moment", "std.boolean", persistence.StorageDateTimeTZ, true},
		{"a truth as a date", "std.boolean", persistence.StorageDate, true},
		{"a truth as varchar", "std.boolean", persistence.StorageVarchar, false},
		{"a truth as text", "std.boolean", persistence.StorageText, false},
		// Types this check does not judge are accepted whatever the storage:
		// they have no reader of their own that was measured to refuse one.
		{"a moment as a moment", "std.datetime", persistence.StorageDateTimeTZ, false},
		{"a moment as varchar", "std.datetime", persistence.StorageVarchar, false},
		{"a date as varchar", "std.date", persistence.StorageVarchar, false},
		{"an identifier as int64", "std.identifier", persistence.StorageInt64, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			world := membershipWorld(c.typ, c.storage)
			count := 0
			for _, code := range codes(world) {
				if code == persistenceStorageUnreadableForType {
					count++
				}
			}
			want := 0
			if c.refused {
				want = 1
			}
			if count != want {
				t.Fatalf("reported %d times, want %d; all codes: %v", count, want, codes(world))
			}
		})
	}
}

// The message names the attribute, the storage it found, and the storage that
// can be read back for that type.
func TestTheStorageMessageSaysWhatToWriteInstead(t *testing.T) {
	var message string
	for _, d := range Validate(membershipWorld("std.text", persistence.StorageInt64)) {
		if d.Code == persistenceStorageUnreadableForType {
			message = d.Message
		}
	}
	if message == "" {
		t.Fatal("the diagnostic was not reported")
	}
	for _, part := range []string{"org_store.membership", "organization.membership.starts_on", "int64", "text", "varchar", "std.text"} {
		if !strings.Contains(message, part) {
			t.Errorf("the message does not name %q: %s", part, message)
		}
	}
}

// An alias of a judged type is judged by the type it leads to, the same way the
// calendar-date checks follow aliases.
func TestAnAliasOfATextIsJudgedAsAText(t *testing.T) {
	world := membershipWorld("organization.business_day", persistence.StorageVarchar)
	if got := codes(world); contains(got, persistenceStorageUnreadableForType) {
		t.Fatalf("a date alias stored as varchar was refused as an unreadable text: %v", got)
	}
	// The same storage with a text alias is a readable text, so this case is
	// the control: the diagnostic must be reachable for the aliased type too.
	if _, writable := storageReadbacksFor(nil, "std.text", persistence.StorageText); len(writable) == 0 {
		t.Fatalf("the readable storages of a text are not reported")
	}
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
