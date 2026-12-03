package main

import (
	"embed"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"tei/internal/studiohost"
)

//go:embed assets
var assets embed.FS

type workspaces []string

func (w *workspaces) String() string { return strings.Join(*w, ",") }
func (w *workspaces) Set(value string) error {
	*w = append(*w, value)
	return nil
}

// StudioBridge is a Wails-only surface. Semantics and authorization are not
// reimplemented here; the preconfigured read-only host is the sole delegate.
// Keep the exported method set intentionally small.
type StudioBridge struct {
	host *studiohost.ReadOnly
	// save is the one-cell Source change. It is nil-safe: without a
	// -source-write-grant every Accept is refused as not configured.
	save *studioSourceSave
}

// PlanRequiredCellChange asks the selected Inspector Provider for a one-cell
// required change at the caller's previous snapshot and returns the Shared
// Acceptance Review. Nothing is written.
func (b *StudioBridge) PlanRequiredCellChange(workspaceID, dataID, attributeID, snapshotFingerprint string, required bool) RequiredCellChangeResponse {
	return sourceSaveOf(b).Plan(workspaceID, dataID, attributeID, snapshotFingerprint, required)
}

// AcceptRequiredCellChange saves a reviewed candidate through Shared
// Acceptance after re-checking Workspace, Provider, snapshot and Writer Grant.
func (b *StudioBridge) AcceptRequiredCellChange(workspaceID, candidateFingerprint, reviewFingerprint string) RequiredCellAcceptanceResponse {
	return sourceSaveOf(b).Accept(workspaceID, candidateFingerprint, reviewFingerprint)
}

// LookupRequiredCellChange is the result inquiry for an Accept whose outcome
// is unknown. It never writes.
func (b *StudioBridge) LookupRequiredCellChange(workspaceID, candidateFingerprint string) RequiredCellAcceptanceResponse {
	return sourceSaveOf(b).Lookup(workspaceID, candidateFingerprint)
}

func sourceSaveOf(b *StudioBridge) *studioSourceSave {
	if b.save == nil {
		b.save = &studioSourceSave{host: b.host, pending: map[pendingKey]*pendingChange{}}
	}
	return b.save
}

func (b *StudioBridge) ListWorkspaces() studiohost.ListResponse {
	return b.host.ListWorkspaces()
}
func (b *StudioBridge) CatalogWorkspace(workspaceID, namespace string) studiohost.CatalogResponse {
	return b.host.CatalogWorkspace(workspaceID, namespace)
}
func (b *StudioBridge) ValidateWorkspace(workspaceID string) studiohost.ValidationResponse {
	return b.host.ValidateWorkspace(workspaceID)
}
func (b *StudioBridge) InspectSubject(workspaceID, kind, subjectID string) studiohost.InspectionResponse {
	return b.host.InspectSubject(workspaceID, kind, subjectID)
}

// InspectSubjectAtSnapshot is a read-only freshness check for an earlier
// Inspect result. It neither verifies raw Source bytes nor authorizes a save.
func (b *StudioBridge) InspectSubjectAtSnapshot(workspaceID, kind, subjectID, expectedSnapshotFingerprint string) studiohost.InspectionResponse {
	return b.host.InspectSubjectAtSnapshot(workspaceID, kind, subjectID, expectedSnapshotFingerprint)
}

func (b *StudioBridge) ObserveXead(workspaceID, relativePath string) studiohost.XeadObservationResponse {
	return b.host.ObserveXead(workspaceID, relativePath)
}

// OpenShoDocument relays a draft the TEI projection produced into the real SHO
// document CLI and returns the document state it reports. The Studio does not
// edit, save or interpret the document: it shows what the consumer's own tool
// said. Save is deliberately absent from this surface.
func (b *StudioBridge) OpenShoDocument(draftPath, documentPath string) StudioShoDocumentResponse {
	return studioShoDocumentFromEnvironment().Run(StudioShoDocumentRequest{
		Operation: "open", DraftPath: draftPath, DocumentPath: documentPath,
	})
}

// ResumeShoDocument reads a saved document's state back through the real SHO
// document CLI.
func (b *StudioBridge) ResumeShoDocument(documentPath string) StudioShoDocumentResponse {
	return studioShoDocumentFromEnvironment().Run(StudioShoDocumentRequest{
		Operation: "resume", DocumentPath: documentPath,
	})
}

// The projections below exist on the host and are called by
// assets/client.mjs, which names them as main.StudioBridge methods. They were
// missing from this service, so every Workbench view and command action
// reached a method that was never registered and failed at the binding
// (#4295). Each one delegates; the host decides what a projection means.

func (b *StudioBridge) ViewPattern(workspaceID, applicationID, patternID string) studiohost.ViewResponse {
	return b.host.ViewPattern(workspaceID, applicationID, patternID)
}
func (b *StudioBridge) ViewApplication(workspaceID, applicationID string) studiohost.ViewResponse {
	return b.host.ViewApplication(workspaceID, applicationID)
}
func (b *StudioBridge) ViewPackage(workspaceID, applicationID, packageID string) studiohost.PackageResponse {
	return b.host.ViewPackage(workspaceID, applicationID, packageID)
}

