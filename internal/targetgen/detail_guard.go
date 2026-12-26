package targetgen

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"sort"
	"strings"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/detaildigest"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/saveunit"
)

// DetailGuardRead is what a detail reader additionally reads, in the snapshot
// its rows come from, so that an operation declaring `detailGuard digest` can
// state the detail set the person was shown.
type DetailGuardRead struct {
	Relation core.CanonicalID
	// Why says why this reader can never offer the operations. The queries below
	// are then empty.
	Why string
	// HeaderSQL reads the one header row; HeaderAttributes name its columns.
	HeaderSQL        string
	HeaderParameters []string
	HeaderAttributes []core.CanonicalID
	HeaderKey        []core.CanonicalID
	// DigestSQL is the statement the save itself digests.
	DigestSQL        string
	DigestParameters []string
	DigestColumns    []detaildigest.Column
}

// resolveDetailGuard returns nil when no selected operation compares a detail
// set this reader could show.
func resolveDetailGuard(world ir.World, reader Reader, selected []Operation) (*DetailGuardRead, error) {
	var relation core.CanonicalID
	if reader.Coverage != nil {
		relation = reader.Coverage.Relation
	}
	var guarded []Operation
	for _, operation := range selected {
		if operation.DetailRelation != "" && (relation == "" || operation.DetailRelation == relation) {
			guarded = append(guarded, operation)
		}
	}
	if len(guarded) == 0 {
		return nil, nil
	}
	guard := &DetailGuardRead{Relation: guarded[0].DetailRelation}
	switch {
	case reader.Coverage == nil:
		guard.Why = "the Workspace does not state that this read returns every detail row"
		return guard, nil
	case !reader.Coverage.Complete:
		guard.Why = "this read is not known to return every detail row: " + reader.Coverage.Reason
		return guard, nil
	}
	ref := saveunit.DetailSetRef{Relation: relation}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			for _, declared := range data.Relations {
				if declared.ID == relation {
					ref.Parent, ref.Target = data.ID, declared.Target
				}
			}
		}
	}
	header, err := mappingIn(world, reader.Database, ref.Parent)
	if err != nil {
		return nil, err
	}
	detail, err := mappingIn(world, reader.Database, ref.Target)
	if err != nil {
		return nil, err
	}
	digest, err := saveunit.DetailDigestQueryFor(command.WorldSemantics{World: world}, ref, detail)
	if err != nil {
		return nil, fmt.Errorf("detail guard of %s: %w", relation, err)
	}
	parameters := func(attributes []core.CanonicalID) ([]string, error) {
		var out []string
		for _, attribute := range attributes {
			parameter, ok := reader.Coverage.HeaderParameters[attribute]
			if !ok {
				return nil, fmt.Errorf("detail guard of %s: reader %s takes no input for header key %s, so it cannot name the header its rows belong to", relation, reader.ID, attribute)
			}
			out = append(out, parameter)
		}
		return out, nil
	}
	guard.DigestSQL, guard.DigestColumns = digest.SQL, digest.Columns
	if guard.DigestParameters, err = parameters(digest.ParentKeys); err != nil {
		return nil, err
	}
	guard.HeaderKey = header.PrimaryKey
	if guard.HeaderParameters, err = parameters(header.PrimaryKey); err != nil {
		return nil, err
	}
	// Only what the operations need is read: the page must not start showing a
	// header column no declaration put on a screen.
	needed := map[core.CanonicalID]bool{}
	for _, attribute := range header.PrimaryKey {
		needed[attribute] = true
	}
	for _, operation := range guarded {
		for _, attributes := range []map[string]core.CanonicalID{operation.KeyAttributes, operation.MutableAttributes} {
			for _, attribute := range attributes {
				needed[attribute] = true
			}
		}
		if operation.Versioned {
			needed[operation.VersionAttribute] = true
		}
		for _, fixed := range operation.FixedInputs {
			needed[fixed.Attribute] = true
		}
	}
	columnOf := map[core.CanonicalID]string{}
	var selects []string
	for _, column := range header.Columns {
		columnOf[column.Attribute] = column.Column
		if needed[column.Attribute] {
			expression := "h." + column.Column
			if column.Storage == persistence.StorageVarchar || column.Storage == persistence.StorageText {
				expression += "::text" // a char(n) without its padding, as in the digest
			}
			selects = append(selects, expression)
			guard.HeaderAttributes = append(guard.HeaderAttributes, column.Attribute)
		}
	}
	if len(selects) != len(needed) {
		return nil, fmt.Errorf("detail guard of %s: the mapping of %s does not store every value the operation states", relation, ref.Parent)
	}
	var where []string
	for i, attribute := range header.PrimaryKey {
		where = append(where, fmt.Sprintf("h.%s = $%d", columnOf[attribute], i+1))
	}
	guard.HeaderSQL = fmt.Sprintf("SELECT %s FROM %s h WHERE %s", strings.Join(selects, ", "), header.Table, strings.Join(where, " AND "))
	return guard, nil
}

