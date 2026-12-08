package main

import (
	"runtime"
	"strconv"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	uxtheme2 = syscall.NewLazyDLL("uxtheme.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")

	procSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	procCoTaskMemFree        = ole32.NewProc("CoTaskMemFree")
	procCoInitializeEx       = ole32.NewProc("CoInitializeEx")
	procCoUninitialize       = ole32.NewProc("CoUninitialize")

	procCreateWindowExW      = user32.NewProc("CreateWindowExW")
	procDefWindowProcW       = user32.NewProc("DefWindowProcW")
	procRegisterClassExW     = user32.NewProc("RegisterClassExW")
	procGetMessageW          = user32.NewProc("GetMessageW")
	procDispatchMessageW     = user32.NewProc("DispatchMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procPostMessageW         = user32.NewProc("PostMessageW")
	procSendMessageW         = user32.NewProc("SendMessageW")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procSetWindowTextW       = user32.NewProc("SetWindowTextW")
	procGetClientRect        = user32.NewProc("GetClientRect")
	procGetDC                = user32.NewProc("GetDC")
	procReleaseDC            = user32.NewProc("ReleaseDC")
	procMessageBoxW          = user32.NewProc("MessageBoxW")
	procEnableWindow         = user32.NewProc("EnableWindow")
	procSetFocus             = user32.NewProc("SetFocus")
	procGetDpiForWindow      = user32.NewProc("GetDpiForWindow")
	procGetDpiForSystem      = user32.NewProc("GetDpiForSystem")
	procSetWindowPos         = user32.NewProc("SetWindowPos")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procShowWindow           = user32.NewProc("ShowWindow")
	procUpdateWindow         = user32.NewProc("UpdateWindow")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procSetTimer             = user32.NewProc("SetTimer")
	procKillTimer            = user32.NewProc("KillTimer")
	procSetWindowTheme       = uxtheme2.NewProc("SetWindowTheme")
	procInitCommonControl    = comctl32.NewProc("InitCommonControlsEx")
	procCreateFontW          = gdi32.NewProc("CreateFontW")
	procCreateFontIndirectW  = gdi32.NewProc("CreateFontIndirectW")
	procSetProcessDpi        = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetSysColorBrush     = user32.NewProc("GetSysColorBrush")
	procGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
	procGetWindowLongPtrW    = user32.NewProc("GetWindowLongPtrW")
	procWideCharToMultiByte  = kernel32.NewProc("WideCharToMultiByte")
	procGetFocus             = user32.NewProc("GetFocus")
	procDrawTextW            = user32.NewProc("DrawTextW")
	procFillRect             = user32.NewProc("FillRect")
	procCreateSolidBrush     = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject         = gdi32.NewProc("DeleteObject")
	procSelectObject         = gdi32.NewProc("SelectObject")
	procSetBkMode            = gdi32.NewProc("SetBkMode")
	procSetTextColor         = gdi32.NewProc("SetTextColor")
	procTextExtent           = gdi32.NewProc("GetTextExtentPoint32W")
	procCreatePopupMenu      = user32.NewProc("CreatePopupMenu")
	procAppendMenuW          = user32.NewProc("AppendMenuW")
	procTrackPopupMenu       = user32.NewProc("TrackPopupMenu")
	procDestroyMenu          = user32.NewProc("DestroyMenu")
	procGetCursorPos         = user32.NewProc("GetCursorPos")
	procSetForegroundWindow  = user32.NewProc("SetForegroundWindow")
	procCreateAccelTableW    = user32.NewProc("CreateAcceleratorTableW")
	procTranslateAccelW      = user32.NewProc("TranslateAcceleratorW")
	procDestroyAccelTable    = user32.NewProc("DestroyAcceleratorTable")
	procGetKeyState          = user32.NewProc("GetKeyState")
	procGetOpenFileNameW     = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW     = comdlg32.NewProc("GetSaveFileNameW")
	procCommDlgExtendedError = comdlg32.NewProc("CommDlgExtendedError")
	procSetWindowLongPtrW    = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW      = user32.NewProc("CallWindowProcW")
	procInvalidateRect       = user32.NewProc("InvalidateRect")
)

const (
	WS_OVERLAPPEDWINDOW = 0x00CF0000
	WS_CHILD            = 0x40000000
	WS_VISIBLE          = 0x10000000
	WS_TABSTOP          = 0x00010000
	WS_BORDER           = 0x00800000
	WS_VSCROLL          = 0x00200000
	WS_EX_CLIENTEDGE    = 0x00000200
	WS_EX_DLGMODALFRAME = 0x00000001
	WS_CAPTION          = 0x00C00000
	WS_SYSMENU          = 0x00080000
	WS_POPUP            = 0x80000000

	BS_PUSHBUTTON    = 0x00000000
	BS_AUTOCHECKBOX  = 0x00000003
	BS_DEFPUSHBUTTON = 0x00000001

	CBS_DROPDOWNLIST = 0x0003
	ES_AUTOHSCROLL   = 0x0080

	SS_LEFT           = 0x0000
	SS_LEFTNOWORDWRAP = 0x000C
	SS_RIGHT          = 0x0002

	SW_SHOW       = 5
	SW_SHOWNORMAL = 1

	WM_CREATE         = 0x0001
	WM_DESTROY        = 0x0002
	WM_SIZE           = 0x0005
	WM_SETFONT        = 0x0030
	WM_COMMAND        = 0x0111
	WM_TIMER          = 0x0113
	WM_NOTIFY         = 0x004E
	WM_CLOSE          = 0x0010
	WM_GETMINMAXINFO  = 0x0024
	WM_CTLCOLORSTATIC = 0x0138
	WM_ERASEBKGND     = 0x0014

	BN_CLICKED = 0

	MB_OK              = 0x00000000
	MB_OKCANCEL        = 0x00000001
	MB_YESNO           = 0x00000004
	MB_ICONWARNING     = 0x00000030
	MB_ICONERROR       = 0x00000010
	MB_ICONINFORMATION = 0x00000040
	MB_ICONQUESTION    = 0x00000020
	MB_TOPMOST         = 0x00040000
	MB_DEFBUTTON1      = 0x00000000
	MB_DEFBUTTON2      = 0x00000100
	IDYES              = 6
	IDOK               = 1

	LVM_FIRST                    = 0x1000
	LVM_DELETEALLITEMS           = LVM_FIRST + 9
	LVM_SETEXTENDEDLISTVIEWSTYLE = LVM_FIRST + 54
	LVM_INSERTCOLUMNW            = LVM_FIRST + 97
	LVM_INSERTITEMW              = LVM_FIRST + 77
	LVM_SETITEMTEXTW             = LVM_FIRST + 116

	LVS_REPORT         = 0x0001
	LVS_SHOWSELALWAYS  = 0x0008
	LVS_OWNERDRAWFIXED = 0x0400
	LVS_NOSORTHEADER   = 0x8000

	LVS_EX_FULLROWSELECT = 0x00000020
	LVS_EX_GRIDLINES     = 0x00000001
	LVS_EX_DOUBLEBUFFER  = 0x00010000

	LVIF_TEXT   = 0x0001
	LVIF_PARAM  = 0x0004
	LVCF_TEXT   = 0x0004
	LVCF_WIDTH  = 0x0002
	LVCF_FMT    = 0x0001
	LVCFMT_LEFT = 0x0000

	NM_DBLCLK     = -3
	NM_RCLICK     = -5
	LVNI_SELECTED = 0x0002

	LVM_SETITEMSTATE = LVM_FIRST + 43
	LVIF_STATE       = 0x0008
	LVIS_SELECTED    = 0x0002
	LVIS_FOCUSED     = 0x0001

	MF_STRING       = 0x00000000
	MF_SEPARATOR    = 0x00000800
	TPM_LEFTALIGN   = 0x0000
	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100
	WM_NULL         = 0x0000
	WM_KEYDOWN      = 0x0100

	FVIRTKEY = 0x01
	FCONTROL = 0x08

	WM_LBUTTONDOWN   = 0x0201
	WM_LBUTTONUP     = 0x0202
	WM_LBUTTONDBLCLK = 0x0203
	WM_RBUTTONDOWN   = 0x0204
	WM_RBUTTONUP     = 0x0205
	GWLP_WNDPROC     = ^uintptr(3) // -4
	VK_CONTROL       = 0x11
	VK_SHIFT         = 0x10
	VK_MENU          = 0x12
)

type POINT struct{ X, Y int32 }
type RECT struct{ Left, Top, Right, Bottom int32 }

// MINMAXINFO is used by WM_GETMINMAXINFO to clamp the minimum window size, so the bottom controls cannot be squeezed out
type MINMAXINFO struct {
	PtReserved     POINT
	PtMaxSize      POINT
	PtMaxPosition  POINT
	PtMinTrackSize POINT
	PtMaxTrackSize POINT
}

type WNDCLASSEX struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

type LVITEM struct {
	Mask       uint32
	IItem      int32
	ISubItem   int32
	PszText    *uint16
	CchTextMax int32
	IImage     int32
	State      uint32
	StateMask  uint32
	LParam     uintptr
	IIndent    int32
	IGroupId   int32
	CColumns   uint32
	PuColumns  *uint32
	PiColFmt   *int32
	IGroup     int32
}

type LVCOLUMN struct {
	Mask       uint32
	Fmt        int32
	Cx         int32
	PszText    *uint16
	CchTextMax int32
	ISubItem   int32
	IImage     int32
	IOrder     int32
	CxMin      int32
	CxDefault  int32
	CxIdeal    int32
}

type LVITEMA struct {
	Mask       uint32
	IItem      int32
	ISubItem   int32
	PszText    *byte
	CchTextMax int32
	IImage     int32
	State      uint32
	StateMask  uint32
	LParam     uintptr
	IIndent    int32
	IGroupId   int32
	CColumns   uint32
	PuColumns  *uint32
	PiColFmt   *int32
	IGroup     int32
}

type LVCOLUMNA struct {
	Mask       uint32
	Fmt        int32
	Cx         int32
	PszText    *byte
	CchTextMax int32
	ISubItem   int32
	IImage     int32
	IOrder     int32
	CxMin      int32
	CxDefault  int32
	CxIdeal    int32
}

type NMHDR struct {
	HwndFrom uintptr
	IdFrom   uintptr
	Code     uint32
}

type NMITEMACTIVATE struct {
	Hdr      NMHDR
	IItem    int32
	ISubItem int32
	PtAction POINT
	LParam   uintptr
}

type DRAWITEMSTRUCT struct {
	CtlType    uint32
	CtlID      uint32
	ItemID     uint32
	ItemAction uint32
	ItemState  uint32
	_          uint32
	HwndItem   uintptr
	HDC        uintptr
	RcItem     RECT
	ItemData   uintptr
}

type MEASUREITEMSTRUCT struct {
	CtlType    uint32
	CtlID      uint32
	ItemID     uint32
	ItemWidth  uint32
	ItemHeight uint32
	_          uint32
	ItemData   uintptr
}

type ICCEX struct {
	Size uint32
	ICC  uint32
}

func initCommon() {
	var icc ICCEX
	icc.Size = uint32(unsafe.Sizeof(icc))
	icc.ICC = 0x00000001 | 0x00000002 | 0x00000004 | 0x00000008 | 0x00000010 | 0x00000020 | 0x00000100
	procInitCommonControl.Call(uintptr(unsafe.Pointer(&icc)))
}

type LOGFONT struct {
	LfHeight         int32
	LfWidth          int32
	LfEscapement     int32
	LfOrientation    int32
	LfWeight         int32
	LfItalic         byte
	LfUnderline      byte
	LfStrikeOut      byte
	LfCharSet        byte
	LfOutPrecision   byte
	LfClipPrecision  byte
	LfQuality        byte
	LfPitchAndFamily byte
	LfFaceName       [32]uint16
}

func createFont(scale float64) uintptr {
	var lf LOGFONT
	lf.LfHeight = int32(-12 * scale)
	lf.LfWeight = 400
	lf.LfCharSet = 1
	lf.LfQuality = 5
	lf.LfPitchAndFamily = 0
	face := []uint16{'M', 'i', 'c', 'r', 'o', 's', 'o', 'f', 't', ' ', 'Y', 'a', 'h', 'e', 'i', ' ', 'U', 'I'}
	copy(lf.LfFaceName[:], face)
	h, _, _ := procCreateFontIndirectW.Call(uintptr(unsafe.Pointer(&lf)))
	return h
}

func mk(parent uintptr, cls, text string, style, exstyle uint32, id int, x, y, w, h int) uintptr {
	cp, _ := syscall.UTF16PtrFromString(cls)
	var tp *uint16
	if text != "" {
		tp, _ = syscall.UTF16PtrFromString(T(text))
	}
	r, _, _ := procCreateWindowExW.Call(
		uintptr(exstyle), uintptr(unsafe.Pointer(cp)), uintptr(unsafe.Pointer(tp)),
		uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		parent, uintptr(id), 0, 0,
	)
	return r
}

func setFont(h, font uintptr) {
	procSendMessageW.Call(h, WM_SETFONT, font, 1)
}

func txt(h uintptr) string {
	if h == 0 {
		return ""
	}
	var buf [1024]uint16
	procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), 1024)
	return syscall.UTF16ToString(buf[:])
}

