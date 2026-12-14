package validation

import (
	"unicode/utf8"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/subject"
)

// ValidateAttributeValueClauses checks the attribute's declared initial value
// against two declarations the World makes about it (judgment 5 of #8132):
//
//   - when the declared type states a value vocabulary (directly or through its
//     alias chain), the declared value must be one of those values;
//   - when the attribute states a max-length, the declared value must fit it,
//     counted in Unicode code points.
//
// It reads one value at a time and reports one diagnostic per violated clause. The
// check is the ONE place the validity is decided: the screen, the API projection
// and the DDL must not each decide it again. It does not turn the value into a
// stored default or an allowed-value constraint; those remain undecided.
func ValidateAttributeValueClauses(w ir.World) []Diagnostic {
	types := semantic.TypeIndex(w.Semantics)
	var out []Diagnostic
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				if attribute.Value == nil {
					continue
				}
				value := *attribute.Value
				subjectOf := subject.Subject{Kind: "semantic-attribute", ID: string(attribute.ID)}
				if vocabulary, declared := semantic.EffectiveTypeValues(types, attribute.TypeRef); declared {
					if !containsDeclaredValue(vocabulary, value) {
						out = append(out, errFor(
							subjectOf,
							"ATTRIBUTE_VALUE_OUTSIDE_DECLARED_VOCABULARY",
							"attribute %s declares the initial value %q, but the type %s allows only %s; the value clause is the initial-value suggestion, not a value outside the type",
							attribute.ID, value, attribute.TypeRef, formatValueVocabulary(vocabulary),
						))
					}
				}
				if attribute.MaxLength != nil {
					if count := utf8.RuneCountInString(value); count > *attribute.MaxLength {
						out = append(out, errFor(
							subjectOf,
							"ATTRIBUTE_VALUE_EXCEEDS_DECLARED_MAX_LENGTH",
							"attribute %s declares the initial value with %d characters, but the attribute's max-length is %d",
							attribute.ID, count, *attribute.MaxLength,
						))
					}
				}
			}
		}
	}
	return out
}

// containsDeclaredValue reports whether value is one of the declared values. The
// comparison is exact: the vocabulary is a closed set of spellings, so a
// differently cased or padded spelling is not the declared value.
func containsDeclaredValue(vocabulary []string, value string) bool {
	for _, declared := range vocabulary {
		if declared == value {
			return true
		}
	}
	return false
}

// formatValueVocabulary renders the declared values for the diagnostic. It
// quotes each value so a value with spaces stays readable, and it does not
// reorder them: the declaration's order is the author's, not the checker's.
func formatValueVocabulary(vocabulary []string) string {
	out := ""
	for i, value := range vocabulary {
		if i > 0 {
			out += ", "
		}
		out += "\"" + value + "\""
	}
	return out
}
