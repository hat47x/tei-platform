package xeadsource

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Two generations of one small synthetic design Source (#950, #1031).
// Nothing here comes from a real model. Every expected value was written by
// hand from the Source below, not copied from the output.
const twoGenerationSource = `<System FormatVersion="1.2" Name="Demo">
  <DataType ID="D_INT" Name="Count" BasicType="INTEGER"/>
  <DataType ID="D_DEC" Name="Amount" BasicType="DECIMAL"/>
  <Table ID="T1" Name="Order"><TableField ID="F1" Name="OrderNo" DataTypeID="D_INT"/></Table>
  <Table ID="T2" Name="Item"><TableField ID="F3" Name="Qty" DataTypeID="D_INT"/></Table>
  <Function ID="FN1" Name="OrderEntry">
    <IOPanel ID="P1" Name="Entry"/>
    <IOTable ID="IO1" TableID="T1" OpC="+" OpR="+" OpU="+"/>
    <IOTable ID="IO2" TableID="T2" OpR="+"/>
  </Function>
  <Task ID="TK1" Name="HandleOrder">
    <TaskAction ID="A1" Label="look at order"><TaskFunctionIO ID="TF1" FunctionID="FN1" IOID="P1"/></TaskAction>
  </Task>
</System>`

func TestTwoGenerationSyntheticSource(t *testing.T) {
	contract, err := os.ReadFile(filepath.Join("..", "..", "reference", "xead-source-transcription-contract.synthetic.json"))
	if err != nil {
		t.Fatal(err)
	}
	const baseTables = "T1:Order(F1:OrderNo:D_INT) T2:Item(F3:Qty:D_INT)"
	cases := []struct {
		name, old, new string
		tables         string // table and field identities, names and type references
		operations     string // Function-to-Table operations written in the Source
		unresolved     string
		studioReports  string // element/attribute the Studio observation must name
		relational     string // codes of DiagnoseRelationalSourceFacts
		gap            string // set when the row records a limit of today's reader, not a wanted result
	}{
		{name: "first generation", tables: baseTables, operations: "CRU R"},
		{name: "second generation changes one type", old: `Name="Qty" DataTypeID="D_INT"`, new: `Name="Qty" DataTypeID="D_DEC"`,
			tables: "T1:Order(F1:OrderNo:D_INT) T2:Item(F3:Qty:D_DEC)", operations: "CRU R"},
		{name: "ID reused for another table", old: `Name="Item"><TableField ID="F3" Name="Qty"`, new: `Name="Warehouse"><TableField ID="F3" Name="Capacity"`,
			tables: "T1:Order(F1:OrderNo:D_INT) T2:Warehouse(F3:Capacity:D_INT)", operations: "CRU R",
			gap: "nothing says that T2 now means another thing"},
		{name: "same table name, another ID", old: `Name="Item"`, new: `Name="Order"`,
			tables: "T1:Order(F1:OrderNo:D_INT) T2:Order(F3:Qty:D_INT)", operations: "CRU R"},
		{name: "same table ID twice", old: `<Table ID="T2"`, new: `<Table ID="T1"`,
			tables: "T1:Order(F1:OrderNo:D_INT) T1:Item(F3:Qty:D_INT)", operations: "",
			unresolved: "iotable-table-ambiguous iotable-table-not-found",
			relational: "table-id-duplicate",
			gap:        "only the Studio observation is silent about the duplicate ID; DiagnoseRelationalSourceFacts reports it"},
		{name: "alias equal to another table name", old: `Name="Item"`, new: `Name="Item" Alias="Order"`,
			tables: baseTables, operations: "CRU R", studioReports: "Table/Alias"},
		{name: "unknown element", old: `<TableField ID="F3"`, new: `<Trigger ID="TG1"/><TableField ID="F3"`,
			tables: baseTables, operations: "CRU R", studioReports: "Trigger/"},
		{name: "misspelled IOTable", old: `<IOTable ID="IO2"`, new: `<IOTabel ID="IO2"`,
			tables: baseTables, operations: "CRU", studioReports: "IOTabel/",
			gap: "the cross view loses the table use without an unresolved entry"},
		{name: "misspelled operation", old: `OpU="+"`, new: `Opu="+"`,
			tables: baseTables, operations: "CR R", studioReports: "IOTable/Opu",
			gap: "the cross view loses the update without an unresolved entry"},
		{name: "unknown Function", old: `FunctionID="FN1"`, new: `FunctionID="NONE"`,
			tables: baseTables, operations: "CRU R", unresolved: "task-function-io-function-not-found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text := twoGenerationSource
			if tc.old != "" {
				if strings.Count(text, tc.old) != 1 {
					t.Fatalf("the change must match once: %q", tc.old)
				}
				text = strings.Replace(text, tc.old, tc.new, 1)
			}
			source := []byte(text)

			doc, err := Parse(FormatXead, source)
			if err != nil {
				t.Fatal(err)
			}
			studio, err := ProjectStudioObservation(doc)
			if err != nil {
				t.Fatal(err)
			}
			var tables []string
			for _, table := range studio.Tables {
				var fields []string
				for _, field := range table.Fields {
					fields = append(fields, field.Source.ID+":"+field.Name+":"+field.DataType.ID)
				}
				tables = append(tables, table.Source.ID+":"+table.Name+"("+strings.Join(fields, ",")+")")
			}
			if got := strings.Join(tables, " "); got != tc.tables {
				t.Errorf("tables = %s, want %s", got, tc.tables)
			}
			// The observation covers tables and fields only and names every other
			// element as unsupported. A new report about a table or a field fails
			// here, so a recorded limit does not outlive its fix.
			found := tc.studioReports == ""
			for _, diagnostic := range studio.Diagnostics {
				report := diagnostic.Element + "/" + diagnostic.Attribute
				if report == tc.studioReports {
					found = true
				} else if diagnostic.Element == "Table" || diagnostic.Element == "TableField" {
					t.Errorf("the Studio observation also reports %s %s (recorded limit: %q)", diagnostic.Code, report, tc.gap)
				}
			}
			if !found {
				t.Errorf("the Studio observation does not report %s", tc.studioReports)
			}
			var relational []string
			for _, diagnostic := range DiagnoseRelationalSourceFacts(doc, ExtractRelationalSourceFacts(doc)) {
				relational = append(relational, diagnostic.Code)
			}
			if got := strings.Join(relational, " "); got != tc.relational {
				t.Errorf("relational diagnostics = %q, want %q", got, tc.relational)
			}

			view, err := BuildCrossViewProjection(FormatXead, source, contract)
			if err != nil {
				t.Fatal(err)
			}
			var operations, unresolved []string
			for _, edge := range view.SourceEdges {
				if edge.Kind == "function-table-operation" {
					operations = append(operations, edge.Operations)
				}
				// A use written on a Function is not the action's own effect.
				if strings.HasPrefix(edge.Kind, "action-") && edge.Operations != "" {
					t.Errorf("the Source edge %s carries operations %s", edge.Kind, edge.Operations)
				}
			}
			for _, item := range view.Unresolved {
				unresolved = append(unresolved, item.Code)
			}
			sort.Strings(operations)
			sort.Strings(unresolved)
			if got := strings.Join(operations, " "); got != tc.operations {
				t.Errorf("operations = %q, want %q (recorded limit: %q)", got, tc.operations, tc.gap)
			}
			if got := strings.Join(unresolved, " "); got != tc.unresolved {
				t.Errorf("unresolved = %q, want %q (recorded limit: %q)", got, tc.unresolved, tc.gap)
			}
			if string(source) != text {
				t.Error("reading changed the Source")
			}
		})
	}
}
