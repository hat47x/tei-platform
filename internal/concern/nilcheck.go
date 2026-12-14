package concern

import "reflect"

// isNilValue reports whether a value stored in an interface is a typed nil:
// a non-nil interface whose dynamic value is nil (a nil pointer, map, slice,
// function, channel or interface).
//
// A nil handler or transaction that is only nil behind an interface passes the
// plain `== nil` check and then panics when called. The chain refuses those at
// declaration or boundary time instead of running a declaration that cannot run.
func isNilValue(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Interface, reflect.Chan:
		return reflected.IsNil()
	default:
		return false
	}
}
