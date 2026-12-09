package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	idSearch        = 1001
	idMode          = 1002
	idScope         = 1003
	idView          = 1004
	idMax           = 1005
	idBtnSearch     = 1010
	idBtnStop       = 1011
	idChkKey        = 1020
	idChkValNm      = 1021
	idChkValDt      = 1022
	idChkForce      = 1023
	idChkBackup     = 1024
	idBtnBackupDir  = 1025
	idSelectAll     = 1060
	idMenuLocate    = 1071
	idMenuExport    = 1072
	idMenuDelete    = 1073
	idMenuDeleteKey = 1074
	idMenuExpCSV    = 1075
	idMenuExpREG    = 1076
	idMenuDeleteVal = 1077
	idList          = 1030
	idBtnLocate     = 1040
	idBtnExport     = 1041
	idBtnDelete     = 1043
	idBtnHive       = 1044
	idStatus        = 1050
	idTip           = 1051
	idLblMax        = 1052
	idLang          = 1006

	WM_APP_ADD  = 0x8000 + 1
	WM_APP_DONE = 0x8000 + 2
	WM_APP_ERR  = 0x8000 + 3
	WM_APP_INIT = 0x8000 + 4
	// Delete work runs on a background thread; progress and completion are reported back to the UI thread through messages.
	WM_APP_DELPROG = 0x8000 + 5 // wp = processed count, lp = total count
	WM_APP_DELDONE = 0x8000 + 6 // the outcome is delivered in app.delRes
	WM_APP_BAKPROG = 0x8000 + 7 // backup phase progress: wp = backed up, lp = total
)

type App struct {
	hwnd  uintptr
	hInst uintptr
	font  uintptr
	scale float64

	hSearch, hMode, hScope, hView, hMax      uintptr
	chkKey, chkValName, chkValData, chkForce uintptr
	chkBackup                                uintptr
	btnSearch, btnStop, btnLocate, btnExport uintptr
	btnDelete, hList, hStatus, hTip, hLblMax uintptr
	btnBackupDir                             uintptr
	hLang                                    uintptr
	hAccel                                   uintptr
	minClientW                               int // minimum client width computed from the current language

	backupDir string // backup output directory; empty means the program's own directory
	modeIdx   int    // match mode index
	scopeIdx  int    // scan scope index
	viewIdx   int    // registry view index

	results     []Result
	bucket      [3][]int // result indexes per group, in hit order
	gStart      [3]int   // row number of the first data row in each group (-1 when the group is hidden)
	gCount      [3]int   // current number of results in each group
	shown       [3]bool  // whether the group already has results; empty groups take no space, so the top stays clean
	lastInfo    string   // summary of the last search conditions, used by the no-match prompt
	lastCfg     Config   // full conditions of the last search, written to the diagnostic log
	grouped     bool     // whether results are grouped by hit type (currently always true)
	searching   bool
	stopFlag    int32
	scanned     int64
	hits        int
	truncated   bool
	searchDur   time.Duration // duration of the last search
	searchNotes []string      // de-duplication notes from the last search
	addPosted   int32         // a WM_APP_ADD is already queued, so the message queue cannot fill up

	deleting int32 // a delete job is in progress
	delStop  int32 // the user requested a stop of the running delete
	delMu    sync.Mutex
	delRes   *delOutcome

	sel         map[int]bool // selection tracked by the app itself, indexed by results
	selAnchor   int
	oldListProc uintptr

	hiveLoaded bool
	hivePath   string
	hiveKey    uintptr
	btnHive    uintptr
	autoHive   string

	mu      sync.Mutex
	pending []Result
	errMsg  string

	exeDir string
}

var app *App

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--acl-selftest" {
		runtime.LockOSThread()
		runAclSelfTest()
		return
	}
	if len(os.Args) > 2 && os.Args[1] == "--diag" {
		runDiag(os.Args[2])
		return
	}
	loadLangPref() // the language preference must be resolved before any UI text appears
	if !isElevated() && os.Getenv("REGFINDER_NOELEV") != "1" {
		if !selfElevate() {
			msgBox(0, "本工具必须 Administrator 权限才能删除受保护的系统注册表项。\n\n请在 UAC 提示中选择「是」，或右键选择「以管理员身份运行」。", "需要管理员权限", MB_OK|MB_ICONERROR)
			return
		}
		return
	}
	runtime.LockOSThread()
	procSetProcessDpi.Call(0xFFFFFFFFFFFFFFFC) // PER_MONITOR_AWARE_V2
	initCommon()

	app = &App{}
	app.selAnchor = -1
	app.exeDir = exeDirOf()
	for i, arg := range os.Args {
		if arg == "--hive" && i+1 < len(os.Args) {
			app.autoHive = os.Args[i+1]
		}
	}
	app.hInst, _, _ = procGetModuleHandleW.Call(0)
	app.run()
}

func exeDirOf() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func writeDebug(s string) {
	f, err := os.OpenFile(filepath.Join(exeDirOf(), "debug.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	f.WriteString(time.Now().Format("15:04:05 ") + s + "\r\n")
}

var procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
var procLoadIconW = user32.NewProc("LoadIconW")

// loadAppIcon loads the icon embedded in the binary (IDI_ICON from rsrc) and falls back to the system icon
func loadAppIcon(hInst uintptr) uintptr {
	for _, id := range []uintptr{1, 2} {
		if h, _, _ := procLoadIconW.Call(hInst, id); h != 0 {
			return h
		}
	}
	h, _, _ := procLoadIconW.Call(0, 32512) // IDI_APPLICATION
	return h
}

var wndProcPtr = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	return app.wndProc(hwnd, msg, wp, lp)
})

func (a *App) run() {
	a.scale = 1.0
	if d, _, _ := procGetDpiForSystem.Call(); d >= 96 {
		a.scale = float64(d) / 96.0
	}
	cp, _ := syscall.UTF16PtrFromString("RegFinderWnd")
	hIcon := loadAppIcon(a.hInst)
	wc := WNDCLASSEX{
		Style:         0x0002 | 0x0020,
		LpfnWndProc:   wndProcPtr,
		HInstance:     a.hInst,
		HIcon:         hIcon,
		HIconSm:       hIcon,
		HbrBackground: 6, // COLOR_WINDOW + 1
		LpszClassName: cp,
	}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString(T(appTitle) + " " + buildStamp)
	style := uint32(WS_OVERLAPPEDWINDOW &^ 0x00040000) // drop WS_SYSMENU? keep it
	ww := int(1280 * a.scale)
	hh := int(740 * a.scale)
	sw, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
	sh, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
	px := int32((int(sw) - ww) / 2)
	py := int32((int(sh) - hh) / 3)
	if px < 0 {
		px = 0
	}
	if py < 0 {
		py = 0
	}
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cp)),
		uintptr(unsafe.Pointer(title)),
		uintptr(style),
		uintptr(px), uintptr(py),
		uintptr(ww), uintptr(hh),
		0, 0, a.hInst, 0,
	)
	if hwnd == 0 {
		msgBox(0, "窗口创建失败", "错误", MB_OK|MB_ICONERROR)
		return
	}
	a.hwnd = hwnd
	a.hAccel = buildAccelTable([][2]uint16{{0x41, idSelectAll}}) // Ctrl+A selects everything
	procShowWindow.Call(hwnd, SW_SHOW)
	procUpdateWindow.Call(hwnd)

	if a.autoHive != "" {
		hv := a.autoHive
		a.autoHive = ""
		a.loadHiveFile(hv)
	}

	var m MSG
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) == 0 {
			break
		}
		// pressing Enter in the search box starts a search
		if m.Message == 0x0100 && m.WParam == 0x0D {
			focus, _, _ := procGetFocus.Call()
			if focus == a.hSearch {
				a.startSearch()
				continue
			}
		}
		if a.hAccel != 0 {
			// do not steal Ctrl+A from the text boxes: there it means select-all text, not select-all results
			focus, _, _ := procGetFocus.Call()
			if focus != a.hSearch && focus != a.hMax {
				if ra, _, _ := procTranslateAccelW.Call(hwnd, a.hAccel, uintptr(unsafe.Pointer(&m))); ra != 0 {
					continue
				}
			}
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	if a.hAccel != 0 {
		procDestroyAccelTable.Call(a.hAccel)
	}
}

