package query

import (
	"tei/internal/core"
	"tei/internal/environment"
)

// ResultColumnMappingは、native Queryが返す一つのraw列labelをSemantic attributeへ結び付ける。
//
// Persistence Mappingは保存構造との対応を所有するのに対し、このmappingはQuery固有の結果射影を所有する。
// DriverやProviderは、列名の類似やPersistence Mappingからこの意味を推測しない。
// Inputは、Queryが受け付けるパラメータである。
type Input struct {
	Name core.LocalName   `json:"name"`
	Type core.CanonicalID `json:"type"`
	// Optional marks an input the caller may leave out. A left-out optional
	// input binds as SQL NULL, so the Query's own SQL decides what an absent
	// value means (a filter that matches everything, a default, or an empty
	// result). A required input that is left out is an argument error of the
	// caller; it is never filled with a value the caller did not write.
	Optional bool `json:"optional,omitempty"`
}

type ResultColumnMapping struct {
	Column    string           `json:"column"`
	Attribute core.CanonicalID `json:"attribute"`
}

type EmbeddedSQL struct {
	ID            core.CanonicalID             `json:"id"`
	Application   core.CanonicalID             `json:"application"`
	Datasource    core.LocalName               `json:"datasource"`
	Dialect       environment.DatabaseProvider `json:"dialect"`
	Source        string                       `json:"source"`
	Inputs        []Input                      `json:"inputs,omitempty"`
	ResultColumns []ResultColumnMapping        `json:"resultColumns,omitempty"`
}
