package standardadapter

import (
	"fmt"
	"unicode/utf8"

	"tei/internal/core"
	"tei/internal/semantic"
)

// checkMaxLength refuses a text input longer than the attribute's declared
// semantic max-length (#6939). The length is counted in Unicode code points, the
// same unit the declaration and the physical column use, and the refusal comes
// before any statement reaches the database. An attribute with no declared
// max-length, and a value that is not text, are not this check's concern.
func checkMaxLength(attributes map[core.CanonicalID]semantic.Attribute, attribute core.CanonicalID, value any, where string) error {
	text, isText := value.(string)
	declared, known := attributes[attribute]
	if !isText || !known || declared.MaxLength == nil {
		return nil
	}
	if count := utf8.RuneCountInString(text); count > *declared.MaxLength {
		return &CollectionInputError{Code: "INPUT_VALUE_EXCEEDS_MAX_LENGTH",
			Message: fmt.Sprintf("%s%s has %d characters, but its max-length is %d", where, attribute, count, *declared.MaxLength)}
	}
	return nil
}
