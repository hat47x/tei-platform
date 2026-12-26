package applicationview

import "testing"

// The Owner decision for a moment (#8981) accepts only an RFC3339 instant with
// an offset. The command input check now states the same rule as the digest,
// so a timezone-less wall clock is refused as INVALID_COMMAND_INPUT with the
// field name before the save is attempted.
func TestCheckCommandValueRequiresAnOffsetForStdDatetime(t *testing.T) {
	accepted := []string{"2026-12-24T09:30:00Z", "2026-12-24T09:30:00+09:00"}
	for _, value := range accepted {
		if err := checkCommandValue("std.datetime", value, nil); err != nil {
			t.Fatalf("%q has an offset and was refused: %v", value, err)
		}
	}
	refused := []string{"2026-12-24T09:30", "2026-12-24T09:30:00", "2026-12-24"}
	for _, value := range refused {
		if err := checkCommandValue("std.datetime", value, nil); err == nil {
			t.Fatalf("%q has no offset and was accepted by the input check", value)
		}
	}
}