func setTxt(h uintptr, s string) {
	p, _ := syscall.UTF16PtrFromString(s)
	procSetWindowTextW.Call(h, uintptr(unsafe.Pointer(p)))
}

func msgBox(parent uintptr, text, caption string, flags uint32) int {
	t, _ := syscall.UTF16PtrFromString(T(text))
	c, _ := syscall.UTF16PtrFromString(T(caption))
	r, _, _ := procMessageBoxW.Call(parent, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), uintptr(flags))
	return int(r)
}

func clientRect(h uintptr) (int, int) {
	var rc RECT
	procGetClientRect.Call(h, uintptr(unsafe.Pointer(&rc)))
	return int(rc.Right - rc.Left), int(rc.Bottom - rc.Top)
}

func dpiScale(h uintptr) float64 {
	dpi, _, _ := procGetDpiForWindow.Call(h)
	if dpi == 0 || int32(dpi) < 20 {
		return 1.0
	}
	return float64(dpi) / 96.0
}

func moveCtl(h uintptr, x, y, w, hh int) {
	procSetWindowPos.Call(h, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(hh), 0x0004|0x0010)
}

func comboAdd(h uintptr, items []string) {
	for _, it := range items {
		p, _ := syscall.UTF16PtrFromString(it)
		procSendMessageW.Call(h, 0x0143, 0, uintptr(unsafe.Pointer(p))) // CB_ADDSTRING
	}
}

