package services

import "testing"

// The category tree and the selection's actions (decisions 0081, 0082).
func TestCategoryTreeAndSetMany(t *testing.T) {
	e := newEnv(t)
	a, _ := newApp(t, e, nil)
	var ids []string
	for _, title := range []string{"Rake", "Saw"} {
		it, err := a.Items.Create(NewItem{Type: "note", Title: title})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, it.ID)
	}
	if n, err := a.Items.SetMany(ids, []string{"category=home/garden"}); err != nil || n != 2 {
		t.Fatalf("SetMany: %d, %v", n, err)
	}
	if ok, err := a.Items.AddCategory("note", "Drafts"); !ok || err != nil {
		t.Fatalf("AddCategory: %v, %v", ok, err)
	}
	tree, err := a.Items.CategoryTree("note")
	if err != nil || len(tree) != 2 || tree[0].Name != "Drafts" || !tree[0].Empty || tree[1].Total != 2 ||
		tree[1].Children[0].Path != "home / garden" || tree[1].Children[0].Children == nil {
		t.Fatalf("tree: %+v, %v", tree, err)
	}
	if n, err := a.Items.MoveCategory("note", "home", "House"); err != nil || n != 2 {
		t.Fatalf("MoveCategory: %d, %v", n, err)
	}
	if n, err := a.Items.RemoveCategory("note", "House / garden", "Drafts"); err != nil || n != 2 {
		t.Fatalf("RemoveCategory: %d, %v", n, err)
	}
	if list, _ := a.Items.List(ItemFilter{Type: "note", Category: "drafts"}); len(list) != 2 {
		t.Errorf("in Drafts: %d", len(list))
	}
	if _, err := a.Items.CategoryTree("memo"); err == nil {
		t.Error("memo categories")
	}
	if err := a.Items.DeleteMany(ids); err != nil {
		t.Fatal(err)
	}
	if list, _ := a.Items.List(ItemFilter{Type: "note"}); len(list) != 0 {
		t.Errorf("left after DeleteMany: %d", len(list))
	}
}
