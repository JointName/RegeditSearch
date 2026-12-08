package main

import (
	"fmt"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// Language definitions. Code is persisted, Label is shown in the language menu and each language names itself
type langDef struct {
	Code  string
	Label string
}

var langDefs = []langDef{
	{"zh-Hans", "简体中文"},
	{"zh-Hant", "繁體中文"},
	{"en", "English"},
	{"ja", "日本語"},
	{"ko", "한국어"},
	{"fr", "Français"},
	{"ru", "Русский"},
	{"de", "Deutsch"},
}

// curLang is the active language index. Worker goroutines read it (delete log lines, guard labels)
// while the UI thread may switch language at any moment, so it is kept in an atomic instead of a plain int.
var curLang atomic.Int32

// appTitle is the window title, translated per language in dicts
const appTitle = "注册表搜索与删除工具"

func curLangCode() string {
	i := int(curLang.Load())
	if i < 0 || i >= len(langDefs) {
		i = 0
	}
	return langDefs[i].Code
}

// T translates through current language, then English, then the original Chinese text.
// Dictionaries are keyed by the simplified Chinese source, which keeps call sites readable and never breaks on a missing translation.
func T(s string) string {
	if s == "" {
		return s
	}
	l := int(curLang.Load())
	if l <= 0 || l >= len(langDefs) {
		return s
	}
	if m := dicts[langDefs[l].Code]; m != nil {
		if v, ok := m[s]; ok {
			return v
		}
	}
	if m := dicts["en"]; m != nil {
		if v, ok := m[s]; ok {
			return v
		}
	}
	return s
}

// Tf is T with arguments; placeholders are %d, %s and %.2f
func Tf(pattern string, args ...any) string {
	return fmt.Sprintf(T(pattern), args...)
}

// ---------- language preference persistence ----------

const langPrefKey = `Software\RegeditSearch`

func readRegString(key, name string) string {
	h, rc := regOpen(HKEY_CURRENT_USER, key, KEY_READ|KEY_WOW64_64KEY)
	if rc != 0 {
		return ""
	}
	defer regClose(h)
	vn, _ := syscall.UTF16PtrFromString(name)
	var buf [512]uint16
	var size uint32 = uint32(len(buf) * 2)
	r, _, _ := procRegQueryValueExW.Call(h, uintptr(unsafe.Pointer(vn)), 0, 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if int32(r) != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

func writeRegString(key, name, val string) {
	h, rc := regOpen(HKEY_CURRENT_USER, key, KEY_ALL_ACCESS|KEY_WOW64_64KEY)
	if rc != 0 {
		return
	}
	defer regClose(h)
	vn, _ := syscall.UTF16PtrFromString(name)
	d, _ := syscall.UTF16FromString(val)
	procRegSetValueExW.Call(h, uintptr(unsafe.Pointer(vn)), 0, 1,
		uintptr(unsafe.Pointer(&d[0])), uintptr(len(d)*2))
}

func findLang(code string) int {
	for i, l := range langDefs {
		if strings.EqualFold(l.Code, code) {
			return i
		}
	}
	return -1
}

// loadLangPref prefers the user's last choice and falls back to the system language
func loadLangPref() {
	if code := readRegString(langPrefKey, "Lang"); code != "" {
		if i := findLang(code); i >= 0 {
			curLang.Store(int32(i))
			return
		}
	}
	curLang.Store(int32(detectSystemLang()))
}

func saveLangPref() {
	writeRegString(langPrefKey, "Lang", curLangCode())
}

var procGetUserDefaultUILanguage = kernel32.NewProc("GetUserDefaultUILanguage")

func detectSystemLang() int {
	r, _, _ := procGetUserDefaultUILanguage.Call()
	return langFromLANGID(uint16(r))
}

// langFromLANGID maps a Windows LANGID to an index in langDefs; unknown languages fall back to English.
func langFromLANGID(id uint16) int {
	primary := id & 0x3ff
	switch primary {
	case 0x04: // Chinese
		// SUBLANG: 1 Taiwan, 3 Hong Kong, 5 Macau (traditional); 2 mainland, 4 Singapore (simplified)
		switch sub := (id >> 10) & 0x3f; sub {
		case 2, 4:
			return 0 // simplified
		}
		return 1 // traditional
	case 0x11:
		return 3
	case 0x12:
		return 4
	case 0x0c:
		return 5
	case 0x19:
		return 6
	case 0x07:
		return 7
	}
	return 2 // everything else uses English
}

// ---------- dictionaries ----------

var dicts = map[string]map[string]string{
	"en": {
		// background delete (progress, stop and concurrency hints)
		"正在删除… %d/%d（%d%%）":                         "Deleting… %d/%d (%d%%)",
		"正在备份… %d/%d（%d%%）":                         "Backing up… %d/%d (%d%%)",
		"正在删除… %d":                                  "Deleting… %d",
		"正在停止删除…（当前这一条处理完就停）":                       "Stopping… (the current item will finish first)",
		"上一批删除还在进行中，请等它结束，或先点「停止」。":                 "The previous delete is still running. Wait for it to finish, or click Stop first.",
		"删除还在进行中，请等它结束或先点「停止」再关闭。":                  "A delete is still running. Wait for it to finish (or click Stop) before closing.",
		"已停止删除：处理了 %d 条，成功 %d 条，失败 %d 条——其余 %d 条未动": "Stopped: %d processed, %d deleted, %d failed — the remaining %d untouched",
		"已停止删除：共 %d 条，处理了 %d 条（成功 %d，失败 %d），其余 %d 条没有被处理，仍在结果列表里。\n": "Stopped: %d total, %d processed (%d deleted, %d failed); the remaining %d were not processed and stay in the list.\n",
		"已停止删除：共 %d 个整项，处理了 %d 个（成功 %d，失败 %d），其余 %d 个没有被处理。":         "Stopped: %d keys total, %d processed (%d deleted, %d failed); the remaining %d were not processed.",
		// controls
		"搜索":        "Search",
		"停止":        "Stop",
		"结果上限":      "Result limit",
		"键名":        "Key name",
		"值名称":       "Value name",
		"值数据":       "Value data",
		"删除时强制接管权限": "Take ownership",
		"删除前备份":     "Backup before delete",
		"输出目录…":     "Output folder…",
		"导出":        "Export",
		"加载离线注册表":   "Load offline hive",
		"卸载注册表":     "Unload hive",
		"定位":        "Locate",
		"删除选中":      "Delete selected",
		"语言":        "Language",
		"就绪（双击结果可定位到注册表，Ctrl+A 全选，右键有菜单）": "Ready — double-click a result to locate it in the registry, Ctrl+A to select all, right-click for menu",
		"输入关键字，如软件名、服务名、CLSID、安装路径":       "Enter a keyword: app name, service, CLSID or install path",
		// mode, scope and view
		"包含匹配":      "Contains",
		"精确匹配":      "Exact match",
		"通配符 * ?":   "Wildcard * ?",
		"正则表达式":     "Regex",
		"四根键全扫":     "All hives",
		"仅 HKLM":    "HKLM only",
		"仅 HKCU":    "HKCU only",
		"仅 HKCR":    "HKCR only",
		"仅 HKU":     "HKU only",
		"仅离线注册表":    "Offline only",
		"64 位视图":    "64-bit view",
		"32 位视图":    "32-bit view",
		"64+32（去重）": "64+32 (dedup)",
		// context menu
		"定位到注册表":          "Locate in registry",
		"删除选中的值（保留所在项）":   "Delete selected values (keep keys)",
		"删除选中的整项（含子键与值）":  "Delete selected keys (with subkeys and values)",
		"删除此值":            "Delete this value",
		"删除本项所在整项（含子键与值）": "Delete the whole key (with subkeys and values)",
		"删除本项（含子键与值）":     "Delete this key (with subkeys and values)",
		// grouping and headers
		"项名命中":       "Key name hits",
		"值名命中":       "Value name hits",
		"值数据命中":      "Value data hits",
		"%s（共 %d 条）": "%s (%d)",
		"类型":         "Type",
		"路径":         "Path",
		"名称":         "Name",
		"数据类型":       "Data type",
		"数据":         "Data",
		"最后写入":       "Last write",
		"键":          "Key",
		"值":          "Value",
		"(默认)":       "(Default)",
		// status bar
		"就绪":    "Ready",
		"正在停止…": "Stopping…",
		"搜索中… 已扫描 %d 个键，命中 %d 条":            "Searching… scanned %d keys, %d hits",
		"共 %d 条结果，已选中 %d 条（双击定位 / 右键操作）":    "%d results, %d selected (double-click to locate / right-click for menu)",
		"共 %d 条结果（双击定位 / Ctrl+A 全选 / 右键操作）": "%d results (double-click to locate / Ctrl+A / right-click)",
		"就绪 — 双击结果可定位到注册表，Ctrl+A 全选，右键有菜单":  "Ready — double-click a result to locate it, Ctrl+A to select all, right-click for menu",
		"已手动停止：%d 条，耗时 %.2f 秒%s":            "Stopped: %d results in %.2fs%s",
		"完成：%d 条，耗时 %.2f 秒%s":               "Done: %d results in %.2fs%s",
		"已达结果上限 %d 条，结果可能不完整（收紧条件或调大上限）":    "Result limit %d reached, results may be incomplete (narrow the criteria or raise the limit)",
		"，已自动去重":        " (auto-deduplicated)",
		"未找到匹配项 — %s":   "No matches — %s",
		"输出目录：%s":       "Output folder: %s",
		"已导出 .reg：%s":   "Exported .reg: %s",
		"已导出 CSV：%s":    "Exported CSV: %s",
		"已导出 %d 条：\n%s": "Exported %d rows:\n%s",
		"已定位到该值所属的键：%s（值 %s 在右侧面板）": "Located the key: %s (value %s is in the right pane)",
		"已在注册表中定位：%s":               "Located in registry: %s",
		"已取消删除":                     "Delete cancelled",
		"正在导出 %d 条结果（每个键调用一次 reg.exe，条目多时需要稍等）…": "Exporting %d results (one reg.exe call per key, this may take a while)…",
		"正在备份 %d 项（每个键调用一次 reg.exe，条目多时需要稍等）…":   "Backing up %d keys (one reg.exe call per key, this may take a while)…",
		// dialog titles
		"提示":      "Notice",
		"错误":      "Error",
		"完成":      "Done",
		"搜索失败":    "Search failed",
		"确认删除":    "Confirm delete",
		"删除整项":    "Delete keys",
		"删除结果":    "Delete result",
		"已中止":     "Aborted",
		"文件类型不对":  "Wrong file type",
		"加载失败":    "Load failed",
		"卸载失败":    "Unload failed",
		"需要管理员权限": "Administrator required",
		// dialog bodies
		"本工具必须 Administrator 权限才能删除受保护的系统注册表项。\n\n请在 UAC 提示中选择「是」，或右键选择「以管理员身份运行」。": "This tool needs Administrator rights to delete protected registry keys.\n\nChoose \"Yes\" in the UAC prompt, or right-click and select \"Run as administrator\".",
		"没有找到匹配项。\n\n本次搜索条件：":              "No matches found.\n\nSearch criteria: ",
		"请先停止搜索再执行删除。":                     "Stop the search before deleting.",
		"请先在结果列表中选中一行（值或键都行，删除的是它所在的那条键）。": "Select a row in the result list first (a value or key row; the key it belongs to will be deleted).",
		"选中项无法对应到结果数据，请重新搜索后再试。":           "The selection no longer maps to result data. Please search again.",
		"没有可导出的结果。":                        "Nothing to export.",
		"导出失败：":                            "Export failed: ",
		"窗口创建失败":                           "Failed to create window",
		"删除完成：成功 %d，失败 %d。\n":              "Delete finished: %d succeeded, %d failed.\n",
		"删除整项%s：成功 %d，失败 %d。":              "Deleted keys%s: %d succeeded, %d failed.",
		"将删除 %d 个整项，连同其下所有子键和值，不可撤销%s：\n\n%s\n\n确定继续？": "About to delete %d keys together with all subkeys and values. This cannot be undone%s:\n\n%s\n\nContinue?",
		"确认文字不正确，请输入 DELETE。":                          "Confirmation text is wrong. Please type DELETE.",
		"正在删除，请稍候…":                                    "Deleting, please wait…",
		"删除还在进行中，请等它结束再操作离线注册表。":                       "A delete is still running. Wait for it to finish before using the offline hive.",
	},
	"zh-Hant": {
		"正在删除，请稍候…":                                 "正在刪除，請稍候…",
		"删除还在进行中，请等它结束再操作离线注册表。":                    "刪除還在進行中，請等它結束再操作離線登錄檔。",
		"正在删除… %d/%d（%d%%）":                         "正在刪除… %d/%d（%d%%）",
		"正在备份… %d/%d（%d%%）":                         "正在備份… %d/%d（%d%%）",
		"正在删除… %d":                                  "正在刪除… %d",
		"正在停止删除…（当前这一条处理完就停）":                       "正在停止刪除…（目前這一條處理完就停）",
		"上一批删除还在进行中，请等它结束，或先点「停止」。":                 "上一批刪除還在進行中，請等它結束，或先點「停止」。",
		"删除还在进行中，请等它结束或先点「停止」再关闭。":                  "刪除還在進行中，請等它結束或先點「停止」再關閉。",
		"已停止删除：处理了 %d 条，成功 %d 条，失败 %d 条——其余 %d 条未动": "已停止刪除：處理了 %d 條，成功 %d 條，失敗 %d 條——其餘 %d 條未動",
		"已停止删除：共 %d 条，处理了 %d 条（成功 %d，失败 %d），其余 %d 条没有被处理，仍在结果列表里。\n": "已停止刪除：共 %d 條，處理了 %d 條（成功 %d，失敗 %d），其餘 %d 條沒有被處理，仍在結果列表裡。\n",
		"已停止删除：共 %d 个整项，处理了 %d 个（成功 %d，失败 %d），其余 %d 个没有被处理。":         "已停止刪除：共 %d 個整項，處理了 %d 個（成功 %d，失敗 %d），其餘 %d 個沒有被處理。",
		"搜索": "搜尋", "停止": "停止", "结果上限": "結果上限", "键名": "機碼名稱", "值名称": "值名稱",
		"值数据": "值資料", "删除时强制接管权限": "刪除時強制接管權限", "删除前备份": "刪除前備份",
		"输出目录…": "輸出目錄…", "导出": "匯出", "加载离线注册表": "載入離線登錄檔", "卸载注册表": "卸載登錄檔",
		"定位": "定位", "删除选中": "刪除選取", "语言": "語言",
		"就绪（双击结果可定位到注册表，Ctrl+A 全选，右键有菜单）": "就緒（雙擊結果可定位到登錄檔，Ctrl+A 全選，右鍵有選單）",
		"输入关键字，如软件名、服务名、CLSID、安装路径":       "輸入關鍵字，如軟體名、服務名、CLSID、安裝路徑",
		"包含匹配": "包含比對", "精确匹配": "精確比對", "通配符 * ?": "萬用字元 * ?", "正则表达式": "正規表示式",
		"四根键全扫": "四根機碼全掃", "仅 HKLM": "僅 HKLM", "仅 HKCU": "僅 HKCU", "仅 HKCR": "僅 HKCR",
		"仅 HKU": "僅 HKU", "仅离线注册表": "僅離線登錄檔",
		"64 位视图": "64 位元檢視", "32 位视图": "32 位元檢視", "64+32（去重）": "64+32（去重）",
		"定位到注册表": "定位到登錄檔", "删除选中的值（保留所在项）": "刪除選取的值（保留所在機碼）",
		"删除选中的整项（含子键与值）": "刪除選取的整項（含子機碼與值）", "删除此值": "刪除此值",
		"删除本项所在整项（含子键与值）": "刪除本項所在整項（含子機碼與值）", "删除本项（含子键与值）": "刪除本項（含子機碼與值）",
		"项名命中": "項名命中", "值名命中": "值名命中", "值数据命中": "值資料命中", "%s（共 %d 条）": "%s（共 %d 筆）",
		"类型": "類型", "路径": "路徑", "名称": "名稱", "数据类型": "資料類型", "数据": "資料", "最后写入": "最後寫入",
		"键": "機碼", "值": "值", "(默认)": "(預設)",
		"就绪": "就緒", "正在停止…": "正在停止…",
		"搜索中… 已扫描 %d 个键，命中 %d 条":            "搜尋中… 已掃描 %d 個機碼，命中 %d 筆",
		"共 %d 条结果，已选中 %d 条（双击定位 / 右键操作）":    "共 %d 筆結果，已選取 %d 筆（雙擊定位 / 右鍵操作）",
		"共 %d 条结果（双击定位 / Ctrl+A 全选 / 右键操作）": "共 %d 筆結果（雙擊定位 / Ctrl+A 全選 / 右鍵操作）",
		"就绪 — 双击结果可定位到注册表，Ctrl+A 全选，右键有菜单":  "就緒 — 雙擊結果可定位到登錄檔，Ctrl+A 全選，右鍵有選單",
		"已手动停止：%d 条，耗时 %.2f 秒%s":            "已手動停止：%d 筆，耗時 %.2f 秒%s",
		"完成：%d 条，耗时 %.2f 秒%s":               "完成：%d 筆，耗時 %.2f 秒%s",
		"已达结果上限 %d 条，结果可能不完整（收紧条件或调大上限）":    "已達結果上限 %d 筆，結果可能不完整（收緊條件或調大上限）",
		"，已自动去重":      "，已自動去重",
		"未找到匹配项 — %s": "未找到符合項目 — %s",
		"输出目录：%s":     "輸出目錄：%s", "已导出 .reg：%s": "已匯出 .reg：%s", "已导出 CSV：%s": "已匯出 CSV：%s",
		"已导出 %d 条：\n%s": "已匯出 %d 筆：\n%s",
		"已定位到该值所属的键：%s（值 %s 在右侧面板）": "已定位到該值所屬的機碼：%s（值 %s 在右側面板）",
		"已在注册表中定位：%s":               "已在登錄檔中定位：%s", "已取消删除": "已取消刪除",
		"正在导出 %d 条结果（每个键调用一次 reg.exe，条目多时需要稍等）…": "正在匯出 %d 筆結果（每個機碼呼叫一次 reg.exe，筆數多時需稍候）…",
		"正在备份 %d 项（每个键调用一次 reg.exe，条目多时需要稍等）…":   "正在備份 %d 項（每個機碼呼叫一次 reg.exe，筆數多時需稍候）…",
		"提示": "提示", "错误": "錯誤", "完成": "完成", "搜索失败": "搜尋失敗", "确认删除": "確認刪除",
		"删除整项": "刪除整項", "删除结果": "刪除結果", "已中止": "已中止", "文件类型不对": "檔案類型不對",
		"加载失败": "載入失敗", "卸载失败": "卸載失敗", "需要管理员权限": "需要系統管理員權限",
		"请先停止搜索再执行删除。": "請先停止搜尋再執行刪除。",
		"没有可导出的结果。":    "沒有可匯出的結果。",
	},
	"ja": {
		"正在删除，请稍候…":                                 "削除中です。しばらくお待ちください…",
		"删除还在进行中，请等它结束再操作离线注册表。":                    "削除が実行中です。完了してからオフライン ハイブを操作してください。",
		"正在删除… %d/%d（%d%%）":                         "削除中… %d/%d（%d%%）",
		"正在备份… %d/%d（%d%%）":                         "バックアップ中… %d/%d（%d%%）",
		"正在删除… %d":                                  "削除中… %d",
		"正在停止删除…（当前这一条处理完就停）":                       "停止しています…（現在の項目が終わると停止します）",
		"上一批删除还在进行中，请等它结束，或先点「停止」。":                 "前回の削除がまだ実行中です。完了を待つか、先に「停止」を押してください。",
		"删除还在进行中，请等它结束或先点「停止」再关闭。":                  "削除が実行中です。完了を待つか「停止」を押してから閉じてください。",
		"已停止删除：处理了 %d 条，成功 %d 条，失败 %d 条——其余 %d 条未动": "削除を停止：%d 件を処理、成功 %d 件、失敗 %d 件——残り %d 件は未処理",
		"已停止删除：共 %d 条，处理了 %d 条（成功 %d，失败 %d），其余 %d 条没有被处理，仍在结果列表里。\n": "削除を停止：全 %d 件中 %d 件を処理（成功 %d、失敗 %d）、残り %d 件は未処理で一覧に残っています。\n",
		"已停止删除：共 %d 个整项，处理了 %d 个（成功 %d，失败 %d），其余 %d 个没有被处理。":         "削除を停止：全 %d 個のキーのうち %d 個を処理（成功 %d、失敗 %d）、残り %d 個は未処理です。",
		"搜索": "検索", "停止": "停止", "结果上限": "件数上限", "键名": "キー名", "值名称": "値の名前",
		"值数据": "値のデータ", "删除时强制接管权限": "所有権を取得", "删除前备份": "バックアップ",
		"输出目录…": "出力先…", "导出": "エクスポート", "加载离线注册表": "オフライン ハイブ", "卸载注册表": "ハイブを解放",
		"定位": "ジャンプ", "删除选中": "削除", "语言": "言語",
		"就绪（双击结果可定位到注册表，Ctrl+A 全选，右键有菜单）": "待機中（結果をダブルクリックでレジストリにジャンプ、Ctrl+A で全選択、右クリックでメニュー）",
		"输入关键字，如软件名、服务名、CLSID、安装路径":       "キーワードを入力（アプリ名、サービス名、CLSID、インストール先など）",
		"包含匹配": "部分一致", "精确匹配": "完全一致", "通配符 * ?": "ワイルドカード * ?", "正则表达式": "正規表現",
		"四根键全扫": "全ハイブ", "仅 HKLM": "HKLM のみ", "仅 HKCU": "HKCU のみ", "仅 HKCR": "HKCR のみ",
		"仅 HKU": "HKU のみ", "仅离线注册表": "オフラインのみ",
		"64 位视图": "64 ビット", "32 位视图": "32 ビット", "64+32（去重）": "64+32（重複除去）",
		"定位到注册表": "レジストリで開く", "删除选中的值（保留所在项）": "選択した値を削除（キーは残す）",
		"删除选中的整项（含子键与值）": "選択したキーを削除（サブキーと値を含む）", "删除此值": "この値を削除",
		"删除本项所在整项（含子键与值）": "このキー全体を削除（サブキーと値を含む）", "删除本项（含子键与值）": "このキーを削除（サブキーと値を含む）",
		"项名命中": "キー名の一致", "值名命中": "値名の一致", "值数据命中": "値データの一致", "%s（共 %d 条）": "%s（%d 件）",
		"类型": "種類", "路径": "パス", "名称": "名前", "数据类型": "データ型", "数据": "データ", "最后写入": "最終更新",
		"键": "キー", "值": "値", "(默认)": "(既定)",
		"就绪": "待機中", "正在停止…": "停止中…",
		"搜索中… 已扫描 %d 个键，命中 %d 条":            "検索中… %d 個のキーを走査、%d 件一致",
		"共 %d 条结果，已选中 %d 条（双击定位 / 右键操作）":    "%d 件の結果、%d 件選択中（ダブルクリックでジャンプ / 右クリックでメニュー）",
		"共 %d 条结果（双击定位 / Ctrl+A 全选 / 右键操作）": "%d 件の結果（ダブルクリックでジャンプ / Ctrl+A / 右クリック）",
		"就绪 — 双击结果可定位到注册表，Ctrl+A 全选，右键有菜单":  "待機中 — 結果をダブルクリックでジャンプ、Ctrl+A で全選択、右クリックでメニュー",
		"已手动停止：%d 条，耗时 %.2f 秒%s":            "手動停止：%d 件、%.2f 秒%s",
		"完成：%d 条，耗时 %.2f 秒%s":               "完了：%d 件、%.2f 秒%s",
		"已达结果上限 %d 条，结果可能不完整（收紧条件或调大上限）":    "上限 %d 件に到達。結果が不完全な可能性があります（条件を絞るか上限を上げてください）",
		"，已自动去重":      "（重複を自動除去）",
		"未找到匹配项 — %s": "一致する項目なし — %s",
		"输出目录：%s":     "出力先：%s", "已导出 .reg：%s": ".reg を書き出しました：%s", "已导出 CSV：%s": "CSV を書き出しました：%s",
		"已导出 %d 条：\n%s": "%d 件を書き出しました：\n%s",
		"已定位到该值所属的键：%s（值 %s 在右侧面板）": "値が属するキーを開きました：%s（値 %s は右側）",
		"已在注册表中定位：%s":               "レジストリで開きました：%s", "已取消删除": "削除を中止しました",
		"正在导出 %d 条结果（每个键调用一次 reg.exe，条目多时需要稍等）…": "%d 件を書き出し中（キーごとに reg.exe を呼ぶため時間がかかります）…",
		"正在备份 %d 项（每个键调用一次 reg.exe，条目多时需要稍等）…":   "%d 個をバックアップ中（キーごとに reg.exe を呼ぶため時間がかかります）…",
		"提示": "お知らせ", "错误": "エラー", "完成": "完了", "搜索失败": "検索失敗", "确认删除": "削除の確認",
		"删除整项": "キーの削除", "删除结果": "削除結果", "已中止": "中止しました", "文件类型不对": "ファイル形式が違います",
		"加载失败": "読み込み失敗", "卸载失败": "解放失敗", "需要管理员权限": "管理者権限が必要です",
		"请先停止搜索再执行删除。": "削除の前に検索を停止してください。",
		"没有可导出的结果。":    "書き出す結果がありません。",
	},
	"ko": {
		"正在删除，请稍候…":                                 "삭제 중입니다. 잠시만 기다려 주세요…",
		"删除还在进行中，请等它结束再操作离线注册表。":                    "삭제가 진행 중입니다. 완료된 후 오프라인 하이브를 조작하세요.",
		"正在删除… %d/%d（%d%%）":                         "삭제 중… %d/%d(%d%%)",
		"正在备份… %d/%d（%d%%）":                         "백업 중… %d/%d(%d%%)",
		"正在删除… %d":                                  "삭제 중… %d",
		"正在停止删除…（当前这一条处理完就停）":                       "중지하는 중…(현재 항목이 끝나면 중지됩니다)",
		"上一批删除还在进行中，请等它结束，或先点「停止」。":                 "이전 삭제 작업이 아직 진행 중입니다. 끝날 때까지 기다리거나 먼저 「중지」를 누르세요.",
		"删除还在进行中，请等它结束或先点「停止」再关闭。":                  "삭제가 진행 중입니다. 완료될 때까지 기다리거나 「중지」를 누른 뒤 닫으세요.",
		"已停止删除：处理了 %d 条，成功 %d 条，失败 %d 条——其余 %d 条未动": "삭제 중지됨: %d개 처리, 성공 %d개, 실패 %d개 — 나머지 %d개는 그대로",
		"已停止删除：共 %d 条，处理了 %d 条（成功 %d，失败 %d），其余 %d 条没有被处理，仍在结果列表里。\n": "삭제 중지됨: 총 %d개 중 %d개 처리(성공 %d, 실패 %d), 나머지 %d개는 처리되지 않았으며 목록에 남아 있습니다.\n",
		"已停止删除：共 %d 个整项，处理了 %d 个（成功 %d，失败 %d），其余 %d 个没有被处理。":         "삭제 중지됨: 총 %d개 키 중 %d개 처리(성공 %d, 실패 %d), 나머지 %d개는 처리되지 않았습니다.",
		"搜索": "검색", "停止": "중지", "结果上限": "결과 상한", "键名": "키 이름", "值名称": "값 이름",
		"值数据": "값 데이터", "删除时强制接管权限": "소유권 획득", "删除前备份": "백업",
		"输出目录…": "출력 폴더…", "导出": "내보내기", "加载离线注册表": "오프라인 하이브", "卸载注册表": "하이브 닫기",
		"定位": "위치 열기", "删除选中": "선택 삭제", "语言": "언어",
		"就绪（双击结果可定位到注册表，Ctrl+A 全选，右键有菜单）": "준비됨 (결과를 두 번 클릭하면 레지스트리에서 열기, Ctrl+A 전체 선택, 우클릭 메뉴)",
		"输入关键字，如软件名、服务名、CLSID、安装路径":       "키워드 입력: 프로그램 이름, 서비스 이름, CLSID, 설치 경로",
		"包含匹配": "부분 일치", "精确匹配": "정확히 일치", "通配符 * ?": "와일드카드 * ?", "正则表达式": "정규식",
		"四根键全扫": "전체 하이브", "仅 HKLM": "HKLM만", "仅 HKCU": "HKCU만", "仅 HKCR": "HKCR만",
		"仅 HKU": "HKU만", "仅离线注册表": "오프라인만",
		"64 位视图": "64비트 보기", "32 位视图": "32비트 보기", "64+32（去重）": "64+32 (중복 제거)",
		"定位到注册表": "레지스트리에서 열기", "删除选中的值（保留所在项）": "선택한 값 삭제 (키는 유지)",
		"删除选中的整项（含子键与值）": "선택한 키 삭제 (하위 키와 값 포함)", "删除此值": "이 값 삭제",
		"删除本项所在整项（含子键与值）": "이 키 전체 삭제 (하위 키와 값 포함)", "删除本项（含子键与值）": "이 키 삭제 (하위 키와 값 포함)",
		"项名命中": "키 이름 일치", "值名命中": "값 이름 일치", "值数据命中": "값 데이터 일치", "%s（共 %d 条）": "%s (%d건)",
		"类型": "종류", "路径": "경로", "名称": "이름", "数据类型": "데이터 형식", "数据": "데이터", "最后写入": "마지막 쓰기",
		"键": "키", "值": "값", "(默认)": "(기본값)",
		"就绪": "준비됨", "正在停止…": "중지 중…",
		"搜索中… 已扫描 %d 个键，命中 %d 条":            "검색 중… %d개 키 검사, %d건 일치",
		"共 %d 条结果，已选中 %d 条（双击定位 / 右键操作）":    "결과 %d건, %d건 선택됨 (두 번 클릭 위치 열기 / 우클릭 메뉴)",
		"共 %d 条结果（双击定位 / Ctrl+A 全选 / 右键操作）": "결과 %d건 (두 번 클릭 위치 열기 / Ctrl+A / 우클릭)",
		"就绪 — 双击结果可定位到注册表，Ctrl+A 全选，右键有菜单":  "준비됨 — 결과를 두 번 클릭하면 열기, Ctrl+A 전체 선택, 우클릭 메뉴",
		"已手动停止：%d 条，耗时 %.2f 秒%s":            "수동 중지: %d건, %.2f초%s",
		"完成：%d 条，耗时 %.2f 秒%s":               "완료: %d건, %.2f초%s",
		"已达结果上限 %d 条，结果可能不完整（收紧条件或调大上限）":    "결과 상한 %d건 도달, 결과가 불완전할 수 있습니다 (조건을 좁히거나 상한을 늘리세요)",
		"，已自动去重":      " (중복 자동 제거)",
		"未找到匹配项 — %s": "일치 항목 없음 — %s",
		"输出目录：%s":     "출력 폴더: %s", "已导出 .reg：%s": ".reg 내보냄: %s", "已导出 CSV：%s": "CSV 내보냄: %s",
		"已导出 %d 条：\n%s": "%d건 내보냄:\n%s",
		"已定位到该值所属的键：%s（值 %s 在右侧面板）": "값이 속한 키를 열었습니다: %s (값 %s 은 오른쪽 창)",
		"已在注册表中定位：%s":               "레지스트리에서 열었습니다: %s", "已取消删除": "삭제 취소됨",
		"正在导出 %d 条结果（每个键调用一次 reg.exe，条目多时需要稍等）…": "%d건 내보내는 중 (키마다 reg.exe 호출, 시간이 걸릴 수 있음)…",
		"正在备份 %d 项（每个键调用一次 reg.exe，条目多时需要稍等）…":   "%d개 백업 중 (키마다 reg.exe 호출, 시간이 걸릴 수 있음)…",
		"提示": "알림", "错误": "오류", "完成": "완료", "搜索失败": "검색 실패", "确认删除": "삭제 확인",
		"删除整项": "키 삭제", "删除结果": "삭제 결과", "已中止": "중단됨", "文件类型不对": "파일 형식이 다름",
		"加载失败": "불러오기 실패", "卸载失败": "닫기 실패", "需要管理员权限": "관리자 권한 필요",
		"请先停止搜索再执行删除。": "삭제 전에 검색을 중지하세요.",
		"没有可导出的结果。":    "내보낼 결과가 없습니다.",
	},
	"fr": {
		"正在删除，请稍候…":                                 "Suppression en cours, veuillez patienter…",
		"删除还在进行中，请等它结束再操作离线注册表。":                    "Une suppression est en cours. Attendez la fin avant d'utiliser la ruche hors ligne.",
		"正在删除… %d/%d（%d%%）":                         "Suppression… %d/%d (%d%%)",
		"正在备份… %d/%d（%d%%）":                         "Sauvegarde… %d/%d (%d%%)",
		"正在删除… %d":                                  "Suppression… %d",
		"正在停止删除…（当前这一条处理完就停）":                       "Arrêt en cours… (l'élément en cours se termine d'abord)",
		"上一批删除还在进行中，请等它结束，或先点「停止」。":                 "La suppression précédente est toujours en cours. Attendez la fin ou cliquez d'abord sur « Arrêter ».",
		"删除还在进行中，请等它结束或先点「停止」再关闭。":                  "Une suppression est en cours. Attendez la fin (ou cliquez sur Arrêter) avant de fermer.",
		"已停止删除：处理了 %d 条，成功 %d 条，失败 %d 条——其余 %d 条未动": "Arrêté : %d traités, %d supprimés, %d échecs — les %d restants intacts",
		"已停止删除：共 %d 条，处理了 %d 条（成功 %d，失败 %d），其余 %d 条没有被处理，仍在结果列表里。\n": "Arrêté : %d au total, %d traités (%d supprimés, %d échecs) ; les %d restants n'ont pas été traités et restent dans la liste.\n",
		"已停止删除：共 %d 个整项，处理了 %d 个（成功 %d，失败 %d），其余 %d 个没有被处理。":         "Arrêté : %d clés au total, %d traitées (%d supprimées, %d échecs) ; les %d restantes n'ont pas été traitées.",
		"搜索": "Rechercher", "停止": "Arrêter", "结果上限": "Limite", "键名": "Clé", "值名称": "Valeur",
		"值数据": "Données", "删除时强制接管权限": "Prendre possession", "删除前备份": "Sauvegarder",
		"输出目录…": "Dossier…", "导出": "Exporter", "加载离线注册表": "Charger ruche", "卸载注册表": "Démonter la ruche",
		"定位": "Aller", "删除选中": "Supprimer", "语言": "Langue",
		"就绪（双击结果可定位到注册表，Ctrl+A 全选，右键有菜单）": "Prêt — double-clic pour localiser dans le registre, Ctrl+A pour tout sélectionner, clic droit pour le menu",
		"输入关键字，如软件名、服务名、CLSID、安装路径":       "Saisir un mot-clé : nom d'application, service, CLSID ou chemin d'installation",
		"包含匹配": "Contient", "精确匹配": "Exact", "通配符 * ?": "Joker * ?", "正则表达式": "Expression régulière",
		"四根键全扫": "Toutes les ruches", "仅 HKLM": "HKLM seul", "仅 HKCU": "HKCU seul", "仅 HKCR": "HKCR seul",
		"仅 HKU": "HKU seul", "仅离线注册表": "Hors ligne seul",
		"64 位视图": "Vue 64 bits", "32 位视图": "Vue 32 bits", "64+32（去重）": "64+32 (dédoublonné)",
		"定位到注册表": "Localiser dans le registre", "删除选中的值（保留所在项）": "Supprimer les valeurs (garder les clés)",
		"删除选中的整项（含子键与值）": "Supprimer les clés (avec sous-clés et valeurs)", "删除此值": "Supprimer cette valeur",
		"删除本项所在整项（含子键与值）": "Supprimer toute la clé (sous-clés et valeurs)", "删除本项（含子键与值）": "Supprimer cette clé (sous-clés et valeurs)",
		"项名命中": "Correspondances sur le nom de clé", "值名命中": "Correspondances sur le nom de valeur", "值数据命中": "Correspondances sur les données",
		"%s（共 %d 条）": "%s (%d)",
		"类型":         "Type", "路径": "Chemin", "名称": "Nom", "数据类型": "Type de données", "数据": "Données", "最后写入": "Dernière écriture",
		"键": "Clé", "值": "Valeur", "(默认)": "(Par défaut)",
		"就绪": "Prêt", "正在停止…": "Arrêt…",
		"搜索中… 已扫描 %d 个键，命中 %d 条":            "Recherche… %d clés analysées, %d résultats",
		"共 %d 条结果，已选中 %d 条（双击定位 / 右键操作）":    "%d résultats, %d sélectionnés (double-clic pour localiser / clic droit)",
		"共 %d 条结果（双击定位 / Ctrl+A 全选 / 右键操作）": "%d résultats (double-clic / Ctrl+A / clic droit)",
		"就绪 — 双击结果可定位到注册表，Ctrl+A 全选，右键有菜单":  "Prêt — double-clic pour localiser, Ctrl+A pour tout sélectionner, clic droit pour le menu",
		"已手动停止：%d 条，耗时 %.2f 秒%s":            "Arrêté : %d résultats en %.2f s%s",
		"完成：%d 条，耗时 %.2f 秒%s":               "Terminé : %d résultats en %.2f s%s",
		"已达结果上限 %d 条，结果可能不完整（收紧条件或调大上限）":    "Limite de %d atteinte, résultats peut-être incomplets (affinez les critères ou augmentez la limite)",
		"，已自动去重":      " (dédoublonné automatiquement)",
		"未找到匹配项 — %s": "Aucun résultat — %s",
		"输出目录：%s":     "Dossier de sortie : %s", "已导出 .reg：%s": ".reg exporté : %s", "已导出 CSV：%s": "CSV exporté : %s",
		"已导出 %d 条：\n%s": "%d lignes exportées :\n%s",
		"已定位到该值所属的键：%s（值 %s 在右侧面板）": "Clé localisée : %s (valeur %s dans le volet droit)",
		"已在注册表中定位：%s":               "Localisé dans le registre : %s", "已取消删除": "Suppression annulée",
		"正在导出 %d 条结果（每个键调用一次 reg.exe，条目多时需要稍等）…": "Export de %d résultats (un appel reg.exe par clé, cela peut prendre du temps)…",
		"正在备份 %d 项（每个键调用一次 reg.exe，条目多时需要稍等）…":   "Sauvegarde de %d clés (un appel reg.exe par clé, cela peut prendre du temps)…",
		"提示": "Information", "错误": "Erreur", "完成": "Terminé", "搜索失败": "Échec de la recherche", "确认删除": "Confirmer la suppression",
		"删除整项": "Supprimer les clés", "删除结果": "Résultat de la suppression", "已中止": "Interrompu", "文件类型不对": "Type de fichier incorrect",
		"加载失败": "Échec du chargement", "卸载失败": "Échec du démontage", "需要管理员权限": "Droits administrateur requis",
		"请先停止搜索再执行删除。": "Arrêtez la recherche avant de supprimer.",
		"没有可导出的结果。":    "Aucun résultat à exporter.",
	},
	"ru": {
		"正在删除，请稍候…":                                 "Идёт удаление, подождите…",
		"删除还在进行中，请等它结束再操作离线注册表。":                    "Удаление ещё выполняется. Дождитесь завершения, прежде чем работать с офлайн-hive.",
		"正在删除… %d/%d（%d%%）":                         "Удаление… %d/%d (%d%%)",
		"正在备份… %d/%d（%d%%）":                         "Резервное копирование… %d/%d (%d%%)",
		"正在删除… %d":                                  "Удаление… %d",
		"正在停止删除…（当前这一条处理完就停）":                       "Остановка… (текущий элемент будет завершён)",
		"上一批删除还在进行中，请等它结束，或先点「停止」。":                 "Предыдущее удаление ещё выполняется. Дождитесь завершения или нажмите «Стоп».",
		"删除还在进行中，请等它结束或先点「停止」再关闭。":                  "Удаление ещё выполняется. Дождитесь завершения (или нажмите «Стоп») перед закрытием.",
		"已停止删除：处理了 %d 条，成功 %d 条，失败 %d 条——其余 %d 条未动": "Остановлено: обработано %d, удалено %d, ошибок %d — остальные %d не тронуты",
		"已停止删除：共 %d 条，处理了 %d 条（成功 %d，失败 %d），其余 %d 条没有被处理，仍在结果列表里。\n": "Остановлено: всего %d, обработано %d (удалено %d, ошибок %d); остальные %d не обработаны и остались в списке.\n",
		"已停止删除：共 %d 个整项，处理了 %d 个（成功 %d，失败 %d），其余 %d 个没有被处理。":         "Остановлено: всего %d ключей, обработано %d (удалено %d, ошибок %d); остальные %d не обработаны.",
		"搜索": "Поиск", "停止": "Стоп", "结果上限": "Лимит", "键名": "Ключ", "值名称": "Значение",
		"值数据": "Данные", "删除时强制接管权限": "Забирать права", "删除前备份": "Копия",
		"输出目录…": "Папка…", "导出": "Экспорт", "加载离线注册表": "Загрузить куст", "卸载注册表": "Выгрузить куст",
		"定位": "Открыть", "删除选中": "Удалить", "语言": "Язык",
		"就绪（双击结果可定位到注册表，Ctrl+A 全选，右键有菜单）": "Готово — двойной щелчок открывает ключ в реестре, Ctrl+A — выделить всё, правый клик — меню",
		"输入关键字，如软件名、服务名、CLSID、安装路径":       "Введите слово: имя программы, службы, CLSID или путь установки",
		"包含匹配": "Содержит", "精确匹配": "Точное", "通配符 * ?": "Шаблон * ?", "正则表达式": "Регулярное выражение",
		"四根键全扫": "Все кусты", "仅 HKLM": "Только HKLM", "仅 HKCU": "Только HKCU", "仅 HKCR": "Только HKCR",
		"仅 HKU": "Только HKU", "仅离线注册表": "Только офлайн",
		"64 位视图": "64-бит", "32 位视图": "32-бит", "64+32（去重）": "64+32 (без дублей)",
		"定位到注册表": "Открыть в реестре", "删除选中的值（保留所在项）": "Удалить значения (ключи оставить)",
		"删除选中的整项（含子键与值）": "Удалить ключи (с подключами и значениями)", "删除此值": "Удалить это значение",
		"删除本项所在整项（含子键与值）": "Удалить весь ключ (с подключами и значениями)", "删除本项（含子键与值）": "Удалить этот ключ (с подключами и значениями)",
		"项名命中": "Совпадения по имени ключа", "值名命中": "Совпадения по имени значения", "值数据命中": "Совпадения по данным",
		"%s（共 %d 条）": "%s (всего %d)",
		"类型":         "Тип", "路径": "Путь", "名称": "Имя", "数据类型": "Тип данных", "数据": "Данные", "最后写入": "Изменён",
		"键": "Ключ", "值": "Значение", "(默认)": "(По умолчанию)",
		"就绪": "Готово", "正在停止…": "Остановка…",
		"搜索中… 已扫描 %d 个键，命中 %d 条":            "Поиск… проверено %d ключей, найдено %d",
		"共 %d 条结果，已选中 %d 条（双击定位 / 右键操作）":    "%d результатов, выбрано %d (двойной щелчок — перейти / правый клик — меню)",
		"共 %d 条结果（双击定位 / Ctrl+A 全选 / 右键操作）": "%d результатов (двойной щелчок / Ctrl+A / правый клик)",
		"就绪 — 双击结果可定位到注册表，Ctrl+A 全选，右键有菜单":  "Готово — двойной щелчок открывает ключ, Ctrl+A — выделить всё, правый клик — меню",
		"已手动停止：%d 条，耗时 %.2f 秒%s":            "Остановлено: %d результатов за %.2f с%s",
		"完成：%d 条，耗时 %.2f 秒%s":               "Готово: %d результатов за %.2f с%s",
		"已达结果上限 %d 条，结果可能不完整（收紧条件或调大上限）":    "Достигнут лимит %d, результаты могут быть неполными (уточните условия или увеличьте лимит)",
		"，已自动去重":      " (дубликаты удалены)",
		"未找到匹配项 — %s": "Совпадений нет — %s",
		"输出目录：%s":     "Папка вывода: %s", "已导出 .reg：%s": "Экспортирован .reg: %s", "已导出 CSV：%s": "Экспортирован CSV: %s",
		"已导出 %d 条：\n%s": "Экспортировано %d строк:\n%s",
		"已定位到该值所属的键：%s（值 %s 在右侧面板）": "Открыт ключ: %s (значение %s в правой панели)",
		"已在注册表中定位：%s":               "Открыто в реестре: %s", "已取消删除": "Удаление отменено",
		"正在导出 %d 条结果（每个键调用一次 reg.exe，条目多时需要稍等）…": "Экспорт %d результатов (по одному вызову reg.exe на ключ, может занять время)…",
		"正在备份 %d 项（每个键调用一次 reg.exe，条目多时需要稍等）…":   "Резервное копирование %d ключей (по одному вызову reg.exe на ключ)…",
		"提示": "Сообщение", "错误": "Ошибка", "完成": "Готово", "搜索失败": "Ошибка поиска", "确认删除": "Подтвердите удаление",
		"删除整项": "Удаление ключей", "删除结果": "Результат удаления", "已中止": "Прервано", "文件类型不对": "Неверный тип файла",
		"加载失败": "Ошибка загрузки", "卸载失败": "Ошибка выгрузки", "需要管理员权限": "Нужны права администратора",
		"请先停止搜索再执行删除。": "Остановите поиск перед удалением.",
		"没有可导出的结果。":    "Нечего экспортировать.",
	},
	"de": {
		"正在删除，请稍候…":                                 "Wird gelöscht, bitte warten…",
		"删除还在进行中，请等它结束再操作离线注册表。":                    "Ein Löschvorgang läuft noch. Warten Sie, bevor Sie den Offline-Hive verwenden.",
		"正在删除… %d/%d（%d%%）":                         "Wird gelöscht… %d/%d (%d%%)",
		"正在备份… %d/%d（%d%%）":                         "Sicherung… %d/%d (%d%%)",
		"正在删除… %d":                                  "Wird gelöscht… %d",
		"正在停止删除…（当前这一条处理完就停）":                       "Wird angehalten… (der aktuelle Eintrag wird noch abgeschlossen)",
		"上一批删除还在进行中，请等它结束，或先点「停止」。":                 "Der vorherige Löschvorgang läuft noch. Warten Sie, bis er fertig ist, oder klicken Sie zuerst auf „Stopp“.",
		"删除还在进行中，请等它结束或先点「停止」再关闭。":                  "Ein Löschvorgang läuft noch. Warten Sie (oder klicken Sie auf „Stopp“), bevor Sie schließen.",
		"已停止删除：处理了 %d 条，成功 %d 条，失败 %d 条——其余 %d 条未动": "Angehalten: %d verarbeitet, %d gelöscht, %d fehlgeschlagen — die übrigen %d unverändert",
		"已停止删除：共 %d 条，处理了 %d 条（成功 %d，失败 %d），其余 %d 条没有被处理，仍在结果列表里。\n": "Angehalten: %d insgesamt, %d verarbeitet (%d gelöscht, %d fehlgeschlagen); die übrigen %d wurden nicht verarbeitet und bleiben in der Liste.\n",
		"已停止删除：共 %d 个整项，处理了 %d 个（成功 %d，失败 %d），其余 %d 个没有被处理。":         "Angehalten: %d Schlüssel insgesamt, %d verarbeitet (%d gelöscht, %d fehlgeschlagen); die übrigen %d wurden nicht verarbeitet.",
		"搜索": "Suchen", "停止": "Stopp", "结果上限": "Limit", "键名": "Schlüssel", "值名称": "Wertname",
		"值数据": "Wertdaten", "删除时强制接管权限": "Besitz übernehmen", "删除前备份": "Sichern",
		"输出目录…": "Ordner…", "导出": "Exportieren", "加载离线注册表": "Hive laden", "卸载注册表": "Hive entladen",
		"定位": "Anzeigen", "删除选中": "Löschen", "语言": "Sprache",
		"就绪（双击结果可定位到注册表，Ctrl+A 全选，右键有菜单）": "Bereit — Doppelklick öffnet den Schlüssel, Strg+A wählt alles, Rechtsklick öffnet das Menü",
		"输入关键字，如软件名、服务名、CLSID、安装路径":       "Suchbegriff eingeben: Programmname, Dienst, CLSID oder Installationspfad",
		"包含匹配": "Enthält", "精确匹配": "Exakt", "通配符 * ?": "Platzhalter * ?", "正则表达式": "Regex",
		"四根键全扫": "Alle Hives", "仅 HKLM": "Nur HKLM", "仅 HKCU": "Nur HKCU", "仅 HKCR": "Nur HKCR",
		"仅 HKU": "Nur HKU", "仅离线注册表": "Nur offline",
		"64 位视图": "64-Bit", "32 位视图": "32-Bit", "64+32（去重）": "64+32 (entdoppelt)",
		"定位到注册表": "Im Registrierungseditor zeigen", "删除选中的值（保留所在项）": "Gewählte Werte löschen (Schlüssel behalten)",
		"删除选中的整项（含子键与值）": "Gewählte Schlüssel löschen (mit Unterschlüsseln)", "删除此值": "Diesen Wert löschen",
		"删除本项所在整项（含子键与值）": "Ganzen Schlüssel löschen (mit Unterschlüsseln)", "删除本项（含子键与值）": "Diesen Schlüssel löschen (mit Unterschlüsseln)",
		"项名命中": "Treffer im Schlüsselnamen", "值名命中": "Treffer im Wertnamen", "值数据命中": "Treffer in den Wertdaten",
		"%s（共 %d 条）": "%s (%d)",
		"类型":         "Typ", "路径": "Pfad", "名称": "Name", "数据类型": "Datentyp", "数据": "Daten", "最后写入": "Zuletzt geändert",
		"键": "Schlüssel", "值": "Wert", "(默认)": "(Standard)",
		"就绪": "Bereit", "正在停止…": "Wird gestoppt…",
		"搜索中… 已扫描 %d 个键，命中 %d 条":            "Suche… %d Schlüssel geprüft, %d Treffer",
		"共 %d 条结果，已选中 %d 条（双击定位 / 右键操作）":    "%d Ergebnisse, %d ausgewählt (Doppelklick zum Anzeigen / Rechtsklick für Menü)",
		"共 %d 条结果（双击定位 / Ctrl+A 全选 / 右键操作）": "%d Ergebnisse (Doppelklick / Strg+A / Rechtsklick)",
		"就绪 — 双击结果可定位到注册表，Ctrl+A 全选，右键有菜单":  "Bereit — Doppelklick öffnet den Schlüssel, Strg+A wählt alles, Rechtsklick öffnet das Menü",
		"已手动停止：%d 条，耗时 %.2f 秒%s":            "Gestoppt: %d Ergebnisse in %.2f s%s",
		"完成：%d 条，耗时 %.2f 秒%s":               "Fertig: %d Ergebnisse in %.2f s%s",
		"已达结果上限 %d 条，结果可能不完整（收紧条件或调大上限）":    "Limit von %d erreicht, Ergebnis evtl. unvollständig (Kriterien eingrenzen oder Limit erhöhen)",
		"，已自动去重":      " (automatisch entdoppelt)",
		"未找到匹配项 — %s": "Keine Treffer — %s",
		"输出目录：%s":     "Ausgabeordner: %s", "已导出 .reg：%s": ".reg exportiert: %s", "已导出 CSV：%s": "CSV exportiert: %s",
		"已导出 %d 条：\n%s": "%d Zeilen exportiert:\n%s",
		"已定位到该值所属的键：%s（值 %s 在右侧面板）": "Schlüssel geöffnet: %s (Wert %s im rechten Bereich)",
		"已在注册表中定位：%s":               "Im Registrierungseditor gezeigt: %s", "已取消删除": "Löschen abgebrochen",
		"正在导出 %d 条结果（每个键调用一次 reg.exe，条目多时需要稍等）…": "%d Ergebnisse werden exportiert (ein reg.exe-Aufruf pro Schlüssel, kann dauern)…",
		"正在备份 %d 项（每个键调用一次 reg.exe，条目多时需要稍等）…":   "%d Schlüssel werden gesichert (ein reg.exe-Aufruf pro Schlüssel)…",
		"提示": "Hinweis", "错误": "Fehler", "完成": "Fertig", "搜索失败": "Suche fehlgeschlagen", "确认删除": "Löschen bestätigen",
		"删除整项": "Schlüssel löschen", "删除结果": "Löschergebnis", "已中止": "Abgebrochen", "文件类型不对": "Falscher Dateityp",
		"加载失败": "Laden fehlgeschlagen", "卸载失败": "Entladen fehlgeschlagen", "需要管理员权限": "Administratorrechte erforderlich",
		"请先停止搜索再执行删除。": "Bitte zuerst die Suche stoppen.",
		"没有可导出的结果。":    "Nichts zu exportieren.",
	},
}
