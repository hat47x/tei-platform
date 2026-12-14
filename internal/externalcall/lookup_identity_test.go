package externalcall

import "testing"

func TestLookupBindingCannotAuthorizeAnotherReceiver(t *testing.T) {
	contract := loadFixtureContract(t)
	binding := loadFixtureBinding(t)
	plan := buildOrderPlan(t, binding.BaseURL)
	prior := NewRecord(plan, Result{Outcome: OutcomeTransportError, Attempt: Attempt{Number: 1}}, mustTime(t))
	for _, tt := range []struct {
		name string
		edit func(*Binding)
	}{
		{"origin", func(b *Binding) { b.BaseURL = "http://127.0.0.1:18081" }},
		{"tenant", func(b *Binding) { b.DefaultHeaders = map[string]string{"X-Tenant": "B"} }},
		{"credential", func(b *Binding) { b.Credential = &Credential{Scheme: "bearer", Env: "OTHER_TOKEN"} }},
		{"lookup-path", func(b *Binding) { b.Lookup = &LookupBinding{Method: "GET", Path: "/other/{idempotencyKey}"} }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			other := loadFixtureBinding(t)
			tt.edit(&other)
			inquiry, err := BuildLookupPlan(contract, other, "createOrder", "K1")
			if err != nil {
				t.Fatal(err)
			}
			if Code(CheckLookupBinding(prior, true, inquiry)) != "LOOKUP_BINDING_MISMATCH" {
				t.Fatal("different binding was accepted")
			}
			record := NewLookupRecord(prior, true, inquiry, Result{Outcome: OutcomeLookupNotFound, Lookup: &LookupResult{Status: 404}}, mustTime(t))
			if record.RequestHash != "" {
				t.Fatal("different binding inquiry inherited send hash")
			}
			if _, err := CheckRerun([]Record{prior, record}, plan); Code(err) != "RERUN_REQUIRES_LOOKUP_RESULT" {
				t.Fatalf("different binding authorized resend: %v", err)
			}
		})
	}
	inquiry, err := BuildLookupPlan(contract, binding, "createOrder", "K1")
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckLookupBinding(prior, true, inquiry); err != nil {
		t.Fatal(err)
	}
	record := NewLookupRecord(prior, true, inquiry, Result{Outcome: OutcomeLookupNotFound, Lookup: &LookupResult{Status: 404}}, mustTime(t))
	if _, err := CheckRerun([]Record{prior, record}, plan); err != nil {
		t.Fatalf("matching inquiry refused: %v", err)
	}
	prior.BindingIdentity = ""
	if Code(CheckLookupBinding(prior, true, inquiry)) != "LOOKUP_BINDING_MISMATCH" {
		t.Fatal("legacy record inferred binding identity")
	}
}
