package operations

// Independent acceptance tests for B1-B4. Expected values come only from the
// handwritten expectations fixed before the repair. Synthetic data only.

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// ---- B1 ----

// kiImmutableWorld is contractWorld plus one required immutable attribute.
func kiImmutableWorld() ir.World {
	w := writeContractWorld()
	w.Semantics[0].Data[0].Attributes = append(w.Semantics[0].Data[0].Attributes,
		semantic.Attribute{ID: "sales.customer.code", Symbol: "code", TypeRef: "std.identifier", Required: true, Immutable: true})
	w.Persistence[0].Columns = append(w.Persistence[0].Columns, persistence.ColumnMapping{
		Attribute: "sales.customer.code", Column: "code", Storage: persistence.StorageVarchar, Nullability: persistence.Required})
	return w
}

func kiHasSlot(names []string, want string) bool {
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}

func TestKiB1CreateAsksRequiredImmutable(t *testing.T) {
	const op = "app.create.sales.customer"
	s, err := StartDialogueSession(kiImmutableWorld(), "app", op, "natural-language")
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	t.Logf("create remaining at start=%v", s.Remaining)
	if !kiHasSlot(s.Remaining, "code") {
		t.Errorf("B1: create dialogue does not ask the required immutable attribute code; remaining=%v", s.Remaining)
	}
	plan, err := BuildDialogueTurnPlan(kiImmutableWorld(), "app", op, "natural-language")
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	asked := false
	for _, turn := range plan.Turns {
		if turn.Kind == "ask" && turn.Slot == "code" {
			asked = true
		}
	}
	if !asked {
		t.Errorf("B1: turn plan has no ask turn for code: %+v", plan.Turns)
	}
	// Answer every other slot: the conversation must not be complete.
	for _, kv := range [][2]string{{"customer_id", "1"}, {"name", "n"}} {
		b, err := s.Answer(kv[0], kv[1])
		if err != nil || !b.Accepted {
			t.Fatalf("fixture: answer %s: %v %+v", kv[0], err, b)
		}
	}
	if s.Complete() || s.Inputs != nil {
		t.Errorf("B1: complete=%v with code unanswered, inputs=%v; want complete=false", s.Complete(), s.Inputs)
	}
	b, err := s.Answer("code", "C-1")
	if err != nil || !b.Accepted {
		t.Errorf("B1: the answer for code was not accepted: err=%v binding=%+v", err, b)
	}
	if !s.Complete() || s.Inputs["code"] != "C-1" {
		t.Errorf("B1: after answering code: complete=%v inputs=%v", s.Complete(), s.Inputs)
	}
}

func TestKiB1ControlUpdateDoesNotAskImmutable(t *testing.T) {
	s, err := StartDialogueSession(kiImmutableWorld(), "app", "app.update.sales.customer", "natural-language")
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	t.Logf("update remaining=%v", s.Remaining)
	if kiHasSlot(s.Remaining, "code") {
		t.Errorf("B1 control: update asks the immutable attribute: %v", s.Remaining)
	}
	if !kiHasSlot(s.Remaining, "name") || !kiHasSlot(s.Remaining, "customer_id") {
		t.Errorf("B1 control: update lost its ordinary slots: %v", s.Remaining)
	}
}

// ---- B2 ----

func kiCommandPattern(id, capability string, commands ...application.InteractionCommand) application.Pattern {
	p := application.Pattern{ID: core.CanonicalID(id), Kind: application.PatternCommand, Capability: core.CanonicalID(capability)}
	if len(commands) > 0 {
		p.Interaction = &application.Interaction{Commands: commands}
	}
	return p
}

func kiCommand(capability, route string) application.InteractionCommand {
	c := application.InteractionCommand{Capability: core.CanonicalID(capability)}
	if route != "" {
		c.Bindings = []application.InteractionBinding{{Entry: "http-api", Route: route, Method: "post", BodyFormat: "json", SecretRef: "cred" + route[1:]}}
	}
	return c
}

// kiOverrideWorld: app's create is overridden by app.register (own), and another
// application declares a command pattern for the same capability with /foreign.
// The other application is listed FIRST so that a first-match search sees it.
func kiOverrideWorld(own, foreign string) ir.World {
	const capability = "sales.customer.register"
	w := contractWorld()
	var ownCommands []application.InteractionCommand
	if own != "" {
		ownCommands = append(ownCommands, kiCommand(capability, own))
	}
	w.Applications[0].Patterns = []application.Pattern{kiCommandPattern("app.register", capability, ownCommands...)}
	if foreign != "" {
		other := application.Application{ID: "aaa_other", SemanticUses: []core.CanonicalID{"sales"},
			Patterns: []application.Pattern{kiCommandPattern("aaa_other.register", capability, kiCommand(capability, foreign))}}
		w.Applications = append([]application.Application{other}, w.Applications...)
	}
	return w
}

