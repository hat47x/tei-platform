package remotesupply

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// publishedDocument reads the published contract from the repository. The
// loader resolves the path relative to this file so the tests and any local
// consumer read the same disclosure regardless of the working directory.
func publishedDocument() ([]byte, error) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		return nil, fmt.Errorf("resolve the published document path")
	}
	root := filepath.Dir(thisFile)
	path := filepath.Join(root, publishedDocumentPath)
	document, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the published document: %w", err)
	}
	return document, nil
}
