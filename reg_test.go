package main

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"unsafe"
)

func TestSearchHKCU(t *testing.T) {
	var scanned int64
	var stop int32
	cfg := Config{
		Keyword:      "Microsoft",
		Mode:         "contains",
		MatchKey:     true,
		MatchValName: true,
		Roots:        []RootDef{rootList[1]},
		Views:        []uint32{KEY_WOW64_64KEY},
		MaxResults:   200,
	}
	var got []Result
	s, err := NewSearch(cfg, &stop, &scanned, func(r Result) bool {
		got = append(got, r)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Run()
	if len(got) == 0 {
		t.Fatalf("未搜到任何结果，扫描了 %d 个键", atomic.LoadInt64(&scanned))
	}
	fmt.Println("命中:", len(got), "扫描:", atomic.LoadInt64(&scanned))
	fmt.Printf("示例: kind=%s path=%s name=%s type=%s data=%.60s time=%s\n",
		got[0].Kind, got[0].Path, got[0].Name, got[0].Type, got[0].Data, got[0].Time)
	if got[0].Path == "" {
		t.Fatal("path 为空")
	}
}

// end to end: create a test key, find it, back it up, delete it, confirm it is gone
func TestCreateSearchDelete(t *testing.T) {
	const testRoot = "Software\\RegFinderSelfTest"
	const subKey = "Software\\RegFinderSelfTest\\Child1"
	const valueName = "TestValueZeta"
	const valueData = "hello-RegFinder-1234"

	// setup
	h2, rc2 := testCreateKey(subKey)
	if rc2 != 0 {
		t.Fatalf("创建子键失败: %d", rc2)
	}
	setStrValue(h2, valueName, valueData)
	regClose(h2)
	defer func() {
		deleteKeyForce("HKEY_CURRENT_USER\\"+testRoot, 0, true)
	}()

	// search
	var scanned int64
	var stop int32
	cfg := Config{
		Keyword:      valueData,
		Mode:         "contains",
		MatchValData: true,
		Roots:        []RootDef{rootList[1]},
		Views:        []uint32{KEY_WOW64_64KEY},
		MaxResults:   50,
	}
	var hits []Result
	s, err := NewSearch(cfg, &stop, &scanned, func(r Result) bool {
		hits = append(hits, r)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Run()

	found := false
	for _, h := range hits {
		if h.Kind == "值" && h.Name == valueName && strings.EqualFold(h.Path, "HKEY_CURRENT_USER\\"+subKey) {
			found = true
		}
	}
	if !found {
		t.Fatalf("未命中测试值，命中总数 %d: %+v", len(hits), hits)
	}
	fmt.Println("搜索命中测试值 OK")

	// backup
	dir, files, err := BackupTargets(hits, os.Getenv("TEMP"))
	if err != nil {
		t.Fatalf("备份失败: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("备份文件为 0")
	}
	for _, f := range files {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("备份文件不存在: %s", f)
		}
	}
	fmt.Println("备份 OK ->", dir)

	// delete the value
	code, _ := deleteValueForce("HKEY_CURRENT_USER\\"+subKey, valueName, KEY_WOW64_64KEY, true)
	if code != 0 {
		t.Fatalf("删除值失败: %s", errText(code))
	}
	vh, vrc := regOpen(HKEY_CURRENT_USER, subKey, KEY_READ)
	if vrc != 0 {
		t.Fatalf("删除后打开子键失败: %d", vrc)
	}
	if regHasValue(vh, valueName) {
		regClose(vh)
		t.Fatal("值仍存在，删除失败")
	}
	regClose(vh)
	fmt.Println("删除值 OK")

	// delete the whole key
	kcode, _ := deleteKeyForce("HKEY_CURRENT_USER\\"+testRoot, KEY_WOW64_64KEY, true)
	if kcode != 0 {
		t.Fatalf("删除整键失败: %s", errText(kcode))
	}
	if hh, r := regOpen(HKEY_CURRENT_USER, testRoot, KEY_READ); r == 0 {
		regClose(hh)
		t.Fatal("整键仍存在")
	}
	fmt.Println("删除整键 OK")
}

// privilege takeover chain: the three API paths (set owner, append ACE, replace DACL) must all work without collateral damage
func TestAclTakeOwnership(t *testing.T) {
	const sub = "Software\\RegFinderAclTest"

	h, rc := testCreateKey(sub)
	if rc != 0 {
		t.Fatalf("创建测试键失败: %d", rc)
	}
	setStrValue(h, "Marker", "acl-test")
	regClose(h)
	defer deleteKeyForce("HKEY_CURRENT_USER\\"+sub, KEY_WOW64_64KEY, true)

	wow := uint32(KEY_WOW64_64KEY)
	elevated := isElevated()
	fmt.Println("提权状态:", elevated)

	// 1) set owner: open with WRITE_OWNER and call RegSetKeySecurity(OWNER)
	// without elevation there is no SeTakeOwnershipPrivilege, so this step fails by design and is skipped
	if elevated {
		h1, rc1 := regOpen(HKEY_CURRENT_USER, sub, WRITE_OWNER|wow)
		if rc1 != 0 {
			t.Fatalf("WRITE_OWNER 打开失败: %d", rc1)
		}
		if !setOwnerSelf(h1) {
			regClose(h1)
			t.Fatal("设置 owner 失败")
		}
		regClose(h1)
		fmt.Println("设置 owner OK")
	}

	// 2) reopen and append an ACE (used for the parent key case)
	h2, rc2 := regOpen(HKEY_CURRENT_USER, sub, READ_CONTROL|WRITE_DAC|wow)
	if rc2 != 0 {
		t.Fatalf("READ_CONTROL|WRITE_DAC 打开失败: %d", rc2)
	}
	if !appendAce(h2, adminSIDPtr()) {
		regClose(h2)
		t.Fatal("追加 ACE 失败")
	}
	regClose(h2)
	fmt.Println("追加 ACE OK")

	// 3) replace the whole DACL (used for keys about to be deleted)
	h3, rc3 := regOpen(HKEY_CURRENT_USER, sub, READ_CONTROL|WRITE_DAC|wow)
	if rc3 != 0 {
		t.Fatalf("重开失败: %d", rc3)
	}
	if !replaceDacl(h3) {
		regClose(h3)
		t.Fatal("替换 DACL 失败")
	}
	regClose(h3)
	fmt.Println("替换 DACL OK")

	// 4) the key is still readable and writable after the takeover
	h4, rc4 := regOpen(HKEY_CURRENT_USER, sub, KEY_ALL_ACCESS|wow)
	if rc4 != 0 {
		t.Fatalf("接管后 KEY_ALL_ACCESS 打开失败: %d", rc4)
	}
	if !regHasValue(h4, "Marker") {
		regClose(h4)
		t.Fatal("接管后读不到原值，DACL 被破坏")
	}
	regClose(h4)
	fmt.Println("接管后读写 OK")

	// 5) both takeKey paths, requires elevation
	if elevated {
		if !takeKey(HKEY_CURRENT_USER, sub, wow, false) {
			t.Fatal("takeKey(append) 失败")
		}
		if !takeKey(HKEY_CURRENT_USER, sub, wow, true) {
			t.Fatal("takeKey(replace) 失败")
		}
		fmt.Println("takeKey OK")
	}

	// 6) cleanup
	if code, _ := deleteKeyForce("HKEY_CURRENT_USER\\"+sub, wow, true); code != 0 {
		t.Fatalf("清理失败: %d", code)
	}
}

func testCreateKey(sub string) (uintptr, uint32) {
	var h uintptr
	var disp uint32
	p, _ := syscall.UTF16PtrFromString(sub)
	r, _, _ := procRegCreateKeyExW.Call(
		HKEY_CURRENT_USER, uintptr(unsafe.Pointer(p)), 0, 0, 0,
		uintptr(KEY_ALL_ACCESS|KEY_WOW64_64KEY), 0,
		uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&disp)),
	)
	return h, uint32(r)
}

func setStrValue(h uintptr, name, val string) {
	v, _ := syscallUTF16(name)
	d, _ := syscallUTF16(val)
	procRegSetValueExW.Call(h, v, 0, KEY_REG_SZ, d, uintptr(len(val)*2+2))
}

func regHasValue(h uintptr, name string) bool {
	v, _ := syscallUTF16(name)
	r, _, _ := procRegQueryValueExW.Call(h, v, 0, 0, 0, 0)
	return r == 0
}

func syscallUTF16(s string) (uintptr, error) {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return 0, err
	}
	return uintptr(unsafe.Pointer(p)), nil
}
