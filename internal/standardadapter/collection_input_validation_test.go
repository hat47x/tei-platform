package standardadapter_test

import (
	"context"
	"strings"
	"testing"
)

// TestCollectionInputValidationRefusesImplicitCoercion fixes #8363's negative
// boundary with independent SQLite worlds: an undeclared attribute, a mismatched
// parent key, a missing required value, a null required value and a value of
// the wrong storage are named refusals, not silent coercion. The digest is
// irrelevant here because validation runs before any write; a non-empty value
// only satisfies the "caller must state a digest" check.
func TestCollectionInputValidationRefusesImplicitCoercion(t *testing.T) {
	writer, _ := openCollectionDatabase(t)
	adapter := newCollection(t, writer)

	cases := []struct {
		name string
		row  map[string]any
		want string
	}{
		{
			name: "unknown attribute",
			row: map[string]any{
				"school.enrollment.enrollment_id": int64(11),
				"school.enrollment.student_id":    int64(501),
				"school.enrollment.status":        "enrolled",
				"school.enrollment.unknown":       "x",
			},
			want: "does not declare",
		},
		{
			name: "parent key mismatch",
			row: map[string]any{
				"school.enrollment.enrollment_id": int64(11),
				"school.enrollment.course_id":     int64(2),
				"school.enrollment.student_id":    int64(501),
				"school.enrollment.status":        "enrolled",
			},
			want: "mismatched key",
		},
		{
			name: "missing required",
			row: map[string]any{
				"school.enrollment.enrollment_id": int64(11),
				"school.enrollment.status":        "enrolled",
			},
			want: "lacks required attribute school.enrollment.student_id",
		},
		{
			name: "null required",
			row: map[string]any{
				"school.enrollment.enrollment_id": int64(11),
				"school.enrollment.student_id":    nil,
				"school.enrollment.status":        "enrolled",
			},
			want: "null school.enrollment.student_id",
		},
		{
			name: "wrong storage",
			row: map[string]any{
				"school.enrollment.enrollment_id": "eleven",
				"school.enrollment.student_id":    int64(501),
				"school.enrollment.status":        "enrolled",
			},
			want: "storage int64",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct",
				detailInput("stated", []map[string]any{test.row}))
			if err == nil {
				t.Fatalf("an invalid detail row was accepted: %+v", test.row)
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error=%q, want it to contain %q", err, test.want)
			}
		})
	}
}

// TestCollectionInputValidationAllowsTheParentKeyToBeOmitted fixes the
// positive half: a row need not restate the parent key the save already names;
// the adapter supplies it, so omission is not a required-value violation.
func TestCollectionInputValidationAllowsTheParentKeyToBeOmitted(t *testing.T) {
	writer, _ := openCollectionDatabase(t)
	adapter := newCollection(t, writer)
	digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}
	_, err = adapter.Invoke(context.Background(), "school.enrollment.save_all_direct",
		detailInput(digest, []map[string]any{{
			"school.enrollment.enrollment_id": int64(11),
			"school.enrollment.student_id":    int64(501),
			"school.enrollment.status":        "enrolled",
		}}))
	if err != nil {
		t.Fatalf("a row that omits the parent key was refused: %v", err)
	}
}
