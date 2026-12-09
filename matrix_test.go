package main

import (
	"encoding/csv"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// ---------- helpers ----------

func addVal(t *testing.T, key, name, data string) {
	t.Helper()
	if out, err := exec.Command("reg", "add", key, "/v", name, "/t", "REG_SZ", "/d", data, "/f").CombinedOutput(); err != nil {
		t.Fatalf("建值失败 %s\\%s: %v %s", key, name, err, out)
	}
}

func addKey(t *testing.T, key string) {
	t.Helper()
	if out, err := exec.Command("reg", "add", key, "/f").CombinedOutput(); err != nil {
		t.Fatalf("建键失败 %s: %v %s", key, err, out)
	}
}

func delKey(key string) { exec.Command("reg", "delete", key, "/f").Run() }

func search(cfg Config) []Result { return runCfg2(cfg) }

func baseCfg(kw string) Config {
	return Config{Keyword: kw, Mode: "contains",
		MatchKey: true, MatchValName: true, MatchValData: true,
		Roots: []RootDef{rootList[1]}, Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 200}
}

// ---------- 1. scope matrix ----------

func TestMatrixScopes(t *testing.T) {
	type sc struct {
		name  string
		key   string
		kw    string
		root  RootDef
		setup func()
	}
	cases := []sc{
		{"HKLM", `HKEY_LOCAL_MACHINE\SOFTWARE\ZZRFMxL`, "zzrfmxl9", rootList[0], func() { delKey(`HKEY_LOCAL_MACHINE\SOFTWARE\ZZRFMxL`) }},
		{"HKCU", `HKEY_CURRENT_USER\Software\ZZRFMxC`, "zzrfmxc9", rootList[1], func() { delKey(`HKEY_CURRENT_USER\Software\ZZRFMxC`) }},
		{"HKCR", `HKEY_CLASSES_ROOT\.zzrfmxr`, "zzrfmxr9", rootList[2], func() { delKey(`HKEY_CLASSES_ROOT\.zzrfmxr`) }},
		{"HKU", `HKEY_USERS\.DEFAULT\Software\ZZRFMxU`, "zzrfmxu9", rootList[3], func() { delKey(`HKEY_USERS\.DEFAULT\Software\ZZRFMxU`) }},
	}
	for _, c := range cases {
		c.setup()
		addVal(t, c.key, c.kw, "v")
	}
	defer func() {
		for _, c := range cases {
			c.setup()
		}
	}()

	for i, c := range cases {
		cfg := baseCfg(c.kw)
		cfg.Roots = []RootDef{c.root}
		hits := search(cfg)
		if len(hits) != 1 {
			t.Errorf("范围[%s] 命中 %d 条，want 1：%+v", c.name, len(hits), hits)
		}
		// reverse direction: a keyword from another scope must not hit here.
		// The exception is real containment: HKLM contains HKCR (SOFTWARE\Classes) and HKU contains HKCU (current user SID).
		for j, other := range cases {
			if i == j {
				continue
			}
			if (c.name == "HKLM" && other.name == "HKCR") || (c.name == "HKU" && other.name == "HKCU") {
				continue
			}
			cfg2 := baseCfg(other.kw)
			cfg2.Roots = []RootDef{c.root}
			if got := search(cfg2); len(got) != 0 {
				t.Errorf("范围[%s] 串入了 %s 的结果 %d 条", c.name, other.name, len(got))
			}
		}
	}

	// all four roots are scanned: all four are found
	for _, c := range cases {
		hits := search(func() Config {
			cfg := baseCfg(c.kw)
			cfg.Roots = rootList
			return cfg
		}())
		if len(hits) < 1 {
			t.Errorf("四根键全扫 找不到 %s 的项", c.name)
		}
	}
}

// ---------- 2. view matrix ----------

func TestMatrixViews(t *testing.T) {
	k64 := `HKEY_LOCAL_MACHINE\SOFTWARE\ZZRFMxV64`
	k32 := `HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\ZZRFMxV32`
	delKey(k64)
	delKey(k32)
	defer delKey(k64)
	defer delKey(k32)
	addVal(t, k64, "zzrfmxv64", "only64")
	addVal(t, k32, "zzrfmxv32", "only32")

	cases := []struct {
		name  string
		views []uint32
		kw    string
		want  int
	}{
		{"64视图-找64项", []uint32{KEY_WOW64_64KEY}, "zzrfmxv64", 1},
		{"64视图-找32项", []uint32{KEY_WOW64_64KEY}, "zzrfmxv32", 1}, // the 64-bit view sees the WOW6432Node subtree
		{"32视图-找32项", []uint32{KEY_WOW64_32KEY}, "zzrfmxv32", 1},
		{"双视图-找32项", []uint32{KEY_WOW64_64KEY, KEY_WOW64_32KEY}, "zzrfmxv32", 1}, // still one hit after de-duplication
	}
	for _, c := range cases {
		cfg := baseCfg(c.kw)
		cfg.Roots = []RootDef{rootList[0]}
		cfg.Views = c.views
		cfg.MatchKey = false // compare values only, otherwise a key name and a value name containing the keyword count separately
		if hits := search(cfg); len(hits) != c.want {
			t.Errorf("[%s] 命中 %d 条，want %d：%+v", c.name, len(hits), c.want, hits)
		}
	}
}

// ---------- 3. mode matrix ----------

func TestMatrixModes(t *testing.T) {
	key := `HKEY_CURRENT_USER\Software\ZZRFModeKey`
	delKey(key)
	defer delKey(key)
	addVal(t, key, "旗帜值", "内容ABC")

	cases := []struct {
		name string
		kw   string
		mode string
		want int
	}{
		{"包含-键名小写", "zzrfmodekey", "contains", 1},
		{"精确-键名原样", "ZZRFModeKey", "exact", 1},
		{"精确-键名大小写不同", "zzrfmodekey", "exact", 1},
		{"精确-前缀不算", "ZZRFMode", "exact", 0},
		{"通配符-星号", "ZZRFMode*", "wildcard", 1},
		{"通配符-问号多一位", "ZZRFModeKey?", "wildcard", 0},
		{"通配符-问号", "ZZRFModeKe?", "wildcard", 1},
		{"正则-锚定", "^ZZRFModeKey$", "regex", 1},
		{"正则-分支", "ZZRF(Mode|Xxx)Key", "regex", 1},
		{"正则-不匹配", "^nope$", "regex", 0},
	}
	for _, c := range cases {
		cfg := baseCfg(c.kw)
		cfg.Mode = c.mode
		cfg.MatchKey = true
		cfg.MatchValName = false
		cfg.MatchValData = false
		if hits := search(cfg); len(hits) != c.want {
			t.Errorf("[%s] 命中 %d 条，want %d", c.name, len(hits), c.want)
		}
	}
}

// ---------- 4. hit type matrix ----------

func TestMatrixHitTargets(t *testing.T) {
	key := `HKEY_CURRENT_USER\Software\ZZRFHitKey`
	delKey(key)
	defer delKey(key)
	addVal(t, key, "zzrfhit_name", "普通数据")
	addVal(t, key, "普通名", "数据里含 zzrfhit_data")
	addVal(t, key, "zzrfhit_both", "也含 zzrfhit_both")

	t.Run("只搜键名", func(t *testing.T) {
		cfg := baseCfg("ZZRFHit")
		cfg.MatchValName, cfg.MatchValData = false, false
		for _, h := range search(cfg) {
			if h.Kind != "键" {
				t.Errorf("只搜键名却返回了值结果：%+v", h)
			}
		}
	})
	t.Run("只搜值名", func(t *testing.T) {
		cfg := baseCfg("zzrfhit_name")
		cfg.MatchKey, cfg.MatchValData = false, false
		hits := search(cfg)
		if len(hits) != 1 || hits[0].Hit != "值名" {
			t.Errorf("只搜值名结果不对：%+v", hits)
		}
	})
	t.Run("只搜值数据", func(t *testing.T) {
		cfg := baseCfg("zzrfhit_data")
		cfg.MatchKey, cfg.MatchValName = false, false
		hits := search(cfg)
		if len(hits) != 1 || hits[0].Hit != "值数据" {
			t.Errorf("只搜值数据结果不对：%+v", hits)
		}
	})
	t.Run("值名与数据同时命中只算一条", func(t *testing.T) {
		cfg := baseCfg("zzrfhit_both")
		hits := search(cfg)
		n := 0
		for _, h := range hits {
			if h.Name == "zzrfhit_both" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("同名值命中了 %d 条，want 1", n)
		}
	})
}

// ---------- 5. result limit ----------

func TestMatrixTruncate(t *testing.T) {
	key := `HKEY_CURRENT_USER\Software\ZZRFTrunc`
	delKey(key)
	defer delKey(key)
	for i := 0; i < 5; i++ {
		addVal(t, key, "zzrftrunc"+string(rune('a'+i)), "x")
	}
	cfg := baseCfg("zzrftrunc")
	cfg.MatchKey, cfg.MatchValData = false, false
	cfg.MaxResults = 3
	var stop int32
	var scanned int64
	var got []Result
	s, err := NewSearch(cfg, &stop, &scanned, func(r Result) bool {
		got = append(got, r)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Run()
	if len(got) != 3 {
		t.Errorf("上限 3 实际返回 %d 条", len(got))
	}
	if !s.Truncated() {
		t.Errorf("达到上限却没标记 Truncated")
	}
}

// ---------- 6. operations: delete value, delete key, export, backup ----------

func TestMatrixOps(t *testing.T) {
	key := `HKEY_CURRENT_USER\Software\ZZRFOps`
	delKey(key)
	defer delKey(key)
	addVal(t, key, "keep", "a")
	addVal(t, key, "zzrfops9", "b")
	addKey(t, key+`\Sub`)
	addVal(t, key+`\Sub`, "zzrfops9sub", "c")

	// 6.1 delete only the value: sibling values and subkeys must be kept
	if code, _ := deleteValueForce(key, "zzrfops9", KEY_WOW64_64KEY, true); code != 0 {
		t.Fatalf("删值失败 rc=%d", code)
	}
	if valueExists(HKEY_CURRENT_USER, `Software\ZZRFOps`, "zzrfops9", KEY_WOW64_64KEY) {
		t.Fatalf("值没删掉")
	}
	if !valueExists(HKEY_CURRENT_USER, `Software\ZZRFOps`, "keep", KEY_WOW64_64KEY) {
		t.Fatalf("兄弟值被误删")
	}

	// 6.2 backup: the exported content can be restored
	hits := search(func() Config {
		cfg := baseCfg("sub")
		cfg.MatchKey, cfg.MatchValName = false, true
		return cfg
	}())
	if len(hits) == 0 {
		t.Fatalf("找不到 Sub 里的值")
	}
	dir, files, err := BackupTargets([]Result{{Kind: "键", Path: key + `\Sub`, Wow: KEY_WOW64_64KEY}}, os.TempDir())
	if err != nil {
		t.Fatalf("备份失败: %v", err)
	}
	defer os.RemoveAll(dir)
	if len(files) == 0 {
		t.Fatalf("备份没产生文件")
	}
	if code, _ := deleteKeyForce(key+`\Sub`, KEY_WOW64_64KEY, true); code != 0 {
		t.Fatalf("删子项失败")
	}
	if out, err := exec.Command("reg", "import", files[0]).CombinedOutput(); err != nil {
		t.Fatalf("导入备份失败: %v %s", err, out)
	}
	if !valueExists(HKEY_CURRENT_USER, `Software\ZZRFOps\Sub`, "zzrfops9sub", KEY_WOW64_64KEY) {
		t.Fatalf("备份还原后值没回来")
	}

	// 6.3 delete the whole key including subkeys
	if code, _ := deleteKeyForce(key, KEY_WOW64_64KEY, true); code != 0 {
		t.Fatalf("删整项失败")
	}
	if exists, _ := keyIsEmpty(key, KEY_WOW64_64KEY); exists {
		t.Fatalf("整项没删干净")
	}
}

// ---------- 7. CSV export content (commas, quotes, newlines, leading equals, Chinese) ----------

func TestMatrixCSV(t *testing.T) {
	sel := []Result{
		{Kind: "值", Path: `HKEY_CURRENT_USER\Software\ZZRFCsv`, Name: "含,逗号", Type: "REG_SZ", Data: `带"引号"的数据`, Time: "2026-12-04 12:00:00"},
		{Kind: "键", Path: `HKEY_CURRENT_USER\Software\ZZRFCsv`, Name: "多行", Type: "", Data: "第一行\n第二行", Time: ""},
		{Kind: "值", Path: `HKEY_CURRENT_USER\Software\ZZRFCsv`, Name: "公式", Type: "REG_SZ", Data: "=SUM(A1:A2)", Time: ""},
	}
	dest := os.TempDir() + `\zzrf_csv.csv`
	defer os.Remove(dest)
	n, err := exportCSVFile(sel, dest)
	if err != nil {
		t.Fatalf("写 CSV 失败: %v", err)
	}
	if n != len(sel) {
		t.Fatalf("写入条数 %d，want %d", n, len(sel))
	}
	b, _ := os.ReadFile(dest)
	if len(b) < 3 || b[0] != 0xEF || b[1] != 0xBB || b[2] != 0xBF {
		t.Fatalf("缺少 UTF-8 BOM")
	}
	r := csv.NewReader(strings.NewReader(string(b[3:])))
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("CSV 解析失败: %v", err)
	}
	if len(rows) != len(sel)+1 {
		t.Fatalf("行数 %d，want %d", len(rows), len(sel)+1)
	}
	if len(rows[0]) != 7 || rows[0][6] != T("实际存储") {
		t.Fatalf("表头不对：%v", rows[0])
	}
	for i, want := range sel {
		got := rows[i+1]
		if len(got) != 7 || got[2] != want.Name || got[4] != want.Data {
			t.Fatalf("第 %d 行内容不对：got=%q/%q want=%q/%q", i+1, got[2], got[4], want.Name, want.Data)
		}
	}
}
