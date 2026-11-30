package main

import (
	"reflect"
	"testing"
)

// The baseline declares `shipped_on` as the reference persistence does (optional
// varchar). A test that needs it to be a `date` column says so, and the statement
// must carry the test's type once, not both.
func TestMergeOrderLinesColumnsLetsAnExtraReplaceTheBaselineColumn(t *testing.T) {
	baseline := []string{
		"order_line_id bigint primary key",
		"shipped_on varchar",
		"unit_price numeric(12,2) not null",
	}
	for _, tc := range []struct {
		name  string
		extra []string
		want  []string
	}{
		{
			name:  "the baseline alone",
			extra: nil,
			want:  baseline,
		},
		{
			name:  "a type the test needs",
			extra: []string{"shipped_on date not null"},
			want: []string{
				"order_line_id bigint primary key",
				"shipped_on date not null",
				"unit_price numeric(12,2) not null",
			},
		},
		{
			name:  "another column is added after",
			extra: []string{"shipped_on date", "deadline_on date"},
			want: []string{
				"order_line_id bigint primary key",
				"shipped_on date",
				"unit_price numeric(12,2) not null",
				"deadline_on date",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := mergeOrderLinesColumns(baseline, tc.extra)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("columns=%v, want %v", got, tc.want)
			}
			for i := range got {
				for j := i + 1; j < len(got); j++ {
					if got[i] == got[j] {
						t.Fatalf("column %q is declared twice: %v", got[i], got)
					}
				}
			}
		})
	}
}