func mappingIn(world ir.World, database, data core.CanonicalID) (persistence.Mapping, error) {
	var found []persistence.Mapping
	for _, mapping := range world.Persistence {
		if mapping.Database == database && mapping.SemanticData == data {
			found = append(found, mapping)
		}
	}
	if len(found) != 1 || found[0].Table == "" || len(found[0].PrimaryKey) == 0 {
		return persistence.Mapping{}, fmt.Errorf("detail guard: database %s needs exactly one keyed table mapping of %s", database, data)
	}
	return found[0], nil
}

// specs are the guarded operations this read can offer from its header row.
func (g DetailGuardRead) specs(selected []Operation) []operationScreenSpec {
	header := &Reader{}
	for _, attribute := range g.HeaderAttributes {
		header.Columns = append(header.Columns, ReaderColumn{Attribute: attribute})
	}
	var out []operationScreenSpec
	for _, operation := range selected {
		if operation.DetailRelation != g.Relation {
			continue
		}
		if g.Why != "" {
			out = append(out, operationScreenSpec{id: operation.ID, route: operation.Route})
			continue
		}
		operation.DetailRelation = "" // the row screen's rule does not apply to the header row
		out = append(out, operationScreenSpecs([]Operation{operation}, header)...)
	}
	return out
}

func quoteAttributes(attributes []core.CanonicalID) string {
	names := make([]string, len(attributes))
	for i, attribute := range attributes {
		names[i] = string(attribute)
	}
	return quoteList(names)
}

// replaceOnce edits generated text at a place that must exist exactly once, so
// a change of the shared template cannot silently drop the guard.
func replaceOnce(text string, pairs ...string) (string, error) {
	for i := 0; i < len(pairs); i += 2 {
		if strings.Count(text, pairs[i]) != 1 {
			return "", fmt.Errorf("the generated template no longer has exactly one %q", pairs[i])
		}
		text = strings.Replace(text, pairs[i], pairs[i+1], 1)
	}
	return text, nil
}

func mustReplaceOnce(text string, pairs ...string) string {
	out, err := replaceOnce(text, pairs...)
	if err != nil {
		panic(err)
	}
	return out
}

