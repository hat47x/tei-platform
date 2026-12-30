package command

import (
	"context"
	"strings"
	"testing"
)

func TestReferenceDataExecutorRefusesTypedExpectedVersionAndNullState(t *testing.T) {
	version := "7"
	cases := []struct {
		name    string
		request Request
	}{
		{
			name: "business version",
			request: Request{
				Application: "order_entry", Pattern: "order_entry.order_record", Capability: "sales.submit",
				ExpectedVersion: &version,
			},
		},
		{
			name: "NULL expected state",
			request: Request{
				Application: "order_entry", Pattern: "order_entry.order_record", Capability: "sales.submit",
				ExpectedState: map[string]*string{"order_id": nil},
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			executor := ReferenceDataExecutor{World: commandWorld(), Store: NewMemoryStore()}
			_, err := executor.Execute(context.Background(), test.request)
			if err == nil || !strings.Contains(err.Error(), "does not compare expected state or business version") {
				t.Fatalf("err=%v, expected the reference store to refuse the precondition", err)
			}
		})
	}
}
