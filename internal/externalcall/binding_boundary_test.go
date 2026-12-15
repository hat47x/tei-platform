package externalcall

import "testing"

func TestBindingRejectsConflictingChannels(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(*Binding)
	}{
		{"userinfo", func(b *Binding) { b.BaseURL = "https://user:password@example.test" }},
		{"query", func(b *Binding) { b.BaseURL = "https://example.test?key=secret" }},
		{"fragment", func(b *Binding) { b.BaseURL = "https://example.test#fragment" }},
		{"relative", func(b *Binding) { b.BaseURL = "/api" }},
		{"non-http", func(b *Binding) { b.BaseURL = "ftp://example.test" }},
		{"bearer-key-collision", func(b *Binding) { b.Idempotency.Header = "authorization" }},
		{"custom-key-collision", func(b *Binding) {
			b.Credential = &Credential{Scheme: "api-key-header", Env: "TEST_SECRET", Header: "x-custom-key"}
			b.Idempotency.Header = "X-Custom-Key"
		}},
		{"custom-default-collision", func(b *Binding) {
			b.Credential = &Credential{Scheme: "api-key-header", Env: "TEST_SECRET", Header: "x-custom-key"}
			b.DefaultHeaders = map[string]string{"X-Custom-Key": "not-a-secret"}
		}},
		{"default-key-collision", func(b *Binding) {
			b.DefaultHeaders = map[string]string{"idempotency-key": "another-key"}
		}},
		{"duplicate-default", func(b *Binding) {
			b.DefaultHeaders = map[string]string{"X-Tenant": "A", "x-tenant": "B"}
		}},
		{"reserved-key", func(b *Binding) { b.Idempotency.Header = "Content-Length" }},
		{"invalid-key", func(b *Binding) { b.Idempotency.Header = "X Key" }},
		{"reserved-credential", func(b *Binding) {
			b.Credential = &Credential{Scheme: "api-key-header", Env: "TEST_SECRET", Header: "Host"}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := loadFixtureBinding(t)
			tt.edit(&b)
			if b.Validate() == nil {
				t.Fatal("ambiguous binding was accepted")
			}
		})
	}
}

func TestBindingAllowsIndependentChannels(t *testing.T) {
	b := loadFixtureBinding(t)
	b.BaseURL = "https://example.test/api"
	b.Credential = &Credential{Scheme: "api-key-header", Env: "TEST_SECRET", Header: "X-Custom-Key"}
	b.DefaultHeaders = map[string]string{"X-Tenant": "A"}
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
}