// addGuardedHeaderRead makes readRows also read the header and the digest,
// before its transaction ends.
func addGuardedHeaderRead(b *bytes.Buffer, guard DetailGuardRead) error {
	text, err := replaceOnce(b.String(),
		"\tCoverage string\n\tWhy      string\n}\n", "\tCoverage string\n\tWhy      string\n"+
			"\t// Header and DetailDigest are the header row and the digest of its whole detail\n"+
			"\t// set in the snapshot of Rows. GuardWhy says why they are not available.\n"+
			"\tHeader readerRow\n\tDetailDigest string\n\tGuardWhy string\n}\n",
		"\treturn reading, nil\n}\n", "\treturn readGuardedHeader(ctx, tx, values, reading), nil\n}\n")
	if err != nil {
		return err
	}
	b.Reset()
	b.WriteString(text)
	fmt.Fprintf(b, "\n// readGuardedHeader completes one read with what a header operation compares.\n"+
		"// It runs in the transaction of the rows: a digest read later would describe\n"+
		"// rows this page never showed.\n"+
		"func readGuardedHeader(ctx context.Context, tx *sql.Tx, values map[string]any, reading readerRead) readerRead {\n")
	if guard.Why != "" {
		fmt.Fprintf(b, "\treading.GuardWhy = %s\n\treturn reading\n}\n", quote(guard.Why))
		return nil
	}
	var columns strings.Builder
	for _, column := range guard.DigestColumns {
		fmt.Fprintf(&columns, "\t\t{Attribute: %s, Storage: %s},\n", quote(column.Attribute), quote(string(column.Storage)))
	}
	fmt.Fprintf(b, `	unavailable := func(why string) readerRead {
		reading.Header, reading.DetailDigest, reading.GuardWhy = nil, "", why
		return reading
	}
	if reading.Coverage != "complete" {
		return unavailable("this read is not known to return every detail row: " + reading.Why)
	}
	attributes := %s
	cells := make([]any, len(attributes))
	destinations := make([]any, len(attributes))
	for i := range cells {
		destinations[i] = &cells[i]
	}
	header, err := tx.QueryContext(ctx, %s, guardedArguments(values, %s)...)
	if err != nil {
		return unavailable("the header row could not be read: " + err.Error())
	}
	defer header.Close()
	columnTypes, err := header.ColumnTypes()
	if err != nil {
		return unavailable("the header row could not be read: " + err.Error())
	}
	found := header.Next()
	if found {
		err = header.Scan(destinations...)
	}
	header.Close()
	if err == nil {
		err = header.Err()
	}
	if err != nil {
		return unavailable("the header row could not be read: " + err.Error())
	}
	if !found {
		return unavailable("the header row does not exist")
	}
	reading.Header = readerRow{}
	for i, attribute := range attributes {
		reading.Header[attribute] = nil
		if cells[i] != nil {
			text := formatCell(cells[i], columnTypes[i].DatabaseTypeName())
			reading.Header[attribute] = &text
		}
	}
	columns := []detailDigestColumn{
%s	}
	rows, err := tx.QueryContext(ctx, %s, guardedArguments(values, %s)...)
	if err != nil {
		return unavailable("the detail rows could not be digested: " + err.Error())
	}
	defer rows.Close()
	var set []detailDigestRow
	for rows.Next() {
		raw := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range raw {
			pointers[i] = &raw[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return unavailable("the detail rows could not be digested: " + err.Error())
		}
		row := make(detailDigestRow, len(columns))
		for i, column := range columns {
			if row[i], err = detailDigestCanonicalValue(column, raw[i]); err != nil {
				return unavailable("the detail rows could not be digested: " + err.Error())
			}
		}
		set = append(set, row)
	}
	if err := rows.Err(); err != nil {
		return unavailable("the detail rows could not be digested: " + err.Error())
	}
	if reading.DetailDigest, err = detailDigestOf(columns, set); err != nil {
		return unavailable("the detail rows could not be digested: " + err.Error())
	}
	return reading
}

func guardedArguments(values map[string]any, parameters []string) []any {
	out := make([]any, 0, len(parameters))
	for _, parameter := range parameters {
		out = append(out, values[parameter])
	}
	return out
}
`, quoteAttributes(guard.HeaderAttributes), quote(guard.HeaderSQL), quoteList(guard.HeaderParameters),
		columns.String(), quote(guard.DigestSQL), quoteList(guard.DigestParameters))
	return nil
}

var persistenceStorage = regexp.MustCompile(`persistence\.(Storage\w+)`)

