package main

import (
	"testing"
)

// TestCountKey: the impact counts shown before deleting a whole key must be accurate
func TestCountKey(t *testing.T) {
	sub := `SOFTWARE\RegFinderCount`
	setVal64(t, sub, "", "x")
	createKeyW(t, `SOFTWARE\RegFinderCount\Child`, KEY_WOW64_64KEY)
	createKeyW(t, `SOFTWARE\RegFinderCount\Child2`, KEY_WOW64_64KEY)
	setVal64(t, sub, "v2", "y")

	subs, vals := countKey(`HKEY_LOCAL_MACHINE\`+sub, KEY_WOW64_64KEY)
	if subs != 2 || vals != 2 {
		t.Fatalf("统计不准：subs=%d vals=%d（应为 2 / 2）", subs, vals)
	}
	if code, _ := deleteKeyForce(`HKEY_LOCAL_MACHINE\`+sub, KEY_WOW64_64KEY, false); code != 0 {
		t.Fatalf("删整键失败 rc=%d", code)
	}
}
