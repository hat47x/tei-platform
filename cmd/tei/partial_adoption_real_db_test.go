package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// An existing Go application adopts a generated generation without giving up
// its own code or its own module. The Host here is a module that already has a
// business behaviour of its own (a package with its own test) and its own
// module files; `tei target -place` writes only the members it names beside
// them. The Host, not TEI, then builds those members inside its own module.
//
// The trial has three steps, and each one is checked against answers written
// here from the rule meaning and the seeded rows, never read back from the
// generation:
//
//  1. one Rule is placed, built by the Host, and answers the two real rows;
//  2. one Rule is added to the Source, the generation is placed again, and the
//     added Rule answers while the member of the first Rule keeps its bytes;
//  3. the Source change is withdrawn, the generation is placed again, and the
//     members and the answers return to the first step's bytes.
//
// The Host's own files are compared before and after every step, so an adoption
// that silently rewrote the application would fail here. The built executable is
// checked for a TEI module dependency, because a Host that has to carry TEI to
// run the generation has not adopted it.
//
// A withdrawn Rule's member is not deleted from the Host: the placement touches
// only the members it names, and deleting a Host file it no longer manages
// would be a Host change. What is checked is that the recorded generation no
// longer names it and that the answers no longer include it.
const partialAdoptionDatabase = "tei_destination_order_e2e"

// partialAdoptionRule is the Rule placed first; it reads a per-row value.
const partialAdoptionRule = "sales.order_line.quantity_positive"

// partialAdoptionAddedRule is appended to the Source in the second step.
const partialAdoptionAddedRule = "sales.order_line.unit_price_positive"

// partialAdoptionSource is the Source file both steps edit.
const partialAdoptionSource = "semantic/sales/validation.tei"

