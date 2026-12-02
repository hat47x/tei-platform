package main

import (
    "fmt"
    "tei/internal/documentdraft"
    "tei/internal/threeelement"
    "os"
)

func main() {
    draft, err := documentdraft.Build(documentdraft.Request{
        DocumentKind: documentdraft.DocumentKindThreeElementDiagram,
        ModelPath:    "testdata/three-element/tei-self-model/model.json",
    })
    if err != nil { panic(err) }
    d := draft.Occurrences[0].Content.Diagram
    rel := 0
    for _, e := range d.Edges {
        if e.Source == documentdraft.DiagramEdgeSourceDataRelation { rel++ }
    }
    fmt.Printf("nodes=%d edges=%d cruds=%d rel=%d xref=%d\n", len(d.Nodes), len(d.Edges), len(d.CRUDs), rel, len(d.Edges)-rel)
    raw, _ := os.ReadFile("testdata/three-element/tei-self-model/model.json")
    m, err := threeelement.DecodeModel(raw)
    if err != nil { panic(err) }
    fmt.Printf("data=%d functions=%d business=%d fingerprint=%s\n", len(m.DataElements), len(m.FunctionElements), len(m.BusinessElements), threeelement.ModelFingerprint(m))
}
