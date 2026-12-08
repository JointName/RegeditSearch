package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// TestI18nCoverage is the pre-release check: every literal translation key in the source must exist in the English dictionary.
// English is the fallback language, so a missing entry leaves half-translated text with Chinese inside an English UI.
func TestI18nCoverage(t *testing.T) {
	lit := regexp.MustCompile(`\bT(?:f)?\("((?:[^"\\]|\\.)*)"`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("列文件失败: %v", err)
	}
	en := dicts["en"]
	if en == nil {
		t.Fatal("英文词典为空")
	}
	seen := map[string]bool{}
	var missing []string
	for _, f := range files {
		if len(f) > 5 && f[len(f)-5:] == "_test" {
			continue
		}
		if filepath.Base(f) == "i18n_test.go" {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读 %s 失败: %v", f, err)
		}
		for _, m := range lit.FindAllStringSubmatch(string(src), -1) {
			key, err := strconv.Unquote(`"` + m[1] + `"`)
			if err != nil || key == "" {
				continue
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			if _, ok := en[key]; !ok {
				missing = append(missing, key)
			}
		}
	}
	if len(missing) > 0 {
		t.Fatalf("以下 UI 文案在英文词典里缺失（%d 条）：\n%v", len(missing), missing)
	}
	t.Logf("检查了 %d 个翻译键，英文词典覆盖完整", len(seen))
}

// TestI18nDictsConsistent: every key of every language must exist in the English dictionary, so no orphan entries appear.
func TestI18nDictsConsistent(t *testing.T) {
	en := dicts["en"]
	for code, m := range dicts {
		if code == "en" {
			continue
		}
		for k := range m {
			if _, ok := en[k]; !ok {
				t.Fatalf("%s 里有英文词典不存在的键：%q", code, k)
			}
		}
	}
}

// TestI18nSwitch: key texts really change after switching and come back when switching to Chinese
func TestI18nSwitch(t *testing.T) {
	saved := curLang.Load()
	defer func() { curLang.Store(saved) }()
	curLang.Store(0)
	if got := T("搜索"); got != "搜索" {
		t.Fatalf("简体下 T(搜索)=%q", got)
	}
	curLang.Store(2) // en
	if got := T("搜索"); got != "Search" {
		t.Fatalf("英文下 T(搜索)=%q", got)
	}
	if got := T("语言"); got != "Language" {
		t.Fatalf("英文下 T(语言)=%q", got)
	}
	if got := T("（未勾选）"); got != "(none selected)" {
		t.Fatalf("英文下回退词条 T(（未勾选）)=%q", got)
	}
	// data values are not UI text and must be returned unchanged, never translated
	if got := T("HKEY_LOCAL_MACHINE\\SOFTWARE\\Contoso"); got != "HKEY_LOCAL_MACHINE\\SOFTWARE\\Contoso" {
		t.Fatalf("数据被误翻译: %q", got)
	}
	if got := Tf("完成：%d 条，耗时 %.2f 秒%s", 5, 1.5, ""); got != "Done: 5 results in 1.50s" {
		t.Fatalf("Tf 模板替换错误: %q", got)
	}
	for i := range langDefs {
		curLang.Store(int32(i))
		if T("搜索") == "" && T("搜索") != "搜索" {
			t.Fatalf("%s 下 T(搜索) 为空", langDefs[i].Code)
		}
		if len(dicts[langDefs[i].Code]) == 0 && langDefs[i].Code != "zh-Hans" {
			t.Fatalf("%s 词典为空", langDefs[i].Code)
		}
	}
}
