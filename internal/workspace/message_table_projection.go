package workspace

import (
	"tei/internal/messagedecl"
)

// ProjectMessageTables copies the loaded Workspace's message tables into the
// leaf shape internal/messagedecl declares.
//
// The resolver must not depend on the loader: a frozen-World build excludes the
// Workspace loader and the syntax parser from its closure (#6871), so a display
// path that carried the loader's type would drag them back in. This projection
// is the one place where the loader's shape becomes the resolver's shape. A
// change to the Workspace's declaration lands here first, and the resolver
// keeps working unchanged.
//
// It deliberately drops the file path and the source ranges: a display does not
// need where a text came from, and carrying them would couple the resolver to
// the source index.
func (r Result) ProjectMessageTables() []messagedecl.Table {
	tables := r.MessageTables
	out := make([]messagedecl.Table, 0, len(tables))
	for _, table := range tables {
		projected := messagedecl.Table{
			Sheet:     table.Sheet,
			Languages: make([]messagedecl.Language, 0, len(table.Languages)),
			Messages:  make([]messagedecl.Message, 0, len(table.Messages)),
		}
		for _, language := range table.Languages {
			projected.Languages = append(projected.Languages, messagedecl.Language{
				Tag:      language.Tag,
				Editable: language.Editable,
			})
		}
		for _, message := range table.Messages {
			texts := make(map[string]string, len(message.Texts))
			for tag, text := range message.Texts {
				texts[tag] = text
			}
			projected.Messages = append(projected.Messages, messagedecl.Message{
				ID:    message.ID,
				Kind:  message.Kind,
				Texts: texts,
			})
		}
		out = append(out, projected)
	}
	return out
}
