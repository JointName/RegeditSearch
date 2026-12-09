package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// errMoreData is what RegEnumKeyExW and RegEnumValueW return when the buffer is too small (ERROR_MORE_DATA)
const errMoreData = 234

// enumDebug: with RF_ENUM_DEBUG=1, enumeration errors (key path plus error code) are appended to
// %TEMP%\rf_enum_err.log, which helps diagnose why keys under a path never show up in results.
var enumDebug = os.Getenv("RF_ENUM_DEBUG") == "1"

// noteEnumErr records one enumeration error: a single bad index no longer hides the remaining keys of the same level
func (s *Search) noteEnumErr(path string, rc uintptr) {
	atomic.AddInt64(&s.enumErrs, 1)
	if !enumDebug {
		return
	}
	f, err := os.OpenFile(filepath.Join(os.TempDir(), "rf_enum_err.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s rc=%d %s\n", time.Now().Format("15:04:05"), rc, path)
}

// EnumErrs is the number of enumeration errors during this search, diagnostics only
func (s *Search) EnumErrs() int64 { return atomic.LoadInt64(&s.enumErrs) }

// errSharingViolation is ERROR_SHARING_VIOLATION, usually a momentary lock
const errSharingViolation = 32

var (
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	procRegOpenKeyExW      = advapi32.NewProc("RegOpenKeyExW")
	procRegCreateKeyExW    = advapi32.NewProc("RegCreateKeyExW")
	procRegCloseKey        = advapi32.NewProc("RegCloseKey")
	procRegEnumKeyExW      = advapi32.NewProc("RegEnumKeyExW")
	procRegEnumValueW      = advapi32.NewProc("RegEnumValueW")
	procRegQueryInfoKeyW   = advapi32.NewProc("RegQueryInfoKeyW")
	procRegQueryValueExW   = advapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW     = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW    = advapi32.NewProc("RegDeleteValueW")
	procRegDeleteKeyW      = advapi32.NewProc("RegDeleteKeyW")
	procRegDeleteTreeW     = advapi32.NewProc("RegDeleteTreeW")
	procRegSetKeySecurity  = advapi32.NewProc("RegSetKeySecurity")
	procConvertSD          = advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	procAdjustTokenPriv    = advapi32.NewProc("AdjustTokenPrivileges")
	procLookupPrivilegeVal = advapi32.NewProc("LookupPrivilegeValueW")
	procOpenProcessToken   = advapi32.NewProc("OpenProcessToken")
	procGetTokenInfo       = advapi32.NewProc("GetTokenInformation")
	procConvertSidToStr    = advapi32.NewProc("ConvertSidToStringSidW")
	procConvertStrToSid    = advapi32.NewProc("ConvertStringSidToSidW")
	procGetSecurityInfo    = advapi32.NewProc("GetSecurityInfo")
	procSetSecurityInfo    = advapi32.NewProc("SetSecurityInfo")
	procSetEntriesInAclW   = advapi32.NewProc("SetEntriesInAclW")
	procLocalFree          = kernel32.NewProc("LocalFree")
	procShellExecuteW      = shell32.NewProc("ShellExecuteW")
	procGetModuleFileNameW = kernel32.NewProc("GetModuleFileNameW")
	procRegLoadKeyW        = advapi32.NewProc("RegLoadKeyW")
	procRegUnLoadKeyW      = advapi32.NewProc("RegUnLoadKeyW")
)

const (
	KEY_QUERY_VALUE        = 0x0001
	KEY_SET_VALUE          = 0x0002
	KEY_CREATE_SUB_KEY     = 0x0004
	KEY_ENUMERATE_SUB_KEYS = 0x0008
	KEY_NOTIFY             = 0x0010
	KEY_CREATE_LINK        = 0x0020
	KEY_WOW64_32KEY        = 0x0200
	KEY_WOW64_64KEY        = 0x0100
	KEY_ALL_ACCESS         = 0xF003F
	KEY_READ               = 0x20019

	READ_CONTROL  = 0x00020000
	WRITE_DAC     = 0x00040000
	WRITE_OWNER   = 0x00080000
	DELETE_ACCESS = 0x00010000

	ERROR_ACCESS_DENIED = 5
	ERROR_NO_MORE_ITEMS = 259

	KEY_REG_SZ        = 1
	KEY_REG_EXPAND_SZ = 2
	KEY_REG_BINARY    = 3
	KEY_REG_DWORD     = 4
	KEY_REG_MULTI_SZ  = 7
	KEY_REG_QWORD     = 11

	SE_PRIVILEGE_ENABLED = 0x2
)

// predefined root key handles
const (
	HKEY_CLASSES_ROOT   = 0x80000000
	HKEY_CURRENT_USER   = 0x80000001
	HKEY_LOCAL_MACHINE  = 0x80000002
	HKEY_USERS          = 0x80000003
	HKEY_CURRENT_CONFIG = 0x80000005
)

type RootDef struct {
	Name  string
	HKey  uintptr
	Label string
}

var rootList = []RootDef{
	{"HKEY_LOCAL_MACHINE", HKEY_LOCAL_MACHINE, "HKEY_LOCAL_MACHINE (HKLM)"},
	{"HKEY_CURRENT_USER", HKEY_CURRENT_USER, "HKEY_CURRENT_USER (HKCU)"},
	{"HKEY_CLASSES_ROOT", HKEY_CLASSES_ROOT, "HKEY_CLASSES_ROOT (HKCR)"},
	{"HKEY_USERS", HKEY_USERS, "HKEY_USERS (HKU)"},
}

// Result is one search hit
type Result struct {
	// Kind holds the literal tag "键" (key) or "值" (value). It is an internal identifier compared
	// all over the code and is also the dictionary key used for display, so it must stay unchanged.
	Kind string
	Path string // for key hits, the full key path; for value hits, the full path of the owning key
	Name string // key name or value name
	Type string // value type, empty for key hits
	Data string // value data, empty for key hits
	Time string // last write time
	Wow  uint32 // KEY_WOW64_64KEY / KEY_WOW64_32KEY
	// Hit holds the literal tag "键名", "值名" or "值数据" (key name / value name / value data).
	// Same rule as Kind: internal identifier first, dictionary key for display second.
	Hit string
}

func (r Result) FullPath() string {
	if r.Kind == "值" {
		return r.Path + "\\" + r.Name
	}
	return r.Path
}

// Config is the search configuration
type Config struct {
	Keyword      string
	Mode         string // contains / exact / wildcard / regex
	MatchKey     bool
	MatchValName bool
	MatchValData bool
	Roots        []RootDef
	Views        []uint32 // KEY_WOW64_64KEY and/or KEY_WOW64_32KEY
	MaxResults   int
}

// Search is one search job
type Search struct {
	cfg          Config
	re           *regexp.Regexp
	onHit        func(Result) bool
	stop         *int32
	scanned      *int64
	hits         int64 // accessed atomically
	truncated    int32 // accessed atomically: 1 means the limit was reached
	errMsg       string
	skipPrefixes []string
	kwLower      string // lower-cased keyword for contains mode, enabling allocation-free matching
	kwU16        []byte // lower-cased UTF-16LE bytes of the keyword, used for string data
	fast         bool   // contains mode uses the allocation-free matcher
	notes        []string
	enumErrs     int64 // atomic: enumeration errors other than no-more-items, diagnostics only
}

func NewSearch(cfg Config, stop *int32, scanned *int64, onHit func(Result) bool) (*Search, error) {
	s := &Search{cfg: cfg, onHit: onHit, stop: stop, scanned: scanned}
	switch cfg.Mode {
	case "regex":
		re, err := regexp.Compile(cfg.Keyword)
		if err != nil {
			return nil, fmt.Errorf("%s", Tf("正则表达式无效：%v", err))
		}
		s.re = re
	case "wildcard":
		pat := wilcardToRegex(cfg.Keyword)
		re, err := regexp.Compile("(?i)" + pat)
		if err != nil {
			return nil, fmt.Errorf("%s", Tf("通配符无效：%v", err))
		}
		s.re = re
	default:
		if cfg.Keyword != "" {
			s.fast = true
			s.kwLower = strings.ToLower(cfg.Keyword)
			u := utf16.Encode([]rune(s.kwLower))
			buf := make([]byte, 0, len(u)*2)
			for _, c := range u {
				buf = append(buf, byte(c), byte(c>>8))
			}
			s.kwU16 = buf
		}
	}
	return s, nil
}

// Hits is the number of hits so far
func (s *Search) Hits() int64 { return atomic.LoadInt64(&s.hits) }

// Truncated reports whether the search stopped at the limit
func (s *Search) Truncated() bool { return atomic.LoadInt32(&s.truncated) != 0 }

func (s *Search) setTruncated() { atomic.StoreInt32(&s.truncated, 1) }

func wilcardToRegex(s string) string {
	var b strings.Builder
	b.WriteString("^")
	for _, c := range s {
		switch c {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return b.String()
}

func (s *Search) match(t string) bool {
	if t == "" || s.cfg.Keyword == "" {
		return false
	}
	switch s.cfg.Mode {
	case "exact":
		return strings.EqualFold(t, s.cfg.Keyword)
	case "regex", "wildcard":
		if s.re == nil {
			return false
		}
		return s.re.MatchString(t)
	default:
		return containsFold(t, s.kwLower)
	}
}

// foldByte lower-cases ASCII letters only; every other byte is returned unchanged
func foldByte(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + 32
	}
	return b
}

// containsFold is a case-insensitive substring search; kw must already be lower case; no allocations
func containsFold(s, kw string) bool {
	n := len(kw)
	if n == 0 || len(s) < n {
		return false
	}
	last := len(s) - n
	first := kw[0]
	for i := 0; i <= last; i++ {
		if foldByte(s[i]) != first {
			continue
		}
		j := 1
		for ; j < n; j++ {
			if foldByte(s[i+j]) != kw[j] {
				break
			}
		}
		if j == n {
			return true
		}
	}
	return false
}

// containsUTF16Fold does a case-insensitive substring search over UTF-16LE data; pat is lower-cased UTF-16LE
func containsUTF16Fold(data, pat []byte) bool {
	n := len(pat)
	if n == 0 || len(data) < n {
		return false
	}
	last := len(data) - n
	first := pat[0]
	for i := 0; i <= last; i += 2 {
		if foldByte(data[i]) != first || data[i+1] != pat[1] {
			continue
		}
		j := 2
		for ; j < n; j += 2 {
			if foldByte(data[i+j]) != pat[j] || data[i+j+1] != pat[j+1] {
				break
			}
		}
		if j >= n {
			return true
		}
	}
	return false
}

func (s *Search) emit(r Result) bool {
	if s.cfg.MaxResults > 0 {
		if atomic.AddInt64(&s.hits, 1) > int64(s.cfg.MaxResults) {
			atomic.AddInt64(&s.hits, -1)
			s.setTruncated()
			return false
		}
	} else {
		atomic.AddInt64(&s.hits, 1)
	}
	if !s.onHit(r) {
		s.setTruncated()
		return false
	}
	return true
}

func (s *Search) stopped() bool {
	return atomic.LoadInt32(s.stop) != 0
}

func (s *Search) halted() bool {
	return s.stopped() || s.Truncated()
}

// scanTask is one pending key; h is owned by the task and closed when done
type scanTask struct {
	h     uintptr
	path  string
	depth int
	wow   uint32
	owned bool // true when the handle was opened here and must be closed after processing
}

type scanBuf struct {
	name []uint16
	data []byte
}

func (s *Search) Run() {
	roots, views := s.plan()
	// skip the current user's SID subtree under HKU only when HKCU is scanned too, otherwise an HKU-only scan would miss it entirely
	hasHKCU := false
	for _, r := range roots {
		if r.HKey == HKEY_CURRENT_USER {
			hasHKCU = true
			break
		}
	}
	s.skipPrefixes = nil
	if hasHKCU {
		if userSID := currentUserSID(); userSID != "" {
			s.skipPrefixes = append(s.skipPrefixes, "HKEY_USERS\\"+userSID)
		}
	}
	// S-1-5-18 (LocalSystem) uses the .DEFAULT hive, which is the same data
	s.skipPrefixes = append(s.skipPrefixes, `HKEY_USERS\S-1-5-18`)
	var seeds []scanTask
	for _, root := range roots {
		for _, wow := range views {
			seeds = append(seeds, scanTask{h: root.HKey, path: root.Name, wow: wow})
		}
	}
	if len(seeds) == 0 {
		return
	}
	s.runParallel(seeds, workerCount())
}

// plan works out the root keys and views to scan and drops parts that are necessarily duplicated, cutting redundancy without losing results
func (s *Search) plan() ([]RootDef, []uint32) {
	views := s.cfg.Views
	has64, has32 := false, false
	for _, v := range views {
		if v == KEY_WOW64_64KEY {
			has64 = true
		}
		if v == KEY_WOW64_32KEY {
			has32 = true
		}
	}
	// the 64-bit view already exposes the WOW6432Node subtree, so scanning both views only walks the same keys twice
	if has64 && has32 {
		views = []uint32{KEY_WOW64_64KEY}
		s.notes = append(s.notes, T("两个视图内容重叠，已只扫 64 位视图（WOW6432Node 仍会被扫到）"))
	}

	roots := s.cfg.Roots
	hasHKLM, hasHKCU := false, false
	for _, r := range roots {
		if r.HKey == HKEY_LOCAL_MACHINE {
			hasHKLM = true
		}
		if r.HKey == HKEY_CURRENT_USER {
			hasHKCU = true
		}
	}
	// HKCR is just a merged view of HKLM\SOFTWARE\Classes and HKCU\SOFTWARE\Classes, scanning it separately is pure duplication
	if hasHKLM && hasHKCU {
		out := roots[:0:0]
		for _, r := range roots {
			if r.HKey == HKEY_CLASSES_ROOT {
				s.notes = append(s.notes, T("HKCR 与 HKLM/HKCU 的 Classes 重复，已跳过 HKCR"))
				continue
			}
			out = append(out, r)
		}
		roots = out
	}
	return roots, views
}

// Notes lists the de-duplication decisions made for this search
func (s *Search) Notes() []string { return s.notes }

func workerCount() int {
	n := runtime.NumCPU()
	if n < 2 {
		n = 2
	}
	if n > 8 {
		n = 8
	}
	return n
}

// runParallel walks the registry with several goroutines: a task stack plus a condition variable, work-stealing style
func (s *Search) runParallel(seeds []scanTask, workers int) {
	var mu sync.Mutex
	cond := sync.NewCond(&mu)
	stack := make([]scanTask, len(seeds))
	copy(stack, seeds)
	active := len(stack) // queued plus in-flight tasks
	stopping := false

	worker := func() {
		buf := &scanBuf{name: make([]uint16, 1024), data: make([]byte, 32768)}
		for {
			mu.Lock()
			for !stopping && len(stack) == 0 && active > 0 {
				cond.Wait()
			}
			if stopping || (len(stack) == 0 && active == 0) {
				mu.Unlock()
				return
			}
			t := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			mu.Unlock()

			s.process(t, buf, func(nt scanTask) {
				mu.Lock()
				active++
				stack = append(stack, nt)
				cond.Signal()
				mu.Unlock()
			})
			if t.owned {
				regClose(t.h)
			}

			mu.Lock()
			active--
			if active == 0 {
				cond.Broadcast()
			}
			mu.Unlock()
		}
	}

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			worker()
		}()
	}

	// on stop or when the limit is reached, wake every worker and release the handles still in the queue
	wg.Wait()
}