func (a *App) wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case WM_CREATE:
		a.hwnd = hwnd
		a.scale = dpiScale(hwnd)
		if a.scale != 1.0 {
			procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(int(1280*a.scale)), uintptr(int(740*a.scale)), 0x0002|0x0004)
		}
		a.createControls()
		a.layout()
		procSetTimer.Call(hwnd, 1, 300, 0)
		a.updateStatus()
		return 0

	case WM_SIZE:
		if a.hList != 0 {
			a.layout()
		}
		return 0

	case WM_GETMINMAXINFO:
		// the minimum width is measured from the real text of the current language; anything narrower clips the second row
		if lp != 0 {
			minW := int32(1000 * a.scale)
			if a.minClientW > 0 {
				if v := int32(a.minClientW) + int32(24*a.scale); v > minW {
					minW = v
				}
			}
			mmi := (*MINMAXINFO)(unsafe.Pointer(lp))
			mmi.PtMinTrackSize.X = minW
			mmi.PtMinTrackSize.Y = int32(580 * a.scale)
		}
		return 0

	case WM_TIMER:
		if a.searching {
			a.updateStatus()
		}
		return 0

	case WM_MEASUREITEM:
		mis := (*MEASUREITEMSTRUCT)(unsafe.Pointer(lp))
		if int(mis.CtlID) == idList {
			mis.ItemHeight = uint32(int(24 * a.scale))
			return 1
		}
		return 0

	case WM_DRAWITEM:
		dis := (*DRAWITEMSTRUCT)(unsafe.Pointer(lp))
		if int(dis.CtlID) == idList {
			a.drawItem(dis)
			return 1
		}
		return 0

	case WM_CTLCOLORSTATIC:
		procSetBkMode.Call(wp, 1) // TRANSPARENT
		r, _, _ := procGetSysColorBrush.Call(5)
		return r

	case WM_COMMAND:
		id := int(wp & 0xFFFF)
		switch id {
		case idBtnSearch:
			a.startSearch()
		case idBtnStop:
			// do not touch the status bar when Stop is pressed while idle, it would overwrite the finished message
			if a.deleteBusy() {
				a.stopDelete()
			} else if a.searching {
				a.stopSearch()
			}
		case idBtnLocate:
			a.locateSelected()
		case idBtnExport:
			a.exportMenu()
		case idBtnDelete:
			a.doDelete()
		case idBtnHive:
			a.toggleHive()
		case idBtnBackupDir:
			a.pickBackupDir()
		case idSelectAll:
			a.selectAll()
		case idMode:
			a.pickFrom(modeItems, &a.modeIdx, a.hMode)
			return 0
		case idScope:
			a.pickFrom(scopeItems, &a.scopeIdx, a.hScope)
			return 0
		case idView:
			a.pickFrom(viewItems, &a.viewIdx, a.hView)
			return 0
		case idLang:
			a.pickLang()
			return 0
		case idMenuLocate:
			a.locateSelected()
		case idMenuExport:
			a.exportMenu()
		case idMenuDelete:
			a.doDelete()
		}
		return 0

	case WM_NOTIFY:
		nm := (*NMHDR)(unsafe.Pointer(lp))
		// header resize: force a full repaint so owner-drawn rows cannot drift out of sync with the header
		if nm.Code == uint32(uint32(0xFFFFFEBF)) || nm.Code == 0xFFFFFEB9 {
			procInvalidateRect.Call(a.hList, 0, 0)
			return 0
		}
		if nm.IdFrom != uintptr(idList) {
			return 0
		}
		switch int32(nm.Code) {
		case NM_DBLCLK:
			a.locateSelected()
		case NM_RCLICK:
			a.showContextMenu(lp)
		}
		return 0

	case WM_CLOSE:
		if a.deleteBusy() {
			msgBox(hwnd, T("删除还在进行中，请等它结束或先点「停止」再关闭。"), T("提示"), MB_OK|MB_ICONINFORMATION)
			return 0
		}
		atomic.StoreInt32(&a.stopFlag, 1)
		procKillTimer.Call(hwnd, 1)
		// the offline hive must be unloaded before exit, otherwise changes are never written back and the file stays locked
		if a.hiveLoaded {
			regClose(a.hiveKey)
			a.hiveKey = 0
			if err := UnloadHive(); err != nil {
				msgBox(hwnd, T("离线 Hive 卸载失败，改动可能未写回文件：\n")+err.Error(), T("提示"), MB_OK|MB_ICONWARNING)
			}
			a.hiveLoaded = false
		}
		procDestroyWindow.Call(hwnd)
		return 0

	case WM_DESTROY:
		procPostQuitMessage.Call(0)
		return 0

	case WM_APP_INIT:
		defer func() {
			if e := recover(); e != nil {
				writeDebug(fmt.Sprintf("WM_APP_INIT panic: %v", e))
			}
		}()
		cols := []string{"类型", "路径", "名称", "数据类型", "值数据", "最后写入"}
		for i, name := range cols {
			listAddColumn(a.hList, i, T(name), int(float64(lvColWidths[i])*a.scale))
		}
		// command-line search: RegeditSearch.exe -q=Contoso, optionally with -max=300 to cap the result count
		if kw := autoSearchKeyword(); kw != "" {
			if v := autoArgValue("-max=", "--max=", "/max="); v != "" {
				setTxt(a.hMax, v)
			}
			setTxt(a.hSearch, kw)
			procPostMessageW.Call(a.hwnd, WM_COMMAND, uintptr(idBtnSearch), 0)
		}
		return 0

	case WM_APP_ADD:
		a.flushPending()
		return 0

	case WM_APP_DONE:
		a.searching = false
		a.hits = int(wp)
		a.truncated = lp != 0
		a.flushPendingChunked(false) // flush the tail at once so the row count and the log stay accurate
		if groupMode == "end" {
			a.sortAndRebuild()
		}
		a.mu.Lock()
		dur := a.searchDur
		notes := len(a.searchNotes)
		a.mu.Unlock()
		a.writeSearchLog()
		a.setUIBusy(false)
		a.updateStatus()
		if a.truncated {
			setTxt(a.hStatus, Tf("已达结果上限 %d 条，结果可能不完整（收紧条件或调大上限）", len(a.results)))
		} else if len(a.results) == 0 && atomic.LoadInt32(&a.stopFlag) == 0 {
			// zero hits after a manual stop is not nothing found, so no misleading dialog is shown
			a.showNoResult()
		}
		if a.hStatus != 0 && !a.truncated {
			extra := ""
			if notes > 0 {
				extra = T("，已自动去重")
			}
			if atomic.LoadInt32(&a.stopFlag) != 0 {
				setTxt(a.hStatus, Tf("已手动停止：%d 条，耗时 %.2f 秒%s", len(a.results), dur.Seconds(), extra))
			} else {
				setTxt(a.hStatus, Tf("完成：%d 条，耗时 %.2f 秒%s", len(a.results), dur.Seconds(), extra))
			}
		}
		return 0

	case WM_APP_ERR:
		a.searching = false
		a.setUIBusy(false)
		a.mu.Lock()
		e := a.errMsg
		a.mu.Unlock()
		msgBox(hwnd, e, "搜索失败", MB_OK|MB_ICONERROR)
		a.updateStatus()
		return 0

	case WM_APP_DELPROG:
		if !a.deleteBusy() {
			return 0 // the job already finished, discard the stale progress message
		}
		total, done := int(lp), int(wp)
		if total > 0 {
			setTxt(a.hStatus, Tf("正在删除… %d/%d（%d%%）", done, total, done*100/total))
		} else {
			setTxt(a.hStatus, Tf("正在删除… %d", done))
		}
		return 0

	case WM_APP_BAKPROG:
		if !a.deleteBusy() {
			return 0
		}
		total, done := int(lp), int(wp)
		if total > 0 {
			setTxt(a.hStatus, Tf("正在备份… %d/%d（%d%%）", done, total, done*100/total))
		}
		return 0

	case WM_APP_DELDONE:
		a.setUIBusy(false)
		a.delMu.Lock()
		o := a.delRes
		a.delRes = nil
		a.delMu.Unlock()
		if o == nil {
			a.updateStatus()
			return 0
		}
		if o.ownerMode {
			a.finishOwnerDelete(o)
		} else {
			a.finishBatchDelete(o)
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

var modeItems = []string{"包含匹配", "精确匹配", "通配符 * ?", "正则表达式"}
var scopeItems = []string{"四根键全扫", "仅 HKLM", "仅 HKCU", "仅 HKCR", "仅 HKU", "仅离线注册表"}
var viewItems = []string{"64 位视图", "32 位视图", "64+32（去重）"}

// cellName renders the name column: the default value has an empty name in the registry, which would show as a blank cell
// and make it look like a key instead of a value, so it is shown as (default)
func cellName(r Result) string {
	if r.Kind == "值" && r.Name == "" {
		return T("(默认)")
	}
	return r.Name
}

// refreshSelectors updates the three drop-down button captions to the current selection
func (a *App) refreshSelectors() {
	if a.hMode != 0 {
		setTxt(a.hMode, T(modeItems[a.modeIdx])+"  ▾")
	}
	if a.hScope != 0 {
		setTxt(a.hScope, T(scopeItems[a.scopeIdx])+"  ▾")
	}
	if a.hView != 0 {
		setTxt(a.hView, T(viewItems[a.viewIdx])+"  ▾")
	}
}

// pickFrom pops the option menu below the button; the chosen index is stored and the caption refreshed
func (a *App) pickFrom(items []string, idx *int, btn uintptr) {
	cmds := make([]int, len(items))
	for i := range items {
		cmds[i] = 2000 + i
	}
	sel := popupMenu(a.hwnd, items, cmds)
	if sel == 0 {
		return
	}
	i := sel - 2000
	if i >= 0 && i < len(items) {
		*idx = i
		a.refreshSelectors()
	}
}

// langButtonText shows the word for language, translated per current UI language
func langButtonText() string {
	return T("语言") + "  ▾"
}

// pickLang pops the language menu; the choice takes effect immediately and is remembered
func (a *App) pickLang() {
	labels := make([]string, len(langDefs))
	cmds := make([]int, len(langDefs))
	for i, l := range langDefs {
		labels[i] = l.Label
		cmds[i] = 3000 + i
	}
	sel := popupMenu(a.hwnd, labels, cmds)
	if sel == 0 {
		return
	}
	i := sel - 3000
	if i < 0 || i >= len(langDefs) {
		return
	}
	curLang.Store(int32(i))
	saveLangPref()
	a.applyLanguage()
	// switching to a longer language such as German or English can leave the window below the new minimum, so grow it
	a.growToMin()
}

// growToMin widens the window to this language's minimum client width when it is currently narrower
func (a *App) growToMin() {
	if a.hwnd == 0 || a.minClientW <= 0 {
		return
	}
	w, h := clientRect(a.hwnd)
	if w >= a.minClientW {
		return
	}
	needW := a.minClientW + int(24*a.scale)
	if h < int(580*a.scale) {
		h = int(580 * a.scale)
	}
	procSetWindowPos.Call(a.hwnd, 0, 0, 0, uintptr(needW), uintptr(h), 0x0002|0x0004)
}

// refreshColumns rebuilds the header, which must follow a language switch
func (a *App) refreshColumns() {
	if a.hList == 0 {
		return
	}
	// ListView has no delete-all-columns message, so column 0 is deleted in a loop.
	// This used to send 0x1019 (actually LVM_SETIMAGELIST), so no column was removed and
	// every language switch left another set of old headers on the right.
	for i := 0; i < 64; i++ {
		if r, _, _ := procSendMessageW.Call(a.hList, 0x101C, 0, 0); int32(r) == 0 { // LVM_DELETECOLUMN
			break
		}
	}
	cols := []string{"类型", "路径", "名称", "数据类型", "值数据", "最后写入"}
	for i, name := range cols {
		listAddColumn(a.hList, i, T(name), int(float64(lvColWidths[i])*a.scale))
	}
	if w, _ := clientRect(a.hwnd); w > 0 {
		a.fitColumns(w - int(24*a.scale))
	}
}

// applyLanguage applies the current language to every UI string
func (a *App) applyLanguage() {
	if a.hwnd == 0 {
		return
	}
	setTxt(a.hMode, T(modeItems[a.modeIdx])+"  ▾")
	setTxt(a.hScope, T(scopeItems[a.scopeIdx])+"  ▾")
	setTxt(a.hView, T(viewItems[a.viewIdx])+"  ▾")
	setTxt(a.btnSearch, T("搜索"))
	setTxt(a.btnStop, T("停止"))
	setTxt(a.hLblMax, T("结果上限"))
	setTxt(a.chkKey, T("键名"))
	setTxt(a.chkValName, T("值名称"))
	setTxt(a.chkValData, T("值数据"))
	setTxt(a.chkForce, T("删除时强制接管权限"))
	setTxt(a.chkBackup, T("删除前备份"))
	setTxt(a.btnBackupDir, T("输出目录…"))
	setTxt(a.btnExport, T("导出"))
	// the caption follows the mount state, otherwise switching language while loaded still reads load offline registry
	if a.hiveLoaded {
		setTxt(a.btnHive, T("卸载注册表"))
	} else {
		setTxt(a.btnHive, T("加载离线注册表"))
	}
	setTxt(a.btnLocate, T("定位"))
	setTxt(a.btnDelete, T("删除选中"))
	setTxt(a.hLang, langButtonText())
	setTxt(a.hwnd, T(appTitle)+" "+buildStamp)
	cue, _ := syscall.UTF16PtrFromString(T("输入关键字，如软件名、服务名、CLSID、安装路径"))
	procSendMessageW.Call(a.hSearch, 0x1501, 1, uintptr(unsafe.Pointer(cue)))
	a.refreshColumns()
	a.updateStatus()
	a.layout()
	procInvalidateRect.Call(a.hwnd, 0, 1)
}

func (a *App) createControls() {
	s := a.scale
	sc := func(v int) int { return int(float64(v) * s) }
	a.font = createFont(s)

	a.hSearch = mk(a.hwnd, "EDIT", "", WS_CHILD|WS_VISIBLE|WS_TABSTOP|ES_AUTOHSCROLL, WS_EX_CLIENTEDGE, idSearch, sc(12), sc(12), sc(400), sc(28))
	a.hMode = mk(a.hwnd, "BUTTON", modeItems[0]+"  ▾", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, 0, idMode, sc(418), sc(12), sc(120), sc(28))
	a.hScope = mk(a.hwnd, "BUTTON", scopeItems[0]+"  ▾", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, 0, idScope, sc(546), sc(12), sc(170), sc(28))
	a.hView = mk(a.hwnd, "BUTTON", viewItems[0]+"  ▾", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, 0, idView, sc(724), sc(12), sc(110), sc(28))
	a.btnSearch = mk(a.hwnd, "BUTTON", "搜索", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, 0, idBtnSearch, sc(832), sc(12), sc(90), sc(28))
	a.btnStop = mk(a.hwnd, "BUTTON", "停止", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, 0, idBtnStop, sc(930), sc(12), sc(90), sc(28))
	a.hLang = mk(a.hwnd, "BUTTON", langButtonText(), WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, 0, idLang, sc(1030), sc(12), sc(110), sc(28))
	a.hLblMax = mk(a.hwnd, "STATIC", "结果上限", WS_CHILD|WS_VISIBLE|SS_RIGHT, 0, idLblMax, sc(1022), sc(18), sc(60), sc(20))
	a.hMax = mk(a.hwnd, "EDIT", "20000", WS_CHILD|WS_VISIBLE|WS_TABSTOP|ES_AUTOHSCROLL|0x0001, WS_EX_CLIENTEDGE, idMax, sc(1086), sc(12), sc(66), sc(28))

	a.chkKey = mk(a.hwnd, "BUTTON", "键名", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_AUTOCHECKBOX, 0, idChkKey, sc(12), sc(50), sc(76), sc(24))
	a.chkValName = mk(a.hwnd, "BUTTON", "值名称", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_AUTOCHECKBOX, 0, idChkValNm, sc(96), sc(50), sc(92), sc(24))
	a.chkValData = mk(a.hwnd, "BUTTON", "值数据", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_AUTOCHECKBOX, 0, idChkValDt, sc(196), sc(50), sc(92), sc(24))
	a.chkForce = mk(a.hwnd, "BUTTON", "删除时强制接管权限", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_AUTOCHECKBOX, 0, idChkForce, sc(296), sc(50), sc(180), sc(24))
	a.chkBackup = mk(a.hwnd, "BUTTON", "删除前备份", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_AUTOCHECKBOX, 0, idChkBackup, sc(484), sc(50), sc(88), sc(24))
	subclassRedCheck(a.chkBackup, a.scale) // this checkbox is drawn in red to warn that nothing is backed up
	a.btnBackupDir = mk(a.hwnd, "BUTTON", "输出目录…", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, 0, idBtnBackupDir, sc(580), sc(50), sc(88), sc(24))
	a.btnExport = mk(a.hwnd, "BUTTON", "导出", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, 0, idBtnExport, sc(672), sc(50), sc(62), sc(24))

	a.hList = mk(a.hwnd, "SysListView32", "", WS_CHILD|WS_VISIBLE|LVS_REPORT|LVS_SHOWSELALWAYS|LVS_NOSORTHEADER|LVS_OWNERDRAWFIXED, WS_EX_CLIENTEDGE, idList, sc(12), sc(88), sc(1140), sc(560))

	a.hStatus = mk(a.hwnd, "STATIC", "就绪（双击结果可定位到注册表，Ctrl+A 全选，右键有菜单）", WS_CHILD|WS_VISIBLE|SS_LEFTNOWORDWRAP|0x0200, 0, idStatus, sc(12), sc(666), sc(600), sc(28))
	a.btnHive = mk(a.hwnd, "BUTTON", "加载离线注册表", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, 0, idBtnHive, sc(846), sc(50), sc(120), sc(24))
	a.btnLocate = mk(a.hwnd, "BUTTON", "定位", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, 0, idBtnLocate, sc(974), sc(50), sc(70), sc(24))
	a.btnDelete = mk(a.hwnd, "BUTTON", "删除选中", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, 0, idBtnDelete, sc(1052), sc(50), sc(100), sc(24))

	for _, h := range []uintptr{a.hSearch, a.hMode, a.hScope, a.hView, a.btnSearch, a.btnStop, a.hLang,
		a.chkKey, a.chkValName, a.chkValData, a.chkForce, a.chkBackup, a.hLblMax, a.hMax,
		a.hList, a.hStatus, a.btnLocate, a.btnExport, a.btnDelete, a.btnHive, a.btnBackupDir} {
		setFont(h, a.font)
	}

	setListViewEx(a.hList)
	a.oldListProc = subclassList(a.hList, listSubProcPtr)
	procPostMessageW.Call(a.hwnd, WM_APP_INIT, 0, 0)

	a.refreshSelectors()
	chkSet(a.chkKey, true)
	chkSet(a.chkValName, true)
	chkSet(a.chkValData, true)
	chkSet(a.chkForce, true)
	// backup before delete is off by default: it calls reg.exe per key and is slow for large batches.
	// When it is unchecked, the confirmation dialog states clearly that deletion cannot be undone.
	chkSet(a.chkBackup, false)

	cue, _ := syscall.UTF16PtrFromString(T("输入关键字，如软件名、服务名、CLSID、安装路径"))
	procSendMessageW.Call(a.hSearch, 0x1501, 1, uintptr(unsafe.Pointer(cue)))
	a.setUIBusy(false)
}

// drawItem renders an owner-drawn list row; text and colors are fully controlled here
func (a *App) drawItem(dis *DRAWITEMSTRUCT) {
	hdc := dis.HDC
	rc := dis.RcItem
	idx := int(dis.ItemID)
	sel := a.sel != nil && a.sel[idx]

	// group title row: a very light group tint across the row plus thick rules above and below;
	// text starts at the path column, clear of the divider between type and path
	if k, ok := a.titleGroup(idx); ok {
		groupColors := [3]uint32{
			0x00FDF3EA, // light blue #EAF3FD, key-name hit
			0x00ECF7EA, // light green #EAF7EC, value-name hit
			0x00E4F2FD, // light orange #FDF2E4, value-data hit
		}
		c := uint32(0x00F7F7F7)
		if k >= 0 && k < len(groupColors) {
			c = groupColors[k]
		}
		if br, _, _ := procCreateSolidBrush.Call(uintptr(c)); br != 0 {
			procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), br)
			procDeleteObject.Call(br)
		}
		line := func(top int32) {
			r := RECT{Left: rc.Left, Top: top, Right: rc.Right, Bottom: top + int32(2*a.scale)}
			if b, _, _ := procCreateSolidBrush.Call(0x009A9A9A); b != 0 {
				procFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), b)
				procDeleteObject.Call(b)
			}
		}
		line(rc.Top)
		line(rc.Bottom - int32(2*a.scale))
		procSetTextColor.Call(hdc, 0x00503030)
		procSetBkMode.Call(hdc, 1)
		procSelectObject.Call(hdc, a.font)
		cw0 := listColWidth(a.hList, 0)
		if cw0 <= 0 {
			cw0 = int(float64(lvColWidths[0]) * a.scale)
		}
		drawCell(hdc, Tf("%s（共 %d 条）", T(groupNames[k]), a.gCount[k]), RECT{
			Left:   rc.Left + int32(cw0) + int32(6*a.scale),
			Top:    rc.Top,
			Right:  rc.Right,
			Bottom: rc.Bottom,
		})
		return
	}

	bg := uintptr(5) // COLOR_WINDOW
	if sel {
		bg = 13 // COLOR_HIGHLIGHT
	}
	brush, _, _ := procGetSysColorBrush.Call(bg)
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), brush)

	resIdx, ok := a.rowResult(idx)
	if !ok {
		return
	}
	r := a.results[resIdx]

	fg := uintptr(0x00404040) // COLORREF: dark gray
	if sel {
		fg = 0x00FFFFFF
	} else if r.Kind == "键" {
		fg = 0x00A06020 // blue tone
	}

	procSetTextColor.Call(hdc, fg)
	procSetBkMode.Call(hdc, 1)
	procSelectObject.Call(hdc, a.font)

	cells := []string{T(r.Kind), r.Path, T(cellName(r)), r.Type, r.Data, r.Time}
	x := int(rc.Left)
	for i := 0; i < len(cells) && i < len(lvColWidths); i++ {
		cw := listColWidth(a.hList, i)
		if cw <= 0 {
			cw = int(float64(lvColWidths[i]) * a.scale)
		}
		w := cw
		cellRc := RECT{
			Left:   int32(x) + 6,
			Top:    rc.Top,
			Right:  int32(x+w) - 4,
			Bottom: rc.Bottom,
		}
		if i == 1 {
			drawCellMid(hdc, cells[i], cellRc)
		} else {
			drawCell(hdc, cells[i], cellRc)
		}
		x += w
	}
}

