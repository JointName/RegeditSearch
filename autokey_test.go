package main

import (
	"syscall"
	"testing"
	"unsafe"
)

func setVal64(t *testing.T, sub, name, data string) {
	t.Helper()
	var h uintptr
	p, _ := syscall.UTF16PtrFromString(sub)
	r, _, _ := procRegCreateKeyExW.Call(uintptr(HKEY_LOCAL_MACHINE), uintptr(unsafe.Pointer(p)), 0, 0, 0, uintptr(KEY_ALL_ACCESS|KEY_WOW64_64KEY), 0, uintptr(unsafe.Pointer(&h)), 0)
	if int32(r) != 0 {
		t.Fatalf("create rc=%d", r)
	}
	vn, _ := syscall.UTF16PtrFromString(name)
	d, _ := syscall.UTF16PtrFromString(data)
	if r2, _, _ := procRegSetValueExW.Call(h, uintptr(unsafe.Pointer(vn)), 0, uintptr(KEY_REG_SZ), uintptr(unsafe.Pointer(d)), uintptr(len(data)*2+2)); int32(r2) != 0 {
		t.Fatalf("setvalue rc=%d", r2)
	}
	procRegCloseKey.Call(h)
}

// TestDeleteValueAutoDeleteKey: deleting the last value of a key must also remove the now-empty key
func TestDeleteValueAutoDeleteKey(t *testing.T) {
	sub := `SOFTWARE\RegFinderAutoEmpty`
	setVal64(t, sub, "", "x")
	path := `HKEY_LOCAL_MACHINE\` + sub

	okN, failN, _, msgs := DeleteResultsWithLog([]Result{{Kind: "值", Path: path, Name: "", Wow: KEY_WOW64_64KEY}}, false, true)
	if okN != 1 || failN != 0 {
		t.Fatalf("删除值失败 ok=%d fail=%d %v", okN, failN, msgs)
	}
	if _, emp := keyIsEmpty(path, KEY_WOW64_64KEY); keyExistsW(sub, KEY_WOW64_64KEY) && !emp {
		t.Fatalf("删值后键未连带删除")
	}
	if keyExistsW(sub, KEY_WOW64_64KEY) {
		t.Errorf("空键仍然存在：%v", msgs)
	}
}

// TestDeleteValueKeepKey: when the key still holds other values, delete only the value and keep the key
func TestDeleteValueKeepKey(t *testing.T) {
	sub := `SOFTWARE\RegFinderKeepKey`
	setVal64(t, sub, "", "x")
	setVal64(t, sub, "other", "y")
	path := `HKEY_LOCAL_MACHINE\` + sub
	DeleteResultsWithLog([]Result{{Kind: "值", Path: path, Name: "", Wow: KEY_WOW64_64KEY}}, false, true)
	if !keyExistsW(sub, KEY_WOW64_64KEY) {
		t.Fatalf("键被误删（里面还有其它值）")
	}
	deleteKeyForce(path, KEY_WOW64_64KEY, false)
}
