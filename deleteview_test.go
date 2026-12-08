package main

import (
	"syscall"
	"testing"
	"unsafe"
)

func createKeyW(t *testing.T, sub string, wow uint32) {
	t.Helper()
	var h uintptr
	p, _ := syscall.UTF16PtrFromString(sub)
	r, _, _ := procRegCreateKeyExW.Call(uintptr(HKEY_LOCAL_MACHINE), uintptr(unsafe.Pointer(p)), 0, 0, 0, uintptr(wow), 0, uintptr(unsafe.Pointer(&h)), 0)
	if int32(r) != 0 {
		t.Fatalf("create key %s wow=%x rc=%d", sub, wow, r)
	}
	procRegCloseKey.Call(h)
}

func keyExistsW(sub string, wow uint32) bool {
	p, _ := syscall.UTF16PtrFromString(sub)
	var h uintptr
	r, _, _ := procRegOpenKeyExW.Call(uintptr(HKEY_LOCAL_MACHINE), uintptr(unsafe.Pointer(p)), 0, uintptr(KEY_READ|wow), uintptr(unsafe.Pointer(&h)))
	if int32(r) != 0 {
		return false
	}
	procRegCloseKey.Call(h)
	return true
}

// TestDeleteKeyDualView: when the 32-bit and 64-bit views hold same-named keys, deleting the 32-bit one must not touch the 64-bit one,
// and the key must really be gone afterwards, with no reported success while it still exists
func TestDeleteKeyDualView(t *testing.T) {
	sub := `SOFTWARE\RegFinderDup`
	createKeyW(t, sub, KEY_WOW64_64KEY)
	createKeyW(t, sub, KEY_WOW64_32KEY)
	if !keyExistsW(sub, KEY_WOW64_64KEY) || !keyExistsW(sub, KEY_WOW64_32KEY) {
		t.Fatalf("双视图测试键创建失败")
	}
	code, _ := deleteKeyForce(`HKEY_LOCAL_MACHINE\`+sub, KEY_WOW64_32KEY, false)
	if code != 0 {
		t.Fatalf("删 32 位视图返回 %d", code)
	}
	if keyExistsW(sub, KEY_WOW64_32KEY) {
		t.Errorf("32 位视图下的键仍然存在（假成功）")
	}
	if !keyExistsW(sub, KEY_WOW64_64KEY) {
		t.Errorf("64 位视图下的同名键被误删")
	}
	// cleanup
	deleteKeyForce(`HKEY_LOCAL_MACHINE\`+sub, KEY_WOW64_64KEY, false)
	if keyExistsW(sub, KEY_WOW64_64KEY) {
		t.Errorf("64 位视图清理失败")
	}
}
