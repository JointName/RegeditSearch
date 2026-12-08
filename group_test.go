package main

import "testing"

// TestRealtimeGroupInsert: hits must be inserted into their group in arrival order, groups separated by title rows
func TestRealtimeGroupInsert(t *testing.T) {
	a := &App{}
	a.initGroupedList()

	a.appendResult(Result{Kind: "值", Hit: "值数据", Path: "B", Name: "x"}, false)
	a.appendResult(Result{Kind: "键", Hit: "项名", Path: "C"}, false)
	a.appendResult(Result{Kind: "值", Hit: "值名", Path: "A", Name: "y"}, false)
	a.appendResult(Result{Kind: "键", Hit: "项名", Path: "D"}, false)

	if a.totalRows() != 7 {
		t.Fatalf("行数应为 3 标题+4 数据=7，实际 %d", a.totalRows())
	}
	for _, r := range []int{0, 3, 5} {
		if !a.isTitleRow(r) {
			t.Fatalf("第 %d 行应为分组标题行", r)
		}
	}
	// group 0 (key name) rows 1 and 2 hold C and D; group 1 (value name) row 4 holds A; group 2 (value data) row 6 holds B
	want := map[int]string{1: "C", 2: "D", 4: "A", 6: "B"}
	for row, path := range want {
		i, ok := a.rowResult(row)
		if !ok {
			t.Fatalf("第 %d 行映射失败", row)
		}
		if a.results[i].Path != path {
			t.Fatalf("第 %d 行应为 %s，实际 %s", row, path, a.results[i].Path)
		}
	}
	if _, ok := a.rowResult(0); ok {
		t.Fatalf("标题行不该映射到结果")
	}
	if a.gCount[0] != 2 || a.gCount[1] != 1 || a.gCount[2] != 1 {
		t.Fatalf("分组计数不对：%v", a.gCount)
	}
}

// TestRebuildGroupsAfterDelete: rebuilding after a delete must keep grouping and row mapping consistent
func TestRebuildGroupsAfterDelete(t *testing.T) {
	a := &App{}
	a.initGroupedList()
	a.appendResult(Result{Kind: "键", Hit: "项名", Path: "K1"}, false)
	a.appendResult(Result{Kind: "值", Hit: "值名", Path: "K1", Name: "v1"}, false)
	a.appendResult(Result{Kind: "值", Hit: "值数据", Path: "K2", Name: "v2", Data: "x"}, false)

	a.results = []Result{a.results[2]}
	a.rebuildGroups()
	if a.totalRows() != 2 {
		t.Fatalf("重建后应只有值数据段（1 标题+1 数据=2 行），实际 %d", a.totalRows())
	}
	if a.gCount[0] != 0 || a.gCount[1] != 0 || a.gCount[2] != 1 {
		t.Fatalf("重建后分组计数不对：%v", a.gCount)
	}
	if a.shown[0] || a.shown[1] || !a.shown[2] {
		t.Fatalf("重建后只应显示值数据段：%v", a.shown)
	}
	i, ok := a.rowResult(1)
	if !ok || a.results[i].Name != "v2" {
		t.Fatalf("重建后第 1 行应映射到唯一那条结果")
	}
}
