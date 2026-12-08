package main

import "testing"

// verify that rebuildGroups does not duplicate results, which used to double every count
func TestRebuildGroupsNoDup(t *testing.T) {
	a := &App{}
	a.resetGroups()
	want := []Result{
		{Kind: "键", Hit: "项名", Path: `HKEY_LOCAL_MACHINE\SOFTWARE\A`, Name: "a"},
		{Kind: "值", Hit: "值名", Path: `HKEY_LOCAL_MACHINE\SOFTWARE\A`, Name: "b"},
		{Kind: "值", Hit: "值数据", Path: `HKEY_LOCAL_MACHINE\SOFTWARE\A`, Name: "c", Data: "x"},
	}
	for _, r := range want {
		a.appendResult(r, false)
	}
	for round := 0; round < 3; round++ {
		a.rebuildGroups()
		if len(a.results) != len(want) {
			t.Fatalf("round %d: results=%d want=%d", round, len(a.results), len(want))
		}
		sum := 0
		for _, g := range a.gCount {
			sum += g
		}
		if sum != len(want) {
			t.Fatalf("round %d: bucket sum=%d want=%d", round, sum, len(want))
		}
		for k := 0; k < len(groupNames); k++ {
			if a.gCount[k] != len(a.bucket[k]) {
				t.Fatalf("round %d: gCount[%d]=%d bucket=%d", round, k, a.gCount[k], len(a.bucket[k]))
			}
			for _, idx := range a.bucket[k] {
				if idx >= len(a.results) {
					t.Fatalf("round %d: bucket[%d] 下标 %d 越界 (results=%d)", round, k, idx, len(a.results))
				}
			}
		}
	}
}
