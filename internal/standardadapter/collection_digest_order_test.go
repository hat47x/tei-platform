package standardadapter_test

import (
	"context"
	"testing"

	"tei/internal/standardadapter"
)

// TestStoredDigestIsDeterministicByTheDeclaredDetailKey fixes #8361's
// mechanical rule: the digest is a function of the stored detail set, not of
// the order the storage happens to return. The declared detail primary key
// gives the total order, and the hashed columns are the declared ones.
func TestStoredDigestIsDeterministicByTheDeclaredDetailKey(t *testing.T) {
	writer, _ := openCollectionDatabase(t)
	adapter := newCollection(t, writer)

	reload := func(t *testing.T, rows [][3]any) string {
		t.Helper()
		if _, err := writer.Exec(`DELETE FROM enrollments WHERE course_id = 1`); err != nil {
			t.Fatalf("clear detail: %v", err)
		}
		for _, row := range rows {
			if _, err := writer.Exec(
				`INSERT INTO enrollments (enrollment_id, course_id, student_id, status) VALUES (?, 1, ?, ?)`,
				row[0], row[1], row[2]); err != nil {
				t.Fatalf("insert detail row: %v", err)
			}
		}
		digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
		if err != nil {
			t.Fatalf("read the stored digest: %v", err)
		}
		return digest
	}

	first := reload(t, [][3]any{
		{int64(10), int64(500), "enrolled"},
		{int64(11), int64(501), "active"},
	})
	reversed := reload(t, [][3]any{
		{int64(11), int64(501), "active"},
		{int64(10), int64(500), "enrolled"},
	})
	if first != reversed {
		t.Fatalf("the same set in a different physical order hashed differently: %q vs %q", first, reversed)
	}

	added := reload(t, [][3]any{
		{int64(10), int64(500), "enrolled"},
		{int64(11), int64(501), "active"},
		{int64(12), int64(502), "enrolled"},
	})
	if added == reversed {
		t.Fatal("adding a detail row did not change the digest")
	}

	changed := reload(t, [][3]any{
		{int64(10), int64(500), "active"},
		{int64(11), int64(501), "active"},
		{int64(12), int64(502), "enrolled"},
	})
	if changed == added {
		t.Fatal("changing a detail attribute did not change the digest")
	}

	removed := reload(t, [][3]any{
		{int64(11), int64(501), "active"},
		{int64(12), int64(502), "enrolled"},
	})
	if removed == changed {
		t.Fatal("removing a detail row did not change the digest")
	}
}

func TestStoredDigestRefusesAMappingWithoutADeclaredKey(t *testing.T) {
	writer, _ := openCollectionDatabase(t)
	base := newCollection(t, writer)
	world := collectionWorld()
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData == "school.enrollment" {
			world.Persistence[i].PrimaryKey = nil
		}
	}
	adapter, err := standardadapter.NewCollection(world, writer, base.Dialect, "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	_, err = adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err == nil {
		t.Fatal("a detail mapping without a declared primary key must refuse the digest read")
	}
}