func comboSet(h uintptr, i int) {
	procSendMessageW.Call(h, 0x014E, uintptr(i), 0) // CB_SETCURSEL
}

func comboGet(h uintptr) int {
	r, _, _ := procSendMessageW.Call(h, 0x0147, 0, 0) // CB_GETCURSEL
	if int32(r) < 0 {
		return 0
	}
	return int(r)
}

func chkGet(h uintptr) bool {
	r, _, _ := procSendMessageW.Call(h, 0x00F0, 0, 0) // BM_GETCHECK
	return r == 1
}

func chkSet(h uintptr, v bool) {
	code := uintptr(0)
	if v {
		code = 1
	}
	procSendMessageW.Call(h, 0x00F1, code, 0) // BM_SETCHECK
}

func listClear(h uintptr) {
	procSendMessageW.Call(h, LVM_DELETEALLITEMS, 0, 0)
}

func listCount(h uintptr) int {
	r, _, _ := procSendMessageW.Call(h, LVM_FIRST+4, 0, 0) // LVM_GETITEMCOUNT
	return int(r)
}

func listAddRow(h uintptr, idx int, cells []string) {
	item := LVITEM{Mask: LVIF_PARAM, IItem: int32(idx), ISubItem: 0, LParam: uintptr(idx)}
	procSendMessageW.Call(h, LVM_FIRST+77, 0, uintptr(unsafe.Pointer(&item)))
	runtime.KeepAlive(item)
}

