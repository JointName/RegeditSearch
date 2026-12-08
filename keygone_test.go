package main

import "testing"

// when a key exists but this process cannot open it, keyGone must answer that it is still there.
//
// This is exactly the root cause of failed entries disappearing from the list after a batch delete: the old code used
// the exists flag of keyIsEmpty and treated cannot-open (access denied) as already deleted.
// HKLM\SECURITY only allows SYSTEM by default and even an administrator gets ERROR_ACCESS_DENIED,
// which makes it the ideal key to lock this behaviour down.
func TestKeyGoneDeniedIsNotGone(t *testing.T) {
	const p = `HKEY_LOCAL_MACHINE\SECURITY`
	if ex, _ := keyIsEmpty(p, KEY_WOW64_64KEY); ex {
		t.Skip("当前进程能读 HKLM\\SECURITY（可能以 SYSTEM 身份运行），此环境无法构造拒绝访问场景")
	}
	if keyGone(p, KEY_WOW64_64KEY) {
		t.Fatalf("keyGone 把打不开的键判成了已删除：%s（批量删除时会导致该行被错误地从列表移除）", p)
	}
}

// exists -> false, gone -> true; keyGone has exactly these two answers and nothing vague
func TestKeyGoneSemantics(t *testing.T) {
	if keyGone(`HKEY_CURRENT_USER\Software`, KEY_WOW64_64KEY) {
		t.Fatal("存在的键被判成了已删除")
	}
	if !keyGone(`HKEY_CURRENT_USER\Software\ZZKeyGoneNotExist_9f3a7c`, KEY_WOW64_64KEY) {
		t.Fatal("不存在的键没有判成已删除")
	}
	if keyGone(`HKEY_CURRENT_USER\Software\ZZKeyGoneNotExist_9f3a7c\Deeper`, KEY_WOW64_64KEY) != true {
		t.Fatal("路径中段不存在的键没有判成已删除")
	}
}
