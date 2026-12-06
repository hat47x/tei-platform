package workspace

import (
	"tei/internal/messageresolve"
)

// ProjectMessageTables copies the loaded Workspace's message tables into the
// leaf shape internal/messageresolve declares.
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
func (r Result) ProjectMessageTables() []messageresolve.Table {
	tables := r.MessageTables
	out := make([]messageresolve.Table, 0, len(tables))
	for _, table := range tables {
		projected := messageresolve.Table{
			Sheet:     table.Sheet,
			Languages: make([]messageresolve.Language, 0, len(table.Languages)),
			Messages:  make([]messageresolve.Message, 0, len(table.Messages)),
		}
		for _, language := range table.Languages {
			projected.Languages = append(projected.Languages, messageresolve.Language{
				Tag:      language.Tag,
				Editable: language.Editable,
			})
		}
		for _, message := range table.Messages {
			texts := make(map[string]string, len(message.Texts))
			for tag, text := range message.Texts {
				texts[tag] = text
			}
			projected.Messages = append(projected.Messages, messageresolve.Message{
				ID:    message.ID,
				Kind:  message.Kind,
				Texts: texts,
			})
		}
		out = append(out, projected)
	}
	return out
}