// process handles one key: scan its values first, then enumerate subkeys and queue them
func (s *Search) process(t scanTask, buf *scanBuf, push func(scanTask)) {
	if s.halted() || t.depth > 40 {
		return
	}
	// these subtrees under HKU already have an equivalent view, skipping them avoids duplicate hits:
	//   current user SID -> equivalent to HKCU
	//   S-1-5-18        -> equivalent to HKU\.DEFAULT, the hive LocalSystem uses
	for _, p := range s.skipPrefixes {
		if p != "" && len(t.path) >= len(p) && strings.EqualFold(t.path[:len(p)], p) {
			return
		}
	}
	atomic.AddInt64(s.scanned, 1)

	s.scanValues(t.h, t.path, t.wow, buf)

	var idx uint32
	// bad counts consecutive enumeration failures: a single bad index is skipped instead of dropping the rest of the level
	// (the code used to return on any non-zero result, silently skipping every later subkey)
	bad := 0
	retried := false
	for {
		if s.halted() {
			return
		}
		nameLen := uint32(len(buf.name))
		var ft syscall.Filetime
		r, _, _ := procRegEnumKeyExW.Call(
			t.h, uintptr(idx),
			uintptr(unsafe.Pointer(&buf.name[0])),
			uintptr(unsafe.Pointer(&nameLen)),
			0, 0, 0,
			uintptr(unsafe.Pointer(&ft)),
		)
		if r == errMoreData {
			// subkey name exceeded the buffer: grow it and retry the same index
			buf.name = make([]uint16, nameLen*2+2)
			continue
		}
		if r != 0 {
			if r == ERROR_NO_MORE_ITEMS {
				return
			}
			if !retried {
				// one transient failure (antivirus, a busy hive) must not shift the index and skip a sibling key,
				// so retry the same index once before giving up on it
				retried = true
				time.Sleep(2 * time.Millisecond)
				continue
			}
			retried = false
			bad++
			s.noteEnumErr(t.path, r)
			if bad > 64 {
				return
			}
			idx++
			continue
		}
		bad = 0
		retried = false
		idx++
		name := syscall.UTF16ToString(buf.name[:nameLen])
		childPath := t.path + "\\" + name

		if s.cfg.MatchKey && s.match(name) {
			s.emit(Result{
				Kind: "键",
				Path: childPath,
				Name: name,
				Time: ftimeStr(ft),
				Wow:  t.wow,
				Hit:  "项名",
			})
		}

		ch, rc := regOpen(t.h, name, KEY_READ|t.wow)
		if rc == errSharingViolation {
			// a sharing violation is transient (antivirus or a system process is scanning the key), retry once after a short wait,
			// otherwise the whole subtree would be silently skipped
			time.Sleep(3 * time.Millisecond)
			ch, rc = regOpen(t.h, name, KEY_READ|t.wow)
		}
		if rc == 0 {
			push(scanTask{h: ch, path: childPath, depth: t.depth + 1, wow: t.wow, owned: true})
		}
	}
}

// scanValues scans all values of one key, reusing buffers and matching string data in place without formatting
func (s *Search) scanValues(h uintptr, path string, wow uint32, buf *scanBuf) {
	var idx uint32
	bad := 0
	retried := false
	for {
		if s.halted() {
			return
		}
		nameLen := uint32(len(buf.name))
		dataLen := uint32(len(buf.data))
		var vtype uint32
		r, _, _ := procRegEnumValueW.Call(
			h, uintptr(idx),
			uintptr(unsafe.Pointer(&buf.name[0])),
			uintptr(unsafe.Pointer(&nameLen)),
			0,
			uintptr(unsafe.Pointer(&vtype)),
			uintptr(unsafe.Pointer(&buf.data[0])),
			uintptr(unsafe.Pointer(&dataLen)),
		)
		if r == errMoreData {
			// buffer too small (over-long value name or oversized data): grow it and retry the same index instead of skipping the remaining values
			if int(nameLen) > len(buf.name) {
				buf.name = make([]uint16, nameLen)
			}
			need := int(dataLen)
			if need <= len(buf.data) {
				need = len(buf.data) * 2
			}
			buf.data = make([]byte, need)
			continue
		}
		if r != 0 {
			if r == ERROR_NO_MORE_ITEMS {
				return
			}
			if !retried {
				// same index retry: a transient error must not shift the value index and skip later values
				retried = true
				time.Sleep(2 * time.Millisecond)
				continue
			}
			retried = false
			bad++
			s.noteEnumErr(path, r)
			if bad > 64 {
				return
			}
			idx++
			continue
		}
		bad = 0
		retried = false
		idx++
		name := syscall.UTF16ToString(buf.name[:nameLen])
		if dataLen > uint32(len(buf.data)) {
			dataLen = uint32(len(buf.data))
		}
		data := buf.data[:dataLen]

		nameHit := s.cfg.MatchValName && s.match(name)
		dataHit := false
		if s.cfg.MatchValData {
			dataHit = s.matchData(vtype, data)
			if dataHit && nameHit {
				nameHit = true // hit both the name and the data, counted as a value-name hit
			}
		}
		if nameHit || dataHit {
			hitKind := "值数据"
			if nameHit {
				hitKind = "值名"
			}
			var ft syscall.Filetime
			queryTimes(h, &ft)
			if !s.emit(Result{
				Kind: "值",
				Path: path,
				Name: name,
				Type: typeName(vtype),
				Data: formatValue(vtype, data),
				Time: ftimeStr(ft),
				Wow:  wow,
				Hit:  hitKind,
			}) {
				return
			}
		}
	}
}

