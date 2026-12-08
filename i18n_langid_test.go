package main

import "testing"

// TestLangFromLANGID locks the system-language to UI-language mapping,
// especially the Chinese SUBLANG values: 1 Taiwan, 3 Hong Kong, 5 Macau are traditional; 2 mainland, 4 Singapore are simplified.
func TestLangFromLANGID(t *testing.T) {
	cases := []struct {
		id   uint16
		want string
		desc string
	}{
		{0x0804, "zh-Hans", "大陆简体"},
		{0x1004, "zh-Hans", "新加坡简体"},
		{0x0004, "zh-Hant", "中文·未指定子语言"},
		{0x0404, "zh-Hant", "台湾繁体"},
		{0x0C04, "zh-Hant", "香港繁体"},
		{0x1404, "zh-Hant", "澳门繁体"},
		{0x0411, "ja", "日语"},
		{0x0412, "ko", "韩语"},
		{0x040C, "fr", "法语"},
		{0x0C0C, "fr", "加拿大法语"},
		{0x0419, "ru", "俄语"},
		{0x0407, "de", "德语"},
		{0x0807, "de", "瑞士德语"},
		{0x0409, "en", "英语"},
		{0x0413, "en", "荷兰语（未支持，回落英语）"},
		{0x0416, "en", "葡萄牙语（未支持，回落英语）"},
	}
	for _, c := range cases {
		got := langDefs[langFromLANGID(c.id)].Code
		if got != c.want {
			t.Errorf("LANGID 0x%04X (%s): 得到 %s，期望 %s", c.id, c.desc, got, c.want)
		}
	}
}

// TestLangIndexInRange guarantees the mapping always lands inside langDefs, so it can never panic.
func TestLangIndexInRange(t *testing.T) {
	for id := 0; id <= 0xFFFF; id++ {
		i := langFromLANGID(uint16(id))
		if i < 0 || i >= len(langDefs) {
			t.Fatalf("LANGID 0x%04X 映射出越界下标 %d", id, i)
		}
	}
}
