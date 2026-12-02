package main

import (
    "encoding/json"
    "fmt"
    "tei/internal/documentdraft"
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
    b, _ := json.MarshalIndent(d, "", " ")
    _ = b
}
