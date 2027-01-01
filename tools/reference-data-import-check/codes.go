package dataimportcheck

// The finding codes are a contract: a caller branches on them and a reader
// treats them as something that can be returned. They were written as string
// literals in two tools, which meant a typo in one produced a code the other
// reader never matched, and no place named the set.
//
// They are constants here, in the package that reads a file against a
// semantic.Data, and other tools import this set instead of restating it. The
// names are the existing vocabulary rather than a new one: renaming them would
// break every caller for a cosmetic gain.
const (
	// CodeUnknownColumn means the header named a column the Data does not
	// declare.
	CodeUnknownColumn = "unknown-column"
	// CodeDuplicateColumn means the header named the same declared attribute
	// twice.
	CodeDuplicateColumn = "duplicate-column"
	// CodeDeclaredColumnMissing means the Data declares an attribute the header
	// does not carry.
	CodeDeclaredColumnMissing = "declared-column-missing"
	// CodeMissingKeyColumn means the Data's key attributes are not all present
	// as columns, so no row can be keyed.
	CodeMissingKeyColumn = "missing-key-column"
	// CodeFieldCountMismatch means a row's field count differs from the
	// header's.
	CodeFieldCountMismatch = "field-count-mismatch"
	// CodeMissingKeyValue means a key cell of a row is absent.
	CodeMissingKeyValue = "missing-key-value"
	// CodeDuplicateKeyOfRow is the prefix of "duplicate-key-of-row-N", which
	// names the first row that used the key.
	CodeDuplicateKeyOfRow = "duplicate-key-of-row"
	// CodeAmbiguousIdentityKey means the Data declares several candidate keys and
	// nothing says which one identifies a row, so no row is keyed.
	CodeAmbiguousIdentityKey = "ambiguous-identity-key"
	// CodeTypeMismatch means a present cell does not fit its declared type.
	CodeTypeMismatch = "type-mismatch"
	// CodeReferenceTargetMissing means a declared reference target was not
	// resolved. It is only produced by the batch reader, which checks
	// references; the shape check does not.
	CodeReferenceTargetMissing = "reference-target-missing"
)

// DuplicateKeyCode names the row that first used a duplicated key. The row
// number is part of the code so a reader can go to that row; it is built by this
// function so the format is in one place.
//
// The code is exactly "duplicate-key-of-row-N", the spelling callers already
// match, so the prefix constant and this function agree by construction.
func DuplicateKeyCode(firstRow int) string {
	return CodeDuplicateKeyOfRow + "-" + itoa(firstRow)
}

// itoa formats a small positive row number without pulling strconv into a file
// whose job is the vocabulary.
func itoa(value int) string {
	if value <= 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for value > 0 {
		i--
		digits[i] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[i:])
}
