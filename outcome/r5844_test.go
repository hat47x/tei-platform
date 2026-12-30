package threeelement

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReview5844(t *testing.T) {
	filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		raw, err := os.ReadFile(path)
		var m ThreeElementModel
		if err != nil || !strings.Contains(string(raw), `"compositeKey"`) || json.Unmarshal(raw, &m) != nil || len(m.DataElements) == 0 {
			return nil
		}
		report := ValidateModel(m)
		count := map[string]int{}
		for _, x := range report.Diagnostics {
			if strings.Contains(x.Code, "KEY") {
				count[x.Severity+":"+x.Code]++
			}
		}
		t.Logf("SAYS %s ok=%v %v", path, report.OK, count)
		return nil
	})
}