// matchData matches value data: string types are searched in the raw UTF-16 bytes, everything else via its display text
func (s *Search) matchData(vtype uint32, data []byte) bool {
	if s.cfg.Keyword == "" || len(data) == 0 {
		return false
	}
	switch vtype {
	case KEY_REG_SZ, KEY_REG_EXPAND_SZ, KEY_REG_MULTI_SZ, 6:
		if s.fast {
			return containsUTF16Fold(data, s.kwU16)
		}
	}
	// other types are matched on their display text; binary data is limited to the first 4KB so hits in large blobs are not missed
	return s.match(formatValueCap(vtype, data, 4096))
}

// walkSkipping is deprecated

// currentUserSID returns the string SID of the user owning the current process token
func currentUserSID() string {
	var tok uintptr
	if r, _, _ := procOpenProcessToken.Call(curProcU(), 0x0008, uintptr(unsafe.Pointer(&tok))); r == 0 {
		return ""
	}
	defer syscall.CloseHandle(syscall.Handle(tok))

	var buf [512]byte
	var n uint32
	if r, _, _ := procGetTokenInfo.Call(tok, 1, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	sidPtr := *(*uintptr)(unsafe.Pointer(&buf[0]))
	if sidPtr == 0 {
		return ""
	}
	var strPtr *uint16
	if r, _, _ := procConvertSidToStr.Call(sidPtr, uintptr(unsafe.Pointer(&strPtr))); r == 0 || strPtr == nil {
		return ""
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(strPtr)))
	return utf16PtrToString(strPtr)
}

// utf16PtrToString converts a UTF-16 string pointer into a Go string
func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	var runes []uint16
	base := uintptr(unsafe.Pointer(p))
	for i := uintptr(0); i < 4096; i++ {
		c := *(*uint16)(unsafe.Pointer(base + i*2))
		if c == 0 {
			break
		}
		runes = append(runes, c)
	}
	return string(utf16.Decode(runes))
}

func typeName(t uint32) string {
	switch t {
	case KEY_REG_SZ:
		return "REG_SZ"
	case KEY_REG_EXPAND_SZ:
		return "REG_EXPAND_SZ"
	case KEY_REG_BINARY:
		return "REG_BINARY"
	case KEY_REG_DWORD:
		return "REG_DWORD"
	case 5:
		return "REG_DWORD_BIG_ENDIAN"
	case 6:
		return "REG_LINK"
	case KEY_REG_MULTI_SZ:
		return "REG_MULTI_SZ"
	case 8:
		return "REG_RESOURCE_LIST"
	case 9:
		return "REG_FULL_RESOURCE_DESCRIPTOR"
	case 10:
		return "REG_RESOURCE_REQUIREMENTS_LIST"
	case KEY_REG_QWORD:
		return "REG_QWORD"
	default:
		return fmt.Sprintf("REG_0x%X", t)
	}
}

func formatValue(t uint32, data []byte) string {
	return formatValueCap(t, data, 64)
}

// formatValueCap formats value data as display text; binCap limits how many bytes of binary data are shown
func formatValueCap(t uint32, data []byte, binCap int) string {
	switch t {
	case KEY_REG_SZ, KEY_REG_EXPAND_SZ, 6:
		return utf16FromBytes(data)
	case KEY_REG_MULTI_SZ:
		var parts []string
		cur := ""
		for i := 0; i+1 < len(data); i += 2 {
			ch := *(*uint16)(unsafe.Pointer(&data[i]))
			if ch == 0 {
				if cur != "" {
					parts = append(parts, cur)
					cur = ""
				}
				continue
			}
			cur += string(rune(ch))
		}
		if cur != "" {
			parts = append(parts, cur)
		}
		return strings.Join(parts, " | ")
	case KEY_REG_DWORD:
		if len(data) >= 4 {
			v := *(*uint32)(unsafe.Pointer(&data[0]))
			return fmt.Sprintf("0x%08X (%d)", v, v)
		}
	case KEY_REG_QWORD:
		if len(data) >= 8 {
			v := *(*uint64)(unsafe.Pointer(&data[0]))
			return fmt.Sprintf("0x%016X (%d)", v, v)
		}
	case KEY_REG_BINARY:
		n := len(data)
		if n > binCap {
			n = binCap
		}
		hexs := make([]string, 0, n)
		for i := 0; i < n; i += 2 {
			if i+1 < n {
				hexs = append(hexs, fmt.Sprintf("%02X%02X", data[i], data[i+1]))
			} else {
				hexs = append(hexs, fmt.Sprintf("%02X", data[i]))
			}
		}
		out := strings.Join(hexs, " ")
		if len(data) > n {
			out += " …"
		}
		return out
	}
	if len(data) == 0 {
		return ""
	}
	return utf16FromBytes(data)
}

func utf16FromBytes(data []byte) string {
	if len(data) < 2 {
		return ""
	}
	u := unsafe.Slice((*uint16)(unsafe.Pointer(&data[0])), len(data)/2)
	return syscall.UTF16ToString(u)
}

// keyIsEmpty reports whether a key exists and has neither subkeys nor values, used to decide whether an empty key is removed after its last value
func keyIsEmpty(fullPath string, wow uint32) (exists bool, empty bool) {
	root, _, sub, ok := splitRoot(fullPath)
	if !ok {
		return false, false
	}
	h, rc := regOpen(root, sub, KEY_READ|wow)
	if rc != 0 {
		return false, false
	}
	defer regClose(h)
	var nSub, nVal uint32
	procRegQueryInfoKeyW.Call(
		h, 0, 0, 0,
		uintptr(unsafe.Pointer(&nSub)), 0, 0,
		uintptr(unsafe.Pointer(&nVal)), 0, 0, 0, 0,
	)
	return true, nSub == 0 && nVal == 0
}

// keyGone reports whether a key is really gone.
// Only an explicit not-found answer from the system counts as deleted; errors such as ACCESS_DENIED
// mean the key most likely still exists and merely cannot be opened. Rows must be dropped from the list with this function,
// never with the exists flag of keyIsEmpty, which treats cannot-open as already-deleted and
// makes failed deletions vanish from the list after a batch delete: the user believes the cleanup is complete, yet a new search finds the entry again.
func keyGone(fullPath string, wow uint32) bool {
	root, _, sub, ok := splitRoot(fullPath)
	if !ok || sub == "" {
		return false
	}
	h, rc := regOpen(root, sub, KEY_READ|wow)
	if rc == 0 {
		regClose(h)
		return false
	}
	// 2 = ERROR_FILE_NOT_FOUND, 3 = ERROR_PATH_NOT_FOUND: only these two mean the key is really gone
	return int32(rc) == 2 || int32(rc) == 3
}

func queryTimes(h uintptr, ft *syscall.Filetime) {
	procRegQueryInfoKeyW.Call(
		h, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(ft)),
	)
}

func ftimeStr(ft syscall.Filetime) string {
	if ft.LowDateTime == 0 && ft.HighDateTime == 0 {
		return ""
	}
	return time.Unix(0, ft.Nanoseconds()).Format("2006-01-02 15:04:05")
}

// ---------- basic registry operations ----------

func regOpen(root uintptr, sub string, sam uint32) (uintptr, uint32) {
	var h uintptr
	var p *uint16
	if sub != "" {
		p, _ = syscall.UTF16PtrFromString(sub)
	}
	r, _, _ := procRegOpenKeyExW.Call(
		root, uintptr(unsafe.Pointer(p)), 0, uintptr(sam),
		uintptr(unsafe.Pointer(&h)),
	)
	return h, uint32(r)
}

func regClose(h uintptr) {
	procRegCloseKey.Call(h)
}

func splitRoot(full string) (uintptr, string, string, bool) {
	for _, r := range rootList {
		if len(full) > len(r.Name) && strings.EqualFold(full[:len(r.Name)], r.Name) && full[len(r.Name)] == '\\' {
			return r.HKey, r.Name, full[len(r.Name)+1:], true
		}
	}
	return 0, "", "", false
}

func errText(code uint32) string {
	if code == 0 {
		return T("成功")
	}
	e := syscall.Errno(code)
	switch code {
	case ERROR_ACCESS_DENIED:
		return T("拒绝访问（权限不足）")
	case errStillExists:
		return T("删除后复查仍存在")
	}
	return e.Error()
}

// ---------- privilege takeover ----------

func curProcU() uintptr {
	p, _ := syscall.GetCurrentProcess()
	return uintptr(p)
}

func isElevated() bool {
	var tok uintptr
	r, _, _ := procOpenProcessToken.Call(
		curProcU(), 0x0008, uintptr(unsafe.Pointer(&tok)),
	)
	if r == 0 {
		return false
	}
	defer syscall.CloseHandle(syscall.Handle(tok))
	var elev struct{ TokenIsElevated uint32 }
	var retLen uint32
	r, _, _ = procGetTokenInfo.Call(tok, 20, uintptr(unsafe.Pointer(&elev)), 4, uintptr(unsafe.Pointer(&retLen)))
	if r == 0 {
		return false
	}
	return elev.TokenIsElevated != 0
}

