package main

// English versions of the long paragraph strings, so other languages fall back to English rather than Chinese when these are missing
var enExtra = map[string]string{
	"离线注册表: ": "Offline hive: ",
	"（未勾选）":   "(none selected)",
	"取消":      "Cancel",
	"二次确认":    "Confirm",
	"未找到匹配项":  "No matches",
	"选择输出目录（导出的 CSV 与删除备份都存放在这里）": "Choose the output folder (exported CSV and delete backups go here)",
	"导出搜索结果（保存类型默认 REG，可另选 CSV）":  "Export results (default type REG, CSV optional)",
	"导出搜索结果（.reg 可双击导入还原）":        "Export results (.reg can be imported by double-click)",
	"注册表文件 (*.reg)":               "Registry files (*.reg)",
	"CSV 表格 (*.csv)":              "CSV table (*.csv)",

	// no-result prompt
	"\n\n已经是条件最宽松的搜索（包含匹配 + 键名/值名称/值数据全开）。\n请检查关键字拼写，或换一个更短的关键字再试。": "\n\nThis is already the loosest search (Contains + key name / value name / value data).\nCheck the spelling, or try a shorter keyword.",
	"\n\n要改成「包含匹配」，并同时搜索「键名 + 值名称 + 值数据」再搜一次吗？":                     "\n\nSwitch to Contains and search key name + value name + value data again?",

	// search condition description, shown in the status bar and the no-match dialog
	"关键字「%s」，模式 %s，%s，命中位置 %s": "keyword \"%s\", mode %s, %s, matching %s",
	"请输入搜索关键字。":                "Please enter a search keyword.",

	// confirmation before delete
	"备份失败，已中止删除，注册表未做任何改动。\n\n":                        "Backup failed, deletion aborted. Nothing was changed in the registry.\n\n",
	"请先在结果列表中选中要删除的条目（可按住 Ctrl / Shift 多选，Ctrl+A 全选）。": "Select the rows to delete first (Ctrl / Shift for multi-select, Ctrl+A for all).",
	"选中项里没有可删除的“值”。":                                   "The selection contains no values to delete.",
	"将删除 %d 条选中内容（键 %d 条、值 %d 条）。":                     "About to delete %d rows (%d keys, %d values).",
	"将删除 %d 个值，其所属项保留（不会连带删项）。":                        "About to delete %d values; their keys are kept.",
	"\n删空的值所属项会一并删除。":                                  "\nKeys left empty by the deletion are removed as well.",
	"\n\n删除前会自动备份，但注册表改动本身不可撤销。确定删除？":                  "\n\nA backup will be taken first, but registry changes cannot be undone. Delete?",
	"\n\n当前已关闭“删除前备份”，删除后无法恢复。确定删除？":                   "\n\n\"Backup before delete\" is off, this cannot be undone. Delete?",
	"（删除前会自动备份）":                                       " (a backup will be created first)",
	"（当前已关闭“删除前备份”，删除后无法恢复）":                           "(backup is off, this cannot be undone)",
	"\n  …（另有 %d 个）":                                   "\n  …and %d more",
	"\n\n合计 %d 个子键、%d 个值。":                             "\n\n%d subkeys and %d values in total.",
	"\n（选中项含值，删除的是这些值所在的整项）":                           "\n(the selection contains values; the keys that hold them will be deleted)",

	// delete outcome
	"\n已删除的对象：\n· ":     "Deleted:\n· ",
	"\n· …（其余 %d 项见日志）": "…and %d more (see the log)",
	"\n说明：本次只删掉了值；它所属的键里还有其它值或子键，所以键仍然保留。若要把整个键一起删掉，请选中类型为「键」的那一行再删除。\n": "Note: only the value was deleted. Its key still holds other values or subkeys, so the key remains. To remove the whole key, select the row whose type is Key and delete that.",
	"\n该值所属的键已无其它内容，已连同空键一并删除。\n":            "The key had nothing left, so the empty key was removed too.",
	"备份目录：\n%s\n备份文件 %d 个，日志 delete_log.txt": "Backup folder:\n%s\n%d backup files, log: delete_log.txt",
	"未做备份（按设置跳过）。日志目录：\n%s":                  "No backup (skipped by setting). Log folder:\n%s",
	"\n\n失败明细（前 8 条）：\n":                     "\n\nFailures (first 8):\n",
	"\n\n失败明细（前 8 条，这些项目没有被删除）：\n":           "\n\nFailures (first 8, these items were NOT deleted):\n",
	"删除完成：成功 %d 条":                           "Delete finished: %d deleted",
	"删除完成：成功 %d 条，失败 %d 条——没删掉的仍留在列表里":       "Delete finished: %d deleted, %d failed — the failed ones stay in the list",
	"\n注意：有 %d 条没删掉，它们仍然留在结果列表里（不会消失），可以再执行一次或先处理下面的原因。\n":                                                                                  "\nNote: %d items were not deleted and stay in the result list. You can run the delete again, or fix the cause below first.\n",
	"\n\n已生成离线删除脚本：\n%s\n若失败原因是安全软件保护，重启进入「安全模式」（或 WinPE）后双击该 .reg 文件导入，即可删掉这些项。":                                                           "\n\nOffline delete script created:\n%s\nIf the failures come from security software, boot into Safe Mode (or WinPE) and double-click this .reg file to delete those keys.",
	"\n\n原因提示：检测到 %s 正在运行。\n这类安全软件的自我保护在驱动层直接拦截注册表写入/删除，此时即使本程序已是管理员、并且成功接管了注册表项的权限，删除依然会返回「拒绝访问」。\n处理办法：退出该安全软件，或在其设置里关闭「自我保护 / 主动防御」后重试。": "\n\nLikely cause: %s is running. Its self-protection blocks registry writes/deletes at driver level; even as administrator with ownership taken, deletes return Access Denied.\nFix: exit that security product, or turn off its self-protection / proactive defense and retry.",
	"\n\n失败明细：\n": "\n\nFailures:\n",
	"\n\n备份目录：\n": "\n\nBackup folder:\n",
	"\n\n检测到 %s 正在运行：其自我保护会在驱动层拦截这类删除（甚至返回成功却不生效）。请关闭其自我保护，或进安全模式后再删。": "\n\n%s is running: its self-protection blocks such deletes at driver level (it may even report success without effect). Turn it off, or delete in Safe Mode.",
	"删除整项%s：成功 %d，失败 %d。": "Deleted keys%s: %d succeeded, %d failed.",
	"删除完成：成功 %d，失败 %d。\n": "Delete finished: %d succeeded, %d failed.\n",
	"已导出 %d 个键为 .reg：\n%s\n\n双击该文件即可导入还原（regedit 会弹一次确认）。": "Exported %d keys to .reg:\n%s\n\nDouble-click the file to import it back (regedit asks once).",
	"\n\n另有 %d 项导出失败（多半是权限不足，请以管理员运行）。":                    "\n\n%d items failed to export (usually insufficient rights, run as administrator).",

	// type-DELETE confirmation dialog, legacy entries kept for a removed feature
	"将删除 %d 个注册表条目，删除后不可恢复（已自动备份 .reg）。\n\n请在下方输入 DELETE 以确认：":                     "About to delete %d registry items. This cannot be undone (a .reg backup was taken).\n\nType DELETE below to confirm:",
	"将删除 %d 个注册表条目，删除后不可恢复。\n\n⚠ 本次未勾选「删除前备份」，没有 .reg 备份可用。\n\n请在下方输入 DELETE 以确认：": "About to delete %d registry items. This cannot be undone.\n\n⚠ \"Backup before delete\" is off, there is no .reg backup.\n\nType DELETE below to confirm:",

	// offline hive entries
	"离线 Hive 卸载失败，改动可能未写回文件：\n": "Failed to unload the offline hive; changes may not have been written back:\n",
	"加载失败：\n": "Load failed:\n",
	"\n\n提示：\n1) WinPE 下请确认该 hive 的 .LOG 文件在同一目录\n2) 若系统正在运行，先在其他系统/PE 中操作，避免文件被占用":                                                                                                                    "\n\nTips:\n1) Under WinPE, make sure the hive's .LOG files are in the same folder\n2) If Windows is running, operate from another system/PE so the file is not locked",
	"这是 .reg 文本导出文件，不是配置单元。\n\n请选择 Windows 的 hive 文件，例如：\n  Windows\\System32\\config\\SOFTWARE\n  Windows\\System32\\config\\SYSTEM\n  用户目录\\NTUSER.DAT\n\n（扩展名可能是 .hive，也可能没有扩展名，直接从文件对话框选「所有文件」即可）": "This is a .reg text export, not a hive file.\n\nPick a Windows hive file instead, for example:\n  Windows\\System32\\config\\SOFTWARE\n  Windows\\System32\\config\\SYSTEM\n  Users\\<name>\\NTUSER.DAT\n\n(The extension may be .hive or missing; choose \"All files\" in the dialog.)",
	"请先停止搜索。": "Please stop the search first.",
}

func init() {
	if m := dicts["en"]; m != nil {
		for k, v := range enExtra {
			m[k] = v
		}
	}
}
