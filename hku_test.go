package main

import (
	"os/exec"
	"strings"
	"testing"
)

// the HKU-only scope must find the current user's own data, which must not be lost to the skip-current-SID rule
func TestHkuOnlyScope(t *testing.T) {
	key := `HKEY_CURRENT_USER\Software\ZZRFHkuOnly`
	defer exec.Command("reg", "delete", key, "/f").Run()
	if out, err := exec.Command("reg", "add", key, "/v", "zzrfhkuonly9", "/t", "REG_SZ", "/d", "x", "/f").CombinedOutput(); err != nil {
		t.Fatalf("建键失败: %v %s", err, out)
	}

	hits := runCfg2(Config{Keyword: "zzrfhkuonly9", Mode: "contains", MatchValName: true,
		Roots: []RootDef{rootList[3]}, Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 50})
	if len(hits) != 1 {
		t.Fatalf("仅 HKU 命中 %d 条，want 1：%+v", len(hits), hits)
	}
	if !strings.HasPrefix(strings.ToUpper(hits[0].Path), `HKEY_USERS\S-1-5-`) {
		t.Fatalf("命中路径不像 HKU\\<SID>：%s", hits[0].Path)
	}
}

// when all four roots are scanned, .DEFAULT and S-1-5-18 are the same data and must not count twice
func TestDefaultHiveNoDuplicate(t *testing.T) {
	key := `HKEY_USERS\.DEFAULT\Software\ZZRFDup2`
	defer exec.Command("reg", "delete", key, "/f").Run()
	if out, err := exec.Command("reg", "add", key, "/v", "zzrfdup29", "/t", "REG_SZ", "/d", "x", "/f").CombinedOutput(); err != nil {
		t.Fatalf("建键失败: %v %s", err, out)
	}
	hits := runCfg2(Config{Keyword: "zzrfdup29", Mode: "contains", MatchValName: true,
		Roots: rootList, Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 100})
	if len(hits) != 1 {
		for _, h := range hits {
			t.Logf("命中: %s", h.Path)
		}
		t.Fatalf(".DEFAULT 里的同一条结果出现 %d 次，want 1", len(hits))
	}
	if !strings.EqualFold(hits[0].Path, `HKEY_USERS\.DEFAULT\Software\ZZRFDup2`) {
		t.Fatalf("保留的应是 .DEFAULT 视角，实际：%s", hits[0].Path)
	}
}
