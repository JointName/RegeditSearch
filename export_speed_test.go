package main

import (
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

// measure the cost of one reg.exe call per owning key, to estimate the duration of large export runs
func TestExportSpeed(t *testing.T) {
	const n = 30
	root := `HKEY_CURRENT_USER\Software\ZZRFExportSpeed`
	defer exec.Command("reg", "delete", root, "/f").Run()
	var sel []Result
	for i := 0; i < n; i++ {
		p := fmt.Sprintf(`%s\K%02d`, root, i)
		if out, err := exec.Command("reg", "add", p, "/v", "v", "/t", "REG_SZ", "/d", "x", "/f").CombinedOutput(); err != nil {
			t.Fatalf("建键失败 %s: %v %s", p, err, out)
		}
		sel = append(sel, Result{Kind: "键", Path: p, Wow: KEY_WOW64_64KEY})
	}
	dest := os.TempDir() + `\zzrf_export_speed.reg`
	defer os.Remove(dest)
	t0 := time.Now()
	okN, failN, err := exportREGFile(sel, dest)
	d := time.Since(t0)
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	st, _ := os.Stat(dest)
	t.Logf("导出 %d 个键：成功 %d 失败 %d，耗时 %v（单键 %v），文件 %d 字节", n, okN, failN, d, d/n, st.Size())
	if okN != n || failN != 0 {
		t.Fatalf("成功数不对：ok=%d fail=%d", okN, failN)
	}
	t.Logf("按此外推：1000 键≈%v，3000 键≈%v", d*1000/n, d*3000/n)
}
