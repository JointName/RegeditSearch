package main

import (
	"syscall"
	"testing"
	"unsafe"
)

func createKey32(t *testing.T, sub string) {
	t.Helper()
	var h uintptr
	p, _ := syscall.UTF16PtrFromString(sub)
	r, _, _ := procRegCreateKeyExW.Call(uintptr(HKEY_LOCAL_MACHINE), uintptr(unsafe.Pointer(p)), 0, 0, 0, KEY_WOW64_32KEY, 0, uintptr(unsafe.Pointer(&h)), 0)
	if int32(r) != 0 {
		t.Fatalf("create 32bit key %s: rc=%d", sub, r)
	}
	// create a subkey to verify recursive deletion
	var hs uintptr
	sp, _ := syscall.UTF16PtrFromString(`SOFTWARE\RegFinderDel32\Child`)
	r2, _, _ := procRegCreateKeyExW.Call(uintptr(HKEY_LOCAL_MACHINE), uintptr(unsafe.Pointer(sp)), 0, 0, 0, KEY_WOW64_32KEY, 0, uintptr(unsafe.Pointer(&hs)), 0)
	if int32(r2) != 0 {
		t.Fatalf("create child: rc=%d", r2)
	}
	procRegCloseKey.Call(hs)
	procRegCloseKey.Call(h)
}

func keyExists32(sub string) bool {
	p, _ := syscall.UTF16PtrFromString(sub)
	var h uintptr
	r, _, _ := procRegOpenKeyExW.Call(uintptr(HKEY_LOCAL_MACHINE), uintptr(unsafe.Pointer(p)), 0, KEY_READ|KEY_WOW64_32KEY, uintptr(unsafe.Pointer(&h)))
	if int32(r) != 0 {
		return false
	}
	procRegCloseKey.Call(h)
	return true
}

// TestDeleteKey32 verifies that a key in the 32-bit view (WOW6432Node) is really deleted
func TestDeleteKey32(t *testing.T) {
	sub := `SOFTWARE\RegFinderDel32`
	createKey32(t, sub)
	if !keyExists32(sub) {
		t.Fatalf("32 位视图键创建失败")
	}
	code, _ := deleteKeyForce(`HKEY_LOCAL_MACHINE\`+sub, KEY_WOW64_32KEY, false)
	if code != 0 {
		t.Fatalf("deleteKeyForce 返回 %d", code)
	}
	if keyExists32(sub) {
		t.Fatalf("deleteKeyForce 返回成功，但 32 位视图下键仍存在（假成功）")
	}
}