func (a *App) layout() {
	if a.hList == 0 {
		return
	}
	chkBackupRedScale = a.scale // scale for the red checkbox owner-draw at the current DPI
	w, h := clientRect(a.hwnd)
	s := a.scale
	sc := func(v float64) int { return int(v * s) }

	listX := sc(12)
	listY := sc(88)
	listW := w - sc(24)
	listH := h - listY - sc(56)
	if listW < 200 {
		listW = 200
	}
	if listH < 100 {
		listH = 100
	}
	moveCtl(a.hList, listX, listY, listW, listH)
	a.fitColumns(listW)

	// row 1: search box (absorbs the extra width) / mode / scope / search / stop / language
	// every width is measured from the real text, so long English, German or French labels are not clipped
	tw := func(s string, pad int) int {
		return measureTextPx(a.hwnd, a.font, s) + pad
	}
	atLeast := func(v, min int) int {
		if v < min {
			return min
		}
		return v
	}
	vy := sc(12)
	vh := sc(28)
	modeW := atLeast(tw(txt(a.hMode), sc(46)), sc(112))
	scopeW := atLeast(tw(txt(a.hScope), sc(46)), sc(140))
	searchBtnW := atLeast(tw(txt(a.btnSearch), sc(42)), sc(84))
	stopBtnW := atLeast(tw(txt(a.btnStop), sc(42)), sc(84))
	langW := atLeast(tw(txt(a.hLang), sc(40)), sc(100))
	// the language button lives in the bottom-right corner, so the search box takes the rest of row 1
	sw := w - sc(12)*2 - sc(8)*4 - modeW - scopeW - searchBtnW - stopBtnW
	if sw < sc(180) {
		sw = sc(180)
	}
	sx := sc(12)
	moveCtl(a.hSearch, sx, vy, sw, vh)
	cx := sx + sw + sc(8)
	moveCtl(a.hMode, cx, vy, modeW, vh)
	cx += modeW + sc(8)
	moveCtl(a.hScope, cx, vy, scopeW, vh)
	cx += scopeW + sc(8)
	moveCtl(a.btnSearch, cx, vy, searchBtnW, vh)
	cx += searchBtnW + sc(8)
	moveCtl(a.btnStop, cx, vy, stopBtnW, vh)

	// row 2 right side: load offline hive / locate / delete selected, measured and right aligned
	rowY := sc(50)
	bh := sc(24)
	delW := atLeast(tw(txt(a.btnDelete), sc(40)), sc(92))
	locW := atLeast(tw(txt(a.btnLocate), sc(40)), sc(66))
	hiveW := atLeast(tw(txt(a.btnHive), sc(40)), sc(110))
	bx := w - sc(12) - delW
	moveCtl(a.btnDelete, bx, rowY, delW, bh)
	bx -= sc(8) + locW
	moveCtl(a.btnLocate, bx, rowY, locW, bh)
	bx -= sc(8) + hiveW
	moveCtl(a.btnHive, bx, rowY, hiveW, bh)
	rightEdge := bx - sc(16) // checkboxes on the left must not cross this line

	// row 2 left: three hit targets, two options and two buttons, laid out at natural width first,
	// then tighten gaps, shrink buttons and finally shrink checkboxes so no label gets cut in half
	type rowItem struct {
		h    uintptr
		text string
		pad  int
		min  int
	}
	items := []rowItem{
		{a.chkKey, txt(a.chkKey), sc(34), sc(64)},
		{a.chkValName, txt(a.chkValName), sc(34), sc(64)},
		{a.chkValData, txt(a.chkValData), sc(34), sc(64)},
		{a.chkForce, txt(a.chkForce), sc(34), sc(64)},
		{a.chkBackup, txt(a.chkBackup), sc(34), sc(64)},
		{a.btnBackupDir, txt(a.btnBackupDir), sc(48), sc(88)},
		{a.btnExport, txt(a.btnExport), sc(48), sc(62)},
	}
	widths := make([]int, len(items))
	for i, it := range items {
		widths[i] = atLeast(tw(it.text, it.pad), it.min)
	}
	// remember how wide this row really needs to be and report it through WM_GETMINMAXINFO,
	// since text length differs per language and so does the minimum width
	natSum := sc(10) * (len(items) - 1)
	for _, w := range widths {
		natSum += w
	}
	rightGroupW := w - sc(12) - bx
	a.minClientW = sc(12) + natSum + sc(16) + rightGroupW + sc(12)

	avail := rightEdge - sc(12)
	overflow := func(gap int) int {
		total := gap * (len(items) - 1)
		for _, w := range widths {
			total += w
		}
		return total - avail
	}
	gap := sc(10)
	for _, g := range []int{sc(10), sc(8), sc(6), sc(4)} {
		gap = g
		if overflow(g) <= 0 {
			break
		}
	}
	over := overflow(gap)
	shrink := func(idx int) {
		for over > 0 {
			d := widths[idx] - items[idx].min
			if d <= 0 {
				return
			}
			cut := d
			if cut > over {
				cut = over
			}
			widths[idx] -= cut
			over -= cut
		}
	}
	for i := len(items) - 1; i >= 5; i-- { // shrink buttons first
		shrink(i)
	}
	for i := 0; i < len(items) && over > 0; i++ { // then shrink checkboxes
		shrink(i)
	}
	lx := sc(12)
	for i, it := range items {
		w := widths[i]
		if lx+w > rightEdge {
			w = rightEdge - lx
		}
		if w < sc(40) {
			break
		}
		moveCtl(it.h, lx, rowY, w, bh)
		lx += w + gap
	}

	// bottom row: status bar on the left; from the right: language / view / result limit box / result limit label
	statusY := listY + listH + sc(12)
	lgx := w - sc(12) - langW
	moveCtl(a.hLang, lgx, statusY, langW, vh)
	viewW := atLeast(tw(txt(a.hView), sc(40)), sc(100))
	vmx := lgx - sc(10) - viewW
	moveCtl(a.hView, vmx, statusY, viewW, vh)
	maxW := atLeast(tw("20000", sc(18)), sc(66))
	mmx := vmx - sc(10) - maxW
	moveCtl(a.hMax, mmx, statusY, maxW, vh)
	lblW := atLeast(tw(txt(a.hLblMax), sc(10)), sc(60))
	lmx := mmx - sc(6) - lblW
	moveCtl(a.hLblMax, lmx, statusY+sc(4), lblW, sc(20))
	stw := lmx - sc(8) - sc(12)
	if stw < sc(160) {
		stw = sc(160)
	}
	moveCtl(a.hStatus, sc(12), statusY, stw, vh)
}