// selfElevate restarts itself through runas and reports whether the elevation request was issued
func selfElevate() bool {
	exe, _ := os.Executable()
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	// forward the original arguments, otherwise -q= / -max= / --hive disappear after the UAC prompt
	var params *uint16
	if len(os.Args) > 1 {
		quoted := make([]string, 0, len(os.Args)-1)
		for _, a := range os.Args[1:] {
			if a == "" || strings.ContainsAny(a, " \t\"") {
				quoted = append(quoted, `"`+strings.ReplaceAll(a, `"`, `\"`)+`"`)
			} else {
				quoted = append(quoted, a)
			}
		}
		params, _ = syscall.UTF16PtrFromString(strings.Join(quoted, " "))
	}
	var pParams uintptr
	if params != nil {
		pParams = uintptr(unsafe.Pointer(params))
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), pParams, 0, 1)
	runtime.KeepAlive(params)
	// ShellExecute returns a value above 32 on success
	return int(r) > 32
}

func enablePrivilege(name string) bool {
	var tok uintptr
	r, _, _ := procOpenProcessToken.Call(
		curProcU(), 0x0020|0x0008, uintptr(unsafe.Pointer(&tok)),
	)
	if r == 0 {
		return false
	}
	defer syscall.CloseHandle(syscall.Handle(tok))

	var luid int64
	n, _ := syscall.UTF16PtrFromString(name)
	r, _, _ = procLookupPrivilegeVal.Call(0, uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(&luid)))
	if r == 0 {
		return false
	}

	type luidAttr struct {
		Luid       int64
		Attributes uint32
		_          uint32
	}
	type tokenPriv struct {
		Count uint32
		_     uint32
		Priv  [1]luidAttr
	}
	tp := tokenPriv{Count: 1, Priv: [1]luidAttr{{Luid: luid, Attributes: SE_PRIVILEGE_ENABLED}}}
	r, _, _ = procAdjustTokenPriv.Call(tok, 0, uintptr(unsafe.Pointer(&tp)), 0, 0, 0)
	if r == 0 {
		return false
	}
	return privilegeEnabled(name)
}

// privilegeEnabled reports whether the given privilege is already enabled in the current process token
func privilegeEnabled(name string) bool {
	var tok uintptr
	if r, _, _ := procOpenProcessToken.Call(curProcU(), 0x0008, uintptr(unsafe.Pointer(&tok))); r == 0 {
		return false
	}
	defer syscall.CloseHandle(syscall.Handle(tok))

	var luid int64
	n, _ := syscall.UTF16PtrFromString(name)
	if r, _, _ := procLookupPrivilegeVal.Call(0, uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(&luid))); r == 0 {
		return false
	}

	var buf [8192]byte
	var retLen uint32
	r, _, _ := procGetTokenInfo.Call(tok, 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&retLen)))
	if r == 0 {
		return false
	}
	count := *(*uint32)(unsafe.Pointer(&buf[0]))
	for i := 0; i < int(count); i++ {
		off := 8 + i*16
		if off+16 > len(buf) {
			break
		}
		l := *(*int64)(unsafe.Pointer(&buf[off]))
		a := *(*uint32)(unsafe.Pointer(&buf[off+8]))
		if l == luid {
			return a&0x00000002 != 0 // SE_PRIVILEGE_ENABLED
		}
	}
	return false
}

// ---------- privilege takeover ----------
//
// Windows rule: setting a DACL requires WRITE_DAC, and that right is granted by the existing DACL.
// Takeover therefore has two steps: first change the owner to yourself (SeTakeOwnershipPrivilege allows writing
// the owner of any key), then reopen to obtain WRITE_DAC and append an ACE instead of replacing the whole DACL,
// which grants delete rights without breaking the permission structure of other software.

type trusteeW struct {
	MultipleTrustee          uintptr
	MultipleTrusteeOperation uint32
	TrusteeForm              uint32
	TrusteeType              uint32
	Name                     uintptr
}

type explicitAccessW struct {
	AccessPermissions uint32
	AccessMode        uint32
	Inheritance       uint32
	_                 uint32
	Trustee           trusteeW
}

const (
	secInfoOwner  = 0x00000001
	secInfoDacl   = 0x00000004
	seRegistryKey = 4
	grantAccess   = 1
	trusteeIsSid  = 0
	trusteeIsUser = 1
)

var (
	ownerSDCache  uintptr
	daclSDCache   uintptr
	userSIDCache  uintptr
	adminSIDCache uintptr
)

func ownerSD() uintptr {
	if ownerSDCache != 0 {
		return ownerSDCache
	}
	p, _ := syscall.UTF16PtrFromString("O:BA")
	var sd uintptr
	var sz uint32
	if r, _, _ := procConvertSD.Call(uintptr(unsafe.Pointer(p)), 1, uintptr(unsafe.Pointer(&sd)), uintptr(unsafe.Pointer(&sz))); r == 0 {
		return 0
	}
	ownerSDCache = sd
	return sd
}

func sidOf(s string, cache *uintptr) uintptr {
	if *cache != 0 {
		return *cache
	}
	p, _ := syscall.UTF16PtrFromString(s)
	var sid uintptr
	if r, _, _ := procConvertStrToSid.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&sid))); r == 0 || sid == 0 {
		return 0
	}
	*cache = sid
	return sid
}

func userSIDPtr() uintptr {
	if s := currentUserSID(); s != "" {
		if v := sidOf(s, &userSIDCache); v != 0 {
			return v
		}
	}
	return sidOf("S-1-5-32-544", &adminSIDCache)
}

func adminSIDPtr() uintptr {
	return sidOf("S-1-5-32-544", &adminSIDCache)
}

// setOwnerSelf changes the key owner to Administrators, requires SeTakeOwnershipPrivilege
func setOwnerSelf(h uintptr) bool {
	sd := ownerSD()
	if sd == 0 {
		return false
	}
	r, _, _ := procRegSetKeySecurity.Call(h, secInfoOwner, sd)
	return r == 0
}

// appendAce appends a full-control ACE for the given SID to the existing DACL, keeping every original ACE
func appendAce(h uintptr, sid uintptr) bool {
	if sid == 0 {
		return false
	}
	var owner, group, dacl, sacl, sd uintptr
	r, _, _ := procGetSecurityInfo.Call(
		h, seRegistryKey, secInfoDacl,
		uintptr(unsafe.Pointer(&owner)), uintptr(unsafe.Pointer(&group)),
		uintptr(unsafe.Pointer(&dacl)), uintptr(unsafe.Pointer(&sacl)),
		uintptr(unsafe.Pointer(&sd)),
	)
	if r != 0 {
		return false
	}
	defer procLocalFree.Call(sd)

	ea := explicitAccessW{
		AccessPermissions: KEY_ALL_ACCESS,
		AccessMode:        grantAccess,
		Inheritance:       0,
		Trustee: trusteeW{
			TrusteeForm: trusteeIsSid,
			TrusteeType: trusteeIsUser,
			Name:        sid,
		},
	}
	var newAcl uintptr
	if r2, _, _ := procSetEntriesInAclW.Call(1, uintptr(unsafe.Pointer(&ea)), dacl, uintptr(unsafe.Pointer(&newAcl))); r2 != 0 || newAcl == 0 {
		return false
	}
	defer procLocalFree.Call(newAcl)

	r3, _, _ := procSetSecurityInfo.Call(h, seRegistryKey, secInfoDacl, 0, 0, newAcl, 0)
	return r3 == 0
}

// replaceDacl replaces the whole DACL with one that grants SY, BA and Everyone full control,
// used for keys about to be deleted: it clears DENY rules aimed at the tool without touching other keys
func replaceDacl(h uintptr) bool {
	if daclSDCache == 0 {
		p, _ := syscall.UTF16PtrFromString("D:PAI(A;CI;KA;;;SY)(A;CI;KA;;;BA)(A;CI;KA;;;WD)")
		var sd uintptr
		var sz uint32
		if r, _, _ := procConvertSD.Call(uintptr(unsafe.Pointer(p)), 1, uintptr(unsafe.Pointer(&sd)), uintptr(unsafe.Pointer(&sz))); r == 0 {
			return false
		}
		daclSDCache = sd
	}
	r, _, _ := procRegSetKeySecurity.Call(h, secInfoDacl, daclSDCache)
	return r == 0
}

// takeKey takes over one key, trying three paths from most to least likely to succeed:
//  1. direct WRITE_DAC, fastest when the caller is the owner or the DACL already allows changing permissions
//  2. change the owner (SeTakeOwnershipPrivilege) and then write the DACL, needed when the object belongs to someone else
//  3. append an ACE only (parent key case), preserving the existing permission structure
func takeKey(root uintptr, sub string, wow uint32, replace bool) bool {
	enablePrivilege("SeTakeOwnershipPrivilege")
	enablePrivilege("SeRestorePrivilege")
	enablePrivilege("SeBackupPrivilege")

	apply := func(h uintptr) bool {
		if replace {
			return replaceDacl(h)
		}
		ok1 := appendAce(h, userSIDPtr())
		ok2 := appendAce(h, adminSIDPtr())
		return ok1 || ok2
	}

	// path 1: obtain WRITE_DAC directly
	if h, rc := regOpen(root, sub, READ_CONTROL|WRITE_DAC|wow); rc == 0 {
		ok := apply(h)
		regClose(h)
		if ok {
			return true
		}
	}

	// path 2: take ownership first, then reopen and write the DACL
	owned := false
	if h, rc := regOpen(root, sub, WRITE_OWNER|wow); rc == 0 {
		owned = setOwnerSelf(h)
		regClose(h)
	} else if h2, rc2 := regOpen(root, sub, WRITE_OWNER|READ_CONTROL|wow); rc2 == 0 {
		owned = setOwnerSelf(h2)
		regClose(h2)
	}
	if !owned {
		return false
	}
	h3, rc3 := regOpen(root, sub, READ_CONTROL|WRITE_DAC|wow)
	if rc3 != 0 {
		return false
	}
	ok := apply(h3)
	regClose(h3)
	return ok
}

// enumerateSubkeyNames lists the first-level subkey names of an open key
func enumerateSubkeyNames(h uintptr) []string {
	var names []string
	buf := make([]uint16, 512)
	var idx uint32
	for {
		n := uint32(len(buf))
		r, _, _ := procRegEnumKeyExW.Call(h, uintptr(idx), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0, 0, 0, 0)
		if r != 0 {
			break
		}
		names = append(names, syscall.UTF16ToString(buf[:n]))
		idx++
		if len(names) > 50000 {
			break
		}
	}
	return names
}

