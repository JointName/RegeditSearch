package main

import (
	"os"
	"os/exec"
	"testing"
	"unsafe"
)

// read the string value directly from the registry, avoiding the console code page of reg.exe output
func readStrValue(h uintptr, name string) (string, bool) {
	v, _ := syscallUTF16(name)
	buf := make([]byte, 4096)
	var n uint32 = uint32(len(buf))
	r, _, _ := procRegQueryValueExW.Call(h, v, 0, 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r != 0 {
		return "", false
	}
	if n < 2 {
		return "", true
	}
	u := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[0])), n/2)
	// strip the trailing NUL
	for len(u) > 0 && u[len(u)-1] == 0 {
		u = u[:len(u)-1]
	}
	return string(utf16Decode(u)), true
}

func utf16Decode(u []uint16) []rune {
	out := make([]rune, 0, len(u))
	for i := 0; i < len(u); i++ {
		c := rune(u[i])
		if c >= 0xD800 && c < 0xDC00 && i+1 < len(u) {
			c2 := rune(u[i+1])
			if c2 >= 0xDC00 && c2 < 0xE000 {
				c = 0x10000 + (c-0xD800)<<10 + (c2 - 0xDC00)
				i++
			}
		}
		out = append(out, c)
	}
	return out
}

// whether the exported .reg restores the original data: Chinese key and value names, data with commas and quotes, default values
func TestExportRegRoundTrip(t *testing.T) {
	key := `HKEY_CURRENT_USER\Software\ZZRF中文键`
	defer exec.Command("reg", "delete", key, "/f").Run()

	mustRun := func(args ...string) {
		out, err := exec.Command("reg", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("reg %v 失败: %v %s", args, err, out)
		}
	}
	mustRun("add", key, "/v", "普通值", "/t", "REG_SZ", "/d", "中文数据", "/f")
	mustRun("add", key, "/v", `含,逗号"引号`, "/t", "REG_SZ", "/d", `a,b"c\d`, "/f")
	mustRun("add", key, "/ve", "/t", "REG_SZ", "/d", "默认值内容", "/f")

	dest := os.TempDir() + `\zzrf_roundtrip.reg`
	defer os.Remove(dest)

	okN, failN, err := exportREGFile([]Result{{Kind: "键", Path: key}}, dest)
	if err != nil || okN != 1 || failN != 0 {
		t.Fatalf("导出异常 ok=%d fail=%d err=%v", okN, failN, err)
	}

	if out, err := exec.Command("reg", "delete", key, "/f").CombinedOutput(); err != nil {
		t.Fatalf("删除原键失败: %v %s", err, out)
	}
	if out, err := exec.Command("reg", "import", dest).CombinedOutput(); err != nil {
		t.Fatalf("导入失败: %v %s", err, out)
	}

	h, rc := regOpen(HKEY_CURRENT_USER, `Software\ZZRF中文键`, KEY_READ)
	if rc != 0 {
		t.Fatalf("导入后打不开键，rc=%d", rc)
	}
	defer regClose(h)
	cases := []struct{ name, want string }{
		{"普通值", "中文数据"},
		{`含,逗号"引号`, `a,b"c\d`},
		{"", "默认值内容"},
	}
	for _, c := range cases {
		got, ok := readStrValue(h, c.name)
		if !ok {
			t.Fatalf("导入后缺少值 %q", c.name)
		}
		if got != c.want {
			t.Fatalf("值 %q 内容不对：got=%q want=%q", c.name, got, c.want)
		}
	}
}
