package operations

import (
	"testing"

	"tei/internal/workspace"
)

func TestDSH09InspectRealFixtures(t *testing.T) {
	for _, root := range []string{"../../reference/standard-crud/workspace", "../../reference/model-driven-pattern/workspace"} {
		loaded, err := workspace.Load(root)
		if err != nil {
			t.Fatalf("load %s: %v", root, err)
		}
		t.Logf("ROOT %s apps=%d mappings=%d", root, len(loaded.World.Applications), len(loaded.World.Persistence))
		for _, app := range loaded.World.Applications {
			t.Logf("APP %s aliases:", app.ID)
			for _, d := range app.Databases {
				t.Logf("  alias=%s target=%s access=%s", d.Alias, d.TargetDatabase, d.Access)
			}
		}
		for _, m := range loaded.World.Persistence {
			t.Logf("MAP id=%s data=%s db=%s table=%s version=%s cols=%d", m.ID, m.SemanticData, m.Database, m.Table, m.VersionAttribute, len(m.Columns))
		}
		surface := DeriveOperationSurface(loaded.World, "")
		for _, op := range surface.Operations {
			if op.Kind == "update" || op.Kind == "save_collection" {
				t.Logf("OP %s kind=%s target=%s binding=%s basis=%s", op.ID, op.Kind, op.Target, op.Binding, op.Basis)
			}
		}
		for _, g := range surface.Gaps {
			if g.Kind == "update" || g.Kind == "save_collection" {
				t.Logf("GAP %s kind=%s reason=%s detail=%s", g.Target, g.Kind, g.Reason, g.Detail)
			}
		}
	}
}
