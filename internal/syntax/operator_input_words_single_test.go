package syntax

import (
	"testing"
)

// The hint that tells an author which input-type words are accepted and the
// check that decides what is accepted read one list, so a word cannot be
// offered and then refused (see the comment above acceptedOperatorInputWords).
// A list that repeats a word is still one list, but the hint then reads
// `date, text, truth, any, date, text, truth, any`, which looks like a second
// set of words that does not exist. The duplicate entries came in when the
// typed words were added beside the number and presence words.
func TestAcceptedOperatorInputWordsAreListedOnce(t *testing.T) {
	seen := make(map[OperatorInputWord]int, len(acceptedOperatorInputWords))
	for index, word := range acceptedOperatorInputWords {
		if first, ok := seen[word]; ok {
			t.Fatalf("input word %q appears at positions %d and %d; the list must name each accepted word once, or the hint offered to authors repeats it", word, first, index)
		}
		seen[word] = index
	}
}