func listInsertRow(h uintptr, pos, idx int) {
	item := LVITEM{Mask: LVIF_PARAM, IItem: int32(pos), ISubItem: 0, LParam: uintptr(idx)}
	procSendMessageW.Call(h, LVM_FIRST+77, 0, uintptr(unsafe.Pointer(&item)))
	runtime.KeepAlive(item)
}

func listDeleteRow(h uintptr, idx int) {
	procSendMessageW.Call(h, LVM_FIRST+8, uintptr(idx), 0) // LVM_DELETEITEM
}

func listSetColWidth(h uintptr, idx, width int) {
	procSendMessageW.Call(h, LVM_FIRST+30, uintptr(idx), uintptr(width)) // LVM_SETCOLUMNWIDTH
}

// listColWidth reads the current header column width, which is authoritative once the user drags a divider
func listColWidth(h uintptr, idx int) int {
	r, _, _ := procSendMessageW.Call(h, LVM_FIRST+29, uintptr(idx), 0) // LVM_GETCOLUMNWIDTH
	return int(int32(r))
}

// comboItemHeight is the visible row height of a combo box (CB_GETITEMHEIGHT)
func comboItemHeight(h uintptr) int {
	r, _, _ := procSendMessageW.Call(h, 0x0154, 0, 0)
	return int(int32(r))
}

// comboSetItemHeight sets the list item or display area height of a combo box (CB_SETITEMHEIGHT, wParam -1 is the display area)
func comboSetItemHeight(h uintptr, px int) {
	if h == 0 || px <= 0 {
		return
	}
	procSendMessageW.Call(h, 0x0153, ^uintptr(0), uintptr(px))
}

func listSelected(h uintptr) []int {
	var out []int
	var start int32 = -1
	for {
		r, _, _ := procSendMessageW.Call(h, LVM_FIRST+12, uintptr(start), LVNI_SELECTED) // LVM_GETNEXTITEM
		if int32(r) < 0 {
			break
		}
		out = append(out, int(r))
		start = int32(r)
	}
	return out
}

func listRowParam(h uintptr, idx int) int {
	item := LVITEMA{Mask: LVIF_PARAM, IItem: int32(idx)}
	procSendMessageW.Call(h, LVM_FIRST+5, 0, uintptr(unsafe.Pointer(&item)))
	return int(item.LParam)
}