// kiCheckRoute checks both readings (operation-api and dialogue channel).
func kiCheckRoute(t *testing.T, w ir.World, app, op core.CanonicalID, wantRoute string) {
	t.Helper()
	api, err := BuildOperationAPI(w, app, op)
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	channel, err := BuildDialogueChannel(w, app, op)
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	var routes []string
	for r := range api.Paths {
		routes = append(routes, r)
	}
	http := channelProjection(t, channel, "http-api")
	t.Logf("origin=%s overriddenBy=%q paths=%v transport=%s/%s channelRoute=%q method=%q", api.XTeiOperation.Origin, api.XTeiOperation.OverriddenBy, routes, api.XTeiTransport.Binding, api.XTeiTransport.Security, http.Route, http.Method)
	if wantRoute == "" {
		if len(api.Paths) != 0 || api.XTeiTransport.Binding != "not-derived" || api.XTeiTransport.Security != "not-derived" {
			t.Errorf("operation-api: want no route, got paths=%v transport=%s security=%s", routes, api.XTeiTransport.Binding, api.XTeiTransport.Security)
		}
		if http.Route != "" || http.Method != "" {
			t.Errorf("dialogue channel: want no route, got %q %q", http.Route, http.Method)
		}
		return
	}
	if len(routes) != 1 || routes[0] != wantRoute || api.XTeiTransport.Security != "cred"+wantRoute[1:] {
		t.Errorf("operation-api: want only %s, got paths=%v security=%s", wantRoute, routes, api.XTeiTransport.Security)
	}
	if http.Route != wantRoute || http.Method != "post" {
		t.Errorf("dialogue channel: want %s post, got %q %q", wantRoute, http.Route, http.Method)
	}
}

func kiRequireOverridden(t *testing.T, w ir.World, by string) {
	t.Helper()
	contract, err := BuildOperationContract(w, "app", "app.create.sales.customer")
	if err != nil || contract.Origin != "overridden" || contract.OverriddenBy != by {
		t.Fatalf("fixture: not overridden by %s: %v origin=%s by=%s", by, err, contract.Origin, contract.OverriddenBy)
	}
}

func TestKiB2OverriddenWithoutRouteDoesNotBorrow(t *testing.T) {
	w := kiOverrideWorld("", "/foreign")
	kiRequireOverridden(t, w, "app.register")
	kiCheckRoute(t, w, "app", "app.create.sales.customer", "")
}

func TestKiB2OverriddenUsesOwnRouteOverForeign(t *testing.T) {
	w := kiOverrideWorld("/own", "/foreign")
	kiRequireOverridden(t, w, "app.register")
	kiCheckRoute(t, w, "app", "app.create.sales.customer", "/own")
}

func TestKiB2ControlOverriddenOwnRoute(t *testing.T) {
	w := kiOverrideWorld("/own", "")
	kiRequireOverridden(t, w, "app.register")
	kiCheckRoute(t, w, "app", "app.create.sales.customer", "/own")
}

func TestKiB2ControlOverriddenNoRouteAnywhere(t *testing.T) {
	w := kiOverrideWorld("", "")
	kiRequireOverridden(t, w, "app.register")
	kiCheckRoute(t, w, "app", "app.create.sales.customer", "")
}

// ---- B3 ----

func kiMultiCommandWorld(commands ...application.InteractionCommand) ir.World {
	w := contractWorld()
	w.Applications[0].Patterns = []application.Pattern{kiCommandPattern("app.register", "sales.customer.register", commands...)}
	return w
}

func TestKiB3OverriddenIgnoresOtherCapabilityCommandRoute(t *testing.T) {
	w := kiMultiCommandWorld(kiCommand("sales.customer.rename", "/rename"), kiCommand("sales.customer.register", "/register"))
	kiCheckRoute(t, w, "app", "app.create.sales.customer", "/register")
}

func TestKiB3OverriddenOnlyOtherCapabilityHasRoute(t *testing.T) {
	w := kiMultiCommandWorld(kiCommand("sales.customer.rename", "/rename"), kiCommand("sales.customer.register", ""))
	kiCheckRoute(t, w, "app", "app.create.sales.customer", "")
}

func TestKiB3ControlSameCapabilityFirst(t *testing.T) {
	w := kiMultiCommandWorld(kiCommand("sales.customer.register", "/register"), kiCommand("sales.customer.rename", "/rename"))
	kiCheckRoute(t, w, "app", "app.create.sales.customer", "/register")
}

// Named transition operation (basis declared:<pattern>) with two commands.
func TestKiB3NamedTransitionIgnoresOtherCapabilityCommandRoute(t *testing.T) {
	w := outcomeNamedActionOperationWorld()
	for i := range w.Applications[0].Patterns {
		if w.Applications[0].Patterns[i].ID == "order_entry.approve_order" {
			w.Applications[0].Patterns[i].Interaction = &application.Interaction{Commands: []application.InteractionCommand{
				kiCommand("sales.order.cancel", "/wrong"), kiCommand("sales.order.approve", "/right"),
			}}
		}
	}
	kiCheckRoute(t, w, "order_entry", "order_entry.approve_order", "/right")
}