// detailDigestSource is the product's own digest definition as a file of the
// generated program: the same text, with the one TEI type it names written out
// and every top-level name under a detailDigest prefix.
func detailDigestSource() ([]byte, error) {
	values := map[string]persistence.StorageType{
		"StorageInt64": persistence.StorageInt64, "StorageDecimal": persistence.StorageDecimal,
		"StorageBoolean": persistence.StorageBoolean, "StorageVarchar": persistence.StorageVarchar,
		"StorageText": persistence.StorageText, "StorageJSON": persistence.StorageJSON,
		"StorageDate": persistence.StorageDate, "StorageDateTimeTZ": persistence.StorageDateTimeTZ,
	}
	used := map[string]bool{}
	for _, match := range persistenceStorage.FindAllStringSubmatch(detaildigest.Source, -1) {
		used[match[1]] = true
	}
	delete(used, "StorageType")
	var constants []string
	for name := range used {
		value, ok := values[name]
		if !ok {
			return nil, fmt.Errorf("the detail digest names storage type %s, which the generator does not carry", name)
		}
		constants = append(constants, fmt.Sprintf("\t%s StorageType = %s\n", name, quote(string(value))))
	}
	sort.Strings(constants)
	text, err := replaceOnce(strings.ReplaceAll(detaildigest.Source, "\r\n", "\n"),
		"\n\t\"tei/internal/database/persistence\"\n", "",
		"\npackage detaildigest\n", "\npackage main\n")
	if err != nil {
		return nil, err
	}
	text = "// Code generated by TEI targetgen; DO NOT EDIT.\n\n" + strings.ReplaceAll(text, "persistence.", "") +
		"\n// StorageType is the declared storage type of a detail column.\ntype StorageType string\n\nconst (\n" + strings.Join(constants, "") + ")\n"
	file, err := parser.ParseFile(token.NewFileSet(), "detail_digest.go", text, 0)
	if err != nil {
		return nil, fmt.Errorf("carry the detail digest: %w", err)
	}
	names := map[string]string{}
	add := func(name string) { names[name] = "detailDigest" + strings.ToUpper(name[:1]) + name[1:] }
	for _, declaration := range file.Decls {
		switch declared := declaration.(type) {
		case *ast.FuncDecl:
			if declared.Recv == nil {
				add(declared.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range declared.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					add(spec.Name.Name)
				case *ast.ValueSpec:
					for _, name := range spec.Names {
						add(name.Name)
					}
				}
			}
		}
	}
	return renameGeneratedIdentifiers([]byte(text), names)
}

// guardedOperationHandlerSource is the operation route of an operation that
// must state detail_digest. Every other operation keeps its route unchanged.
var guardedOperationHandlerSource = mustReplaceOnce(operationHandlerSource,
	"\tallowed := map[string]bool{\"expected\": true}\n",
	"\tallowed := map[string]bool{\"expected\": true, "+quote(operations.DeclaredUpdateDetailDigestField)+": true}\n",
	"\t// The generation, not the caller, says which Workspace this program is from.\n",
	"\tvar digest string\n\tif json.Unmarshal(body["+quote(operations.DeclaredUpdateDetailDigestField)+"], &digest) != nil || digest == \"\" {\n"+
		"\t\tanswer(w, http.StatusUnprocessableEntity, operationAnswer{Status: \"rejected\", Code: \"PRECONDITION_REQUIRED\", Message: \"state the detail_digest that was read together with the detail rows\"})\n\t\treturn\n\t}\n"+
		"\t// The generation, not the caller, says which Workspace this program is from.\n")

// guardedFormSource builds the header form from the header row the same way a
// row form is built, and adds the digest of the rows on the page.
func guardedFormSource() string {
	return mustReplaceOnce(strings.ReplaceAll(strings.ReplaceAll(screenOperationFormSource,
		"screenOperationFormsFor", "screenGuardedFormsFor"), "range screenOperations ", "range screenGuardedOperations "),
		"(row readerRow)", "(row readerRow, digest string)",
		"for one selected read row", "for the header of the detail rows shown",
		"\t\tbody := map[string]any{}\n",
		"\t\tbody := map[string]any{"+quote(operations.DeclaredUpdateDetailDigestField)+": digest}\n")
}