func listAddColumn(h uintptr, idx int, title string, width int) int {
	// the W (wide) API must be used: the A variant converts through the system code page, so Chinese headers become question marks on German, Russian, Japanese or Korean systems
	w, err := syscall.UTF16FromString(title)
	if err != nil || len(w) == 0 {
		w = []uint16{0}
	}
	col := LVCOLUMN{Mask: LVCF_TEXT | LVCF_WIDTH | LVCF_FMT, Fmt: LVCFMT_LEFT, Cx: int32(width), PszText: &w[0]}
	r, _, _ := procSendMessageW.Call(h, LVM_INSERTCOLUMNW, uintptr(idx), uintptr(unsafe.Pointer(&col)))
	runtime.KeepAlive(w)
	runtime.KeepAlive(col)
	return int(r)
}

// toANSI converts a UTF-16 string to system ANSI code page bytes, NUL terminated, trailing NUL included
func toANSI(s string) []byte {
	w, err := syscall.UTF16FromString(s)
	if err != nil || len(w) == 0 {
		return []byte{0}
	}
	buf := make([]byte, len(w)*2+8)
	n, _, _ := procWideCharToMultiByte.Call(
		0, 0,
		uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
		0, 0,
	)
	if n == 0 {
		return []byte{0}
	}
	buf[n] = 0
	return buf[:n+1]
}

func setListViewEx(h uintptr) {
	style := uintptr(LVS_EX_FULLROWSELECT | LVS_EX_GRIDLINES | LVS_EX_DOUBLEBUFFER)
	procSendMessageW.Call(h, LVM_SETEXTENDEDLISTVIEWSTYLE, style, style)
	// CCM_SETUNICODEFORMAT: force the control to parse structs as Unicode
	procSendMessageW.Call(h, 0x2005, 1, 0)
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

func cStr(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

type LVHITTESTINFO struct {
	Pt       POINT
	Flags    uint32
	IItem    int32
	ISubItem int32
	IGroup   int32
}

// listHitTest returns the row at client coordinates (x,y), or -1 when nothing is hit
func listHitTest(h uintptr, x, y int) int {
	hti := LVHITTESTINFO{Pt: POINT{X: int32(x), Y: int32(y)}}
	procSendMessageW.Call(h, LVM_FIRST+18, 0, uintptr(unsafe.Pointer(&hti))) // LVM_HITTEST
	runtime.KeepAlive(hti)
	return int(hti.IItem)
}

// keyDown reports whether a virtual key is currently held down
func keyDown(vk int) bool {
	r, _, _ := procGetKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

// subclassList replaces the list control procedure with a custom one and returns the original procedure address
func subclassList(h uintptr, newProc uintptr) uintptr {
	old, _, _ := procGetWindowLongPtrW.Call(h, GWLP_WNDPROC)
	procSetWindowLongPtrW.Call(h, GWLP_WNDPROC, newProc)
	return old
}

func callOldProc(old, hwnd, msg, wp, lp uintptr) uintptr {
	r, _, _ := procCallWindowProcW.Call(old, hwnd, msg, wp, lp)
	return r
}

var lvColWidths = []int{46, 398, 130, 96, 300, 120}

// drawCell draws a single Unicode cell with DrawTextW
func drawCell(hdc uintptr, s string, rc RECT) {
	if s == "" {
		return
	}
	u, err := syscall.UTF16FromString(s)
	if err != nil || len(u) == 0 {
		return
	}
	flags := uintptr(0x0000 | 0x0004 | 0x0020 | 0x0800 | 0x8000) // LEFT|VCENTER|SINGLELINE|NOPREFIX|END_ELLIPSIS
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&rc)), flags)
	runtime.KeepAlive(u)
}

const (
	WM_DRAWITEM    = 0x002B
	WM_MEASUREITEM = 0x002C
)

type sizeT struct {
	CX, CY int32
}

// textPx measures the pixel width of text using the font currently selected into hdc
func textPx(hdc uintptr, s string) int {
	u, err := syscall.UTF16FromString(s)
	if err != nil || len(u) <= 1 {
		return 0
	}
	var sz sizeT
	r, _, _ := procTextExtent.Call(hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&sz)))
	runtime.KeepAlive(u)
	if r == 0 {
		return 0
	}
	return int(sz.CX)
}

