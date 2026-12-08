package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func runReg(args ...string) (string, error) {
	cmd := exec.Command("reg.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestExportREGFile verifies that the selection exports to a .reg file accepted by regedit and reg import
func TestExportREGFile(t *testing.T) {
	root := `HKEY_CURRENT_USER\Software\RFExportTest`
	if out, err := runReg("add", root+`\Sub`, "/v", "S", "/t", "REG_SZ", "/d", "hello", "/f"); err != nil {
		t.Skipf("准备测试键失败（可能未提权）：%v %s", err, out)
	}
	if _, err := runReg("add", root+`\Sub`, "/v", "D", "/t", "REG_DWORD", "/d", "66", "/f"); err != nil {
		t.Logf("dword 准备失败: %v", err)
	}
	defer runReg("delete", root, "/f")

	dest := filepath.Join(t.TempDir(), "out.reg")
	okN, failN, err := exportREGFile([]Result{{Kind: "键", Path: root}}, dest)
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	if okN == 0 {
		t.Fatalf("没有成功导出任何键，failN=%d", failN)
	}

	b, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xFE {
		t.Fatalf("文件不是 UTF-16LE+BOM")
	}
	body := strings.Join(regFileBody(b), "\n")
	if !strings.Contains(body, "Windows Registry Editor") && !strings.Contains(body, "RFExportTest") {
		t.Fatalf("内容异常: %s", body)
	}
	if !strings.Contains(body, "RFExportTest") {
		t.Fatalf("缺少目标键: %s", body)
	}
	if !strings.Contains(body, "hello") {
		t.Fatalf("缺少值数据: %s", body)
	}

	if out, err := runReg("import", dest); err != nil {
		t.Fatalf("导入校验失败: %v %s", err, out)
	}
	t.Logf("导出成功，okN=%d failN=%d", okN, failN)
}