// grantRecursive takes over a whole subtree top-down, including the target key, since every level needs its rights before deletion
func grantRecursive(fullPath string, wow uint32) bool {
	return grantRecursiveDepth(fullPath, wow, 0)
}

func grantRecursiveDepth(fullPath string, wow uint32, depth int) bool {
	if depth > 24 {
		return true
	}
	root, _, sub, ok := splitRoot(fullPath)
	if !ok {
		return false
	}
	any := takeKey(root, sub, wow, true)
	h, rc := regOpen(root, sub, KEY_ENUMERATE_SUB_KEYS|wow)
	if rc != 0 {
		return any
	}
	names := enumerateSubkeyNames(h)
	regClose(h)
	for _, n := range names {
		if !grantRecursiveDepth(fullPath+"\\"+n, wow, depth+1) {
			any = false
		}
	}
	return any
}

func parentPathOf(fullPath string) string {
	i := strings.LastIndex(fullPath, "\\")
	if i < 0 {
		return ""
	}
	return fullPath[:i]
}

// grantParentDelete adds delete and create rights to the parent key; deleting a subkey requires DELETE on the parent
func grantParentDelete(fullPath string, wow uint32) {
	parent := parentPathOf(fullPath)
	if parent == "" {
		return
	}
	root, _, sub, ok := splitRoot(parent)
	if !ok || sub == "" {
		return // root keys are left alone
	}
	if h, rc := regOpen(root, sub, KEY_ALL_ACCESS|wow); rc == 0 {
		regClose(h)
		return
	}
	takeKey(root, sub, wow, false)
}

// ---------- backup ----------

func backupDir(base string) (string, error) {
	ts := time.Now().Format("20060102_150405")
	dir := filepath.Join(base, "Backup_"+ts)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return dir, nil
}

// exportKey exports one key with reg.exe.
// wow is the view the result came from: paths shown in the 32-bit view do not contain WOW6432Node,
// so /reg:32 must be passed, otherwise reg.exe exports the same-named key from the 64-bit view (wrong content or not found).
func exportKey(fullPath, outFile string, wow uint32) error {
	args := []string{"export", fullPath, outFile, "/y"}
	use32 := wow&KEY_WOW64_32KEY != 0 && !strings.Contains(strings.ToLower(fullPath), "wow6432node")
	if use32 {
		args = append(args, "/reg:32")
	}
	cmd := exec.Command("reg.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v %s", err, strings.TrimSpace(string(out)))
	}
	if use32 {
		// reg.exe writes the plain path even with /reg:32; without this rewrite, importing the backup
		// would restore the data into the 64-bit view instead of the 32-bit one it came from
		if err := fixWOW32RegFile(outFile); err != nil {
			return err
		}
	}
	return nil
}

