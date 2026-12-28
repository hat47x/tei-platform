//go:build !tei_order_only && !tei_repair_only

package webcomposition

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/applicationview"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

func declaredCreateWorld() ir.World {
	attributes := []semantic.Attribute{
		{ID: "crm.contact.contact_id", Symbol: "contactId", TypeRef: "std.identifier", Required: true},
		{ID: "crm.contact.active", Symbol: "active", TypeRef: "std.boolean", Required: true},
		{ID: "crm.contact.owner", Symbol: "owner", TypeRef: "std.text", Required: true},
		{ID: "crm.contact.due", Symbol: "due", TypeRef: "std.date"},
		{ID: "crm.contact.met", Symbol: "met", TypeRef: "std.datetime"},
		{ID: "crm.contact.memo", Symbol: "memo", TypeRef: "std.text"},
	}
	interaction := &application.Interaction{}
	world := ir.World{
		Semantics: []semantic.Namespace{{ID: "crm", Data: []semantic.Data{{ID: "crm.contact", Attributes: attributes}}}},
		Persistence: []persistence.Mapping{{
			ID: "crm.contact", SemanticData: "crm.contact", PrimaryKey: []core.CanonicalID{"crm.contact.contact_id"},
		}},
	}
	for _, kind := range []semantic.DataEffectKind{semantic.DataEffectCreate, semantic.DataEffectUpdate} {
		capability := semantic.Capability{
			ID: core.CanonicalID("crm.contact_" + string(kind)), Effect: &semantic.DataEffect{Kind: kind, Data: "crm.contact"},
		}
		invoked := application.InteractionCommand{Capability: capability.ID}
		for _, attribute := range attributes {
			// The input name differs from the page's name for the item.
			name := "p_" + strings.ToLower(attribute.Symbol)
			capability.Inputs = append(capability.Inputs, semantic.Parameter{Name: core.LocalName(name), Type: attribute.TypeRef})
			invoked.Inputs = append(invoked.Inputs, application.CommandInputBinding{Name: name, Attribute: attribute.ID})
		}
		world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities, capability)
		interaction.Commands = append(interaction.Commands, invoked)
	}
	for _, attribute := range attributes {
		interaction.Items = append(interaction.Items, application.InteractionItem{Attribute: attribute.ID})
	}
	world.Applications = []application.Application{{ID: "crm_app", TimeZone: "America/New_York", SemanticUses: []core.CanonicalID{"crm"}, Patterns: []application.Pattern{{
		ID: "crm_app.contact", Kind: application.PatternRecord, Data: "crm.contact", Interaction: interaction,
	}}}}
	return world
}

type refuseCommand struct{}

func (refuseCommand) Authorize(context.Context, command.Request) error {
	return errors.New("rule-17 denies")
}