// measureTextPx measures text width with the control font, used for language-aware layout
func measureTextPx(hwnd, font uintptr, s string) int {
	if hwnd == 0 || s == "" {
		return 0
	}
	hdc, _, _ := procGetDC.Call(hwnd)
	if hdc == 0 {
		return 0
	}
	old, _, _ := procSelectObject.Call(hdc, font)
	w := textPx(hdc, s)
	procSelectObject.Call(hdc, old)
	procReleaseDC.Call(hwnd, hdc)
	return w
}

// drawCellMid keeps head and tail with an ellipsis in between when the text is too wide, used for long paths
func drawCellMid(hdc uintptr, s string, rc RECT) {
	avail := int(rc.Right - rc.Left)
	if avail <= 0 || s == "" {
		return
	}
	if textPx(hdc, s) <= avail {
		drawCell(hdc, s, rc)
		return
	}
	ru := []rune(s)
	n := len(ru)
	if n < 10 {
		drawCell(hdc, s, rc)
		return
	}
	head := n / 2
	tail := n / 2
	best := ""
	for head >= 3 && tail >= 3 {
		cand := string(ru[:head]) + "..." + string(ru[n-tail:])
		if textPx(hdc, cand) <= avail {
			best = cand
			break
		}
		if head >= tail {
			head--
		} else {
			tail--
		}
	}
	if best == "" {
		best = "..."
	}
	drawCell(hdc, best, rc)
}

// open-file dialog constants such as OFN_FILEMUSTEXIST
const (
	OFN_HIDEREADONLY    = 0x00000004
	OFN_NOCHANGEDIR     = 0x00000008
	OFN_PATHMUSTEXIST   = 0x00000800
	OFN_FILEMUSTEXIST   = 0x00001000
	OFN_OVERWRITEPROMPT = 0x00000002
)

type openFileNameW struct {
	Size          uint32
	_             uint32
	Owner         uintptr
	Instance      uintptr
	Filter        *uint16
	CustomFilter  uintptr
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	_             uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	_             uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExt       uint16
	DefExt        *uint16
	CustData      uintptr
	Hook          uintptr
	TemplateName  *uint16
	Reserved      uintptr
	Reserved2     uint32
	FlagsEx       uint32
}

// pickFile opens the file dialog and returns the chosen path, or an empty string when cancelled
func pickFile(owner uintptr, title string, filterParts []string, defExt string) string {
	var filt []uint16
	for _, s := range filterParts {
		u, err := syscall.UTF16FromString(s)
		if err != nil {
			continue
		}
		filt = append(filt, u...)
	}
	if len(filt) == 0 {
		return ""
	}
	filt = append(filt, 0)
	if filt[len(filt)-2] != 0 {
		filt = append(filt, 0)
	}

	buf := make([]uint16, 512)
	buf[0] = 0

	ofn := openFileNameW{}
	ofn.Size = uint32(unsafe.Sizeof(ofn))
	ofn.Owner = owner
	ofn.Filter = &filt[0]
	ofn.FilterIndex = 1
	ofn.File = &buf[0]
	ofn.MaxFile = uint32(len(buf))
	ofn.Flags = OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST | OFN_HIDEREADONLY | OFN_NOCHANGEDIR
	if title != "" {
		ofn.Title, _ = syscall.UTF16PtrFromString(title)
	}
	if defExt != "" {
		ofn.DefExt, _ = syscall.UTF16PtrFromString(defExt)
	}
	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(filt)
	runtime.KeepAlive(buf)
	runtime.KeepAlive(ofn)
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// pickSaveFile opens the save-as dialog and returns the target path plus the chosen filter index (1-based)
func pickSaveFile(owner uintptr, title string, filterParts []string, defName, defExt, initialDir string) (string, int) {
	var filt []uint16
	for _, s := range filterParts {
		u, err := syscall.UTF16FromString(s)
		if err != nil {
			u, _ = syscall.UTF16FromString(T("所有文件 (*.*)"))
		}
		filt = append(filt, u...)
	}
	if len(filt) == 0 {
		return "", 0
	}
	filt = append(filt, 0)

	buf := make([]uint16, 512)
	if defName != "" {
		if u, err := syscall.UTF16FromString(defName); err == nil {
			copy(buf, u)
		}
	}
	buf[len(buf)-1] = 0

	ofn := openFileNameW{}
	ofn.Size = uint32(unsafe.Sizeof(ofn))
	ofn.Owner = owner
	ofn.Filter = &filt[0]
	ofn.FilterIndex = 1
	ofn.File = &buf[0]
	ofn.MaxFile = uint32(len(buf))
	ofn.Flags = OFN_OVERWRITEPROMPT | OFN_PATHMUSTEXIST | OFN_HIDEREADONLY | OFN_NOCHANGEDIR
	if title != "" {
		ofn.Title, _ = syscall.UTF16PtrFromString(title)
	}
	if defExt != "" {
		ofn.DefExt, _ = syscall.UTF16PtrFromString(defExt)
	}
	if initialDir != "" {
		ofn.InitialDir, _ = syscall.UTF16PtrFromString(initialDir)
	}
	r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	fi := int(ofn.FilterIndex)
	runtime.KeepAlive(filt)
	runtime.KeepAlive(buf)
	runtime.KeepAlive(ofn)
	if r == 0 {
		return "", fi
	}
	return syscall.UTF16ToString(buf), fi
}

// pickFolder opens the folder picker (SHBrowseForFolder) and returns the chosen directory path
func pickFolder(owner uintptr, title, initial string) string {
	type browseInfoW struct {
		Owner       uintptr
		Root        uintptr
		DisplayName *uint16
		Title       *uint16
		Flags       uint32
		_           uint32
		Fn          uintptr
		Param       uintptr
		Image       int32
		_2          int32
	}
	const (
		BIF_RETURNONLYFSDIRS = 0x0001
		BIF_NEWDIALOGSTYLE   = 0x0040
		BIF_EDITBOX          = 0x0010
	)
	// SHBrowseForFolder depends on COM, so OLE must be initialized before the call
	r0, _, _ := procCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED
	needUninit := r0 == 0 || r0 == 1          // S_OK / S_FALSE
	if needUninit {
		defer procCoUninitialize.Call()
	}
	bi := browseInfoW{Owner: owner, Flags: BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE | BIF_EDITBOX}
	if title != "" {
		bi.Title, _ = syscall.UTF16PtrFromString(title)
	}
	// a Go callback is unsafe here since it can never be released; with lpfn nil the system still shows the dialog and allows cancelling
	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	runtime.KeepAlive(bi)
	if pidl == 0 {
		return ""
	}
	defer procCoTaskMemFree.Call(pidl)
	buf := make([]uint16, 520)
	if r, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&buf[0]))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// popupMenu pops the context menu at the mouse position and returns the chosen command id (0 means cancelled)
