package targetgen

import (
	"fmt"
	"sort"
	"strings"
)

// readerNotDeclared refuses a reader the Workspace does not declare and names
// the ones it does.
//
// The guide passes `-reader` a long ID; a caller that mistypes it has no way to
// recover from "not declared" alone, because the ID is not derivable from the
// value it typed. The alternatives are exactly the readers Resources indexes,
// and `tei target-readers` lists the same set with their inputs and attributes.
func readerNotDeclared(resources Resources, readerID string) error {
	declared := make([]string, 0, len(resources.readers))
	seen := map[string]bool{}
	for _, readers := range resources.readers {
		for _, reader := range readers {
			if reader.ID == "" || seen[reader.ID] {
				continue
			}
			seen[reader.ID] = true
			declared = append(declared, reader.ID)
		}
	}
	sort.Strings(declared)
	if len(declared) == 0 {
		return fmt.Errorf("the named reader %s is not declared by this Workspace; the Workspace declares no reader", readerID)
	}
	return fmt.Errorf("the named reader %s is not declared by this Workspace; declared readers: %s", readerID, strings.Join(declared, ", "))
}