func TestDeclaredCreateStoresThePageValuesThroughTheHost(t *testing.T) {
	world := declaredCreateWorld()
	view, err := applicationview.Build(world, "crm_app", "crm_app.contact")
	if err != nil {
		t.Fatal(err)
	}
	page, err := applicationview.RenderHTML(view)
	if err != nil {
		t.Fatal(err)
	}
	const full = `{"contact_id":"C-1","active":"false","owner":"O-1","due":"2027-01-31","met":"2027-01-31T10:00","memo":" a\nb "}`
	var names map[string]string
	if err := json.Unmarshal([]byte(full), &names); err != nil {
		t.Fatal(err)
	}
	for name := range names {
		if !strings.Contains(page, `name="crm.contact.`+name+`"`) {
			t.Fatalf("the page has no item %s", name)
		}
	}

	for _, tc := range []struct {
		name, body    string
		capability    core.CanonicalID
		authorizer    command.Authorizer
		noCSRF        bool
		status        int
		code, message string
		stored        string // memo and due of the row; empty when nothing may be stored
	}{
		{name: "as shown", body: full, status: 200, stored: `" a\nb " due=2027-01-31 met=2027-01-31T15:00:00Z`},
		{name: "empty text and omitted date", body: strings.NewReplacer(`"due":"2027-01-31"`, `"due":""`, ` a\nb `, "").Replace(full), status: 200, stored: `"" no due met=2027-01-31T15:00:00Z`},
		{name: "an item left out", body: strings.Replace(full, `"due":"2027-01-31",`, "", 1), status: 422, code: "INVALID_REQUEST", message: "due"},
		{name: "null", body: strings.Replace(full, `"2027-01-31"`, "null", 1), status: 422, code: "INVALID_REQUEST", message: "due"},
		{name: "a truth that is no string", body: strings.Replace(full, `"false"`, "false", 1), status: 422, code: "INVALID_REQUEST", message: "active"},
		{name: "an item the create does not take", body: strings.Replace(full, "{", `{"vip":"x",`, 1), status: 422, code: "INVALID_REQUEST", message: "vip"},
		{name: "the whole attribute name", body: strings.Replace(full, "memo", "crm.contact.memo", 1), status: 422, code: "INVALID_REQUEST"},
		{name: "the input name instead of the item", body: strings.Replace(full, "memo", "p_memo", 1), status: 422, code: "INVALID_REQUEST"},
		{name: "empty key", body: strings.Replace(full, "C-1", "", 1), status: 422, code: "KEY_INCOMPLETE", message: "contact_id"},
		{name: "empty required item", body: strings.Replace(full, "O-1", "", 1), status: 422, code: "INVALID_REQUEST", message: "owner"},
		{name: "a stated offset", body: strings.Replace(full, "T10:00", "T10:00:00+09:00", 1), status: 200, stored: `" a\nb " due=2027-01-31 met=2027-01-31T10:00:00+09:00`},
		{name: "a time the zone repeats", body: strings.Replace(full, "2027-01-31T10:00", "2026-11-01T01:30", 1), status: 422, code: "INVALID_COMMAND_INPUT", message: "met"},
		{name: "no such day", body: strings.Replace(full, "01-31", "02-30", 1), status: 400, code: "INVALID_COMMAND_INPUT", message: "due: "},
		{name: "no JSON", body: "contact_id=C-1", status: 400, code: "INVALID_REQUEST"},
		{name: "the update of the same page", body: full, capability: "crm.contact_update", status: 422, code: "COMMAND_NOT_DECLARED"},
		{name: "not permitted", body: full, authorizer: refuseCommand{}, status: 403, code: "COMMAND_UNAUTHORIZED"},
		{name: "no CSRF", body: full, noCSRF: true, status: 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.capability == "" {
				tc.capability = "crm.contact_create"
			}
			if tc.authorizer == nil {
				tc.authorizer = command.ReferenceAuthorizer{}
			}
			store := command.NewMemoryStore()
			host, err := NewHost(Policy{Path: "/contacts", Method: "POST", ActionID: string(tc.capability), Providers: map[string]string{"p": "i"}}, Dependencies{
				VerifySession: func(*http.Request) (Principal, error) {
					return Principal{ProviderID: "p", Issuer: "i", Subject: "s", PrincipalID: "x"}, nil
				},
				VerifyCSRF: func(*http.Request, Principal) bool { return !tc.noCSRF },
				Authorize:  func(context.Context, Principal, string) (bool, error) { return true, nil },
				Audit:      func(AuditRecord) {},
				Invoke: DeclaredCreateHandler{Application: "crm_app", Pattern: "crm_app.contact", Capability: tc.capability, Keys: []core.CanonicalID{"crm.contact.contact_id"}, Invoker: command.Invoker{
					World: world, Authorizer: tc.authorizer,
					Executor: command.ReferenceDataExecutor{World: world, Store: store, KeyFields: []string{"p_contactid"}},
				}},
			})
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			host.ServeHTTP(w, httptest.NewRequest("POST", "/contacts", strings.NewReader(tc.body)))
			if w.Code != tc.status || strings.Contains(w.Body.String(), "rule-17") || strings.Contains(w.Body.String(), "2027-02-30") || strings.Contains(w.Body.String(), "2026-11-01") || strings.Contains(w.Body.String(), "p_due") {
				t.Fatalf("answer %d %s, want %d", w.Code, w.Body, tc.status)
			}
			if tc.code != "" || tc.status == 200 {
				var answer DeclaredUpdateAnswer
				if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(answer.Message, "p_") {
					t.Errorf("answer %+v names an input the page does not show", answer)
				}
				if answer.Code != tc.code || !strings.Contains(answer.Message, tc.message) || (answer.Status == "applied") != (tc.status == 200) {
					t.Fatalf("answer %+v, want code %q naming %q", answer, tc.code, tc.message)
				}
			}
			got := ""
			for _, record := range store.Records("crm.contact") {
				memo, _ := json.Marshal(record["p_memo"])
				got += string(memo)
				if due, stated := record["p_due"]; stated {
					got += " due=" + due
				} else {
					got += " no due"
				}
				if met, stated := record["p_met"]; stated {
					got += " met=" + met
				}
			}
			if got != tc.stored {
				t.Fatalf("stored %q, want %q", got, tc.stored)
			}
		})
	}
}
