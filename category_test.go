package main

import (
	"testing"
)

// 分类只允许两级：一级下面可以建二级，二级下面不能再建。
func TestCategoryMaxTwoLevels(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	root, err := a.CreateCategory("一级", "", 0)
	if err != nil {
		t.Fatalf("建一级分类失败: %v", err)
	}
	sub, err := a.CreateCategory("二级", "", root.ID)
	if err != nil {
		t.Fatalf("建二级分类失败: %v", err)
	}
	if sub.ParentID != root.ID {
		t.Fatalf("二级分类的 parent 不对: got %d want %d", sub.ParentID, root.ID)
	}
	if _, err := a.CreateCategory("三级", "", sub.ID); err == nil {
		t.Fatal("二级分类下不应该还能建分类")
	}
	// 同级重名仍然要拦住
	if _, err := a.CreateCategory("二级", "", root.ID); err == nil {
		t.Fatal("同一层级下的同名分类应该被拒绝")
	}
	// 改名字时颜色传空，不能把原来的颜色冲掉
	var before string
	if err := a.db.QueryRow("SELECT color FROM categories WHERE id = ?", sub.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := a.UpdateCategory(sub.ID, "二级改名", ""); err != nil {
		t.Fatalf("改名失败: %v", err)
	}
	var after string
	if err := a.db.QueryRow("SELECT color FROM categories WHERE id = ?", sub.ID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("改名不该改动颜色: before=%s after=%s", before, after)
	}
}