// convert a logical pixel gap into a scaled value
func e8(s float64) int { return int(8 * s) }

// fitColumns lets the path column absorb the remaining width, so the right side has no blank strip
func (a *App) fitColumns(listW int) {
	base := 0
	for i, w := range lvColWidths {
		if i != 1 {
			base += w
		}
	}
	wPath := listW - int(float64(base)*a.scale) - int(44*a.scale)
	if wPath < 260 {
		wPath = 260
	}
	listSetColWidth(a.hList, 1, wPath)
}

// autoSearchKeyword reads the search keyword from the command line (-q=, --q=, /q=) for scripting and shortcuts
func autoSearchKeyword() string {
	for _, arg := range os.Args[1:] {
		for _, p := range []string{"-q=", "--q=", "/q="} {
			if strings.HasPrefix(arg, p) {
				return strings.TrimSpace(strings.Trim(arg[len(p):], `"`))
			}
		}
	}
	return ""
}

// autoArgValue returns the value of a command-line argument with the given prefix
func autoArgValue(prefixes ...string) string {
	for _, arg := range os.Args[1:] {
		for _, p := range prefixes {
			if strings.HasPrefix(arg, p) {
				return strings.TrimSpace(strings.Trim(arg[len(p):], `"`))
			}
		}
	}
	return ""
}

// buildStamp is the build identifier, injected with -ldflags -X main.buildStamp=... and shown in the title bar
var buildStamp = "v1.0.1"

// groupMode picks when grouping happens: realtime inserts each hit into its group as it arrives, end groups and sorts once the search finishes (legacy behavior)
var groupMode = "realtime"

// writeSearchLog writes the conditions and hit distribution of the last search to search_last.log next to the exe,
// so it is easy to verify which conditions were used and how many hits were found
func (a *App) writeSearchLog() {
	dir := a.exeDir
	if dir == "" {
		return
	}
	p := filepath.Join(dir, "search_last.log")
	var b strings.Builder
	b.WriteString(T("时间：") + time.Now().Format("2006-01-02 15:04:05") + "\r\n")
	b.WriteString(T("版本：") + buildStamp + "\r\n")
	b.WriteString(T("程序：") + filepath.Join(dir, filepath.Base(os.Args[0])) + "\r\n")
	b.WriteString(Tf("关键字：【%s】 长度 %d", a.lastCfg.Keyword, len([]rune(a.lastCfg.Keyword))) + "\r\n")
	b.WriteString(Tf("模式：%s  范围：%s  视图：%s", T(modeItems[a.idexSafe()]), T(scopeItems[a.scopeIdx]), viewNames(a.lastCfg.Views)) + "\r\n")
	b.WriteString(T("命中目标：") + targetNames(a.lastCfg) + "\r\n")
	b.WriteString(Tf("命中总数：%d（项名 %d / 值名 %d / 值数据 %d） 达到上限：%v",
		len(a.results), a.gCount[0], a.gCount[1], a.gCount[2], a.truncated) + "\r\n")
	b.WriteString(Tf("耗时：%.2f 秒  已扫描：%d 个键", a.searchDur.Seconds(), atomic.LoadInt64(&a.scanned)) + "\r\n")
	a.mu.Lock()
	notes := append([]string(nil), a.searchNotes...)
	a.mu.Unlock()
	for _, n := range notes {
		b.WriteString(T("去重：") + n + "\r\n")
	}
	_ = os.WriteFile(p, []byte(b.String()), 0o644)
}

// viewNames turns the WOW64 flag in Views into a readable view name, so the log no longer shows raw values such as [256]
func viewNames(views []uint32) string {
	if len(views) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(views))
	for _, v := range views {
		switch v {
		case KEY_WOW64_64KEY:
			parts = append(parts, T("64 位视图"))
		case KEY_WOW64_32KEY:
			parts = append(parts, T("32 位视图"))
		default:
			parts = append(parts, fmt.Sprintf("0x%X", v))
		}
	}
	return strings.Join(parts, " + ")
}

// idexSafe returns the mode index, falling back to 0 when out of range
func (a *App) idexSafe() int {
	if a.modeIdx < 0 || a.modeIdx >= len(modeItems) {
		return 0
	}
	return a.modeIdx
}

// showNoResult explains the exact conditions when nothing matched and offers a one-click retry with the loosest settings
func (a *App) showNoResult() {
	setTxt(a.hStatus, Tf("未找到匹配项 — %s", a.lastInfo))
	relaxed := a.modeIdx == 0 && chkGet(a.chkKey) && chkGet(a.chkValName) && chkGet(a.chkValData)
	if relaxed {
		msgBox(a.hwnd, T("没有找到匹配项。\n\n本次搜索条件：")+a.lastInfo+
			T("\n\n已经是条件最宽松的搜索（包含匹配 + 键名/值名称/值数据全开）。\n请检查关键字拼写，或换一个更短的关键字再试。"),
			T("未找到匹配项"), MB_OK|MB_ICONINFORMATION|MB_TOPMOST)
		return
	}
	if msgBox(a.hwnd, T("没有找到匹配项。\n\n本次搜索条件：")+a.lastInfo+
		T("\n\n要改成「包含匹配」，并同时搜索「键名 + 值名称 + 值数据」再搜一次吗？"),
		T("未找到匹配项"), MB_YESNO|MB_ICONQUESTION|MB_TOPMOST) == IDYES {
		a.modeIdx = 0
		chkSet(a.chkKey, true)
		chkSet(a.chkValName, true)
		chkSet(a.chkValData, true)
		a.refreshSelectors()
		a.startSearch()
	}
}

// targetNames joins the checked search targets into a readable sentence
func targetNames(cfg Config) string {
	var parts []string
	if cfg.MatchKey {
		parts = append(parts, T("键名"))
	}
	if cfg.MatchValName {
		parts = append(parts, T("值名称"))
	}
	if cfg.MatchValData {
		parts = append(parts, T("值数据"))
	}
	if len(parts) == 0 {
		return T("（未勾选）")
	}
	return strings.Join(parts, " + ")
}

func (a *App) setUIBusy(busy bool) {
	procEnableWindow.Call(a.btnSearch, boolU(busy == false))
	procEnableWindow.Call(a.btnDelete, boolU(busy == false))
	procEnableWindow.Call(a.hSearch, boolU(busy == false))
	procEnableWindow.Call(a.btnStop, boolU(busy))
	// no hive load or unload while a delete is running: unloading would invalidate the offline paths being deleted
	procEnableWindow.Call(a.btnHive, boolU(busy == false))
	// the result set is about to change, so exporting makes no sense and would stack on top of the result dialog
	procEnableWindow.Call(a.btnExport, boolU(busy == false))
}