// wow32FixLine rewrites one .reg key line to the real 32-bit location.
// WOW64 redirects only SOFTWARE and SOFTWARE\Classes, so other hives are returned unchanged.
func wow32FixLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 3 || trimmed[0] != '[' || trimmed[len(trimmed)-1] != ']' {
		return line
	}
	inner := trimmed[1 : len(trimmed)-1]
	low := strings.ToLower(inner)
	if strings.Contains(low, `\wow6432node`) {
		return line
	}
	rules := []struct{ pre, ins string }{
		{`hkey_local_machine\software\classes\`, `HKEY_LOCAL_MACHINE\SOFTWARE\Classes\WOW6432Node\`},
		{`hkey_current_user\software\classes\`, `HKEY_CURRENT_USER\Software\Classes\WOW6432Node\`},
		{`hkey_local_machine\software\`, `HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\`},
		{`hkey_current_user\software\`, `HKEY_CURRENT_USER\Software\WOW6432Node\`},
	}
	for _, r := range rules {
		if strings.HasPrefix(low, r.pre) {
			rest := inner[len(r.pre):]
			if rest == "" {
				return line
			}
			return "[" + r.ins + rest + "]"
		}
	}
	return line
}

// fixWOW32RegFile rewrites every key line of a .reg file exported from the 32-bit view.
// The file is written through a temporary file, so a failure never leaves a half-written backup behind.
func fixWOW32RegFile(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := regFileBody(b)
	out := make([]string, 0, len(lines)+2)
	out = append(out, "Windows Registry Editor Version 5.00", "")
	for _, ln := range lines {
		out = append(out, wow32FixLine(ln))
	}
	tmp := path + ".tmp"
	if err := writeUTF16LEFile(tmp, out); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// BackupTargets exports a .reg file for every delete target
// BackupTargetsEx exports every target to a .reg backup and reports progress after each one.
// tick returning false means the user asked to stop: files already exported are kept, the rest are skipped.
func BackupTargetsEx(targets []Result, base string, tick func(done, total int) bool) (string, []string, error, bool) {
	dir, err := backupDir(base)
	if err != nil {
		return "", nil, fmt.Errorf("%s", Tf("无法创建备份目录：%v", err)), false
	}
	seen := map[string]bool{}
	var uniq []Result
	for _, t := range targets {
		key := strings.ToLower(t.Path) + fmt.Sprintf("|%x", t.Wow)
		if seen[key] {
			continue
		}
		seen[key] = true
		uniq = append(uniq, t)
	}
	var files []string
	for i, t := range uniq {
		f := filepath.Join(dir, fmt.Sprintf("%03d.reg", i+1))
		if err := exportKey(t.Path, f, t.Wow); err != nil {
			return dir, files, fmt.Errorf("%s", Tf("导出 %s 失败：%v", t.Path, err)), false
		}
		files = append(files, f)
		if tick != nil && !tick(i+1, len(uniq)) {
			return dir, files, nil, true
		}
	}
	return dir, files, nil, false
}

func BackupTargets(targets []Result, base string) (string, []string, error) {
	d, f, err, _ := BackupTargetsEx(targets, base, nil)
	return d, f, err
}

// ---------- delete ----------

func deleteValueForce(ownerPath, valueName string, wow uint32, allowTake bool) (uint32, bool) {
	root, _, sub, ok := splitRoot(ownerPath)
	if !ok {
		return 1, false
	}
	sam := uint32(KEY_SET_VALUE) | wow
	h, rc := regOpen(root, sub, sam)
	if rc == 0 {
		vn, _ := syscall.UTF16PtrFromString(valueName)
		r, _, _ := procRegDeleteValueW.Call(h, uintptr(unsafe.Pointer(vn)))
		regClose(h)
		if r == 0 {
			if valueExists(root, sub, valueName, wow) {
				return errStillExists, false
			}
			return 0, false
		}
		rc = uint32(r)
	}
	if rc != ERROR_ACCESS_DENIED || !allowTake {
		return rc, false
	}
	if !takeKey(root, sub, wow, true) {
		return rc, false
	}
	h2, rc2 := regOpen(root, sub, KEY_ALL_ACCESS|wow)
	if rc2 != 0 {
		h2, rc2 = regOpen(root, sub, sam)
	}
	if rc2 != 0 {
		return rc2, true
	}
	vn, _ := syscall.UTF16PtrFromString(valueName)
	r, _, _ := procRegDeleteValueW.Call(h2, uintptr(unsafe.Pointer(vn)))
	regClose(h2)
	if r == 0 {
		if valueExists(root, sub, valueName, wow) {
			return errStillExists, true
		}
		return 0, true
	}
	return uint32(r), true
}

// errStillExists means the delete API reported success but the key or value is still there (view redirection or a security product restoring it)
const errStillExists = 0x2BAD0001

func keyExists(root uintptr, sub string, wow uint32) bool {
	if sub == "" {
		return true
	}
	h, rc := regOpen(root, sub, KEY_READ|wow)
	if rc != 0 {
		return false
	}
	regClose(h)
	return true
}

func valueExists(root uintptr, sub, name string, wow uint32) bool {
	h, rc := regOpen(root, sub, KEY_READ|wow)
	if rc != 0 {
		return false
	}
	defer regClose(h)
	p, _ := syscall.UTF16PtrFromString(name)
	var typ, sz uint32
	buf := make([]uint16, 512)
	sz = uint32(len(buf))
	r, _, _ := procRegQueryValueExW.Call(h, uintptr(unsafe.Pointer(p)), 0,
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&sz)))
	switch int32(r) {
	case 0:
		return true
	case 2, 1168: // ERROR_FILE_NOT_FOUND / ERROR_NOT_FOUND
		return false
	}
	return true
}

// deleteKeyForce deletes a key recursively, including all subkeys
func deleteKeyForce(fullPath string, wow uint32, allowTake bool) (uint32, bool) {
	root, _, sub, ok := splitRoot(fullPath)
	if !ok {
		return 1, false
	}
	// fast path: RegDeleteTree has no view parameter, so the key must first be opened with a WOW-aware handle
	// and the subtree deleted through that handle; otherwise 32-bit entries delete the same-named key in the 64-bit view
	// and report success while the registry still holds it.
	if h, rc := regOpen(root, sub, KEY_ALL_ACCESS|wow); rc == 0 {
		procRegDeleteTreeW.Call(h, 0)
		regClose(h)
		if !keyExists(root, sub, wow) {
			return 0, false
		}
	}

	if !allowTake {
		usedTake := false
		e := deleteTreeSlow(root, sub, wow, false, 0, &usedTake)
		if e != 0 {
			return e, false
		}
		if keyExists(root, sub, wow) {
			return errStillExists, false
		}
		return 0, false
	}

	// takeover path: grant DELETE on the parent, take over the subtree level by level, then retry
	grantParentDelete(fullPath, wow)
	grantRecursive(fullPath, wow)

	if h, rc := regOpen(root, sub, KEY_ALL_ACCESS|wow); rc == 0 {
		procRegDeleteTreeW.Call(h, 0)
		regClose(h)
	}
	if !keyExists(root, sub, wow) {
		return 0, true
	}

	usedTake := true
	if e := deleteTreeSlow(root, sub, wow, true, 0, &usedTake); e != 0 {
		return e, true
	}
	if keyExists(root, sub, wow) {
		return errStillExists, true
	}
	return 0, true
}

func deleteTreeSlow(root uintptr, sub string, wow uint32, allowTake bool, depth int, usedTake *bool) uint32 {
	if depth > 64 {
		return 1
	}
	h, rc := regOpen(root, sub, KEY_READ|wow)
	if rc != 0 && rc != ERROR_ACCESS_DENIED {
		return rc
	}
	if rc == 0 {
		var idx uint32
		nameBuf := make([]uint16, 512)
		for {
			nameLen := uint32(len(nameBuf))
			r, _, _ := procRegEnumKeyExW.Call(h, uintptr(idx), uintptr(unsafe.Pointer(&nameBuf[0])), uintptr(unsafe.Pointer(&nameLen)), 0, 0, 0, 0)
			if r != 0 {
				break
			}
			idx++
			name := syscall.UTF16ToString(nameBuf[:nameLen])
			if err := deleteTreeSlow(root, sub+"\\"+name, wow, allowTake, depth+1, usedTake); err != 0 {
				regClose(h)
				return err
			}
		}
		regClose(h)
	}

	// delete this key: prefer the parent handle plus the key name
	parentSub, name := splitLast(sub)
	err := deleteEmptyKey(root, parentSub, name, wow)
	if err == 0 {
		return 0
	}
	if !allowTake {
		return err
	}
	*usedTake = true
	// retry after taking over the key and its parent
	takeKey(root, sub, wow, true)
	if parentSub != "" {
		takeKey(root, parentSub, wow, false)
	}
	err = deleteEmptyKey(root, parentSub, name, wow)
	if err == 0 {
		return 0
	}
	// delete directly through the parent handle
	ph, prc := regOpen(root, parentSub, KEY_ALL_ACCESS|wow)
	if prc == 0 {
		np, _ := syscall.UTF16PtrFromString(name)
		r, _, _ := procRegDeleteKeyW.Call(ph, uintptr(unsafe.Pointer(np)))
		regClose(ph)
		if r == 0 {
			return 0
		}
		return uint32(r)
	}
	return err
}

func deleteEmptyKey(root uintptr, parentSub, name string, wow uint32) uint32 {
	if name == "" {
		return 1
	}
	h, rc := regOpen(root, parentSub, KEY_ALL_ACCESS|wow)
	if rc != 0 {
		return rc
	}
	np, _ := syscall.UTF16PtrFromString(name)
	r, _, _ := procRegDeleteKeyW.Call(h, uintptr(unsafe.Pointer(np)))
	regClose(h)
	return uint32(r)
}

func splitLast(sub string) (string, string) {
	i := strings.LastIndex(sub, "\\")
	if i < 0 {
		return "", sub
	}
	return sub[:i], sub[i+1:]
}

// securityGuardRunning returns the name of a running registry-protection security product, or an empty string.
// Such products block registry writes and deletes at the driver level regardless of tool privileges or ACLs,
// so a failed delete can point at the real cause instead of looking like a program bug.
// No tasklist subprocess is spawned (it would flash a console window); a Toolhelp snapshot is read instead.

// processEntry32W mirrors the Win32 PROCESSENTRY32W
type processEntry32W struct {
	Size            uint32
	CntUsage        uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	CntThreads      uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

var (
	procCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW          = kernel32.NewProc("Process32FirstW")
	procProcess32NextW           = kernel32.NewProc("Process32NextW")
)

// processNames returns the image names of all current processes in lower case.
// It reads a Toolhelp snapshot inside this process instead of spawning tasklist,
// which would flash a console window and is much slower.
func processNames() []string {
	const th32csSnapProcess = 0x00000002
	snap, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if int32(snap) == -1 {
		return nil
	}
	defer syscall.CloseHandle(syscall.Handle(snap))
	var e processEntry32W
	e.Size = uint32(unsafe.Sizeof(e))
	var names []string
	r, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&e)))
	for r != 0 {
		if n := syscall.UTF16ToString(e.ExeFile[:]); n != "" {
			names = append(names, strings.ToLower(n))
		}
		r, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&e)))
	}
	return names
}

// guardRules lists registry-protection products: the process name to look for and the label shown to the user.
// The list is deliberately short and easy to extend: any product whose self-protection blocks registry writes
// at driver level can be added here, the hint is generic and not tied to one vendor.
var guardRules = []struct{ key, label string }{
	{"zhudongfangyu.exe", "360 主动防御（ZhuDongFangYu）"},
	{"360tray.exe", "360 安全卫士（360tray）"},
	{"360sd.exe", "360 杀毒（360sd）"},
	{"360safe.exe", "360 安全卫士（360Safe）"},
}

// guardKeys picks the products present in a process name list and returns their exe names, in rule order.
// Returning the raw exe names (not the labels) lets the cache stay language-independent: the labels are
// translated on every call, so switching the UI language also switches this hint.
func guardKeys(names []string) []string {
	var keys []string
	for _, r := range guardRules {
		for _, n := range names {
			if n == r.key {
				keys = append(keys, r.key)
				break
			}
		}
	}
	return keys
}

// guardLabels renders exe names as localised product labels joined by a comma
func guardLabels(keys []string) string {
	var out []string
	for _, k := range keys {
		for _, r := range guardRules {
			if r.key == k {
				out = append(out, T(r.label))
				break
			}
		}
	}
	return strings.Join(out, T("、"))
}

// guardIn picks registry-protection products out of a process name list; a pure function, so it is easy to test.
func guardIn(names []string) string {
	return guardLabels(guardKeys(names))
}

var (
	guardCheckOnce sync.Once
	guardCached    []string
)

// guardRunning is the cached version of guardIn and enumerates processes only on the first call;
// the labels are translated per call, so a language switch is reflected in the hint
func guardRunning() string {
	guardCheckOnce.Do(func() { guardCached = guardKeys(processNames()) })
	return guardLabels(guardCached)
}

// hkcrAliases expands a path under HKEY_CLASSES_ROOT into its real storage locations.
// HKCR is only a merged view of HKLM\SOFTWARE\Classes and HKCU\Software\Classes, and deleting through HKCR
// usually affects just one of them, so regedit still shows the entry.
func hkcrAliases(t Result) []string {
	const pre = `HKEY_CLASSES_ROOT\`
	up := strings.ToUpper(t.Path)
	if !strings.HasPrefix(up, strings.ToUpper(pre)) {
		return nil
	}
	sub := t.Path[len(pre):]
	if sub == "" {
		return nil
	}
	return []string{
		`HKEY_LOCAL_MACHINE\SOFTWARE\Classes\` + sub,
		`HKEY_LOCAL_MACHINE\SOFTWARE\Classes\Wow6432Node\` + sub,
		`HKEY_CURRENT_USER\Software\Classes\` + sub,
	}
}

// hkcrStores lists the three physical locations the HKCR merged view is built from, in display order.
// HKLM covers the 64-bit Classes subtree, HKLM (32) its Wow6432Node, HKCU the per-user Classes subtree.
var hkcrStores = []struct{ label, prefix string }{
	{"HKLM", `HKEY_LOCAL_MACHINE\SOFTWARE\Classes\`},
	{"HKLM (32)", `HKEY_LOCAL_MACHINE\SOFTWARE\Classes\Wow6432Node\`},
	{"HKCU", `HKEY_CURRENT_USER\Software\Classes\`},
}

// hkcrStoreLabels reports where a HKEY_CLASSES_ROOT entry physically lives: HKLM\SOFTWARE\Classes,
// its Wow6432Node, HKCU\Software\Classes, or several of them at once. Used by the CSV export so a name
// seen under the merged HKCR view can be traced back to the machine or the user store before deleting.
// For a value entry it checks that this exact value exists there, not merely the parent key; cache (may be nil)
// memoises the value list of a key, so a key holding dozens of matching values is only enumerated once.
func hkcrStoreLabels(t Result, cache map[string][]string) []string {
	const pre = `HKEY_CLASSES_ROOT\`
	up := strings.ToUpper(t.Path)
	if !strings.HasPrefix(up, pre) {
		return nil
	}
	sub := t.Path[len(pre):]
	if sub == "" {
		return nil
	}
	var labels []string
	for _, s := range hkcrStores {
		full := s.prefix + sub
		ok := pathExistsFull(full)
		if t.Kind == "值" {
			ok = false
			names, hit := cache[full]
			if !hit {
				names = listValueNames(full)
				if cache != nil {
					cache[full] = names
				}
			}
			for _, n := range names {
				if strings.EqualFold(n, t.Name) {
					ok = true
					break
				}
			}
		}
		if ok {
			labels = append(labels, s.label)
		}
	}
	return labels
}

// listValueNames enumerates the value names of a full key path in the 64-bit view, nil when the key cannot be opened
func listValueNames(full string) []string {
	hk, _, sub, ok := splitRoot(full)
	if !ok {
		return nil
	}
	h, rc := regOpen(hk, sub, KEY_READ|KEY_WOW64_64KEY)
	if rc != 0 {
		return nil
	}
	defer regClose(h)
	var names []string
	buf := make([]uint16, 512)
	for i := uint32(0); i < 100000; i++ {
		n := uint32(len(buf))
		r, _, _ := procRegEnumValueW.Call(h, uintptr(i), uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(&n)), 0, 0, 0, 0)
		if r != 0 {
			break
		}
		names = append(names, syscall.UTF16ToString(buf[:n]))
	}
	return names
}

// hiveLogSiblings lists the .LOG1/.LOG2 files sitting next to an offline hive. Their presence means the
// hive was not unmounted cleanly: the original system replays them when it loads the hive again,
// so edits made here may be rolled back or leave the hive inconsistent.
func hiveLogSiblings(file string) []string {
	var found []string
	for _, ext := range []string{".LOG1", ".LOG2"} {
		if st, err := os.Stat(file + ext); err == nil && !st.IsDir() {
			found = append(found, filepath.Base(file+ext))
		}
	}
	return found
}

// cleanHKCRAliases removes HKCR entries at every real location and returns the paths still present
func cleanHKCRAliases(t Result, aliases []string, allowTake bool) []string {
	var left []string
	for _, ap := range aliases {
		if t.Kind == "键" {
			if !pathExistsFull(ap) {
				continue
			}
			deleteKeyForce(ap, KEY_WOW64_64KEY, allowTake)
			if pathExistsFull(ap) {
				left = append(left, ap)
			}
		} else {
			root, _, sub, ok := splitRoot(ap)
			if !ok || !valueExists(root, sub, t.Name, KEY_WOW64_64KEY) {
				continue
			}
			deleteValueForce(ap, t.Name, KEY_WOW64_64KEY, allowTake)
			if valueExists(root, sub, t.Name, KEY_WOW64_64KEY) {
				left = append(left, ap+`\`+t.Name)
			}
		}
	}
	return left
}

// describeResult describes a delete target in plain words, so deleting the default value of a key
// is not mistaken for deleting the whole key
func describeResult(t Result) string {
	if t.Kind == "值" {
		nm := t.Name
		if nm == "" {
			nm = T("(默认)")
		}
		return Tf("值「%s」于键 %s", nm, t.Path)
	}
	return Tf("键 %s", t.Path)
}

func DeleteResultsWithLog(targets []Result, allowTake bool, cascadeEmpty bool) (int, int, []bool, []string) {
	return DeleteResultsWithProgress(targets, allowTake, cascadeEmpty, nil)
}

// DeleteResultsWithProgress behaves like DeleteResultsWithLog but calls back after every entry
// onTick(done, total, current). Returning false means the user pressed stop: remaining entries are skipped,
// already deleted ones still count as success, so a stop never produces a half-written tally (each entry is deleted atomically).
func DeleteResultsWithProgress(targets []Result, allowTake bool, cascadeEmpty bool, onTick func(done, total int, r Result) bool) (int, int, []bool, []string) {
	ok, fail := 0, 0
	flags := make([]bool, len(targets))
	var msgs []string
	guard := ""
	guardOnce := false
	for i, t := range targets {
		var code uint32
		var took bool
		if t.Kind == "值" {
			code, took = deleteValueForce(t.Path, t.Name, t.Wow, allowTake)
		} else {
			code, took = deleteKeyForce(t.Path, t.Wow, allowTake)
		}
		if code == 0 {
			ok++
			flags[i] = true
			note := ""
			if t.Kind == "值" && cascadeEmpty {
				if ex, emp := keyIsEmpty(t.Path, t.Wow); ex && emp {
					if kc, _ := deleteKeyForce(t.Path, t.Wow, allowTake); kc == 0 {
						note = T("（该值所属的键已无其它值/子键，已连同空键一并删除）")
					}
				} else if ex {
					note = T("（该值所属的键里还有其它值或子键，因此只删了这个值）")
				}
			}
			if aliases := hkcrAliases(t); len(aliases) > 0 {
				if left := cleanHKCRAliases(t, aliases, allowTake); len(left) > 0 {
					note += Tf("（同一条目在其它位置仍有残留：%s）", strings.Join(left, T("；")))
				} else {
					note += T("（已一并清理 HKLM / HKCU 下的同名项）")
				}
			}
			msgs = append(msgs, Tf("[OK]%s %s%s", takeTag(took), describeResult(t), note))
		} else {
			fail++
			hint := ""
			if code == ERROR_ACCESS_DENIED {
				if !guardOnce {
					guard = guardRunning()
					guardOnce = true
				}
				if !isElevated() {
					hint = T("（当前未以管理员身份运行，请右键「以管理员身份运行」后重试）")
				} else if guard != "" {
					hint = Tf("（已提权并尝试接管权限；检测到 %s 正在运行，其自我保护会在驱动层拦截注册表写入/删除——请退出该安全软件或在其中关闭自我保护后重试）", guard)
				} else if !took {
					hint = T("（已提权但接管未成功：该键可能被安全软件驱动级保护，关闭「自我保护」后重试）")
				} else {
					hint = T("（已接管权限仍被拒绝，可能被安全软件实时拦截或驱动保护）")
				}
			} else if code == errStillExists {
				hint = T("（删除接口返回成功，但复查该路径仍然存在：多为该条目属于 32 位视图或 HKCR 合并视图的其它存储位置，或多份同名项未清干净；可先勾选「强制接管」再试）")
			}
			msgs = append(msgs, Tf("[FAIL] %s%s %s", errText(code), hint, describeResult(t)))
		}
		if onTick != nil && !onTick(i+1, len(targets), t) {
			if rest := len(targets) - (i + 1); rest > 0 {
				msgs = append(msgs, "[CANCELLED] "+Tf("用户停止删除，剩余 %d 条未处理", rest))
			}
			break
		}
	}
	return ok, fail, flags, msgs
}

// countKey counts subkeys and values under a key, to show the impact before deleting a whole key
func countKey(fullPath string, wow uint32) (subs int, vals int) {
	root, _, sub, ok := splitRoot(fullPath)
	if !ok {
		return -1, -1
	}
	h, rc := regOpen(root, sub, KEY_READ|wow)
	if rc != 0 {
		return -1, -1
	}
	defer regClose(h)
	var nSub, nVal uint32
	procRegQueryInfoKeyW.Call(h, 0, 0, 0,
		uintptr(unsafe.Pointer(&nSub)), 0, 0,
		uintptr(unsafe.Pointer(&nVal)), 0, 0, 0, 0)
	return int(nSub), int(nVal)
}

// writeOfflineDeleteScript writes a .reg delete script for entries that failed:
// when a security driver blocks the delete, importing it in safe mode or WinPE completes the removal.
func writeOfflineDeleteScript(dir string, failed []Result) string {
	var keys []string
	var vals []string
	seen := map[string]bool{}
	for _, r := range failed {
		if r.Kind == "值" {
			vals = append(vals, describeResult(r))
			continue
		}
		if !seen[r.Path] {
			seen[r.Path] = true
			keys = append(keys, r.Path)
		}
	}
	if len(keys) == 0 && len(vals) == 0 {
		return ""
	}
	p := filepath.Join(dir, "OfflineDelete_"+time.Now().Format("20060102_150405")+".reg")
	var b strings.Builder
	b.WriteString("Windows Registry Editor Version 5.00\r\n\r\n")
	for _, v := range vals {
		b.WriteString(T("; 值需在线删除：") + v + "\r\n")
	}
	b.WriteString("\r\n")
	for _, k := range keys {
		b.WriteString("[-" + k + "]\r\n")
	}
	// reg.exe and regedit accept only UTF-16LE with a BOM, or ANSI; UTF-8 is rejected as not a registry file
	u16, err := syscall.UTF16FromString("\ufeff" + b.String())
	if err != nil || len(u16) == 0 {
		return ""
	}
	buf := make([]byte, (len(u16)-1)*2)
	for i := 0; i < len(u16)-1; i++ {
		buf[i*2] = byte(u16[i])
		buf[i*2+1] = byte(u16[i] >> 8)
	}
	if err := os.WriteFile(p, buf, 0o644); err != nil {
		return ""
	}
	return p
}

func takeTag(took bool) string {
	if took {
		return T("·已接管权限")
	}
	return ""
}

// ---------- offline hive (WinPE / offline system disk) ----------

// HiveSubKey is the temporary subkey name used to mount an offline hive under HKLM
const HiveSubKey = "RegFinderOffline"

// runRegCmd runs the system reg.exe to load or unload a hive
// (reg.exe enables SeBackup and SeRestore itself, which is more reliable than calling RegLoadKey in-process)
func runRegCmd(args ...string) (int, string) {
	cmd := exec.Command("reg.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	return code, strings.TrimSpace(string(out))
}

// LoadHive mounts an offline hive file at HKLM\RegFinderOffline and returns the opened root handle
func LoadHive(file string) (uintptr, error) {
	enablePrivilege("SeRestorePrivilege")
	enablePrivilege("SeBackupPrivilege")
	enablePrivilege("SeTakeOwnershipPrivilege")

	target := `HKLM\` + HiveSubKey
	// clean up a mount left over from an earlier run
	runRegCmd("unload", target)

	code, out := runRegCmd("load", target, file)
	if code != 0 {
		_ = out
		return 0, fmt.Errorf("%s", T("挂载失败\n\n请确认：① 程序以管理员身份运行；② 该文件是有效的注册表配置单元（.reg 不是 hive）；③ 文件未被占用；④ WinPE 下 .LOG 文件需与 hive 同目录"))
	}
	h, rc := regOpen(HKEY_LOCAL_MACHINE, HiveSubKey, KEY_READ)
	if rc != 0 {
		runRegCmd("unload", target)
		return 0, fmt.Errorf("%s", Tf("挂载后打开失败，错误码 %d", rc))
	}
	return h, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		return s[:i]
	}
	if s == "" {
		return T("未知原因")
	}
	return s
}

// UnloadHive unloads the offline hive
func UnloadHive() error {
	code, _ := runRegCmd("unload", `HKLM\`+HiveSubKey)
	if code != 0 {
		return fmt.Errorf("%s", T("卸载失败，hive 可能仍被占用（请关闭注册表编辑器后重试）"))
	}
	return nil
}

func hiveErrHint(code uint32) string {
	switch code {
	case 5:
		return T("拒绝访问，请以管理员身份运行")
	case 32:
		return T("文件正被其他进程占用（请关闭注册表编辑器/系统进程）")
	case 1018:
		return T("不是有效的注册表配置单元文件，或文件已损坏")
	case 2:
		return T("文件不存在")
	}
	return T("可能不是有效的 hive 文件，或缺少 .LOG 日志文件")
}

// diagnostics: read-only, no permission changes ----------

// runDiag prints access and permission diagnostics for a registry key to find the real cause of a failed delete
func runDiag(path string) {
	logPath := filepath.Join(exeDirOf(), "diag.log")
	os.Remove(logPath)
	logf := func(format string, a ...any) {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return
		}
		fmt.Fprintf(f, time.Now().Format("15:04:05 ")+format+"\r\n", a...)
		f.Close()
	}

	root, sub, wow, ok := splitFullPath(path)
	if !ok {
		logf("路径无法解析：%s", path)
		return
	}
	logf("path=%s", path)
	logf("elevated=%v  userSID=%s", isElevated(), currentUserSID())

	enablePrivilege("SeTakeOwnershipPrivilege")
	enablePrivilege("SeBackupPrivilege")
	enablePrivilege("SeRestorePrivilege")

	type probe struct {
		name string
		mask uint32
	}
	probes := []probe{
		{"KEY_ALL_ACCESS", KEY_ALL_ACCESS},
		{"KEY_READ", KEY_READ},
		{"READ_CONTROL", READ_CONTROL},
		{"WRITE_DAC", WRITE_DAC},
		{"DELETE", 0x00010000},
		{"WRITE_OWNER", WRITE_OWNER},
	}
	for _, p := range probes {
		h, rc := regOpen(root, sub, p.mask|wow)
		if rc == 0 {
			logf("open %-16s rc=0 OK", p.name)
			regClose(h)
		} else {
			logf("open %-16s rc=%d", p.name, rc)
		}
	}

	// read the owner SID
	h, rc := regOpen(root, sub, READ_CONTROL|wow)
	if rc != 0 {
		logf("无法读取安全描述符：rc=%d", rc)
		return
	}
	defer regClose(h)
	var sidOwner, sd uintptr
	r, _, _ := procGetSecurityInfo.Call(h, seRegistryKey, secInfoOwner,
		uintptr(unsafe.Pointer(&sidOwner)), 0, 0, 0, uintptr(unsafe.Pointer(&sd)))
	if r != 0 {
		logf("GetSecurityInfo rc=%d", r)
		return
	}
	if sd != 0 {
		defer procLocalFree.Call(sd)
	}
	if sidOwner == 0 {
		logf("owner=(null)")
		return
	}
	var strSid *uint16
	r2, _, _ := procConvertSidToStr.Call(sidOwner, uintptr(unsafe.Pointer(&strSid)))
	if r2 == 0 || strSid == nil {
		logf("owner SID 无法转换")
		return
	}
	logf("owner=%s", utf16PtrToString(strSid))
	procLocalFree.Call(uintptr(unsafe.Pointer(strSid)))
}

// splitFullPath splits HKLM\SOFTWARE\xxx into a root key handle and a subpath
func splitFullPath(full string) (uintptr, string, uint32, bool) {
	up := strings.ToUpper(full)
	tbl := []struct {
		p  string
		hk uintptr
	}{
		{"HKEY_LOCAL_MACHINE", HKEY_LOCAL_MACHINE},
		{"HKLM", HKEY_LOCAL_MACHINE},
		{"HKEY_CURRENT_USER", HKEY_CURRENT_USER},
		{"HKCU", HKEY_CURRENT_USER},
		{"HKEY_CLASSES_ROOT", HKEY_CLASSES_ROOT},
		{"HKCR", HKEY_CLASSES_ROOT},
		{"HKEY_USERS", HKEY_USERS},
		{"HKU", HKEY_USERS},
	}
	for _, t := range tbl {
		if strings.HasPrefix(up, t.p) && len(up) > len(t.p) && (up[len(t.p)] == '\\' || up[len(t.p)] == '/') {
			return t.hk, full[len(t.p)+1:], KEY_WOW64_64KEY, true
		}
	}
	return 0, "", 0, false
}

// ---------- self test (debug only, never reached on normal startup) ----------

// runAclSelfTest simulates an access-denied key and verifies the takeover chain
func runAclSelfTest() {
	logPath := filepath.Join(exeDirOf(), "selftest.log")
	logf := func(format string, a ...any) {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return
		}
		fmt.Fprintf(f, time.Now().Format("15:04:05 ")+format+"\r\n", a...)
		f.Close()
	}

	const full = "Software\\RegFinderAclTest"
	const locked = "Software\\RegFinderAclTest\\Locked"
	logf("elevated=%v", isElevated())

	h, rc := testCreateKeyPub(locked)
	if rc != 0 {
		logf("create rc=%d", rc)
		return
	}
	regClose(h)

	// set a DACL that denies the current user and leaves the rest empty, simulating a key protected by a security product
	sddl := "D:PAI(A;;KA;;;SY)"
	p, _ := syscall.UTF16PtrFromString(sddl)
	var sd uintptr
	var sz uint32
	if r, _, _ := procConvertSD.Call(uintptr(unsafe.Pointer(p)), 1, uintptr(unsafe.Pointer(&sd)), uintptr(unsafe.Pointer(&sz))); r == 0 {
		logf("build sd failed")
		return
	}
	hh, rc2 := regOpen(HKEY_CURRENT_USER, locked, READ_CONTROL|WRITE_DAC|KEY_WOW64_64KEY)
	if rc2 != 0 {
		logf("open for dacl rc=%d", rc2)
		return
	}
	r3, _, _ := procRegSetKeySecurity.Call(hh, secInfoDacl, sd)
	regClose(hh)
	logf("set deny dacl rc=%d", r3)

	// opening it must fail at this point
	if _, rcOpen := regOpen(HKEY_CURRENT_USER, locked, KEY_ALL_ACCESS|KEY_WOW64_64KEY); rcOpen == 0 {
		logf("WARN: 仍然可访问，deny 未生效")
	} else {
		logf("before take: open rc=%d (预期 5=拒绝访问)", rcOpen)
	}

	// step-by-step diagnostics: is the privilege enabled, can each SAM be opened
	logf("priv Take=%v Restore=%v Backup=%v",
		enablePrivilege("SeTakeOwnershipPrivilege"),
		enablePrivilege("SeRestorePrivilege"),
		enablePrivilege("SeBackupPrivilege"))
	if _, rc := regOpen(HKEY_CURRENT_USER, locked, WRITE_OWNER|KEY_WOW64_64KEY); rc == 0 {
		logf("open WRITE_OWNER OK")
	} else {
		logf("open WRITE_OWNER rc=%d", rc)
	}
	if _, rc := regOpen(HKEY_CURRENT_USER, locked, WRITE_OWNER|READ_CONTROL|KEY_WOW64_64KEY); rc == 0 {
		logf("open WRITE_OWNER|READ_CONTROL OK")
	} else {
		logf("open WRITE_OWNER|READ_CONTROL rc=%d", rc)
	}
	if _, rc := regOpen(HKEY_CURRENT_USER, locked, READ_CONTROL|KEY_WOW64_64KEY); rc == 0 {
		logf("open READ_CONTROL OK")
	} else {
		logf("open READ_CONTROL rc=%d", rc)
	}
	if _, rc := regOpen(HKEY_CURRENT_USER, locked, KEY_READ|KEY_WOW64_64KEY); rc == 0 {
		logf("open KEY_READ OK")
	} else {
		logf("open KEY_READ rc=%d", rc)
	}

	// takeover
	ok := takeKey(HKEY_CURRENT_USER, locked, KEY_WOW64_64KEY, true)
	logf("takeKey=%v", ok)

	if _, rcAfter := regOpen(HKEY_CURRENT_USER, locked, KEY_ALL_ACCESS|KEY_WOW64_64KEY); rcAfter == 0 {
		logf("after take: open OK")
	} else {
		logf("after take: open rc=%d", rcAfter)
	}

	code, took := deleteKeyForce("HKEY_CURRENT_USER\\"+full, KEY_WOW64_64KEY, true)
	logf("delete rc=%d took=%v", code, took)
}

func testCreateKeyPub(sub string) (uintptr, uint32) {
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

// LocateInRegedit opens regedit and jumps to the given key
// wow32ToNative converts a path shown in the 32-bit view into its real path in the 64-bit view, which is what regedit displays
func wow32ToNative(full string) string {
	const (
		lmClasses = `HKEY_LOCAL_MACHINE\SOFTWARE\Classes\`
		lmSoft    = `HKEY_LOCAL_MACHINE\SOFTWARE\`
		cuClasses = `HKEY_CURRENT_USER\SOFTWARE\Classes\`
		hkcr      = `HKEY_CLASSES_ROOT\`
	)
	up := strings.ToUpper(full)
	has := func(p string) bool { return strings.HasPrefix(up, strings.ToUpper(p)) }
	switch {
	case has(lmClasses):
		return lmClasses + `Wow6432Node\` + full[len(lmClasses):]
	case has(lmSoft):
		return lmSoft + `WOW6432Node\` + full[len(lmSoft):]
	case has(cuClasses):
		return cuClasses + `Wow6432Node\` + full[len(cuClasses):]
	case has(hkcr):
		return `HKEY_LOCAL_MACHINE\SOFTWARE\Classes\Wow6432Node\` + full[len(hkcr):]
	}
	return full
}

// pathExistsFull verifies that a full path exists in the 64-bit view
func pathExistsFull(full string) bool {
	hk, _, sub, ok := splitRoot(full)
	if !ok {
		return false
	}
	h, rc := regOpen(hk, sub, KEY_READ|KEY_WOW64_64KEY)
	if rc != 0 {
		return false
	}
	regClose(h)
	return true
}

func LocateInRegedit(fullPath string, wow uint32) {
	target := fullPath
	// a key from the 32-bit view lives under WOW6432Node or Classes\Wow6432Node in regedit (64-bit view),
	// so writing the original path would leave regedit at the nearest existing parent; the path is converted first.
	if wow == KEY_WOW64_32KEY {
		if alt := wow32ToNative(fullPath); alt != fullPath && pathExistsFull(alt) {
			target = alt
		}
	}
	_, rootName, sub, ok := splitRoot(target)
	if !ok {
		return
	}
	// regedit reads LastKey only at startup; a new process just activates the running window without jumping.
	// So any running regedit is terminated, LastKey is written, and a fresh instance is started.
	kill := exec.Command("taskkill.exe", "/IM", "regedit.exe", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = kill.Run()
	time.Sleep(400 * time.Millisecond)

	const appletsKey = `Software\Microsoft\Windows\CurrentVersion\Applets\Regedit`
	h, rc := regOpen(HKEY_CURRENT_USER, appletsKey, KEY_ALL_ACCESS|KEY_WOW64_64KEY)
	if rc == 0 {
		last := "计算机\\" + rootName
		if sub != "" {
			last += "\\" + sub
		}
		v, _ := syscall.UTF16PtrFromString("LastKey")
		d, _ := syscall.UTF16PtrFromString(last)
		procRegSetValueExW.Call(h, uintptr(unsafe.Pointer(v)), 0, 1, uintptr(unsafe.Pointer(d)), uintptr(len(last)*2+2))
		regClose(h)
	}
	cmd := exec.Command("regedit.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false}
	_ = cmd.Start()
}
