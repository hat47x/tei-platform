package validationgenadapter

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseAnswersRejectsDuplicateElements(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want map[string]string
		err  string
	}{
		{"single", "rule:satisfied\n", map[string]string{"rule": "satisfied"}, ""},
		{"distinct elements", "a:satisfied\nb:undecided\n", map[string]string{"a": "satisfied", "b": "undecided"}, ""},
		{"CRLF and blanks", "\r\nrule:satisfied\r\n \r\n", map[string]string{"rule": "satisfied"}, ""},
		{"colon in element", "scope:rule:satisfied\n", map[string]string{"scope:rule": "satisfied"}, ""},
		{"wrong then right", "rule:wrong\nrule:satisfied\n", nil, "more than one answer"},
		{"right then wrong", "rule:satisfied\nrule:wrong\n", nil, "more than one answer"},
		{"same answer twice", "rule:satisfied\r\nrule:satisfied\n", nil, "more than one answer"},
		{"nonadjacent duplicate", "a:satisfied\nb:undecided\na:satisfied\n", nil, "more than one answer"},
		{"invalid line", "rule\n", nil, "not element:answer"},
		{"empty output", "\n \r\n", nil, "no answer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseAnswers([]byte(tc.raw))
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) || got != nil {
					t.Fatalf("parseAnswers = %v, %v; want nil answers and error containing %q", got, err, tc.err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("parseAnswers = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}