// ---- B4 ----

func kiCLI(t *testing.T, w ir.World, app, op core.CanonicalID, wantBinding string) (ChannelProjection, error) {
	t.Helper()
	channel, err := BuildDialogueChannel(w, app, op)
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	if channel.Binding != wantBinding {
		t.Fatalf("fixture: %s binding=%q want %q", op, channel.Binding, wantBinding)
	}
	cli := channelProjection(t, channel, "cli")
	t.Logf("%s binding=%s cli support=%s name=%q", op, channel.Binding, cli.Support, cli.Name)
	_, sessionErr := StartDialogueSession(w, app, op, "cli")
	return cli, sessionErr
}

func TestKiB4OrdinaryUpdateSharingTransitionCapabilityIsUnsupported(t *testing.T) {
	cli, sessionErr := kiCLI(t, outcomeNamedActionOperationWorld(), "order_entry", "order_entry.update.sales.order", "sales.order.approve")
	if cli.Support != "unsupported" {
		t.Errorf("B4: cli support=%q name=%q; want unsupported", cli.Support, cli.Name)
	}
	if sessionErr == nil {
		t.Errorf("B4: a cli dialogue session was started for the ordinary update")
	}
}

// The same capability, updated through an application that declares no transition.
func TestKiB4OtherApplicationSharingTransitionCapabilityIsUnsupported(t *testing.T) {
	w := outcomeNamedActionOperationWorld()
	other := w.Applications[0]
	other.ID = "back_office"
	other.Patterns = []application.Pattern{{
		ID: "back_office.order_actions", Kind: application.PatternRecord, Data: "sales.order",
		Interaction: &application.Interaction{Commands: []application.InteractionCommand{{Capability: "sales.order.approve"}}},
	}}
	w.Applications = append(w.Applications, other)
	cli, sessionErr := kiCLI(t, w, "back_office", "back_office.update.sales.order", "sales.order.approve")
	if cli.Support != "unsupported" {
		t.Errorf("B4: cli support=%q name=%q; want unsupported", cli.Support, cli.Name)
	}
	if sessionErr == nil {
		t.Errorf("B4: a cli dialogue session was started for the other application's update")
	}
}

// Unrelated capability on other data, in the same World that declares transitions.
func TestKiB4ControlUnrelatedCapabilityStaysDerived(t *testing.T) {
	w := outcomeNamedActionOperationWorld()
	w.Semantics[0].Data = append(w.Semantics[0].Data, semantic.Data{ID: "sales.note",
		Attributes: []semantic.Attribute{
			{ID: "sales.note.note_id", Symbol: "noteId", TypeRef: "std.text"},
			{ID: "sales.note.body", Symbol: "body", TypeRef: "std.text"},
		},
		CandidateKeys: []semantic.CandidateKey{{ID: "sales.note.key", Symbol: "key", Attributes: []core.CanonicalID{"sales.note.note_id"}}},
	})
	w.Semantics[0].Capabilities = append(w.Semantics[0].Capabilities, semantic.Capability{
		ID: "sales.note.edit", Inputs: []semantic.Parameter{{Name: "note", Type: "sales.note"}},
		Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.note"},
	})
	w.Persistence = append(w.Persistence, persistence.Mapping{ID: "sales_core.note", Database: "sales_core", SemanticData: "sales.note", Table: "notes",
		PrimaryKey: []core.CanonicalID{"sales.note.note_id"},
		Columns: []persistence.ColumnMapping{
			{Attribute: "sales.note.note_id", Column: "note_id", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
			{Attribute: "sales.note.body", Column: "body", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
		}})
	w.Databases[0].Contracts = append(w.Databases[0].Contracts, database.Contract{ID: "sales_core.note", Version: database.ContractVersion{Major: 1},
		Reads: []core.CanonicalID{"sales.note"}, Writes: []core.CanonicalID{"sales.note.body"}})
	w.Applications[0].Databases[0].RequiredContracts = append(w.Applications[0].Databases[0].RequiredContracts,
		database.ContractRequirement{ContractID: "sales_core.note", CompatibleMajor: 1})
	w.Applications[0].Patterns = append(w.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.note_record", Kind: application.PatternRecord, Data: "sales.note",
		Interaction: &application.Interaction{Commands: []application.InteractionCommand{{Capability: "sales.note.edit"}}},
	})
	cli, sessionErr := kiCLI(t, w, "order_entry", "order_entry.update.sales.note", "sales.note.edit")
	if cli.Support != "derived" || sessionErr != nil {
		t.Errorf("B4 control: cli support=%q sessionErr=%v; want derived", cli.Support, sessionErr)
	}
}