// ViewOperationSurface and ViewOperationForm expose the derived operation
// surface and one operation's screen form. Both are the same read-only
// projections the CLI prints (`tei operations`, `tei operation-form`), so the
// Studio screen and the CLI answer from one derivation (#1127). Neither method
// executes an operation: the surface's autonomy class is not a runtime grant.
func (b *StudioBridge) ViewOperationSurface(workspaceID, applicationID string) studiohost.OperationSurfaceResponse {
	return b.host.ViewOperationSurface(workspaceID, applicationID)
}
func (b *StudioBridge) ViewOperationForm(workspaceID, applicationID, operationID string) studiohost.OperationFormResponse {
	return b.host.ViewOperationForm(workspaceID, applicationID, operationID)
}
func (b *StudioBridge) ViewApplicationScreen(workspaceID, applicationID string) studiohost.ApplicationScreenResponse {
	return b.host.ViewApplicationScreen(workspaceID, applicationID)
}
func (b *StudioBridge) PlanCommand(workspaceID, applicationID, patternID, capabilityID string, inputs map[string]string) studiohost.CommandPlanResponse {
	return b.host.PlanCommand(workspaceID, applicationID, patternID, capabilityID, inputs)
}
func (b *StudioBridge) ExecuteCommand(workspaceID, applicationID, patternID, capabilityID string, inputs map[string]string) studiohost.CommandRunResponse {
	return b.host.ExecuteCommand(workspaceID, applicationID, patternID, capabilityID, inputs)
}
func (b *StudioBridge) ExecuteCommandWithPeriods(workspaceID, applicationID, patternID, capabilityID string, inputs, periods map[string]string) studiohost.CommandRunResponse {
	return b.host.ExecuteCommandWithPeriods(workspaceID, applicationID, patternID, capabilityID, inputs, periods)
}
func (b *StudioBridge) ExecuteCommandWithPolicy(workspaceID, applicationID, patternID, capabilityID string, inputs, periods map[string]string, allowed []string) studiohost.CommandRunResponse {
	return b.host.ExecuteCommandWithPolicy(workspaceID, applicationID, patternID, capabilityID, inputs, periods, allowed)
}

// ExecuteCommandWithReferenceStore applies the declared effect to an in-memory
// reference store, so the after-change phases have a point to run at.
//
// The reference execution still writes nothing durable: the store lives for the
// length of this call and the response keeps saying so. Asking for it is
// opt-in, and the Workbench sends `applyToReferenceStore` only when the
// operator ticks the box.
func (b *StudioBridge) ExecuteCommandWithReferenceStore(workspaceID, applicationID, patternID, capabilityID string, inputs, periods map[string]string, allowed []string) studiohost.CommandRunResponse {
	return b.host.ExecuteCommandWithReferenceStore(workspaceID, applicationID, patternID, capabilityID, inputs, periods, allowed)
}

func main() {
	var paths workspaces
	var port int
	var webviewDebugPort int
	flag.Var(&paths, "workspace", "read-only allowed workspace directory (repeatable)")
	flag.IntVar(&port, "port", 43123, "loopback HTTP port for server build")
	var sourceWriteGrant string
	flag.StringVar(&sourceWriteGrant, "source-write-grant", "", "operator-issued grant file (outside every workspace) that lets Studio save listed Sources")
	flag.IntVar(&webviewDebugPort, "webview-debug-port", 0, "loopback WebView2 debugging port for desktop smoke checks")
	flag.Parse()
	// Wails server mode honors WAILS_SERVER_HOST over ServerOptions.Host.
	// Do not let inherited environment turn this local-only PoC into a public listener.
	if host, set := os.LookupEnv("WAILS_SERVER_HOST"); set && host != "127.0.0.1" {
		log.Fatal("WAILS_SERVER_HOST must be unset or exactly 127.0.0.1 for this read-only PoC")
	}
	if port < 1 || port > 65535 {
		log.Fatal("port must be between 1 and 65535")
	}
	if webviewDebugPort < 0 || webviewDebugPort > 65535 {
		log.Fatal("webview-debug-port must be 0 (disabled) or between 1 and 65535")
	}
	if err := validateBuildConfiguration(); err != nil {
		log.Fatal(err)
	}
	host, err := newStudioHost(paths)
	if err != nil {
		log.Fatal(err)
	}
	// The HTTP route is local-only and opt-in. The existing Wails Bridge
	// remains available without an API token; neither entrance shells out
	// to the CLI or supplies a new workspace/meaning authority.
	save, err := newStudioSourceSave(host, sourceWriteGrant, host.TrustedRoots())
	if err != nil {
		log.Fatal(err)
	}
	services := []application.Service{application.NewService(&StudioBridge{host: host, save: save})}
	if token, set := os.LookupEnv(inspectionHTTPTokenEnv); set {
		api, err := newInspectionHTTPService(host, token)
		if err != nil {
			log.Fatalf("invalid read-only HTTP API configuration: %v", err)
		}
		services = append(services, application.NewServiceWithOptions(api, application.ServiceOptions{
			Route: inspectionHTTPRoute,
		}))
	}
	windowsOptions := application.WindowsOptions{}
	if webviewDebugPort > 0 {
		windowsOptions.AdditionalBrowserArgs = []string{fmt.Sprintf("--remote-debugging-port=%d", webviewDebugPort)}
	}
	app := application.New(application.Options{
		Name: fmt.Sprintf("TEI Studio PoC A (%d workspace(s))", len(paths)),
		Server: application.ServerOptions{
			Host: "127.0.0.1",
			Port: port,
		},
		Services: services,
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: studioAssetMiddleware(port),
		},
		Windows: windowsOptions,
	})
	setupWindow(app)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