func boolU(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

func (a *App) updateStatus() {
	n := len(a.results)
	sel := len(a.selIndexes())
	hive := ""
	if a.hiveLoaded {
		hive = T("离线注册表: ") + filepath.Base(a.hivePath) + "  |  "
	}
	if a.searching {
		setTxt(a.hStatus, hive+Tf("搜索中… 已扫描 %d 个键，命中 %d 条", atomic.LoadInt64(&a.scanned), a.hitsTotal()))
	} else if a.deleteBusy() {
		// the backup phase may post no progress at all, so show a hint first that progress messages will replace
		setTxt(a.hStatus, hive+T("正在删除，请稍候…"))
	} else if n > 0 {
		if sel > 0 {
			setTxt(a.hStatus, hive+Tf("共 %d 条结果，已选中 %d 条（双击定位 / 右键操作）", n, sel))
		} else {
			setTxt(a.hStatus, hive+Tf("共 %d 条结果（双击定位 / Ctrl+A 全选 / 右键操作）", n))
		}
	} else {
		if hive != "" {
			setTxt(a.hStatus, hive+T("就绪"))
		} else {
			setTxt(a.hStatus, T("就绪 — 双击结果可定位到注册表，Ctrl+A 全选，右键有菜单"))
		}
	}
}

func (a *App) hitsTotal() int {
	return len(a.results)
}

// ---------- grouping and row mapping (realtime grouping) ----------

var groupNames = []string{"项名命中", "值名命中", "值数据命中"}

func groupRank(r Result) int {
	if r.Kind == "键" {
		return 0
	}
	if r.Hit == "值数据" {
		return 2
	}
	return 1 // value-name hit; unmarked legacy data also lands here
}

// resetGroups clears the grouping state; hidden groups get a title row only once they have results
func (a *App) resetGroups() {
	a.bucket = [3][]int{}
	a.gCount = [3]int{}
	a.shown = [3]bool{}
	for k := range groupNames {
		a.gStart[k] = -1
	}
	a.grouped = true
}

// recalcStarts recomputes the first data row of every visible group from its row count
func (a *App) recalcStarts() {
	row := 0
	for k := range groupNames {
		if !a.shown[k] {
			a.gStart[k] = -1
			continue
		}
		a.gStart[k] = row + 1
		row += 1 + a.gCount[k]
	}
}

// totalRows returns the current row count: title rows of visible groups plus their data rows
func (a *App) totalRows() int {
	n := 0
	for k := range groupNames {
		if a.shown[k] {
			n += 1 + a.gCount[k]
		}
	}
	return n
}

// titleGroup returns the group number when the row is a group title row
func (a *App) titleGroup(row int) (int, bool) {
	for k := range groupNames {
		if a.shown[k] && a.gStart[k] > 0 && row == a.gStart[k]-1 {
			return k, true
		}
	}
	return 0, false
}

// isTitleRow reports whether a row is a group title, which is not selectable and not deletable
func (a *App) isTitleRow(row int) bool {
	_, ok := a.titleGroup(row)
	return ok
}

// rowGroupOf returns the group a data row belongs to
func (a *App) rowGroupOf(row int) (int, bool) {
	for k := range groupNames {
		if !a.shown[k] {
			continue
		}
		if row >= a.gStart[k] && row < a.gStart[k]+a.gCount[k] {
			return k, true
		}
	}
	return 0, false
}

// rowResult maps a list row to a result index; title and empty rows return false
func (a *App) rowResult(row int) (int, bool) {
	k, ok := a.rowGroupOf(row)
	if !ok {
		return 0, false
	}
	off := row - a.gStart[k]
	if off < 0 || off >= len(a.bucket[k]) {
		return 0, false
	}
	i := a.bucket[k][off]
	if i < 0 || i >= len(a.results) {
		return 0, false
	}
	return i, true
}

// appendResult appends a new result to the end of its group, preserving hit order
func (a *App) appendResult(r Result, draw bool) int {
	idx := len(a.results)
	a.results = append(a.results, r)
	a.bucketAdd(r, idx, draw)
	return idx
}

// bucketAdd attaches an existing result (index idx) to its group without appending to results again.
// rebuildGroups must use it, otherwise results are duplicated and every count doubles
func (a *App) bucketAdd(r Result, idx int, draw bool) {
	k := groupRank(r)
	a.bucket[k] = append(a.bucket[k], idx)
	a.gCount[k]++

	if !a.shown[k] {
		// first appearance of a group: re-layout once (at most once per group) so the new group lands in the right position
		a.shown[k] = true
		a.recalcStarts()
		if draw {
			a.rebuildList()
		}
		return
	}

	pos := a.gStart[k] + a.gCount[k] - 1
	for j := k + 1; j < len(groupNames); j++ {
		if a.shown[j] {
			a.gStart[j]++
		}
	}
	if draw && a.hList != 0 {
		listInsertRow(a.hList, pos, idx)
	}
}

// sortAndRebuild is used by end mode: sort by group, path and name, then rebuild the whole list
func (a *App) sortAndRebuild() {
	sort.SliceStable(a.results, func(i, j int) bool {
		ri, rj := groupRank(a.results[i]), groupRank(a.results[j])
		if ri != rj {
			return ri < rj
		}
		if a.results[i].Path != a.results[j].Path {
			return a.results[i].Path < a.results[j].Path
		}
		if a.results[i].Name != a.results[j].Name {
			return a.results[i].Name < a.results[j].Name
		}
		return a.results[i].Wow < a.results[j].Wow
	})
	a.rebuildGroups()
}

// rebuildGroups rebuilds the grouping state and the whole list from results, used after sorting and after deletes
func (a *App) rebuildGroups() {
	a.resetGroups()
	for i, r := range a.results {
		a.bucketAdd(r, i, false)
	}
	a.rebuildList()
}

// rebuildList rebuilds the list from the grouping state: one title row plus the data rows of each visible group
func (a *App) rebuildList() {
	a.sel = nil
	a.selAnchor = -1
	if a.hList == 0 {
		return
	}
	a.recalcStarts()
	listClear(a.hList)
	row := 0
	for k := range groupNames {
		if !a.shown[k] {
			continue
		}
		listInsertRow(a.hList, row, -1)
		row++
		for off := 0; off < a.gCount[k]; off++ {
			listInsertRow(a.hList, row, a.bucket[k][off])
			row++
		}
	}
}

// initGroupedList prepares a search by clearing groups and list; title rows are added when the first result arrives
func (a *App) initGroupedList() {
	a.results = nil
	a.resetGroups()
	a.sel = nil
	a.selAnchor = -1
	if a.hList != 0 {
		listClear(a.hList)
	}
}

func (a *App) flushPending() {
	a.flushPendingChunked(true)
}

// flushPendingChunked moves pending results into the list, at most 2000 rows per round;
// the remainder is requeued, so the UI stays responsive during a search
func (a *App) flushPendingChunked(chunked bool) {
	a.mu.Lock()
	batch := a.pending
	a.pending = nil
	a.mu.Unlock()
	atomic.StoreInt32(&a.addPosted, 0)
	if len(batch) == 0 {
		return
	}
	const flushChunk = 2000
	if chunked && len(batch) > flushChunk {
		rest := append([]Result(nil), batch[flushChunk:]...)
		a.mu.Lock()
		a.pending = append(rest, a.pending...)
		a.mu.Unlock()
		atomic.StoreInt32(&a.addPosted, 1)
		postMsgRetry(a.hwnd, WM_APP_ADD)
		batch = batch[:flushChunk]
	}
	if groupMode == "end" {
		// compatibility mode: nothing is inserted during the search; everything is sorted and rebuilt once it finishes (legacy behavior)
		for _, r := range batch {
			a.appendResult(r, false)
		}
		return
	}
	for _, r := range batch {
		a.appendResult(r, true)
	}
	if a.hList != 0 {
		procInvalidateRect.Call(a.hList, 0, 0) // repaint so the group title count refreshes
	}
}

// ---------- search ----------

func (a *App) readConfig() (Config, error) {
	var cfg Config
	kw := strings.TrimSpace(txt(a.hSearch))
	if kw == "" {
		return cfg, fmt.Errorf("请输入搜索关键字。")
	}
	cfg.Keyword = kw
	cfg.Mode = []string{"contains", "exact", "wildcard", "regex"}[a.modeIdx]
	cfg.MatchKey = chkGet(a.chkKey)
	cfg.MatchValName = chkGet(a.chkValName)
	cfg.MatchValData = chkGet(a.chkValData)
	if !cfg.MatchKey && !cfg.MatchValName && !cfg.MatchValData {
		return cfg, fmt.Errorf("请至少勾选一个搜索目标（键名 / 值名称 / 值数据）。")
	}
	switch a.scopeIdx {
	case 0:
		cfg.Roots = rootList
	case 1:
		cfg.Roots = rootList[:1]
	case 2:
		cfg.Roots = rootList[1:2]
	case 3:
		cfg.Roots = rootList[2:3]
	case 4:
		cfg.Roots = rootList[3:4]
	case 5:
		if !a.hiveLoaded || a.hiveKey == 0 {
			return cfg, fmt.Errorf("请先点「加载离线注册表」挂载一个配置单元文件。")
		}
		cfg.Roots = []RootDef{{
			HKey:  a.hiveKey,
			Name:  "HKEY_LOCAL_MACHINE\\" + HiveSubKey,
			Label: "离线 Hive",
		}}
	}
	switch a.viewIdx {
	case 0:
		cfg.Views = []uint32{KEY_WOW64_64KEY}
	case 1:
		cfg.Views = []uint32{KEY_WOW64_32KEY}
	default:
		cfg.Views = []uint32{KEY_WOW64_64KEY, KEY_WOW64_32KEY}
	}
	cfg.MaxResults = atoi(strings.TrimSpace(txt(a.hMax)))
	if cfg.MaxResults <= 0 {
		cfg.MaxResults = 20000
	}
	if cfg.MaxResults > maxResultsCeiling {
		cfg.MaxResults = maxResultsCeiling
	}
	return cfg, nil
}

// maxResultsCeiling is the hard cap on results: every row lives in memory and a user typing 99999999
// would eat gigabytes, so the value is clamped to 200k
const maxResultsCeiling = 200000

func (a *App) startSearch() {
	if a.searching {
		return
	}
	cfg, err := a.readConfig()
	if err != nil {
		msgBox(a.hwnd, err.Error(), "提示", MB_OK|MB_ICONINFORMATION)
		return
	}
	listClear(a.hList)
	a.initGroupedList()
	a.sel = nil
	a.selAnchor = -1
	a.hits = 0
	a.truncated = false
	atomic.StoreInt64(&a.scanned, 0)
	atomic.StoreInt32(&a.stopFlag, 0)
	a.mu.Lock()
	a.pending = nil
	a.errMsg = ""
	a.mu.Unlock()
	atomic.StoreInt32(&a.addPosted, 0)
	a.searching = true
	a.setUIBusy(true)
	a.updateStatus()
	a.lastInfo = Tf("关键字「%s」，模式 %s，%s，命中位置 %s",
		cfg.Keyword, T(modeItems[a.modeIdx]), T(scopeItems[a.scopeIdx]), targetNames(cfg))
	a.lastCfg = cfg
	a.searchNotes = nil
	a.searchDur = 0
	go func() {
		defer func() {
			if e := recover(); e != nil {
				writeDebug("runSearch panic: " + fmt.Sprint(e) + "\r\n" + string(debug.Stack()))
				// do not touch a.searching here: that field belongs to the UI thread.
				// WM_APP_DONE (posted below) resets it on the UI thread, so the worker never writes it.
				postMsgDone(a.hwnd, 0, 0)
			}
		}()
		a.runSearch(cfg)
	}()
}

func (a *App) runSearch(cfg Config) {
	s, err := NewSearch(cfg, &a.stopFlag, &a.scanned, func(r Result) bool {
		a.mu.Lock()
		a.pending = append(a.pending, r)
		n := len(a.pending)
		a.mu.Unlock()
		// post only on the transition from nothing queued to queued, otherwise thousands of hits would flood the queue
		// the queue holds 10000 messages; once full, WM_APP_DONE is dropped and the UI stays on searching forever
		if n >= 200 && atomic.CompareAndSwapInt32(&a.addPosted, 0, 1) {
			postMsgRetry(a.hwnd, WM_APP_ADD)
		}
		return true
	})
	if err != nil {
		a.mu.Lock()
		a.errMsg = err.Error()
		a.mu.Unlock()
		procPostMessageW.Call(a.hwnd, WM_APP_ERR, 0, 0)
		return
	}
	t0 := time.Now()
	s.Run()
	a.mu.Lock()
	a.searchDur = time.Since(t0)
	a.searchNotes = s.Notes()
	a.mu.Unlock()
	postMsgRetry(a.hwnd, WM_APP_ADD)
	var trunc uintptr
	if s.Truncated() {
		trunc = 1
	}
	postMsgDone(a.hwnd, uintptr(s.Hits()), trunc)
}

// postMsgRetry posts a window message; PostMessage fails when the queue is full (10000),
// so retry and finally fall back to a synchronous SendMessage to make sure WM_APP_DONE is never lost
func postMsgRetry(hwnd, msg uintptr) {
	for i := 0; i < 300; i++ {
		if r, _, _ := procPostMessageW.Call(hwnd, msg, 0, 0); r != 0 {
			return
		}
		time.Sleep(3 * time.Millisecond)
	}
	procSendMessageW.Call(hwnd, msg, 0, 0)
}

// postMsgDone posts the search finished message with the hit count and the truncation flag
func postMsgDone(hwnd, hits, trunc uintptr) {
	for i := 0; i < 300; i++ {
		if r, _, _ := procPostMessageW.Call(hwnd, WM_APP_DONE, hits, trunc); r != 0 {
			return
		}
		time.Sleep(3 * time.Millisecond)
	}
	procSendMessageW.Call(hwnd, WM_APP_DONE, hits, trunc)
}

func (a *App) stopSearch() {
	atomic.StoreInt32(&a.stopFlag, 1)
	setTxt(a.hStatus, T("正在停止…"))
}

// ---------- selection ----------

// busyStatus shows a hint before a synchronous slow operation such as per-key reg.exe backup or export,
// otherwise the window looks frozen
func (a *App) busyStatus(msg string) {
	if a.hStatus != 0 {
		setTxt(a.hStatus, msg)
		procUpdateWindow.Call(a.hwnd)
	}
}

func (a *App) selectedResults() []Result {
	var out []Result
	for _, i := range a.selIndexes() {
		out = append(out, a.results[i])
	}
	return out
}

// listSubProcPtr is the list control subclass procedure: self-managed selection, context menu and Ctrl+A fallback
// (LVM_SETITEMSTATE and NM_RCLICK do not work in this environment, so both are handled inside the control procedure)
var listSubProcPtr = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case WM_LBUTTONDOWN:
		if app.deleteBusy() {
			return 0 // the selection must stay frozen while a delete runs, otherwise row numbers no longer match
		}
		app.onListClick(lp)
		return 0
	case WM_LBUTTONDBLCLK:
		if app.deleteBusy() {
			return 0
		}
		app.locateSelected()
		return 0
	case WM_RBUTTONDOWN:
		if app.deleteBusy() {
			return 0
		}
		x := int(int16(lp & 0xFFFF))
		y := int(int16((lp >> 16) & 0xFFFF))
		app.showMenuAt(listHitTest(hwnd, x, y))
		return 0
	case WM_KEYDOWN:
		if app.deleteBusy() {
			return 0
		}
		if wp == 0x41 && keyDown(VK_CONTROL) {
			app.selectAll()
			return 0
		}
	}
	return callOldProc(app.oldListProc, hwnd, msg, wp, lp)
})

// onListClick handles list clicks: single select, Ctrl toggle and Shift range
func (a *App) onListClick(lp uintptr) {
	x := int(int16(lp & 0xFFFF))
	y := int(int16((lp >> 16) & 0xFFFF))
	n := listCount(a.hList)
	idx := listHitTest(a.hList, x, y)
	if a.isTitleRow(idx) {
		idx = -1 // clicking a group title behaves like clicking empty space
	}
	ctrl := keyDown(VK_CONTROL)
	shift := keyDown(VK_SHIFT)

	if a.sel == nil {
		a.sel = map[int]bool{}
	}
	if idx < 0 || idx >= n {
		if !ctrl && !shift {
			a.sel = map[int]bool{}
		}
	} else if shift && a.selAnchor >= 0 && a.selAnchor < n {
		lo, hi := a.selAnchor, idx
		if lo > hi {
			lo, hi = hi, lo
		}
		a.sel = map[int]bool{}
		for i := lo; i <= hi; i++ {
			a.sel[i] = true
		}
	} else if ctrl {
		if a.sel[idx] {
			delete(a.sel, idx)
		} else {
			a.sel[idx] = true
		}
		a.selAnchor = idx
	} else {
		a.sel = map[int]bool{idx: true}
		a.selAnchor = idx
	}
	procInvalidateRect.Call(a.hList, 0, 1)
	a.updateStatus()
}

