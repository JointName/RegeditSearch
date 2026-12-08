package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func runCfg(kw, mode string, roots []RootDef, max int) (*Search, int64) {
	cfg := Config{
		Keyword:      kw,
		Mode:         mode,
		MatchKey:     true,
		MatchValName: true,
		MatchValData: true,
		Roots:        roots,
		Views:        []uint32{KEY_WOW64_64KEY},
		MaxResults:   max,
	}
	var stop int32
	var scanned int64
	s, err := NewSearch(cfg, &stop, &scanned, func(r Result) bool { return true })
	if err != nil {
		panic(err)
	}
	s.Run()
	return s, atomic.LoadInt64(&scanned)
}

// TestRegexMode: regex mode hits. A throwaway key is created for the test, so the result never
// depends on third-party software being installed on the machine
func TestRegexMode(t *testing.T) {
	const root = `HKLM\SOFTWARE\ZZRegexMode2026`
	cleanup := func() { exec.Command("reg", "delete", root, "/f").Run() }
	cleanup()
	if out, err := exec.Command("reg", "add", root, "/v", "zzregexval", "/t", "REG_SZ", "/d", "hello", "/f").CombinedOutput(); err != nil {
		t.Fatalf("建测试键失败: %v %s", err, out)
	}
	defer cleanup()

	s, _ := runCfg(`^ZZRegexMode2026$`, "regex", rootList[:1], 50)
	t.Logf("regex hits=%d", s.Hits())
	if s.Hits() == 0 {
		t.Fatalf("正则模式 0 命中，正则分支可能失效")
	}
}

// TestWildcardMode: wildcard mode matches the whole string, also on a throwaway key
func TestWildcardMode(t *testing.T) {
	const root = `HKLM\SOFTWARE\ZZWildcard2026`
	cleanup := func() { exec.Command("reg", "delete", root, "/f").Run() }
	cleanup()
	if out, err := exec.Command("reg", "add", root, "/v", "zzwildval", "/t", "REG_SZ", "/d", "hello", "/f").CombinedOutput(); err != nil {
		t.Fatalf("建测试键失败: %v %s", err, out)
	}
	defer cleanup()

	s, _ := runCfg(`ZZWildcard*2026`, "wildcard", rootList[:1], 50)
	t.Logf("wildcard hits=%d", s.Hits())
	if s.Hits() == 0 {
		t.Fatalf("通配符模式 0 命中，通配符分支可能失效")
	}
}

// TestThrowawayKeyFullFlow: create a test key, search, export REG, delete the whole key, verify it is gone
func TestThrowawayKeyFullFlow(t *testing.T) {
	const root = `HKLM\SOFTWARE\ZZRFTest2026`
	cleanup := func() { exec.Command("reg", "delete", root, "/f").Run() }
	cleanup()
	must := func(args ...string) {
		if out, err := exec.Command("reg", args...).CombinedOutput(); err != nil {
			t.Fatalf("reg %v 失败: %v %s", args, err, out)
		}
	}
	must("add", root, "/v", "zzrftok9path", "/t", "REG_SZ", "/d", `C:\zzrftok9\a.exe`, "/f")
	must("add", root+`\SubOne`, "/v", "zzrftok9name", "/t", "REG_SZ", "/d", "hello", "/f")
	must("add", root+`\SubTwo`, "/v", "Other", "/t", "REG_DWORD", "/d", "7", "/f")
	defer cleanup()

	s, _ := runCfg("zzrftok9", "contains", rootList[:1], 500)
	if s.Hits() < 2 {
		t.Fatalf("搜索没命中测试键里的内容，hits=%d", s.Hits())
	}

	// export REG
	var got []Result
	orig := s.onHit
	_ = orig
	// collect the results again
	cfg := Config{Keyword: "zzrftok9", Mode: "contains", MatchKey: true, MatchValName: true, MatchValData: true,
		Roots: rootList[:1], Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 500}
	var stop int32
	var scanned int64
	s2, _ := NewSearch(cfg, &stop, &scanned, func(r Result) bool { got = append(got, r); return true })
	s2.Run()
	if len(got) == 0 {
		t.Fatal("收集结果为空")
	}
	dst := filepath.Join(t.TempDir(), "out.reg")
	if _, _, err := exportREGFile(got, dst); err != nil {
		t.Fatalf("导出 REG 失败: %v", err)
	}
	b, _ := os.ReadFile(dst)
	txt := string(b)
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		txt = utf16FromBytes(b[2:]) // the export is UTF-16LE with a BOM, so decode as UTF-16 before comparing
	}
	if !strings.Contains(txt, "Windows Registry Editor Version 5.00") || !strings.Contains(txt, "zzrftok9") {
		t.Fatalf("导出的 REG 内容不对：%q", txt[:min(len(txt), 200)])
	}
	if !strings.Contains(txt, `[HKEY_LOCAL_MACHINE\SOFTWARE\ZZRFTest2026`) {
		t.Fatalf("导出的 REG 缺少键头：%q", txt[:min(len(txt), 300)])
	}
	t.Logf("导出 REG 大小 %d 字节", len(b))

	// delete the whole key
	okN, failN, flags, logs := DeleteResultsWithLog(got, true, true)
	t.Logf("删除（选中条目=删值）：成功 %d 失败 %d", okN, failN)
	for _, l := range logs {
		t.Logf("  %s", l)
	}
	if okN == 0 {
		t.Fatalf("一条都没删掉")
	}
	if valueExists(HKEY_LOCAL_MACHINE, `SOFTWARE\ZZRFTest2026`, "zzrftok9path", KEY_WOW64_64KEY) {
		t.Fatalf("删掉的 zzrftok9path 值还在")
	}
	if keyExists(HKEY_LOCAL_MACHINE, `SOFTWARE\ZZRFTest2026\SubOne`, KEY_WOW64_64KEY) {
		t.Fatalf("删空后的 SubOne 没有被连带删除")
	}
	if !keyExists(HKEY_LOCAL_MACHINE, `SOFTWARE\ZZRFTest2026`, KEY_WOW64_64KEY) {
		t.Fatalf("父项还有 SubTwo 和 Other 值，却被整项删掉了（过度删除）")
	}
	_ = flags

	// search again: deleted content must no longer be found
	s3, _ := runCfg("zzrftok9", "contains", rootList[:1], 500)
	if s3.Hits() != 0 {
		t.Fatalf("删除后再搜索仍命中 %d 条，结果与注册表不同步", s3.Hits())
	}

	// delete the whole key: passing a key hit must also remove its subkeys
	var keyHits []Result
	cfgK := Config{Keyword: "ZZRFTest2026", Mode: "contains", MatchKey: true,
		Roots: rootList[:1], Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 500}
	var stopK int32
	var scannedK int64
	s4, _ := NewSearch(cfgK, &stopK, &scannedK, func(r Result) bool {
		if r.Kind == "键" && strings.EqualFold(r.Path, `HKEY_LOCAL_MACHINE\SOFTWARE\ZZRFTest2026`) {
			keyHits = append(keyHits, r)
		}
		return true
	})
	s4.Run()
	if len(keyHits) == 0 {
		t.Fatal("没搜到测试根项本身")
	}
	okN2, failN2, _, logs2 := DeleteResultsWithLog(keyHits, true, true)
	t.Logf("删除整项：成功 %d 失败 %d", okN2, failN2)
	for _, l := range logs2 {
		t.Logf("  %s", l)
	}
	if keyExists(HKEY_LOCAL_MACHINE, `SOFTWARE\ZZRFTest2026`, KEY_WOW64_64KEY) {
		t.Fatalf("删除整项后测试根项仍然存在")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
