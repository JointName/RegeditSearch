package main

import (
	"testing"
	"unicode"
)

// TestI18nNoChineseLeftInLatin ensures a non-CJK language never renders a Chinese string.
// zh-Hant and ja legitimately contain Han characters, so only en/ko/fr/ru/de are checked.
func TestI18nNoChineseLeftInLatin(t *testing.T) {
	for _, lg := range []string{"en", "ko", "fr", "ru", "de"} {
		d := dicts[lg]
		if d == nil {
			t.Fatalf("%s 词典为空", lg)
		}
		bad := 0
		for k, v := range d {
			for _, r := range v {
				if unicode.Is(unicode.Han, r) {
					bad++
					if bad <= 5 {
						t.Errorf("%s 的译文仍含中文：key=%q value=%q", lg, k, v)
					}
					break
				}
			}
		}
		if bad > 5 {
			t.Errorf("%s 共 %d 条译文含中文", lg, bad)
		}
	}
}
