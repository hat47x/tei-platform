package migration

import "fmt"

// instructionProseIsCarried reports whether the declaration's block reader can
// carry this prose unchanged. It mirrors the reader's rule rather than
// inventing a different one: a single or double quote opens a quoted run, and a
// backslash escapes the next character inside one. A run still open at the end
// is what makes the reader report "unterminated raw block".
//
// The check exists because a rendered declaration must read back. Prose with an
// unpaired quote (an apostrophe in "the owner's decision", for example) would
// render a block the reader stops in the middle of, so the renderer refuses it
// by name instead of writing it.
func instructionProseIsCarried(prose string) error {
	var quote byte
	escaped := false
	for i := 0; i < len(prose); i++ {
		c := prose[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
		}
	}
	if quote != 0 {
		return fmt.Errorf("the prose leaves a %q quote open, so the declaration would not read back; close the quote or remove it", string(quote))
	}
	return nil
}