func popupMenu(owner uintptr, labels []string, cmds []int) int {
	hm, _, _ := procCreatePopupMenu.Call()
	if hm == 0 {
		return 0
	}
	for i, s := range labels {
		if s == "-" {
			procAppendMenuW.Call(hm, MF_SEPARATOR, 0, 0)
			continue
		}
		u, err := syscall.UTF16PtrFromString(T(s))
		if err != nil {
			continue
		}
		procAppendMenuW.Call(hm, MF_STRING, uintptr(cmds[i]), uintptr(unsafe.Pointer(u)))
	}
	var pt POINT
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(owner)
	cmd, _, _ := procTrackPopupMenu.Call(hm,
		TPM_LEFTALIGN|TPM_RIGHTBUTTON|TPM_RETURNCMD,
		uintptr(pt.X), uintptr(pt.Y), 0, owner, 0)
	procDestroyMenu.Call(hm)
	procPostMessageW.Call(owner, WM_NULL, 0, 0)
	return int(int32(cmd))
}

// buildAccelTable builds the Ctrl-key accelerator table (FVirt, Key and Cmd are 8-byte aligned fields)
func buildAccelTable(items [][2]uint16) uintptr {
	buf := make([]byte, 8*len(items))
	for i, it := range items {
		buf[i*8+0] = FVIRTKEY | FCONTROL
		buf[i*8+1] = 0
		*(*uint16)(unsafe.Pointer(&buf[i*8+2])) = it[0] // virtual key code
		*(*uint16)(unsafe.Pointer(&buf[i*8+4])) = it[1] // command id
		*(*uint16)(unsafe.Pointer(&buf[i*8+6])) = 0
	}
	h, _, _ := procCreateAccelTableW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(items)))
	runtime.KeepAlive(buf)
	return h
}

// ---------- backup-before-delete checkbox: a stock checkbox draws black text only, so it is owner-drawn in red as a warning ----------

const (
	WM_PAINT   = 0x000F
	WM_GETFONT = 0x0031

	DFC_BUTTON       = 4
	DFCS_BUTTONCHECK = 0x0000
	DFCS_CHECKED     = 0x0400
	DFCS_INACTIVE    = 0x0100
	DFCS_FLAT        = 0x4000
)

type PAINTSTRUCT struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     RECT
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

var (
	procBeginPaint       = user32.NewProc("BeginPaint")
	procEndPaint         = user32.NewProc("EndPaint")
	procDrawFrameControl = user32.NewProc("DrawFrameControl")
	procDrawFocusRect    = user32.NewProc("DrawFocusRect")
	procIsWindowEnabled  = user32.NewProc("IsWindowEnabled")
)