// selectAll selects every row currently shown in the list
func (a *App) selectAll() {
	n := listCount(a.hList)
	if n == 0 {
		return
	}
	procSetFocus.Call(a.hList)
	a.sel = map[int]bool{}
	for i := 0; i < n; i++ {
		if a.isTitleRow(i) {
			continue
		}
		a.sel[i] = true
	}
	a.selAnchor = 0
	procInvalidateRect.Call(a.hList, 0, 1)
	a.updateStatus()
}

// selIndexes returns the result indexes of the selected rows in ascending order, excluding group title rows
func (a *App) selIndexes() []int {
	out := make([]int, 0, len(a.sel))
	for row := range a.sel {
		i, ok := a.rowResult(row)
		if ok {
			out = append(out, i)
		}
	}
	sort.Ints(out)
	return out
}

// showMenuAt pops the list context menu at the mouse position; idx is the hit row, -1 means empty space
func (a *App) showMenuAt(idx int) {
	if a.sel == nil {
		a.sel = map[int]bool{}
	}
	if a.isTitleRow(idx) {
		idx = -1
	}
	if idx >= 0 && idx < listCount(a.hList) && !a.sel[idx] {
		a.sel = map[int]bool{idx: true}
		a.selAnchor = idx
		procInvalidateRect.Call(a.hList, 0, 1)
		a.updateStatus()
	}
	if len(a.selIndexes()) == 0 {
		return
	}

	// the menu depends on what is selected:
	// a key row offers only delete whole key, since deleting a key always removes its subkeys and values;
	// a value row offers delete this value only or delete the whole key it belongs to
	sel := a.selIndexes()
	hasKey, hasVal := false, false
	for _, i := range sel {
		if i >= 0 && i < len(a.results) {
			if a.results[i].Kind == "键" {
				hasKey = true
			} else {
				hasVal = true
			}
		}
	}
	labels := []string{"定位到注册表", "导出"}
	cmds := []int{idMenuLocate, idMenuExport}
	switch {
	case hasKey && hasVal:
		labels = append(labels, "-", "删除选中的值（保留所在项）", "删除选中的整项（含子键与值）")
		cmds = append(cmds, 0, idMenuDeleteVal, idMenuDeleteKey)
	case hasVal:
		labels = append(labels, "删除此值", "删除本项所在整项（含子键与值）")
		cmds = append(cmds, idMenuDeleteVal, idMenuDeleteKey)
	default:
		labels = append(labels, "删除本项（含子键与值）")
		cmds = append(cmds, idMenuDelete)
	}
	cmd := popupMenu(a.hwnd, labels, cmds)
	switch cmd {
	case idMenuLocate:
		a.locateSelected()
	case idMenuExport:
		a.exportMenu()
	case idMenuDeleteVal:
		a.doDeleteValuesOnly()
	case idMenuDeleteKey:
		a.deleteOwnerKey()
	case idMenuDelete:
		a.doDelete()
	}
}

// showContextMenu handles NM_RCLICK, which some environments do deliver here
func (a *App) showContextMenu(lp uintptr) {
	nia := (*NMITEMACTIVATE)(unsafe.Pointer(lp))
	a.showMenuAt(int(nia.IItem))
}

// pickBackupDir chooses the output directory for export and backup
func (a *App) pickBackupDir() {
	cur := a.backupDir
	if cur == "" {
		cur = a.exeDir
	}
	d := pickFolder(a.hwnd, T("选择输出目录（导出的 CSV 与删除备份都存放在这里）"), cur)
	if d == "" {
		return
	}
	a.backupDir = d
	setTxt(a.hStatus, Tf("输出目录：%s", d))
}

func (a *App) locateSelected() {
	sel := a.selectedResults()
	if len(sel) == 0 {
		return
	}
	// a value hit is located at its owning key; regedit cannot select a single value, but the value is visible in the right pane once the key is selected
	r := sel[0]
	LocateInRegedit(r.Path, r.Wow)
	if r.Kind == "值" {
		nm := r.Name
		if nm == "" {
			nm = T("(默认)")
		}
		setTxt(a.hStatus, Tf("已定位到该值所属的键：%s（值 %s 在右侧面板）", r.Path, nm))
	} else {
		setTxt(a.hStatus, Tf("已在注册表中定位：%s", r.Path))
	}
}

// ---------- export ----------

// exportMenu opens the system save dialog; the format is chosen there (CSV table or REG registry file)
// deleteOwnerKey deletes the entire key a selected row belongs to, including all subkeys and values.
// It covers the case where a value was deleted but the key still holds other data and should be cleaned up as well.
func (a *App) deleteOwnerKey() {
	if a.deleteBusy() {
		msgBox(a.hwnd, T("上一批删除还在进行中，请等它结束，或先点「停止」。"), T("提示"), MB_OK|MB_ICONINFORMATION)
		return
	}
	if a.searching {
		msgBox(a.hwnd, "请先停止搜索再执行删除。", "提示", MB_OK|MB_ICONINFORMATION)
		return
	}
	rows := a.selIndexes()
	if len(rows) == 0 {
		msgBox(a.hwnd, "请先在结果列表中选中一行（值或键都行，删除的是它所在的那条键）。", "提示", MB_OK|MB_ICONINFORMATION)
		return
	}
	// collect the de-duplicated target keys; with a multi-selection, every selected entry contributes its owning key
	type owner struct {
		path string
		wow  uint32
	}
	var owners []owner
	seen := map[string]bool{}
	for _, i := range rows {
		if i < 0 || i >= len(a.results) {
			continue
		}
		r := a.results[i]
		if r.Path == "" {
			continue
		}
		k := strings.ToLower(r.Path) + "|" + fmt.Sprint(r.Wow)
		if seen[k] {
			continue
		}
		seen[k] = true
		owners = append(owners, owner{path: r.Path, wow: r.Wow})
	}
	if len(owners) == 0 {
		msgBox(a.hwnd, "选中项无法对应到结果数据，请重新搜索后再试。", "提示", MB_OK|MB_ICONINFORMATION)
		return
	}

	showN := len(owners)
	if showN > 5 {
		showN = 5
	}
	subsTotal, valsTotal := 0, 0
	var lines []string
	for i, o := range owners {
		subs, vals := countKey(o.path, o.wow)
		if subs > 0 {
			subsTotal += subs
		}
		if vals > 0 {
			valsTotal += vals
		}
		if i < showN {
			lines = append(lines, "  "+o.path)
		}
	}
	desc := strings.Join(lines, "\n")
	if len(owners) > showN {
		desc += Tf("\n  …（另有 %d 个）", len(owners)-showN)
	}
	desc += Tf("\n\n合计 %d 个子键、%d 个值。", subsTotal, valsTotal)
	if hasValSel(a.results, rows) {
		desc += T("\n（选中项含值，删除的是这些值所在的整项）")
	}
	if msgBox(a.hwnd, Tf("将删除 %d 个整项，连同其下所有子键和值，不可撤销%s：\n\n%s\n\n确定继续？",
		len(owners), backupTag(), desc),
		T("删除整项"), MB_YESNO|MB_ICONWARNING|MB_TOPMOST|MB_DEFBUTTON2) != IDYES {
		setTxt(a.hStatus, T("已取消删除"))
		return
	}

	dirBase := a.exeDir
	if a.backupDir != "" {
		dirBase = a.backupDir
	}
	var targets []Result
	for _, ow := range owners {
		targets = append(targets, Result{Kind: "键", Path: ow.path, Wow: ow.wow})
	}
	o := &delOutcome{owners: targets, ownerMode: true, dirBase: dirBase,
		backup: chkGet(a.chkBackup), force: chkGet(a.chkForce)}
	if !o.backup {
		o.dir = logDirFor(dirBase)
	}
	a.runDeleteAsync(o, func(tick func(done, total int)) {
		a.execOwnerDelete(o, tick)
	})
}

// execOwnerDelete runs in the background: back up, delete each whole key, then verify it is really gone
func (a *App) execOwnerDelete(o *delOutcome, tick func(done, total int)) {
	if o.backup {
		d, _, err, aborted := BackupTargetsEx(o.owners, o.dirBase, func(done, total int) bool {
			procPostMessageW.Call(a.hwnd, WM_APP_BAKPROG, uintptr(done), uintptr(total))
			return atomic.LoadInt32(&a.delStop) == 0
		})
		o.dir = d
		if err != nil {
			o.err = err
			return
		}
		if aborted {
			o.cancelled = true
			return
		}
	}
	total := len(o.owners)
	for i, ow := range o.owners {
		code, t := deleteKeyForce(ow.Path, ow.Wow, o.force)
		if t {
			o.took = true
		}
		if code == 0 {
			o.ok++
		} else {
			o.fail++
			if len(o.failInfo) < 5 {
				o.failInfo = append(o.failInfo, "  "+ow.Path+" → "+errText(code))
			}
		}
		o.doneN = i + 1
		tick(i+1, total)
		if atomic.LoadInt32(&a.delStop) != 0 {
			o.cancelled = true
			break
		}
	}
	// same rule as batch delete: only an explicit not found from the system counts as deleted.
	// When a key cannot be opened because of permissions, keyIsEmpty wrongly reports it as deleted, so the row disappears without actually being removed.
	for _, ow := range o.owners {
		if keyGone(ow.Path, ow.Wow) {
			o.goneKeys = append(o.goneKeys, ow)
		}
	}
}

