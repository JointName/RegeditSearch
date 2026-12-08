package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func regMust(t *testing.T, args ...string) {
	t.Helper()
	out, err := exec.Command("reg", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("reg %v 失败: %v %s", args, err, out)
	}
}

func runCfg2(cfg Config) []Result {
	var stop int32
	var scanned int64
	var out []Result
	s, err := NewSearch(cfg, &stop, &scanned, func(r Result) bool {
		out = append(out, r)
		return true
	})
	if err == nil {
		s.Run()
	}
	return out
}

// deep nesting plus a 1000-character value name must still be found and deleted as a whole
func TestDeepNestingAndLongName(t *testing.T) {
	base := `HKEY_CURRENT_USER\Software\ZZRFEdge`
	deep := base
	for i := 1; i <= 20; i++ {
		deep += fmt.Sprintf(`\L%02d`, i)
	}
	defer exec.Command("reg", "delete", base, "/f").Run()

	longName := strings.Repeat("z", 900) + "zzrfedge9" + strings.Repeat("y", 90)
	regMust(t, "add", deep, "/v", longName, "/t", "REG_SZ", "/d", "deep", "/f")

	hits := runCfg2(Config{
		Keyword: "zzrfedge9", Mode: "contains",
		MatchKey: true, MatchValName: true, MatchValData: true,
		Roots: []RootDef{rootList[1]}, Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 100,
	})
	if len(hits) != 1 {
		t.Fatalf("深嵌套/超长值名命中 %d 条，want 1：%+v", len(hits), hits)
	}
	if hits[0].Kind != "值" || hits[0].Hit != "值名" {
		t.Fatalf("命中类型不对：%+v", hits[0])
	}
	// delete the outermost key: all 20 levels disappear
	code, _ := deleteKeyForce(base, KEY_WOW64_64KEY, true)
	if code != 0 {
		t.Fatalf("删除整项失败 rc=%d", code)
	}
	if exists, _ := keyIsEmpty(base, KEY_WOW64_64KEY); exists {
		t.Fatalf("删除后键仍存在")
	}
}

// emoji (UTF-16 surrogate pairs) in value data must be found
func TestEmojiValueData(t *testing.T) {
	key := `HKEY_CURRENT_USER\Software\ZZRFEmoji`
	defer exec.Command("reg", "delete", key, "/f").Run()
	regMust(t, "add", key, "/v", "v", "/t", "REG_SZ", "/d", "火箭🚀发射", "/f")

	for _, kw := range []string{"🚀", "火箭", "发射"} {
		hits := runCfg2(Config{
			Keyword: kw, Mode: "contains",
			MatchValData: true,
			Roots:        []RootDef{rootList[1]}, Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 50,
		})
		if len(hits) < 1 {
			t.Fatalf("关键字 %q 没命中 emoji 数据", kw)
		}
	}
}

// exact match, wildcard and invalid regex
func TestModesEdge(t *testing.T) {
	key := `HKEY_CURRENT_USER\Software\ZZRFEdgeMode`
	defer exec.Command("reg", "delete", key, "/f").Run()
	regMust(t, "add", key, "/v", "zzrfmode9", "/t", "REG_SZ", "/d", "v", "/f")

	// exact match: only an identical full name hits
	exact := runCfg2(Config{Keyword: "ZZRFEdgeMode", Mode: "exact", MatchKey: true,
		Roots: []RootDef{rootList[1]}, Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 50})
	if len(exact) != 1 {
		t.Fatalf("精确匹配（大小写不同）命中 %d 条，want 1", len(exact))
	}
	partial := runCfg2(Config{Keyword: "ZZRFEdge", Mode: "exact", MatchKey: true,
		Roots: []RootDef{rootList[1]}, Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 50})
	if len(partial) != 0 {
		t.Fatalf("精确匹配不该命中前缀，得到 %d 条", len(partial))
	}

	// wildcards ? and *
	wc := runCfg2(Config{Keyword: "zzrfmode?", Mode: "wildcard", MatchValName: true,
		Roots: []RootDef{rootList[1]}, Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 50})
	if len(wc) != 1 {
		t.Fatalf("通配符 zzrfmode? 命中 %d 条，want 1", len(wc))
	}

	// an invalid regex must fail at construction time and never crash
	var stop int32
	var scanned int64
	if _, err := NewSearch(Config{Keyword: "(", Mode: "regex", MatchKey: true,
		Roots: []RootDef{rootList[1]}, Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 10},
		&stop, &scanned, func(r Result) bool { return true }); err == nil {
		t.Fatalf("非法正则没有报错")
	}
}

// delete a value inside an offline hive and unload it: the change must be written back to the file
func TestHiveWriteBack(t *testing.T) {
	src := `HKEY_CURRENT_USER\Software\ZZRFHiveWB`
	defer exec.Command("reg", "delete", src, "/f").Run()
	regMust(t, "add", src, "/v", "zzrfhivewb9", "/t", "REG_SZ", "/d", "hello", "/f")

	hive := os.TempDir() + `\zzrf_wb.hive`
	// clear a mount left over from an earlier run, otherwise the file stays locked and cannot be written
	exec.Command("reg", "unload", `HKLM\`+HiveSubKey).Run()
	os.Remove(hive)
	defer os.Remove(hive)
	regMust(t, "save", src, hive, "/y")

	h, err := LoadHive(hive)
	if err != nil {
		t.Fatalf("挂载失败: %v", err)
	}
	path := `HKEY_LOCAL_MACHINE\` + HiveSubKey
	code, _ := deleteValueForce(path, "zzrfhivewb9", KEY_WOW64_64KEY, true)
	if code != 0 {
		regClose(h)
		UnloadHive()
		t.Fatalf("删 hive 里的值失败 rc=%d", code)
	}
	// the mount handle must be closed before unloading, otherwise it stays locked (the program unloads in the same order)
	regClose(h)
	if err := UnloadHive(); err != nil {
		t.Fatalf("卸载失败: %v", err)
	}

	// mount the same file again, the value must be gone
	h2, err := LoadHive(hive)
	if err != nil {
		t.Fatalf("二次挂载失败: %v", err)
	}
	defer func() {
		regClose(h2)
		UnloadHive()
	}()
	if valueExists(HKEY_LOCAL_MACHINE, HiveSubKey, "zzrfhivewb9", KEY_WOW64_64KEY) {
		t.Fatalf("卸载后值又回来了，改动没写回 hive 文件")
	}
}

// deleting a non-existent value must return an error code, not crash
func TestDeleteMissingValue(t *testing.T) {
	key := `HKEY_CURRENT_USER\Software\ZZRFMissing`
	defer exec.Command("reg", "delete", key, "/f").Run()
	regMust(t, "add", key, "/v", "real", "/t", "REG_SZ", "/d", "x", "/f")
	if code, _ := deleteValueForce(key, "nope-not-here", KEY_WOW64_64KEY, false); code == 0 {
		t.Fatalf("删不存在的值居然返回成功")
	}
}

// a search with no hits must finish in reasonable time instead of scanning forever
func TestNoHitSearchFinishes(t *testing.T) {
	hits := runCfg2(Config{
		Keyword: "zzzznohit999xyz", Mode: "contains",
		MatchKey: true, MatchValName: true, MatchValData: true,
		Roots: []RootDef{rootList[1]}, Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 100,
	})
	if len(hits) != 0 {
		t.Fatalf("假关键字命中 %d 条", len(hits))
	}
}
