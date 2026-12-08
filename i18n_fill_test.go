package main

import (
	"strings"
	"testing"
)

// i18nDeadKeys lists entries removed together with the type-DELETE confirmation feature;
// they remain in the dictionaries but never appear in the UI, so no translation is required.
var i18nDeadKeys = map[string]bool{
	"二次确认": true,
	"确认文字不正确，请输入 DELETE。": true,
	"将删除 %d 个注册表条目，删除后不可恢复（已自动备份 .reg）。\n\n请在下方输入 DELETE 以确认：":                     true,
	"将删除 %d 个注册表条目，删除后不可恢复。\n\n⚠ 本次未勾选「删除前备份」，没有 .reg 备份可用。\n\n请在下方输入 DELETE 以确认：": true,
}

var i18nLangs = []string{"zh-Hant", "ja", "ko", "fr", "ru", "de"}

// TestI18nAllLanguagesComplete: all 8 languages must be complete, simplified Chinese being the key itself.
// A missing entry makes T() fall back to English, so whole paragraphs appear in English in other UIs.
func TestI18nAllLanguagesComplete(t *testing.T) {
	en := dicts["en"]
	for _, lg := range i18nLangs {
		d := dicts[lg]
		var miss []string
		for k := range en {
			if i18nDeadKeys[k] {
				continue
			}
			if _, ok := d[k]; !ok {
				miss = append(miss, k)
			}
		}
		if len(miss) > 0 {
			t.Errorf("%s 缺 %d 条词条，例如：%q", lg, len(miss), firstN(miss, 3))
		}
	}
}

// TestI18nVerbsMatch: format placeholders must match English in every language, otherwise %!d(MISSING) is printed.
func TestI18nVerbsMatch(t *testing.T) {
	en := dicts["en"]
	for _, lg := range i18nLangs {
		for k, ev := range en {
			lv, ok := dicts[lg][k]
			if !ok {
				continue
			}
			a := verbsOf(ev)
			b := verbsOf(lv)
			if a != b {
				t.Errorf("%s 的 %q 占位符不一致：英文 %v，译文 %v", lg, trunc(k, 30), a, b)
			}
		}
	}
}

// TestI18nFillKeysExist prevents typos when adding entries; every key must exist in the English dictionary.
func TestI18nFillKeysExist(t *testing.T) {
	for lg, m := range fillExtra {
		for k := range m {
			if _, ok := dicts["en"][k]; !ok {
				t.Errorf("fillExtra[%s] 里的键在英文词典中不存在：%q", lg, trunc(k, 40))
			}
		}
	}
	for _, extra := range []map[string]map[string]string{fillExtraB, fillExtraC, fillExtraD, fillExtraE} {
		for lg, m := range extra {
			for k := range m {
				if _, ok := dicts["en"][k]; !ok {
					t.Errorf("补词条文件里 %s 的键在英文词典中不存在：%q", lg, trunc(k, 40))
				}
			}
		}
	}
}

// verbsOf extracts placeholder sequences such as %d, %.2f and %%
func verbsOf(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		j := i + 1
		for j < len(s) && (s[j] == '.' || (s[j] >= '0' && s[j] <= '9') || s[j] == '-' || s[j] == '+') {
			j++
		}
		if j < len(s) {
			b.WriteString(s[i : j+1])
			b.WriteByte(' ')
			i = j
		}
	}
	return b.String()
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func firstN(list []string, n int) []string {
	if len(list) <= n {
		return list
	}
	return list[:n]
}