// finishOwnerDelete returns to the UI thread: drop the confirmed keys from the list and show the outcome
func (a *App) finishOwnerDelete(o *delOutcome) {
	if o.err != nil {
		msgBox(a.hwnd, T("备份失败，已中止删除，注册表未做任何改动。\n\n")+o.err.Error(), T("已中止"), MB_OK|MB_ICONERROR)
		a.updateStatus()
		return
	}
	okN, failN, took := o.ok, o.fail, o.took
	failInfo := o.failInfo
	if len(o.goneKeys) > 0 {
		kept := make([]Result, 0, len(a.results))
		for _, x := range a.results {
			hit := false
			for _, g := range o.goneKeys {
				if strings.EqualFold(x.Path, g.Path) || strings.HasPrefix(strings.ToLower(x.Path), strings.ToLower(g.Path)+`\`) {
					hit = true
					break
				}
			}
			if hit {
				continue
			}
			kept = append(kept, x)
		}
		a.mu.Lock()
		a.results = kept
		a.mu.Unlock()
		a.sel = map[int]bool{}
		a.rebuildGroups()
		a.updateStatus()
	}

	var info string
	if o.cancelled {
		info = Tf("已停止删除：共 %d 个整项，处理了 %d 个（成功 %d，失败 %d），其余 %d 个没有被处理。",
			len(o.owners), o.doneN, okN, failN, len(o.owners)-o.doneN)
	} else {
		info = Tf("删除整项%s：成功 %d，失败 %d。", takeTag(took), okN, failN)
	}
	if failN > 0 {
		info += T("\n\n失败明细：\n") + strings.Join(failInfo, "\n")
		if g := guardRunning(); g != "" {
			info += Tf("\n\n检测到 %s 正在运行：其自我保护会在驱动层拦截这类删除（甚至返回成功却不生效）。请关闭其自我保护，或进安全模式后再删。", g)
		}
	}
	if o.backup {
		info += T("\n\n备份目录：\n") + o.dir
	}
	msgBox(a.hwnd, info, T("删除整项"), MB_OK|MB_ICONINFORMATION|MB_TOPMOST)
}

// hasValSel reports whether the selection contains any value entry
func hasValSel(results []Result, rows []int) bool {
	for _, i := range rows {
		if i >= 0 && i < len(results) && results[i].Kind != "键" {
			return true
		}
	}
	return false
}

// backupTag describes the backup state inside the delete confirmation dialog
func backupTag() string {
	if chkGet(app.chkBackup) {
		return T("（删除前会自动备份）")
	}
	return T("（当前已关闭“删除前备份”，删除后无法恢复）")
}

// exportMenu opens the system save dialog; the type defaults to REG and can be switched to CSV
func (a *App) exportMenu() {
	a.exportFile(true)
}

func (a *App) exportFile(toReg bool) {
	rows := a.selIndexes()
	if len(rows) == 0 {
		for i := 0; i < len(a.results); i++ {
			rows = append(rows, i)
		}
	}
	if len(rows) == 0 {
		msgBox(a.hwnd, T("没有可导出的结果。"), T("提示"), MB_OK|MB_ICONINFORMATION)
		return
	}
	var sel []Result
	for _, i := range rows {
		if i >= 0 && i < len(a.results) {
			sel = append(sel, a.results[i])
		}
	}
	if len(sel) == 0 {
		msgBox(a.hwnd, T("没有可导出的结果。"), T("提示"), MB_OK|MB_ICONINFORMATION)
		return
	}

	outDir := a.exeDir
	if a.backupDir != "" {
		outDir = a.backupDir
	}
	ts := time.Now().Format("20060102_150405")
	var def string
	var filters []string
	title := T("导出搜索结果（保存类型默认 REG，可另选 CSV）")
	if toReg {
		def = "regfind_" + ts + ".reg"
		filters = []string{T("注册表文件 (*.reg)"), "*.reg", T("CSV 表格 (*.csv)"), "*.csv"}
		title = T("导出搜索结果（.reg 可双击导入还原）")
	} else {
		def = "regfind_" + ts + ".csv"
		filters = []string{T("CSV 表格 (*.csv)"), "*.csv", T("注册表文件 (*.reg)"), "*.reg"}
	}
	defExt := "csv"
	if toReg {
		defExt = "reg"
	}
	path, fi := pickSaveFile(a.hwnd, title, filters, def, defExt, outDir)
	if path == "" {
		return
	}

	low := strings.ToLower(path)
	switch {
	case strings.HasSuffix(low, ".reg"):
		toReg = true
	case strings.HasSuffix(low, ".csv"):
		toReg = false
	case fi == 1:
		// the first filter entry is the current format
	case fi == 2:
		toReg = !toReg
	}

	if toReg {
		if !strings.HasSuffix(low, ".reg") {
			path += ".reg"
		}
		a.busyStatus(Tf("正在导出 %d 条结果（每个键调用一次 reg.exe，条目多时需要稍等）…", len(sel)))
		okN, failN, err := exportREGFile(sel, path)
		if err != nil {
			msgBox(a.hwnd, T("导出失败：")+err.Error(), T("错误"), MB_OK|MB_ICONERROR)
			return
		}
		tip := Tf("已导出 %d 个键为 .reg：\n%s\n\n双击该文件即可导入还原（regedit 会弹一次确认）。", okN, path)
		if failN > 0 {
			tip += Tf("\n\n另有 %d 项导出失败（多半是权限不足，请以管理员运行）。", failN)
		}
		msgBox(a.hwnd, tip, T("完成"), MB_OK|MB_ICONINFORMATION)
		setTxt(a.hStatus, Tf("已导出 .reg：%s", path))
		return
	}

	if !strings.HasSuffix(low, ".csv") {
		path += ".csv"
	}
	if n, err := exportCSVFile(sel, path); err != nil {
		msgBox(a.hwnd, T("导出失败：")+err.Error(), T("错误"), MB_OK|MB_ICONERROR)
		return
	} else {
		msgBox(a.hwnd, Tf("已导出 %d 条：\n%s", n, path), T("完成"), MB_OK|MB_ICONINFORMATION)
	}
	setTxt(a.hStatus, Tf("已导出 CSV：%s", path))
}

// exportCSVFile writes CSV with a BOM so Excel shows Chinese correctly and returns the number of rows written
func exportCSVFile(sel []Result, path string) (int, error) {
	fh, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer fh.Close()
	if _, err := fh.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return 0, err
	}
	cw := csv.NewWriter(fh)
	// the extra column stays last so anyone reading the first six columns by index keeps working
	if err := cw.Write([]string{T("类型"), T("路径"), T("名称"), T("数据类型"), T("数据"), T("最后写入"), T("实际存储")}); err != nil {
		return 0, err
	}
	storeCache := map[string][]string{}
	for _, r := range sel {
		row := []string{T(r.Kind), r.Path, cellName(r), r.Type, r.Data, r.Time, strings.Join(hkcrStoreLabels(r, storeCache), " + ")}
		if err := cw.Write(row); err != nil {
			return 0, err
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return 0, err
	}
	return len(sel), nil
}

// exportREGFile de-duplicates the selection by owning key and view, then writes one .reg file (UTF-16LE, importable by regedit)
func exportREGFile(sel []Result, dest string) (int, int, error) {
	type keyRef struct {
		path string
		wow  uint32
	}
	var keys []keyRef
	seen := map[string]bool{}
	for _, r := range sel {
		kp := r.Path
		if kp == "" {
			continue
		}
		k := strings.ToLower(kp) + fmt.Sprintf("|%x", r.Wow)
		if seen[k] {
			continue
		}
		seen[k] = true
		keys = append(keys, keyRef{kp, r.Wow})
	}
	if len(keys) == 0 {
		return 0, 0, errors.New(T("没有可导出的键路径"))
	}

	tmpDir, err := os.MkdirTemp("", "regfindexport")
	if err != nil {
		return 0, 0, err
	}
	defer os.RemoveAll(tmpDir)

	okN, failN := 0, 0
	out := []string{"Windows Registry Editor Version 5.00"}
	for i, kr := range keys {
		tf := filepath.Join(tmpDir, fmt.Sprintf("%03d.reg", i))
		if err := exportKey(kr.path, tf, kr.wow); err != nil {
			failN++
			continue
		}
		b, err := os.ReadFile(tf)
		if err != nil {
			failN++
			continue
		}
		lines := regFileBody(b)
		if len(lines) == 0 {
			failN++
			continue
		}
		okN++
		out = append(out, "")
		out = append(out, lines...)
	}
	if okN == 0 {
		return 0, failN, errors.New(T("所有键都导出失败（多半是权限不足，请以管理员身份运行）"))
	}
	if err := writeUTF16LEFile(dest, out); err != nil {
		return okN, failN, err
	}
	return okN, failN, nil
}

// regFileBody reads the UTF-16LE file produced by reg export and strips the BOM and the two header lines
func regFileBody(b []byte) []string {
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		b = b[2:]
	}
	n := len(b) / 2
	u := make([]uint16, n)
	for i := 0; i < n; i++ {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	s := string(utf16.Decode(u))
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if len(lines) > 0 && strings.Contains(lines[0], "Windows Registry Editor") {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// writeUTF16LEFile writes UTF-16LE with a BOM, the only encoding regedit reliably accepts
func writeUTF16LEFile(path string, lines []string) error {
	s := strings.Join(lines, "\r\n") + "\r\n"
	u := utf16.Encode([]rune(s))
	buf := make([]byte, 2+len(u)*2)
	buf[0], buf[1] = 0xFF, 0xFE
	for i, c := range u {
		buf[2+2*i] = byte(c)
		buf[3+2*i] = byte(c >> 8)
	}
	return os.WriteFile(path, buf, 0o644)
}

// toggleHive loads or unloads an offline registry hive, for WinPE and offline system disks
func (a *App) toggleHive() {
	if a.deleteBusy() {
		msgBox(a.hwnd, T("删除还在进行中，请等它结束再操作离线注册表。"), T("提示"), MB_OK|MB_ICONINFORMATION)
		return
	}
	if a.searching {
		msgBox(a.hwnd, "请先停止搜索。", "提示", MB_OK|MB_ICONINFORMATION)
		return
	}
	if a.hiveLoaded {
		regClose(a.hiveKey)
		a.hiveKey = 0
		if err := UnloadHive(); err != nil {
			msgBox(a.hwnd, err.Error(), "卸载失败", MB_OK|MB_ICONERROR)
		}
		a.hiveLoaded = false
		a.hivePath = ""
		setTxt(a.btnHive, T("加载离线注册表"))
		chkSet(a.chkForce, true)
		a.scopeIdx = 0
		a.refreshSelectors()
		a.updateStatus()
		return
	}
	f := pickFile(a.hwnd, T("选择注册表配置单元文件（如 SYSTEM、SOFTWARE、NTUSER.DAT）"),
		[]string{T("注册表配置单元 (*.hive;*.dat;SOFTWARE;SYSTEM;*)"), "*.hive;*.dat;SOFTWARE;SYSTEM;*.*",
			T("所有文件 (*.*)"), "*.*"},
		"")
	if f == "" {
		return
	}
	lower := strings.ToLower(f)
	if strings.HasSuffix(lower, ".reg") {
		msgBox(a.hwnd, "这是 .reg 文本导出文件，不是配置单元。\n\n请选择 Windows 的 hive 文件，例如：\n  Windows\\System32\\config\\SOFTWARE\n  Windows\\System32\\config\\SYSTEM\n  用户目录\\NTUSER.DAT\n\n（扩展名可能是 .hive，也可能没有扩展名，直接从文件对话框选「所有文件」即可）", "文件类型不对", MB_OK|MB_ICONWARNING)
		return
	}
	a.loadHiveFile(f)
}

// loadHiveFile mounts the given hive file and switches the search scope to it
func (a *App) loadHiveFile(f string) {
	if logs := hiveLogSiblings(f); len(logs) > 0 {
		tip := Tf("这个 hive 旁边还有日志文件：%s\n\n说明它没有被原系统正常卸载。原系统下次加载时会回放这些日志，在这里做的修改可能被回滚，或让 hive 变得不一致。\n\n建议先复制一份这个 hive 再动手，或者回到原系统正常关机后再操作。\n\n仍然继续加载吗？", strings.Join(logs, ", "))
		if msgBox(a.hwnd, tip, T("离线注册表带有未回放的日志"), MB_YESNO|MB_ICONWARNING|MB_TOPMOST|MB_DEFBUTTON2) != IDYES {
			return
		}
	}
	h, err := LoadHive(f)
	if err != nil {
		msgBox(a.hwnd, T("加载失败：\n")+err.Error()+T("\n\n提示：\n1) WinPE 下请确认该 hive 的 .LOG 文件在同一目录\n2) 若系统正在运行，先在其他系统/PE 中操作，避免文件被占用"), T("加载失败"), MB_OK|MB_ICONERROR)
		return
	}
	a.hiveLoaded = true
	a.hiveKey = h
	a.hivePath = f
	setTxt(a.btnHive, T("卸载注册表"))
	a.scopeIdx = 5
	a.refreshSelectors()
	a.updateStatus()
}

// ---------- delete ----------

// delOutcome holds the full result of one delete job: the background thread fills it, the UI thread consumes it.
// Backup and deletion both run in the background, so the window only refreshes progress and wraps up,
// which keeps it from turning gray or showing not responding during large batches.
type delOutcome struct {
	sel       []Result
	selIdx    []int
	owners    []Result // target keys for the context-menu delete whole key mode
	ownerMode bool
	dirBase   string
	dir       string
	files     []string
	backup    bool
	force     bool
	cascade   bool
	ok, fail  int
	doneN     int // entries actually processed, less than the total when stopped early
	flags     []bool
	logs      []string
	failInfo  []string
	goneKeys  []Result // keys confirmed gone after delete whole key
	err       error
	cancelled bool
	took      bool
}

func (a *App) deleteBusy() bool { return atomic.LoadInt32(&a.deleting) != 0 }

// runDeleteAsync runs work in the background and posts WM_APP_DELDONE when it finishes.
// tick is called by the worker and posts WM_APP_DELPROG for progress after throttling.
func (a *App) runDeleteAsync(o *delOutcome, work func(tick func(done, total int))) {
	atomic.StoreInt32(&a.delStop, 0)
	atomic.StoreInt32(&a.deleting, 1)
	a.setUIBusy(true)
	a.updateStatus()
	var lastPost time.Time
	tick := func(done, total int) {
		if done < total && time.Since(lastPost) < 80*time.Millisecond {
			return
		}
		lastPost = time.Now()
		procPostMessageW.Call(a.hwnd, WM_APP_DELPROG, uintptr(done), uintptr(total))
	}
	go func() {
		defer func() {
			if e := recover(); e != nil {
				writeDebug("delete panic: " + fmt.Sprint(e) + "\r\n" + string(debug.Stack()))
			}
			atomic.StoreInt32(&a.deleting, 0)
			a.delMu.Lock()
			a.delRes = o
			a.delMu.Unlock()
			postMsgRetry(a.hwnd, WM_APP_DELDONE)
		}()
		work(tick)
	}()
}

// stopDelete requests a stop: the entry in flight is finished, the remaining entries are left untouched
func (a *App) stopDelete() {
	if !a.deleteBusy() {
		return
	}
	atomic.StoreInt32(&a.delStop, 1)
	setTxt(a.hStatus, T("正在停止删除…（当前这一条处理完就停）"))
}

// execBatchDelete runs in the background: back up, delete one by one, write the log
func (a *App) execBatchDelete(o *delOutcome, tick func(done, total int)) {
	if o.backup {
		d, fs, err, aborted := BackupTargetsEx(o.sel, o.dirBase, func(done, total int) bool {
			procPostMessageW.Call(a.hwnd, WM_APP_BAKPROG, uintptr(done), uintptr(total))
			return atomic.LoadInt32(&a.delStop) == 0
		})
		o.dir = d
		if err != nil {
			o.err = err
			return
		}
		o.files = fs
		if aborted {
			o.cancelled = true
			a.writeDeleteLog(o)
			return
		}
	}
	o.ok, o.fail, o.flags, o.logs = DeleteResultsWithProgress(o.sel, o.force, o.cascade,
		func(done, total int, r Result) bool {
			o.doneN = done
			tick(done, total)
			return atomic.LoadInt32(&a.delStop) == 0
		})
	if atomic.LoadInt32(&a.delStop) != 0 {
		o.cancelled = true
	}
	a.writeDeleteLog(o)
}

// logDirFor builds the log directory for this run, next to the program when possible,
// falling back to the system temp directory when that fails, for example when the program sits in a read-only folder,
// so the path shown in the result dialog always exists
func logDirFor(base string) string {
	dir := filepath.Join(base, "Delete_"+time.Now().Format("20060102_150405"))
	if err := os.MkdirAll(dir, 0o755); err == nil {
		return dir
	}
	dir = filepath.Join(os.TempDir(), "RegeditSearch_Delete_"+time.Now().Format("20060102_150405"))
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

// writeDeleteLog writes delete_log.txt
func (a *App) writeDeleteLog(o *delOutcome) {
	if o.dir == "" {
		return
	}
	lf, e := os.Create(filepath.Join(o.dir, "delete_log.txt"))
	if e != nil {
		return
	}
	lf.WriteString(T("时间：") + time.Now().Format("2006-01-02 15:04:05") + "\r\n")
	lf.WriteString(Tf("成功 %d，失败 %d", o.ok, o.fail) + "\r\n")
	if o.cancelled {
		lf.WriteString(T("已停止：删除被用户中途取消，未处理的条目保持原样。") + "\r\n")
	}
	lf.WriteString("\r\n")
	for _, l := range o.logs {
		lf.WriteString(l + "\r\n")
	}
	lf.Close()
}

func (a *App) doDelete() {
	a.doDeleteCore(false)
}

// doDeleteValuesOnly deletes only the selected values and keeps their keys, for the delete this value menu item
func (a *App) doDeleteValuesOnly() {
	a.doDeleteCore(true)
}

// doDeleteCore deletes the selected entries; with onlyVals set it deletes values only, ignores key entries and removes no empty keys
func (a *App) doDeleteCore(onlyVals bool) {
	if a.deleteBusy() {
		msgBox(a.hwnd, T("上一批删除还在进行中，请等它结束，或先点「停止」。"), T("提示"), MB_OK|MB_ICONINFORMATION)
		return
	}
	if a.searching {
		msgBox(a.hwnd, T("请先停止搜索再执行删除。"), T("提示"), MB_OK|MB_ICONINFORMATION)
		return
	}
	rows := a.selIndexes()
	if len(rows) == 0 {
		msgBox(a.hwnd, T("请先在结果列表中选中要删除的条目（可按住 Ctrl / Shift 多选，Ctrl+A 全选）。"), T("提示"), MB_OK|MB_ICONINFORMATION)
		return
	}
	var sel []Result
	var selIdx []int
	for _, i := range rows {
		if i >= 0 && i < len(a.results) {
			if onlyVals && a.results[i].Kind == "键" {
				continue
			}
			sel = append(sel, a.results[i])
			selIdx = append(selIdx, i)
		}
	}
	if len(sel) == 0 {
		if onlyVals {
			msgBox(a.hwnd, T("选中项里没有可删除的“值”。"), T("提示"), MB_OK|MB_ICONINFORMATION)
		} else {
			msgBox(a.hwnd, T("选中项无法对应到结果数据，请重新搜索后再试。"), T("提示"), MB_OK|MB_ICONINFORMATION)
		}
		return
	}

	kn, vn := 0, 0
	for _, r := range sel {
		if r.Kind == "键" {
			kn++
		} else {
			vn++
		}
	}
	doBackup := chkGet(a.chkBackup)

	tip := Tf("将删除 %d 条选中内容（键 %d 条、值 %d 条）。", len(sel), kn, vn)
	if onlyVals {
		tip = Tf("将删除 %d 个值，其所属项保留（不会连带删项）。", vn)
	} else if vn > 0 {
		tip += T("\n删空的值所属项会一并删除。")
	}
	if doBackup {
		tip += T("\n\n删除前会自动备份，但注册表改动本身不可撤销。确定删除？")
	} else {
		tip += T("\n\n当前已关闭“删除前备份”，删除后无法恢复。确定删除？")
	}
	if msgBox(a.hwnd, tip, T("确认删除"), MB_YESNO|MB_ICONWARNING|MB_TOPMOST|MB_DEFBUTTON2) != IDYES {
		setTxt(a.hStatus, T("已取消删除"))
		return
	}

	dirBase := a.exeDir
	if a.backupDir != "" {
		dirBase = a.backupDir
	}
	o := &delOutcome{
		sel: sel, selIdx: selIdx, dirBase: dirBase,
		backup: doBackup, force: chkGet(a.chkForce), cascade: !onlyVals,
	}
	if !doBackup {
		o.dir = logDirFor(dirBase)
	}
	// backup and per-entry deletion run in the background, so this returns immediately and the UI stays interactive
	a.runDeleteAsync(o, func(tick func(done, total int)) {
		a.execBatchDelete(o, tick)
	})
}

// finishBatchDelete returns to the UI thread: remove deleted rows, refresh the status bar, show the summary
func (a *App) finishBatchDelete(o *delOutcome) {
	if o.err != nil {
		msgBox(a.hwnd, T("备份失败，已中止删除，注册表未做任何改动。\n\n")+o.err.Error(), T("已中止"), MB_OK|MB_ICONERROR)
		a.updateStatus()
		return
	}
	sel, selIdx, flags, logLines := o.sel, o.selIdx, o.flags, o.logs
	okN, failN := o.ok, o.fail
	processed := o.doneN
	if processed > len(sel) {
		processed = len(sel)
	}
	dir, files := o.dir, o.files

	// remove successfully deleted entries from the result set and rebuild the list so row numbers and result indexes stay in sync
	drop := map[int]bool{}
	for i := range selIdx {
		if i < len(flags) && flags[i] {
			drop[selIdx[i]] = true
		}
	}
	// if deleting a value also removed its key, drop the other rows with the same path (the key row and the remaining values),
	// so no phantom row is left behind after a delete.
	// This must use keyGone rather than keyIsEmpty: a key that cannot be opened (access denied) still exists
	// and must not be treated as deleted, otherwise failed entries also vanish from the list and everything looks cleanly deleted.
	touched := map[string]uint32{}
	for _, r := range sel {
		touched[r.Path] = r.Wow
	}
	for i, r := range a.results {
		if drop[i] {
			continue
		}
		if wow, ok := touched[r.Path]; ok && keyGone(r.Path, wow) {
			drop[i] = true
		}
	}
	if len(drop) > 0 {
		kept := make([]Result, 0, len(a.results))
		for i, r := range a.results {
			if !drop[i] {
				kept = append(kept, r)
			}
		}
		a.results = kept
		a.rebuildGroups()
	}
	a.updateStatus()
	if o.cancelled {
		setTxt(a.hStatus, Tf("已停止删除：处理了 %d 条，成功 %d 条，失败 %d 条——其余 %d 条未动", processed, okN, failN, len(sel)-processed))
	} else if failN > 0 {
		setTxt(a.hStatus, Tf("删除完成：成功 %d 条，失败 %d 条——没删掉的仍留在列表里", okN, failN))
	} else if okN > 0 {
		setTxt(a.hStatus, Tf("删除完成：成功 %d 条", okN))
	}

	var info string
	if o.cancelled {
		info = Tf("已停止删除：共 %d 条，处理了 %d 条（成功 %d，失败 %d），其余 %d 条没有被处理，仍在结果列表里。\n",
			len(sel), processed, okN, failN, len(sel)-processed)
	} else {
		info = Tf("删除完成：成功 %d，失败 %d。\n", okN, failN)
	}
	if failN > 0 {
		info += Tf("\n注意：有 %d 条没删掉，它们仍然留在结果列表里（不会消失），可以再执行一次或先处理下面的原因。\n", failN)
	}
	var doneList []string
	hasVal, hasKey := false, false
	for i, r := range sel {
		if i < len(flags) && flags[i] {
			if len(doneList) < 6 {
				doneList = append(doneList, describeResult(r))
			}
			if r.Kind == "值" {
				hasVal = true
			} else {
				hasKey = true
			}
		}
	}
	if len(doneList) > 0 {
		info += T("\n已删除的对象：\n· ") + strings.Join(doneList, "\n· ")
		if okN > len(doneList) {
			info += Tf("\n· …（其余 %d 项见日志）", okN-len(doneList))
		}
		info += "\n"
	}
	if hasVal && !hasKey {
		keyLeft := false
		for _, r := range sel {
			if !keyGone(r.Path, r.Wow) {
				keyLeft = true
				break
			}
		}
		if keyLeft {
			info += T("\n说明：本次只删掉了值；它所属的键里还有其它值或子键，所以键仍然保留。若要把整个键一起删掉，请选中类型为「键」的那一行再删除。\n")
		} else {
			info += T("\n该值所属的键已无其它内容，已连同空键一并删除。\n")
		}
	}

	if o.backup {
		info += Tf("备份目录：\n%s\n备份文件 %d 个，日志 delete_log.txt", dir, len(files))
	} else {
		info += Tf("未做备份（按设置跳过）。日志目录：\n%s", dir)
	}
	if failN > 0 {
		var fails []string
		cnt := 0
		for _, l := range logLines {
			if strings.HasPrefix(l, "[FAIL]") {
				fails = append(fails, l)
				cnt++
				if cnt >= 8 {
					break
				}
			}
		}
		info += T("\n\n失败明细（前 8 条，这些项目没有被删除）：\n") + strings.Join(fails, "\n")
		var failed []Result
		for i, r := range sel {
			// entries left untouched after a stop are not failures, keep them out of the failure list
			if i < len(flags) && !flags[i] && i < processed {
				failed = append(failed, r)
			}
		}
		if p := writeOfflineDeleteScript(dir, failed); p != "" {
			info += Tf("\n\n已生成离线删除脚本：\n%s\n若失败原因是安全软件保护，重启进入「安全模式」（或 WinPE）后双击该 .reg 文件导入，即可删掉这些项。", p)
		}
		if g := guardRunning(); g != "" {
			info += Tf("\n\n原因提示：检测到 %s 正在运行。\n这类安全软件的自我保护在驱动层直接拦截注册表写入/删除，此时即使本程序已是管理员、并且成功接管了注册表项的权限，删除依然会返回「拒绝访问」。\n处理办法：退出该安全软件，或在其设置里关闭「自我保护 / 主动防御」后重试。", g)
		}
	}
	msgBox(a.hwnd, info, T("删除结果"), MB_OK|MB_ICONINFORMATION)
}

// ---------- status text details ----------

func (a *App) setSearchHint() {}
