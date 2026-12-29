package targetgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The create route is cut out of the update's template, so a change to the
// update can leave it referring to what was cut away. Build both together.
func TestGeneratedCreateAndUpdateRoutesBuildAndKeepTheirAnswers(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string][]byte{
		"go.mod":         []byte("module generated\n\ngo 1.22\n"),
		"main.go":        []byte("package main\n\nimport \"net/http\"\n\nvar serveRoutes = func(*http.ServeMux) {}\n\nfunc main() {}\n"),
		"create_test.go": []byte(createAnswerCheck),
		"create.go":      operationSource(Operation{Create: true, Route: "/create"}),
		"update.go":      suffixOperationSource(string(operationSource(Operation{Route: "/update", Writer: "w"})), "2"),
		"guarded.go":     suffixOperationSource(string(operationSource(Operation{Route: "/guarded", DetailRelation: "d"})), "3"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), source, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	build := exec.Command("go", "test", "./...")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("generated routes do not build or answer as declared: %v\n%s", err, out)
	}
}

// Run inside the generated module: what the create route says when the Host
// could not read the permission. The update says rejected, the create unknown.
const createAnswerCheck = `package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCreateAnswer(t *testing.T) {
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(` + "`" + `{"status":"rejected","code":"TARGET_PERMISSION_UNAVAILABLE"}` + "`" + `))
	}))
	defer host.Close()
	t.Setenv("TEI_TARGET_HOST_URL", host.URL)
	got := httptest.NewRecorder()
	operationHandler(got, httptest.NewRequest(http.MethodPost, "/create", strings.NewReader("{}")))
	if got.Code != http.StatusBadGateway || !strings.Contains(got.Body.String(), ` + "`" + `"status":"unknown"` + "`" + `) {
		t.Fatalf("status=%d body=%s", got.Code, got.Body)
	}
}
`