// partialAdoptionFixture prepares the disposable database and returns the
// shipped CLI together with the connection string. It refuses to run against a
// database it does not own.
func partialAdoptionFixture(t *testing.T) (cliBinary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL partial adoption not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != partialAdoptionDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", partialAdoptionDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != partialAdoptionDatabase {
		t.Fatalf("expected %q, got %q: %v", partialAdoptionDatabase, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	// Order 7301 holds a positive quantity on line 1 and none on line 2; both
	// unit prices are positive. The expected answers of each step follow from
	// this seed and the Rule meaning.
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price) values
		(1, 7301, 1, 'A-100', 4, 10),
		(2, 7301, 2, 'B-200', 0, 10)`); err != nil {
		t.Fatalf("cannot seed the adopted rows: %v", err)
	}
	return buildCLIForLifecycle(t), dsn
}

// hostModuleGoMod rewrites this repository's module requirements under the
// Host's own module path, so the Host's module files are its own and the
// versions it resolves are already known to this machine's module cache.
func hostModuleGoMod(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	kept := make([]string, 0, len(lines))
	for i, line := range lines {
		if i == 0 && strings.HasPrefix(line, "module ") {
			continue
		}
		kept = append(kept, line)
	}
	return []byte("module legacy.example/app\n" + strings.Join(kept, "\n"))
}

// partialAdoptionHost writes the Host application: its own module files, a
// README, and a package with a business rule and a test of its own. This is the
// code the adoption must not touch.
func partialAdoptionHost(t *testing.T) string {
	t.Helper()
	host := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		full := filepath.Join(host, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("README.md", "the Host's own readme\n")
	write("go.mod", string(hostModuleGoMod(t)))
	sum, err := os.ReadFile(filepath.Join("..", "..", "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	write("go.sum", string(sum))
	write("internal/legacy/legacy.go", `package legacy

// LineQuantity is the Host's own business rule: the quantity of one line.
func LineQuantity(quantity int) int {
	return quantity
}
`)
	write("internal/legacy/legacy_test.go", `package legacy

import "testing"

func TestLineQuantityKeepsTheValue(t *testing.T) {
	if got := LineQuantity(4); got != 4 {
		t.Fatalf("LineQuantity(4)=%d, want 4", got)
	}
}
`)
	return host
}

// hostFileDigests reads the Host's own files so a step can prove it did not
// rewrite them.
func hostFileDigests(t *testing.T, host string) map[string]string {
	t.Helper()
	paths := []string{"README.md", "go.mod", "internal/legacy/legacy.go", "internal/legacy/legacy_test.go"}
	out := map[string]string{}
	for _, path := range paths {
		raw, err := os.ReadFile(filepath.Join(host, filepath.FromSlash(path)))
		if err != nil {
			t.Fatalf("read the Host's %s: %v", path, err)
		}
		out[path] = string(raw)
	}
	return out
}

// requireHostFilesUnchanged compares the Host's own files against what was
// captured before the adoption.
func requireHostFilesUnchanged(t *testing.T, host string, want map[string]string) {
	t.Helper()
	got := hostFileDigests(t, host)
	for path, body := range want {
		if got[path] != body {
			t.Fatalf("the adoption changed the Host's own file %s", path)
		}
	}
}

// placedMemberDigests reads the members the generation placed, keyed by path.
// It excludes the records, whose content is allowed to change with the
// generation.
func placedMemberDigests(t *testing.T, host string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(host)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(host, name))
		if err != nil {
			t.Fatal(err)
		}
		out[name] = string(raw)
	}
	return out
}

// runPartialAdoptionTarget places one generation into the Host and requires it
// to be reported as a Host-aware placement. It returns the reported generation.
func runPartialAdoptionTarget(t *testing.T, cliBinary, workspace, host string, rules ...string) targetEnvelope {
	t.Helper()
	args := []string{
		"target",
		"-workspace", workspace,
		"-out", host,
		"-place", "-no-checkout",
		"-reader", declarationReaderID,
	}
	for _, rule := range rules {
		args = append(args, "-rule", rule)
	}
	streams := runCLIProcessWithStreams(t, cliBinary, args...)
	var envelope targetEnvelope
	if err := json.Unmarshal([]byte(streams.stdout), &envelope); err != nil {
		t.Fatalf("the placement did not answer an envelope: %v\n%s%s", err, streams.stdout, streams.stderr)
	}
	if streams.code != 0 || !envelope.OK {
		t.Fatalf("the placement failed: code=%d error=%+v", streams.code, envelope.Error)
	}
	if envelope.Result.Placement == nil || !envelope.Result.Placement.HostAware {
		t.Fatalf("the placement does not report the Host directory: %+v", envelope.Result.Placement)
	}
	return envelope
}

// hostGo runs one `go` command inside the Host module. The Host owns the
// build; TEI only wrote members beside its files.
func hostGo(t *testing.T, host string, args ...string) []byte {
	t.Helper()
	command := exec.Command("go", args...)
	command.Dir = host
	command.Env = append(os.Environ(),
		"GOTOOLCHAIN=go1.26.12",
		"GOFLAGS=-mod=readonly",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s in the Host failed: %v\n%s", strings.Join(args, " "), err, output)
	}
	return output
}

// buildHostBinary builds the placed members with the Host's own module, which
// is the step a Host performs when it builds its application.
func buildHostBinary(t *testing.T, host string) string {
	t.Helper()
	binary := filepath.Join(host, "host-app.exe")
	if err := os.Remove(binary); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	hostGo(t, host, "build", "-mod=readonly", "-o", "host-app.exe", ".")
	return binary
}

// runHostBinary runs the Host-built executable in the read mode of the
// generated application, with the connection string in the environment only.
func runHostBinary(t *testing.T, binary, dsn string) string {
	t.Helper()
	command := exec.Command(binary, "-read", "order_id=7301")
	command.Env = append(os.Environ(), "TEI_TARGET_PG_DSN="+dsn)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("the Host-built executable did not read the rows: %v\n%s", err, output)
	}
	return string(output)
}

// answersOfRead parses the generated read output into "row|rule" -> decision.
func answersOfRead(t *testing.T, raw string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			t.Fatalf("the read answer %q is not row, rule, decision", line)
		}
		out[fields[0]+"|"+fields[1]] = fields[2]
	}
	return out
}

// requireAnswers compares each rule's answer for each seeded row. The
// expectations are written from the rule meaning and the seed.
func requireAnswers(t *testing.T, got map[string]string, want map[string]string, step string) {
	t.Helper()
	for key, decision := range want {
		if got[key] != decision {
			t.Fatalf("%s: %s answered %q, independently expected %q (all answers: %v)",
				step, key, got[key], decision, got)
		}
	}
	// An answer beyond the expectation would mean a Rule this step did not
	// place, or a row that is not in the seed.
	if len(got) != len(want) {
		t.Fatalf("%s: the read answered %d entries, independently expected %d: %v",
			step, len(got), len(want), got)
	}
}

// TestAnExistingGoHostAdoptsAGenerationAndKeepsItsOwnBusinessBehaviour is the
// partial adoption the objective asks for: an existing Go application keeps
// its own code and module, adds a generated generation beside it, builds and
// runs it against real PostgreSQL, and afterwards withdraws the Source change
// and returns to the first generation's answers and bytes.
func TestAnExistingGoHostAdoptsAGenerationAndKeepsItsOwnBusinessBehaviour(t *testing.T) {
	cliBinary, dsn := partialAdoptionFixture(t)
	workspace := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), workspace)
	host := partialAdoptionHost(t)
	hostBefore := hostFileDigests(t, host)

	originalSource, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(partialAdoptionSource)))
	if err != nil {
		t.Fatal(err)
	}

	// Step 1: place one Rule, build it with the Host's own module, and read
	// the two seeded rows.
	runPartialAdoptionTarget(t, cliBinary, workspace, host, partialAdoptionRule)
	binary := buildHostBinary(t, host)
	requireHostFilesUnchanged(t, host, hostBefore)
	firstMembers := placedMemberDigests(t, host)
	if _, ok := firstMembers["quantity_is_positive.go"]; !ok {
		t.Fatalf("the placement wrote no member for %s: %v", partialAdoptionRule, partialAdoptionMemberNames(firstMembers))
	}

	firstAnswers := answersOfRead(t, runHostBinary(t, binary, dsn))
	requireAnswers(t, firstAnswers, map[string]string{
		"1|" + partialAdoptionRule: "satisfied",
		"2|" + partialAdoptionRule: "not-satisfied",
	}, "step 1")

	// The Host's own package still tests green: the adoption added members
	// beside the application instead of replacing it.
	hostGo(t, host, "test", "-mod=readonly", "-count=1", "./internal/legacy")

	// The built executable must not carry the TEI module: a Host that needs
	// TEI to run the generation has not adopted it.
	for _, line := range strings.Split(string(hostGo(t, host, "list", "-mod=readonly", "-deps", ".")), "\n") {
		line = strings.TrimSpace(line)
		if line == "tei" || strings.HasPrefix(line, "tei/") {
			t.Fatalf("the Host-built executable depends on the generator module: %s", line)
		}
	}

	// Step 2: add one Rule to the Source, as a business change that names no
	// generator, and place the generation again. The member of the first Rule
	// keeps its bytes; the Host's files keep theirs.
	added := string(originalSource) + `
validation ` + partialAdoptionAddedRule + ` positive {
    attribute sales.order_line.unit_price
}
`
	if err := os.WriteFile(filepath.Join(workspace, filepath.FromSlash(partialAdoptionSource)), []byte(added), 0o644); err != nil {
		t.Fatal(err)
	}
	runPartialAdoptionTarget(t, cliBinary, workspace, host, partialAdoptionAddedRule, partialAdoptionRule)
	binary = buildHostBinary(t, host)
	requireHostFilesUnchanged(t, host, hostBefore)
	secondMembers := placedMemberDigests(t, host)
	if secondMembers["quantity_is_positive.go"] != firstMembers["quantity_is_positive.go"] {
		t.Fatal("adding one Rule changed the member of the first Rule")
	}
	if _, ok := secondMembers["unit_price_is_positive.go"]; !ok {
		t.Fatalf("the placement wrote no member for the added Rule: %v", partialAdoptionMemberNames(secondMembers))
	}

	secondAnswers := answersOfRead(t, runHostBinary(t, binary, dsn))
	requireAnswers(t, secondAnswers, map[string]string{
		"1|" + partialAdoptionRule:      "satisfied",
		"2|" + partialAdoptionRule:      "not-satisfied",
		"1|" + partialAdoptionAddedRule: "satisfied",
		"2|" + partialAdoptionAddedRule: "satisfied",
	}, "step 2")

	// Step 3: withdraw the Source change and place again. The generation and
	// its answers return to the first step's bytes.
	if err := os.WriteFile(filepath.Join(workspace, filepath.FromSlash(partialAdoptionSource)), originalSource, 0o644); err != nil {
		t.Fatal(err)
	}
	withdrawn := runPartialAdoptionTarget(t, cliBinary, workspace, host, partialAdoptionRule)
	binary = buildHostBinary(t, host)
	requireHostFilesUnchanged(t, host, hostBefore)

	// The withdrawn Rule's member is reported as removed from the generation;
	// the file itself stays, because the placement does not delete Host files.
	removed := strings.Join(withdrawn.Result.Diff.Removed, ",")
	if !strings.Contains(removed, "unit_price_is_positive.go") {
		t.Fatalf("the withdrawn generation does not report the removed member: removed=%q", removed)
	}
	withdrawnMembers := placedMemberDigests(t, host)
	for path, body := range firstMembers {
		if withdrawnMembers[path] != body {
			t.Fatalf("the withdrawn generation differs from the first generation at %s", path)
		}
	}

	thirdAnswers := answersOfRead(t, runHostBinary(t, binary, dsn))
	requireAnswers(t, thirdAnswers, map[string]string{
		"1|" + partialAdoptionRule: "satisfied",
		"2|" + partialAdoptionRule: "not-satisfied",
	}, "step 3")
}

func partialAdoptionMemberNames(values map[string]string) []string {
	out := make([]string, 0, len(values))
	for key := range values {
		out = append(out, key)
	}
	return out
}
