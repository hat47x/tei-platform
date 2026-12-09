package operations

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
)

// The three projections that take -application and answer with a document
// (integration-surface, event-envelope, data-linkage) narrow their answer by
// the named application. An unknown name yields an empty document, which a
// reader cannot tell apart from "declared but reaches nothing here". Each
// document therefore carries applicationFound: true when the Workspace
// declares the name, false when it does not, and the field is absent when no
// filter was given, because without a filter the projection does not answer an
// application question at all. Whether an unknown name should instead fail the
// command is a separate, version-requiring decision this field does not make.
//
// The expectations below are written from that contract, not from the code:
// the declared name is the one the shipped example declares (order_entry in
// examples/xtea-lowcode), and the unknown name is one this test made up.

const (
	applicationFoundDeclared = "order_entry"
	applicationFoundUnknown  = "application.nobody.declared"
)

func TestIntegrationSurfaceNamesTheFoundApplication(t *testing.T) {
	surface, err := IntegrationSurfaceWorkspace("../../examples/xtea-lowcode", applicationFoundDeclared)
	if err != nil {
		t.Fatalf("derive for the declared application: %v", err)
	}
	if surface.ApplicationFound == nil {
		t.Fatal("a filtered answer states whether the application is declared")
	}
	if !*surface.ApplicationFound {
		t.Fatalf("applicationFound=false for the declared %s", applicationFoundDeclared)
	}
	if surface.Application != applicationFoundDeclared {
		t.Fatalf("application=%q, want the requested name echoed", surface.Application)
	}
}

func TestIntegrationSurfaceSaysAnUnknownApplicationIsNotDeclared(t *testing.T) {
	surface, err := IntegrationSurfaceWorkspace("../../examples/xtea-lowcode", applicationFoundUnknown)
	if err != nil {
		t.Fatalf("an unknown application is an empty answer, not an error: %v", err)
	}
	if surface.ApplicationFound == nil {
		t.Fatal("a filtered answer states whether the application is declared")
	}
	if *surface.ApplicationFound {
		t.Fatalf("applicationFound=true for the undeclared %s", applicationFoundUnknown)
	}
	// The document stays a valid answer: zero counts, no connections.
	if len(surface.Connections) != 0 {
		t.Fatalf("connections=%d, want none for an undeclared application", len(surface.Connections))
	}
	if surface.Declarations.EffectRules != 0 {
		t.Fatalf("effectRules=%d, want 0 for an undeclared application", surface.Declarations.EffectRules)
	}
	// The false must survive encoding: an omitted field would leave the reader
	// exactly where it was.
	encoded, err := json.Marshal(surface)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"applicationFound":false`) {
		t.Fatalf("the encoded document does not carry applicationFound:false: %s", encoded)
	}
}

func TestIntegrationSurfaceOmitsTheFieldWithoutAFilter(t *testing.T) {
	// The zero World declares no application, and no filter is given, so the
	// answer must not carry the field at all.
	surface := DeriveIntegrationSurface(ir.World{}, "")
	if surface.ApplicationFound != nil {
		t.Fatal("without a filter the projection does not answer an application question")
	}
	encoded, err := json.Marshal(surface)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "applicationFound") {
		t.Fatalf("applicationFound appears although no filter was given: %s", encoded)
	}
}

func TestEventEnvelopeNamesTheFoundApplication(t *testing.T) {
	surface, err := EventEnvelopeWorkspace("../../examples/xtea-lowcode", applicationFoundDeclared)
	if err != nil {
		t.Fatalf("derive for the declared application: %v", err)
	}
	if surface.ApplicationFound == nil {
		t.Fatal("a filtered answer states whether the application is declared")
	}
	if !*surface.ApplicationFound {
		t.Fatalf("applicationFound=false for the declared %s", applicationFoundDeclared)
	}
}

func TestEventEnvelopeSaysAnUnknownApplicationIsNotDeclared(t *testing.T) {
	surface, err := EventEnvelopeWorkspace("../../examples/xtea-lowcode", applicationFoundUnknown)
	if err != nil {
		t.Fatalf("an unknown application is an empty answer, not an error: %v", err)
	}
	if surface.ApplicationFound == nil {
		t.Fatal("a filtered answer states whether the application is declared")
	}
	if *surface.ApplicationFound {
		t.Fatalf("applicationFound=true for the undeclared %s", applicationFoundUnknown)
	}
	if len(surface.Events) != 0 {
		t.Fatalf("events=%d, want none for an undeclared application", len(surface.Events))
	}
	encoded, err := json.Marshal(surface)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"applicationFound":false`) {
		t.Fatalf("the encoded document does not carry applicationFound:false: %s", encoded)
	}
}