const guardedPageSource = `	offered := map[string]bool{}
	if reading.GuardWhy == "" {
		key := map[string]string{}
		for _, attribute := range screenGuardedKey {
			if cell := reading.Header[attribute]; cell != nil {
				key[attribute] = *cell
			}
		}
		if token, err := json.Marshal(key); err == nil {
			data.GuardedKey = string(token)
		}
		for _, attribute := range screenGuardedAttributes {
			value := "NULL"
			if cell := reading.Header[attribute]; cell != nil {
				value = *cell
			}
			data.GuardedHeader = append(data.GuardedHeader, screenValue{Attribute: attribute, Value: value})
		}
		data.GuardedForms = screenGuardedFormsFor(reading.Header, reading.DetailDigest)
	}
	for _, form := range data.GuardedForms {
		offered[form.ID] = true
	}
	data.GuardedWhy = reading.GuardWhy
	if data.GuardedWhy == "" {
		data.GuardedWhy = "the header row has no value for its key, version or an input of this operation"
	}
	for _, operation := range screenGuardedOperations {
		if !offered[operation.ID] {
			data.GuardedUnavailable = append(data.GuardedUnavailable, operation.ID)
		}
	}
`

// guardedTemplate adds the header operations to a detail page. The section does
// not depend on a selected row, so a header without details keeps its form.
func guardedTemplate(source string) (string, error) {
	return replaceOnce(source,
		"{{if .OperationForms}}<section", `{{if .GuardedHeader}}<div class="selected-row" data-screen-header><strong>Header</strong><dl>
{{range .GuardedHeader}}<dt>{{.Attribute}}</dt><dd>{{.Value}}</dd>{{end}}</dl></div>
{{end}}{{if .GuardedForms}}<section class="operations"><h2>Operations on the header of these rows</h2>
{{range .GuardedForms}}<form class="operation" method="post" action="{{.Route}}" data-operation-id="{{.ID}}" data-target-key="{{$.GuardedKey}}" data-body="{{.Body}}" data-detail-guard onsubmit="return screenOperationSubmit(event, this)">
<h3>{{.ID}}</h3>
{{range .Mutable}}<label>{{.Name}} <input name="{{.Name}}" value="{{.Value}}"></label>
{{end}}<button type="submit">Send operation</button>
<div class="operation-answer" role="status" aria-live="polite"></div></form>
{{end}}</section>{{end}}
{{range .GuardedUnavailable}}<p class="operation-unavailable" data-operation-id="{{.}}">{{.}}: {{$.GuardedWhy}}</p>
{{end}}{{if .OperationForms}}<section`,
		"{{end}}{{if .OperationForms}}<script>", "{{end}}{{if or .OperationForms .GuardedForms}}<script>",
		`  var currentRows = document.querySelector("[data-screen-rows]");`,
		`  var guarded = form.hasAttribute("data-detail-guard");
  var currentRows = document.querySelector("[data-screen-rows]") || document.querySelector("p.empty");`,
		`  var currentSelected = document.querySelector("[data-screen-selected]");`,
		`  var currentSelected = document.querySelector(guarded ? "[data-screen-header]" : "[data-screen-selected]");`,
		`  var freshSelected = fresh.querySelector("[data-screen-selected]") || fresh.querySelector(".selected-missing");`,
		`  var freshSelected = guarded ? fresh.querySelector("[data-screen-header]") : fresh.querySelector("[data-screen-selected]") || fresh.querySelector(".selected-missing");`,
		`  if (fresh.querySelector("[data-screen-selected]")) {`,
		`  if (guarded || fresh.querySelector("[data-screen-selected]")) {`,
		`  if (freshRows.hasAttribute("data-screen-rows")) {
    currentRows.innerHTML = freshRows.innerHTML;
  } else {
    currentRows.replaceChildren(document.importNode(freshRows, true));
  }`, `  currentRows.replaceWith(document.importNode(freshRows, true));`)
}
