package main

import (
	"reflect"
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/semantic"
)

func TestRecordKeyIsNotChosenByOrder(t *testing.T) {
	data := &semantic.Data{ID: "s.d", CandidateKeys: []semantic.CandidateKey{
		{ID: "s.d.a", Attributes: []core.CanonicalID{"s.d.x"}},
		{ID: "s.d.b", Attributes: []core.CanonicalID{"s.d.y"}},
	}}
	if got := recordKey(data, driver.DeclaredBrowseRelations{}); got != nil {
		t.Fatalf("a key was picked: %v", got)
	}
	got := recordKey(data, driver.DeclaredBrowseRelations{PrimaryKey: []core.CanonicalID{"s.d.y"}})
	if !reflect.DeepEqual(got, []core.CanonicalID{"s.d.y"}) {
		t.Fatalf("the primary key did not settle the identity: %v", got)
	}
}
