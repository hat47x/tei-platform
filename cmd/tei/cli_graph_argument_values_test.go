package main

import (
	"slices"
	"strings"
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/modelref/diagrambridge"
	"tei/internal/operations"
)

// #6961 acceptance 6: `tei commands` names the graph row's closed value sets,
// so a caller can build an invocation without reading the source. The sets are
// read from the packages that validate them (graphview's figure set, the
// GraphOperation list, the walk directions), the same way the trace row reads
// its direction and mode sets. This test pins both the row and the help listing
// to those accessors, so a new figure (for example time-series added by #7910)
// appears in the discovery face without a second list to update here.

func graphCatalogRecord(t *testing.T) cliCommandRecord {
	t.Helper()
	for _, record := range commandCatalog().Commands {
		if record.Name == "graph" {
			return record
		}
	}
	t.Fatalf("the catalog does not advertise graph")
	return cliCommandRecord{}
}

func TestGraphCatalogAdvertisesItsClosedValueSets(t *testing.T) {
	record := graphCatalogRecord(t)
	kinds := slices.Concat(operations.TraceSubjectKinds, diagrambridge.DiagramSubjectKinds)
	want := map[string][]string{
		"subject-kind":    kinds,
		"to-subject-kind": kinds,
		"figure":          graphview.FigureNames(),
		"graph-op":        graphOperationNames(),
		"direction":       modelref.WalkDirections,
	}
	for flag, values := range want {
		got, ok := record.ArgumentValues[flag]
		if !ok {
			t.Errorf("graph advertises no -%s value set; a caller has to read prose or guess", flag)
			continue
		}
		if !slices.Equal(got, values) {
			t.Errorf("graph -%s advertises %v, want %v", flag, got, values)
		}
		if record.ArgumentType[flag] != "string" {
			t.Errorf("graph -%s argumentType=%q, want string", flag, record.ArgumentType[flag])
		}
	}
}

func TestGraphHelpPrintsTheAdvertisedValueSets(t *testing.T) {
	out, code := runCLIProcess(t, sharedCLIBinary(t), "graph", "-h")
	if code != 0 {
		t.Fatalf("graph -h exit=%d", code)
	}
	help := string(out)
	sets := map[string][]string{
		"figure":    graphview.FigureNames(),
		"graph-op":  graphOperationNames(),
		"direction": modelref.WalkDirections,
	}
	for flag, want := range sets {
		t.Run(flag, func(t *testing.T) {
			if !strings.Contains(help, strings.Join(want, ", ")) {
				t.Errorf("graph -h does not print the -%s values %q", flag, strings.Join(want, ", "))
			}
		})
	}
}
