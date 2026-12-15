package notebook

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSQLReadLimitRejectsPartialTable(t *testing.T) {
	dir := t.TempDir()
	createSQLiteFixture(t, filepath.Join(dir, "sales.db"))
	session := NewSession(SessionOptions{BaseDir: dir, DBPath: "sales.db"})
	defer session.Close()

	const query = "SELECT region, amount FROM sales"
	ctx := context.Background()
	got, err := session.sqlWithContext(ctx, query, 2)
	if err != nil || got == nil || got.Height() != 2 {
		t.Fatalf("exact row limit: table=%v, error=%v", got, err)
	}
	got, err = session.sqlWithContext(ctx, query, 1)
	if got != nil || err == nil || !strings.Contains(err.Error(), "exceeds 1 rows") {
		t.Fatalf("row overflow must return no table: table=%v, error=%v", got, err)
	}
	got, err = session.sqlWithContext(ctx, query+" WHERE 1=0", 1)
	if err != nil || got == nil || got.Height() != 0 || len(got.Columns) != 2 {
		t.Fatalf("empty query: table=%v, error=%v", got, err)
	}
	got, err = session.sqlWithContext(ctx, query, 2)
	if err != nil || got == nil || got.Height() != 2 {
		t.Fatalf("read after rejection: table=%v, error=%v", got, err)
	}
}

func TestSQLReadCanceledOrExpiredContextReturnsNoTable(t *testing.T) {
	dir := t.TempDir()
	createSQLiteFixture(t, filepath.Join(dir, "sales.db"))
	session := NewSession(SessionOptions{BaseDir: dir, DBPath: "sales.db"})
	defer session.Close()
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, release := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer release()
	const query = "SELECT region, amount FROM sales"
	for _, ctx := range []context.Context{canceled, expired} {
		got, err := session.sqlWithContext(ctx, query, 2)
		if got != nil || !errors.Is(err, ctx.Err()) {
			t.Fatalf("before opening: table=%v, error=%v, want=%v", got, err, ctx.Err())
		}
	}
	got, err := session.sqlWithContext(context.Background(), query, 2)
	if err != nil || got == nil || got.Height() != 2 {
		t.Fatalf("normal read: table=%v, error=%v", got, err)
	}
	for _, ctx := range []context.Context{canceled, expired} {
		got, err := queryTable(ctx, session.db, query, 2)
		if got != nil || !errors.Is(err, ctx.Err()) {
			t.Fatalf("open database: table=%v, error=%v, want=%v", got, err, ctx.Err())
		}
	}
}

func TestSQLDriverTimeKeepsFractionalSeconds(t *testing.T) {
	zone := time.FixedZone("JST", 9*60*60)
	for _, tc := range []struct {
		nanoseconds int
		want        string
	}{
		{0, "2026-04-01T00:00:00Z"},
		{1000, "2026-04-01T00:00:00.000001Z"},
		{123456789, "2026-04-01T00:00:00.123456789Z"},
	} {
		value := time.Date(2026, 4, 1, 9, 0, 0, tc.nanoseconds, zone)
		got := driverCellTyped(value, "TIMESTAMPTZ")
		if got.Kind != KindText || got.Text != tc.want {
			t.Errorf("time %v: got %+v, want text %q", value, got, tc.want)
		}
	}
}