func TestEventEnvelopeOmitsTheFieldWithoutAFilter(t *testing.T) {
	surface, err := EventEnvelopeWorkspace("../../examples/xtea-lowcode", "")
	if err != nil {
		t.Fatalf("derive without a filter: %v", err)
	}
	if surface.ApplicationFound != nil {
		t.Fatal("without a filter the projection does not answer an application question")
	}
	encoded, err := json.Marshal(surface)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "applicationFound") {
		t.Fatalf("applicationFound appears although no filter was given: %s", encoded)
	}
}

func TestDataLinkageNamesTheFoundApplication(t *testing.T) {
	surface, err := DataLinkageWorkspace("../../examples/xtea-lowcode", applicationFoundDeclared)
	if err != nil {
		t.Fatalf("derive for the declared application: %v", err)
	}
	if surface.ApplicationFound == nil {
		t.Fatal("a filtered answer states whether the application is declared")
	}
	if !*surface.ApplicationFound {
		t.Fatalf("applicationFound=false for the declared %s", applicationFoundDeclared)
	}
}

func TestDataLinkageSaysAnUnknownApplicationIsNotDeclared(t *testing.T) {
	surface, err := DataLinkageWorkspace("../../examples/xtea-lowcode", applicationFoundUnknown)
	if err != nil {
		t.Fatalf("an unknown application is an empty answer, not an error: %v", err)
	}
	if surface.ApplicationFound == nil {
		t.Fatal("a filtered answer states whether the application is declared")
	}
	if *surface.ApplicationFound {
		t.Fatalf("applicationFound=true for the undeclared %s", applicationFoundUnknown)
	}
	if len(surface.Links) != 0 {
		t.Fatalf("links=%d, want none for an undeclared application", len(surface.Links))
	}
	encoded, err := json.Marshal(surface)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"applicationFound":false`) {
		t.Fatalf("the encoded document does not carry applicationFound:false: %s", encoded)
	}
}

func TestDataLinkageOmitsTheFieldWithoutAFilter(t *testing.T) {
	surface, err := DataLinkageWorkspace("../../examples/xtea-lowcode", "")
	if err != nil {
		t.Fatalf("derive without a filter: %v", err)
	}
	if surface.ApplicationFound != nil {
		t.Fatal("without a filter the projection does not answer an application question")
	}
	encoded, err := json.Marshal(surface)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "applicationFound") {
		t.Fatalf("applicationFound appears although no filter was given: %s", encoded)
	}
}

// TestDeclaredApplicationWithNoResultsIsStillFound pins which input answers
// the question: applicationFound is read from the Workspace's application
// declarations, not from the size of the derived result. A World that declares
// an application which reaches no capability, pattern or database alias must
// answer true with empty content — a future change that derives the answer
// from result counts would flip this and be caught here.
func TestDeclaredApplicationWithNoResultsIsStillFound(t *testing.T) {
	// The World declares one application whose semantic uses name a namespace
	// that does not exist, so nothing can be derived from it.
	world := ir.World{
		Applications: []application.Application{{
			ID:           "declared.empty",
			SemanticUses: []core.CanonicalID{"namespace.not.declared"},
		}},
	}

	surface := DeriveIntegrationSurface(world, "declared.empty")
	if surface.ApplicationFound == nil || !*surface.ApplicationFound {
		t.Fatalf("integration-surface: applicationFound=%v, want true for a declared application with no results", surface.ApplicationFound)
	}
	if len(surface.Connections) != 0 || surface.Declarations.EffectRules != 0 {
		t.Fatalf("integration-surface: the declared-but-empty application must yield empty content, got connections=%d effectRules=%d",
			len(surface.Connections), surface.Declarations.EffectRules)
	}

	envelope := DeriveEventEnvelopeSurface(world, "declared.empty")
	if envelope.ApplicationFound == nil || !*envelope.ApplicationFound {
		t.Fatalf("event-envelope: applicationFound=%v, want true for a declared application with no results", envelope.ApplicationFound)
	}
	if len(envelope.Events) != 0 || envelope.Declarations.Patterns != 0 {
		t.Fatalf("event-envelope: the declared-but-empty application must yield empty content, got events=%d patterns=%d",
			len(envelope.Events), envelope.Declarations.Patterns)
	}

	linkage := DeriveDataLinkageSurface(world, "declared.empty")
	if linkage.ApplicationFound == nil || !*linkage.ApplicationFound {
		t.Fatalf("data-linkage: applicationFound=%v, want true for a declared application with no results", linkage.ApplicationFound)
	}
	if len(linkage.Links) != 0 {
		t.Fatalf("data-linkage: the declared-but-empty application must yield no links, got %d", len(linkage.Links))
	}
	// The declaration count says the declared application was examined: it
	// reached no alias, and the count names it as read rather than skipping it.
	if linkage.Declarations.Applications != 1 {
		t.Fatalf("data-linkage: applications=%d, want 1 (the declared application was examined)", linkage.Declarations.Applications)
	}
}
