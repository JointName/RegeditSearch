package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// same-named keys in the 32-bit and 64-bit views: search tells them apart and delete or export touches only the matching view
func TestViewDualDelete(t *testing.T) {
	k32 := `HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\ZZRFViewTest`
	k64 := `HKEY_LOCAL_MACHINE\SOFTWARE\ZZRFViewTest`
	defer exec.Command("reg", "delete", k32, "/f").Run()
	defer exec.Command("reg", "delete", k64, "/f").Run()
	exec.Command("reg", "delete", k32, "/f").Run()
	exec.Command("reg", "delete", k64, "/f").Run()
	if out, err := exec.Command("reg", "add", k32, "/v", "zzrfview9", "/t", "REG_SZ", "/d", "x32", "/f").CombinedOutput(); err != nil {
		t.Fatalf("建 32 位键失败: %v %s", err, out)
	}
	if out, err := exec.Command("reg", "add", k64, "/v", "zzrfview9", "/t", "REG_SZ", "/d", "x64", "/f").CombinedOutput(); err != nil {
		t.Fatalf("建 64 位键失败: %v %s", err, out)
	}

	// 32-bit view only: paths follow the API perspective without WOW6432Node, and the Wow flag must be 32
	hits32 := runCfg2(Config{Keyword: "zzrfview9", Mode: "contains", MatchValName: true,
		Roots: []RootDef{rootList[0]}, Views: []uint32{KEY_WOW64_32KEY}, MaxResults: 100})
	if len(hits32) != 1 {
		t.Fatalf("32 位视图命中 %d 条，want 1：%+v", len(hits32), hits32)
	}
	if hits32[0].Wow != KEY_WOW64_32KEY {
		t.Fatalf("命中项 Wow 标记不对：%x", hits32[0].Wow)
	}
	if hits32[0].Data != "x32" {
		t.Fatalf("32 位视图读到的数据不对：%q", hits32[0].Data)
	}

	// export this 32-bit view result: the file must contain x32, not x64
	dest := os.TempDir() + `\zzrf_view32.reg`
	defer os.Remove(dest)
	if okN, failN, err := exportREGFile(hits32, dest); err != nil || okN != 1 || failN != 0 {
		t.Fatalf("导出 32 位结果异常 ok=%d fail=%d err=%v", okN, failN, err)
	}
	b, _ := os.ReadFile(dest)
	txt := decodeUTF16LE(b)
	if !strings.Contains(txt, "x32") {
		t.Fatalf("导出的 .reg 里没有 32 位内容 x32：\n%s", txt)
	}
	if strings.Contains(txt, "x64") {
		t.Fatalf("导出的 .reg 里混进了 64 位内容 x64：\n%s", txt)
	}

	// delete the 32-bit entry, the 64-bit one must survive
	if code, _ := deleteValueForce(hits32[0].Path, "zzrfview9", KEY_WOW64_32KEY, true); code != 0 {
		t.Fatalf("删 32 位值失败 rc=%d", code)
	}
	if valueExists(HKEY_LOCAL_MACHINE, `SOFTWARE\WOW6432Node\ZZRFViewTest`, "zzrfview9", KEY_WOW64_32KEY) {
		t.Fatalf("32 位值没删掉")
	}
	if !valueExists(HKEY_LOCAL_MACHINE, `SOFTWARE\ZZRFViewTest`, "zzrfview9", KEY_WOW64_64KEY) {
		t.Fatalf("64 位同名值被误删")
	}
}

func decodeUTF16LE(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		b = b[2:]
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return string(utf16Decode(u))
}
