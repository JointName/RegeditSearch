package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestWow32ToNative(t *testing.T) {
	cases := []string{
		`HKEY_LOCAL_MACHINE\SOFTWARE\Classes\CLSID`,
		`HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft`,
	}
	for _, p := range cases {
		alt := wow32ToNative(p)
		if alt == p {
			t.Fatalf("未发生转换: %s", p)
		}
		if !pathExistsFull(alt) {
			t.Errorf("转换后的真实路径不存在: %s -> %s", p, alt)
		}
	}
	if got := wow32ToNative(`HKEY_LOCAL_MACHINE\SOFTWARE\Classes\*\shellex`); got != `HKEY_LOCAL_MACHINE\SOFTWARE\Classes\Wow6432Node\*\shellex` {
		t.Errorf("星号子键转换错误: %s", got)
	}
}

// TestLocateWritesLastKey verifies that locate really points regedit's LastKey at the target key.
// Note: LocateInRegedit kills a running regedit first, so the test is skipped when an instance is running to avoid disturbing the user.
func TestLocateWritesLastKey(t *testing.T) {
	if out, _ := exec.Command("tasklist", "/FI", "IMAGENAME eq regedit.exe", "/NH").Output(); strings.Contains(strings.ToLower(string(out)), "regedit.exe") {
		t.Skip("当前有 regedit 在运行，跳过（避免被杀）")
	}
	defer exec.Command("taskkill", "/IM", "regedit.exe", "/F").Run()

	const key = `HKEY_CURRENT_USER\Software\ZZRFLoc`
	delKey(key)
	defer delKey(key)
	addVal(t, key, "v", "1")

	LocateInRegedit(key, KEY_WOW64_64KEY)

	out, err := exec.Command("reg", "query", `HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Applets\Regedit`, "/v", "LastKey").CombinedOutput()
	if err != nil {
		t.Fatalf("读 LastKey 失败: %v %s", err, out)
	}
	if !strings.Contains(string(out), `ZZRFLoc`) {
		t.Fatalf("LastKey 没指向目标键：%s", out)
	}
}
