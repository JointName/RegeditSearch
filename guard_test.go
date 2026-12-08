package main

import (
	"strings"
	"testing"
)

// TestGuardIn: pure logic for the "which security software is blocking this delete" hint.
// The names mirror real products on purpose, because recognising them is the whole point of the hint;
// it is a generic self-protection detector, not vendor-specific code.
func TestGuardIn(t *testing.T) {
	cases := []struct {
		names []string
		want  string
	}{
		{nil, ""},
		{[]string{"explorer.exe", "svchost.exe"}, ""},
		{[]string{"zhudongfangyu.exe"}, "360 主动防御"},
		{[]string{"360TRAY.EXE"}, ""}, // case is normalised by processNames, guardIn does not normalise
		{[]string{"360tray.exe", "360sd.exe"}, "360 安全卫士（360tray）、360 杀毒"},
		{[]string{"360safe.exe", "360safe.exe"}, "360 安全卫士（360Safe）"},
	}
	for i, c := range cases {
		got := guardIn(c.names)
		if c.want == "" {
			if got != "" {
				t.Fatalf("case %d: 期望空，得到 %q", i, got)
			}
			continue
		}
		if !strings.Contains(got, c.want) {
			t.Fatalf("case %d: 期望包含 %q，得到 %q", i, c.want, got)
		}
	}
}

// TestProcessNames: the snapshot must at least contain this process itself and no empty names
func TestProcessNames(t *testing.T) {
	names := processNames()
	if len(names) == 0 {
		t.Fatal("进程列表为空，Toolhelp 枚举失败")
	}
	hit := false
	for _, n := range names {
		if n == "" {
			t.Fatal("出现空进程名")
		}
		if strings.HasSuffix(n, ".test") || strings.HasSuffix(n, ".exe") {
			hit = true
		}
	}
	if !hit {
		n := 5
		if len(names) < n {
			n = len(names)
		}
		t.Fatalf("进程名里没有 .exe/.test 结尾的项，前几项：%v", names[:n])
	}
	if got := guardRunning(); strings.Contains(strings.ToLower(got), "tasklist") {
		t.Fatalf("guardRunning 返回值异常：%q", got)
	}
}