var chkBackupRedScale = 1.0  // follows the DPI scale, the checkbox box grows with it
var chkBackupOldProc uintptr // original button procedure, unhandled messages are forwarded to it

var chkBackupProcPtr = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case WM_ERASEBKGND:
		return 1 // the whole background is painted in WM_PAINT, so there is no flicker
	case WM_PAINT:
		paintRedCheck(hwnd)
		return 0
	}
	return callOldProc(chkBackupOldProc, hwnd, msg, wp, lp)
})

// subclassRedCheck takes over checkbox painting; clicks, focus and the space key still go through the stock button procedure
func subclassRedCheck(h uintptr, scale float64) {
	chkBackupRedScale = scale
	if chkBackupOldProc == 0 {
		chkBackupOldProc = subclassList(h, chkBackupProcPtr)
	}
}

func paintRedCheck(hwnd uintptr) {
	var ps PAINTSTRUCT
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	var rc RECT
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	// the parent client area is COLOR_WINDOW (white), reusing that color avoids a visible seam
	br, _, _ := procGetSysColorBrush.Call(5)
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), br)

	s := chkBackupRedScale
	if s <= 0 {
		s = 1
	}
	box := int(13 * s)
	bx := int(2 * s)
	by := (int(rc.Bottom-rc.Top) - box) / 2
	if by < 0 {
		by = 0
	}
	boxRC := RECT{int32(bx), int32(by), int32(bx + box), int32(by + box)}

	enabled := true
	if r, _, _ := procIsWindowEnabled.Call(hwnd); r == 0 {
		enabled = false
	}

	// the box is drawn here: white fill, 1px gray border and a hand-drawn tick.
	// DrawFrameControl is not used because it paints the button background as well and
	// would leave a square that does not match the surrounding window.
	frameCol := uintptr(0x00A6A6A6)
	markCol := uintptr(0x00303030)
	if !enabled {
		frameCol = 0x00D0D0D0
		markCol = 0x00A0A0A0
	}
	lw := int(s)
	if lw < 1 {
		lw = 1
	}
	frameBr, _, _ := procCreateSolidBrush.Call(frameCol)
	procFrameRect.Call(hdc, uintptr(unsafe.Pointer(&boxRC)), frameBr)
	procDeleteObject.Call(frameBr)
	inner := RECT{boxRC.Left + int32(lw), boxRC.Top + int32(lw), boxRC.Right - int32(lw), boxRC.Bottom - int32(lw)}
	whiteBr, _, _ := procCreateSolidBrush.Call(0x00FFFFFF)
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&inner)), whiteBr)
	procDeleteObject.Call(whiteBr)
	if chkGet(hwnd) {
		penW := int(1.5*s + 0.5)
		if penW < 1 {
			penW = 1
		}
		pen, _, _ := procCreatePen.Call(0, uintptr(penW), markCol)
		oldPen, _, _ := procSelectObject.Call(hdc, pen)
		px := func(f float64) uintptr { return uintptr(boxRC.Left) + uintptr(f*float64(box)) }
		py := func(f float64) uintptr { return uintptr(boxRC.Top) + uintptr(f*float64(box)) }
		procMoveToEx.Call(hdc, px(0.26), py(0.52), 0)
		procLineTo.Call(hdc, px(0.44), py(0.71))
		procLineTo.Call(hdc, px(0.76), py(0.31))
		procSelectObject.Call(hdc, oldPen)
		procDeleteObject.Call(pen)
	}

	f, _, _ := procSendMessageW.Call(hwnd, WM_GETFONT, 0, 0)
	old, _, _ := procSelectObject.Call(hdc, f)
	procSetBkMode.Call(hdc, 1) // TRANSPARENT
	col := uintptr(0x0000C0)   // dark red; COLORREF is BGR ordered
	if !enabled {
		col = 0x00909090
	}
	procSetTextColor.Call(hdc, col)
	trc := RECT{int32(bx + box + int(4*s)), rc.Top, rc.Right, rc.Bottom}
	drawCell(hdc, txt(hwnd), trc)
	procSelectObject.Call(hdc, old)

	if fcs, _, _ := procGetFocus.Call(); fcs == hwnd {
		fr := RECT{int32(bx), 0, rc.Right - 1, rc.Bottom - 1}
		procDrawFocusRect.Call(hdc, uintptr(unsafe.Pointer(&fr)))
	}
	procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

var (
	procFrameRect = user32.NewProc("FrameRect")
	procCreatePen = gdi32.NewProc("CreatePen")
	procMoveToEx  = gdi32.NewProc("MoveToEx")
	procLineTo    = gdi32.NewProc("LineTo")
)
