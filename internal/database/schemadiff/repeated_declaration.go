package schemadiff

import (
	"fmt"

	"tei/internal/database/physical"
)

// refuseRepeatedDeclarations refuses a declared schema in which two tables, or
// two columns or indexes of one table, have the same name when case is ignored.
// The comparison keeps one entry per such name, so the other declaration would
// leave the plan without a word, and its columns would be planned for removal
// as if nothing declared them. Two mappings may each declare a part of one
// table, so this is reachable from a workspace that passes validation.
func refuseRepeatedDeclarations(desired physical.SchemaSnapshot) error {
	check := func(kind string, names []string) error {
		first := make(map[string]string, len(names))
		for _, name := range names {
			if other, repeated := first[norm(name)]; repeated {
				return fmt.Errorf("the declarations name %s more than once: %q and %q. TEI compares names without case and plans one declaration for each, so the other would be lost. Write one declaration for it, or use names that differ in more than case", kind, other, name)
			}
			first[norm(name)] = name
		}
		return nil
	}
	var tables []string
	for _, table := range desired.Tables {
		tables = append(tables, table.QualifiedName())
	}
	if err := check("a table", tables); err != nil {
		return err
	}
	for _, table := range desired.Tables {
		var columns, indexes []string
		for _, column := range table.Columns {
			columns = append(columns, column.Name)
		}
		for _, index := range table.Indexes {
			indexes = append(indexes, index.Name)
		}
		if err := check("a column of "+table.QualifiedName(), columns); err != nil {
			return err
		}
		if err := check("an index on "+table.QualifiedName(), indexes); err != nil {
			return err
		}
	}
	return nil
}
