//go:build !tei_order_only && !tei_repair_only

package webcomposition

import (
	"tei/internal/saveunit"
	"tei/reference/web-composition/logreason"
)

// LogReason is logreason.Describe with the save's failure codes and the
// undetermined permission.
func LogReason(err error) string {
	return logreason.Describe(err, func(err error) string {
		if err == ErrTargetPermissionUnavailable {
			return err.Error()
		}
		if saved, ok := err.(*saveunit.SaveError); ok {
			return saved.Code
		}
		return ""
	})
}
