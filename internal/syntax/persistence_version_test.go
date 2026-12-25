package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/syntax"
)

func TestParsePersistenceVersionAttribute(t *testing.T) {
	mapping, err := syntax.NewParser(`persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.orders
    column sales.order.order_id -> order_id storage int64 required
    column sales.order.revision -> revision storage int64 required
    version sales.order.revision
    primary-key sales.order.order_id
}`).ParsePersistence()
	if err != nil {
		t.Fatal(err)
	}
	if mapping.VersionAttribute != core.MustCanonicalID("sales.order.revision") {
		t.Fatalf("version attribute=%q", mapping.VersionAttribute)
	}

	withoutVersion, err := syntax.NewParser(`persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.orders
    column sales.order.order_id -> order_id storage int64 required
    primary-key sales.order.order_id
}`).ParsePersistence()
	if err != nil {
		t.Fatal(err)
	}
	if withoutVersion.VersionAttribute != "" {
		t.Fatalf("a mapping without a version declaration gained %q", withoutVersion.VersionAttribute)
	}
}

func TestParsePersistenceVersionRejectsASecondDeclaration(t *testing.T) {
	_, err := syntax.NewParser(`persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.orders
    column sales.order.revision -> revision storage int64 required
    version sales.order.revision
    version sales.order.revision
}`).ParsePersistence()
	if err == nil || !strings.Contains(err.Error(), "more than one version attribute") {
		t.Fatalf("error=%v", err)
	}
}
