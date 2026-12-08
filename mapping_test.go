package main

import (
	"fmt"
	"testing"
)

// verify the row to result mapping: every row maps back to the correct result and every result appears exactly once
func checkMapping(t *testing.T, a *App, tag string) {
	t.Helper()
	seen := map[int]int{}
	rows := a.totalRows()
	titleRows := 0
	for row := 0; row < rows; row++ {
		if k, ok := a.titleGroup(row); ok {
			titleRows++
			// a title row must be followed directly by that group's data
			if a.gCount[k] == 0 {
				t.Fatalf("%s: 第 %d 行是标题但 %s 段没有数据", tag, row, groupNames[k])
			}
			continue
		}
		i, ok := a.rowResult(row)
		if !ok {
			t.Fatalf("%s: 第 %d 行既不是标题也映射不到结果", tag, row)
		}
		if i < 0 || i >= len(a.results) {
			t.Fatalf("%s: 第 %d 行映射到越界下标 %d", tag, row, i)
		}
		if prev, dup := seen[i]; dup {
			t.Fatalf("%s: 结果 %d 被第 %d 行和第 %d 行重复映射", tag, i, prev, row)
		}
		seen[i] = row
		// a row's group must match the hit type of its result
		k, _ := a.rowGroupOf(row)
		if k != groupRank(a.results[i]) {
			t.Fatalf("%s: 第 %d 行在 %s 段，但结果实际属于 %s", tag, row, groupNames[k], groupNames[groupRank(a.results[i])])
		}
	}
	if len(seen) != len(a.results) {
		t.Fatalf("%s: 只映射到 %d 条，results 有 %d 条", tag, len(seen), len(a.results))
	}
	if titleRows != countShown(a) {
		t.Fatalf("%s: 标题行 %d 个，已显示段 %d 个", tag, titleRows, countShown(a))
	}
}

func countShown(a *App) int {
	n := 0
	for k := range groupNames {
		if a.shown[k] {
			n++
		}
	}
	return n
}

func TestRowMapping(t *testing.T) {
	a := &App{}
	a.resetGroups()

	mk := func(kind, hit, name string) Result {
		return Result{Kind: kind, Hit: hit, Path: `HKEY_LOCAL_MACHINE\SOFTWARE\X`, Name: name, Wow: KEY_WOW64_64KEY}
	}
	// deliberately interleaved order, simulating realtime insertion
	seq := []Result{
		mk("值", "值数据", "d1"),
		mk("键", "项名", "k1"),
		mk("值", "值名", "n1"),
		mk("值", "值数据", "d2"),
		mk("键", "项名", "k2"),
		mk("值", "值名", "n2"),
	}
	for _, r := range seq {
		a.appendResult(r, false)
	}
	checkMapping(t, a, "初次插入")

	// simulate rebuilding after deleting two entries in the middle, the path that used to be buggy
	a.results = append(a.results[:2], a.results[4:]...)
	a.rebuildGroups()
	checkMapping(t, a, "删 2 条后重建")

	// then delete the whole value-name group and confirm empty groups disappear and title rows decrease
	keep := a.results[:0]
	for _, r := range a.results {
		if r.Hit != "值名" {
			keep = append(keep, r)
		}
	}
	a.results = keep
	a.rebuildGroups()
	checkMapping(t, a, "删光值名段后")

	// delete everything
	a.results = nil
	a.rebuildGroups()
	if a.totalRows() != 0 {
		t.Fatalf("清空后仍显示 %d 行", a.totalRows())
	}
	for k := range groupNames {
		if a.shown[k] {
			t.Fatalf("清空后 %s 段仍标记显示", groupNames[k])
		}
	}
	fmt.Printf("映射校验通过，最终 groups=%v\n", groupNames)
}
