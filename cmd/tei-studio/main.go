package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"tei/internal/cliops"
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
	// commandCatalog is the CLI command system loaded by -command-catalog.
	// nil when Studio started without one; CommandPalette then returns an empty
	// surface rather than inventing a second command list.
	commandCatalog *cliops.Catalog
}

// CommandPalette returns the Studio command surface derived from the CLI
// command system (#1158, #3420). The Studio names its read-only methods
// differently from CLI words, so the surface names stay declared; namespace,
// verb, typed output contract, flags and the command list come from the
// catalogue the Studio was started with.
func (b *StudioBridge) CommandPalette() []studiohost.CommandSurface {
	if b.commandCatalog == nil {
		return []studiohost.CommandSurface{}
	}
	return studiohost.ReadOnlyCommandSurfaces(*b.commandCatalog)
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

// GraphProjection shows one Workspace graph as a read-only figure and, when a
// layout is named, the placement and the input shape the graph reference
// renderer takes. It is a rendering, not an acceptance: the surface IDs mean
// nothing outside the returned document.
func (b *StudioBridge) GraphProjection(workspaceID, figure, layout string, width, height float64) studiohost.GraphProjectionResponse {
	return b.host.GraphProjection(workspaceID, figure, layout, width, height)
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

// SettingsProjection serves the declared settings structure, the value owner of
// each sheet, and the message tables with their delegated language columns. It
// reads no current value, no deployment configuration and no secret: Studio is a
// design surface, and a value shown there would read as the design.
func (b *StudioBridge) SettingsProjection(workspaceID string) studiohost.SettingsProjectionResponse {
	return b.host.SettingsProjection(workspaceID)
}

// ViewRecipes exposes the standard-recipe composition status: how far the
// standard derivation already carries each Data of one application, which
// declared patterns reach nothing and why, and the declarations that would move
// the design forward, ranked by coverage. It is the same read-only projection
// the CLI prints (`tei recipes`), so the Studio screen and the CLI answer from
// one derivation. The rank it carries is a coverage order within the reported
// set, not a business priority, and the report grants no execution authority.
func (b *StudioBridge) ViewRecipes(workspaceID, applicationID string) studiohost.RecipesResponse {
	return b.host.ViewRecipes(workspaceID, applicationID)
}

// ViewRecipesWorkspace serves the standard-recipe composition status of every
// application in one Workspace: the CLI's reading when `-application` is
// omitted. It is the scope that shows a declaration clearing entries in more
// than one application; the filtered read cannot show that, because its counts
// cover the filtered application only. Like ViewRecipes it is a read-only
// projection: no execution authority, and `rank` is a coverage order, not a
// business priority.
func (b *StudioBridge) ViewRecipesWorkspace(workspaceID string) studiohost.WorkspaceRecipesResponse {
	return b.host.ViewRecipesWorkspace(workspaceID)
}

// SettingsDesignView serves the settings tables as a design view: the three-way
// owner mark per table, the design's initial values, and the counts a screen
// summarizes with. It reads no current value and no secret — the initial value
// is design data the design Source already holds, shown for reading — and it
// writes nothing: editing the initial value goes through the design Source's
// editor.
func (b *StudioBridge) SettingsDesignView(workspaceID string) studiohost.SettingsDesignViewResponse {
	return b.host.SettingsDesignView(workspaceID)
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

// ExecuteDerivedOperation runs the write the derived surface named for one
// operation of one application.
//
// This is the Studio's first entrance that can change data. It is deliberately
// shaped like the projections above it: the caller names an operation the
// surface already showed, and the Host reads the binding from the same
// derivation. A caller cannot supply a capability, so a screen cannot invoke one
// it never displayed.
//
// The Host answers EXECUTION_UNSERVICEABLE when it composes no write service,
// which is the state every unbound write is in. A business refusal (duplicate,
// stale expected state) is a value with an outcome word, not a Failure: the
// operation ran and said no.
func (b *StudioBridge) ExecuteDerivedOperation(workspaceID, applicationID, operationID string, inputs map[string]any) studiohost.DerivedOperationRunResponse {
	return b.host.ExecuteDerivedOperation(workspaceID, applicationID, operationID, inputs)
}

// StoredDerivedDigest answers with the digest of the detail set one derived
// save_collection's parent row currently stores.
//
// This is the READ half of the detailGuard digest: a caller cannot state the
// digest the save guard compares unless it can compute it, and computing it is
// a property of the composed write service's detail set, not something a screen
// can do. It changes nothing: the digest is read, nothing runs.
func (b *StudioBridge) StoredDerivedDigest(workspaceID, applicationID, operationID, parentKey string) studiohost.DigestResponse {
	return b.host.StoredDerivedDigest(workspaceID, applicationID, operationID, parentKey)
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

// verifyStudioCommandCatalog loads the CLI command system and checks that the
// Studio read-only surface mirrors commands it still advertises. It fails
// closed so the Studio and the CLI cannot run with different read contracts.
func verifyStudioCommandCatalog(path string) error {
	_, err := loadStudioCommandCatalog(path)
	return err
}

// loadStudioCommandCatalog reads and verifies the catalogue, and returns it so
// the Studio can serve CommandPalette from the same document it checked.
func loadStudioCommandCatalog(path string) (cliops.Catalog, error) {
	file, err := os.Open(path)
	if err != nil {
		return cliops.Catalog{}, err
	}
	defer file.Close()
	catalog, err := cliops.DecodeReader(file)
	if err != nil {
		return cliops.Catalog{}, fmt.Errorf("read %s: %w", path, err)
	}
	if err := studiohost.VerifyCommandCatalog(catalog); err != nil {
		return cliops.Catalog{}, err
	}
	return catalog, nil
}

func main() {
	var paths workspaces
	var port int
	var webviewDebugPort int
	// -write-dsn is opt-in for the same reason the CLI's -output-dsn is: a
	// write changes business data, so the Host must be told which database to
	// reach rather than discovering one. Without it every Studio entrance stays
	// a read projection and a derived write answers EXECUTION_UNSERVICEABLE.
	var writeDSN string
	// -write-receipts is the confirmed-result table this deployment created
	// (#8096). It is a startup setting: the model does not name it, and without
	// it a capability that declares `receipt required` is refused before it runs.
	var writeReceipts string
	flag.Var(&paths, "workspace", "read-only allowed workspace directory (repeatable)")
	flag.StringVar(&writeDSN, "write-dsn", "", "write-dsn: PostgreSQL DSN for derived writes; when set, the Studio can execute a bound create/update (changes business data, so it is opt-in; requires exactly one -workspace)")
	flag.StringVar(&writeReceipts, "write-receipts", "", "write-receipts: confirmed-result table this deployment created; required for a capability that declares receipt required. The deployment runs the DDL (ReceiptTableDDL); the Studio never creates schema")
	flag.IntVar(&port, "port", 43123, "loopback HTTP port for server build")
	var sourceWriteGrant string
	flag.StringVar(&sourceWriteGrant, "source-write-grant", "", "operator-issued grant file (outside every workspace) that lets Studio save listed Sources")
	flag.IntVar(&webviewDebugPort, "webview-debug-port", 0, "loopback WebView2 debugging port for desktop smoke checks")
	var commandCatalogPath string
	flag.StringVar(&commandCatalogPath, "command-catalog", "", "path to a `tei command-catalog` JSON; when set, the Studio's read-only surface must agree with it or Studio refuses to start")
	flag.Parse()
	var studioCatalog *cliops.Catalog
	if commandCatalogPath != "" {
		catalog, err := loadStudioCommandCatalog(commandCatalogPath)
		if err != nil {
			log.Fatalf("command-catalog disagrees with Studio: %v", err)
		}
		studioCatalog = &catalog
	}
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
	host, err := newStudioHostWithWriteService(context.Background(), paths, writeDSN, writeReceipts)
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
	services := []application.Service{application.NewService(&StudioBridge{host: host, save: save, commandCatalog: studioCatalog})}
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
