package semantic

// Float64AtMost compares the two already-read binary floating-point values.
// This is not the product's exact-decimal operator evaluation. The caller
// owns type, absence and non-finite-value admission.
func Float64AtMost(value, limit float64) bool { return value <= limit }

// TruthIsFalse compares an already-read truth value. Absence is not a truth.
func TruthIsFalse(value bool) bool { return !value }

// TextNonEmpty compares an already-read text, without trimming or coercion.
func TextNonEmpty(value string) bool { return len(value) > 0 }
