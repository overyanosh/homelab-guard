package store

import "testing"

func TestServiceDependenciesLifecycle(t *testing.T) {
	st := newTestStore(t)
	first, err := st.AddServiceDependency("NAS/nextcloud", "NAS/postgres", "database")
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if first.ID == 0 || first.Source != "NAS/nextcloud" {
		t.Fatalf("dependency = %+v", first)
	}
	updated, err := st.AddServiceDependency("NAS/nextcloud", "NAS/postgres", "primary db")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.ID != first.ID || updated.Note != "primary db" {
		t.Fatalf("upsert = %+v", updated)
	}
	if _, err := st.AddServiceDependency("NAS/a", "NAS/a", ""); err == nil {
		t.Fatal("self dependency must be rejected")
	}
	list, err := st.ListServiceDependencies()
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, err %v", list, err)
	}
	removed, err := st.DeleteServiceDependency(first.ID)
	if err != nil || !removed {
		t.Fatalf("delete = %v, err %v", removed, err)
	}
	if list, _ := st.ListServiceDependencies(); len(list) != 0 {
		t.Fatalf("remaining = %+v", list)
	}
}

func TestListStacks(t *testing.T) {
	st := newTestStore(t)
	if err := st.SaveStack("media", "services: {}", ""); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := st.SaveStack("node6/cloud", "services: {}", ""); err != nil {
		t.Fatalf("save: %v", err)
	}
	stacks, err := st.ListStacks()
	if err != nil || len(stacks) != 2 {
		t.Fatalf("stacks = %+v, err %v", stacks, err)
	}
	if stacks[0].Name != "media" || stacks[1].Name != "node6/cloud" {
		t.Fatalf("unexpected order: %+v", stacks)
	}
}
