# RegeditSearch v1.0.1

小版本更新，修的是 v1.0 发布后收到的反馈，没有新增功能。

---

## 支持的系统

- **Windows 10（64 位）**
- **Windows 11（64 位）**
- Windows Server 2019 及更高版本按同一内核推断可用，未单独验证

## 不支持的系统

- **Windows 7 / 8 / 8.1**：无法运行。Go 1.21 起编译器不再支持这些系统，本项目用 Go 1.27 编译；界面还用了 `SetProcessDpiAwarenessContext`、`GetDpiForWindow` 这类 Windows 10 才有的 DPI 接口。不是打包或运行库的问题，加 manifest 也解决不了。
- **Windows Server 2008 R2 / 2012 / 2012 R2**：同上。
- **32 位（x86）Windows**：本版本只提供 x64 二进制。
- **ARM64**：没有单独构建。

## 本次修复

1. **加载离线 hive 前检查 `.LOG1` / `.LOG2`**：hive 旁边还有日志文件，说明原系统没正常卸载它。原系统下次加载会回放这些日志，在这里做的修改可能被回滚。现在加载前会弹窗说明，默认按钮是"否"。
2. **CSV 新增「实际存储」列**：`HKCR` 是合并视图，同一个 ProgID / CLSID 可能同时存在于 `HKLM\SOFTWARE\Classes`、它的 `Wow6432Node`、`HKCU\Software\Classes`。这一列标明每条命中真实存在于哪几处（`HKLM` / `HKLM (32)` / `HKCU`，多处用 `+` 并列）。命中是值时，查的是这个值本身在不在，不只是父键。
3. **新列放在最后**：前六列（类型 / 路径 / 名称 / 数据类型 / 数据 / 最后写入）顺序和 v1.0 一致，按列号取数的脚本不用改。
4. **文档**：新增「注意事项」五条和「运行环境」一节，明确写出支持与不支持的系统。

## 已知问题与限制

1. **没有代码签名。** 首次运行 SmartScreen 会提示"未知发布者"，需要点"更多信息 → 仍要运行"。校验值见文末。
2. **备份只还原键值，不还原权限。** 备份是 `reg export` 生成的 `.reg`，不含所有者与 ACL。如果删除时强制接管过权限，导回去之后权限仍是改过的状态。系统关键键建议不要接管权限、不要删。
3. **没有一键还原。** 备份是逐条 `.reg`，还原要手动导入或自己写循环。
4. **没有路径白名单 / 黑名单。** 程序不判断某个键是否属于软件本体。只以软件名或公司名为关键词时，结果会包含 `RecentDocs`、`MUICache`、`SharedDLLs`、文件打开历史等引用记录，删除后会影响资源管理器历史和卸载列表。建议先搜索、导出 CSV、按路径筛选，再确定删除范围。
5. **`HKCR` 的删除是三处一起清**，不提供"只删其中一处"。若只需处理用户级或系统级，需参照「实际存储」列手动处理。
6. **「实际存储」是导出那一刻的探测结果**，之后的注册表变化不会反映。三处都探测不到时留空，通常说明条目已被删除，也可能是被其他进程修改过。
7. **导出大量 `HKCR` 结果会慢一些**：值命中需要逐处枚举值名，同一个键只枚举一次（有缓存），但几十万条时仍会明显变慢。
8. **CSV 表头跟随界面语言。** 英文界面导出的表头是 `Type, Path, Name, ...`，脚本中不要硬编码中文表头。
9. **离线 hive 的 `.LOG` 提示只做警告，不阻止加载。** 确认后仍可加载带未回放日志的 hive，风险由使用者承担。加载失败最常见的原因仍是文件被占用。
10. **64 位和 32 位视图同时勾选时只扫描 64 位视图**（32 位独有项通过 `WOW6432Node` 仍可访问），`HKLM` 与 `HKCU` 同时勾选时跳过 `HKCR`。两条去重决定会显示在状态栏，同一条结果不会出现两次，也不会被删除两次。
11. **删除没有回收站。** 注册表删除立即生效，误删只能通过备份或系统还原点恢复。
12. **仅在 Windows 10 build 19044 上实测**，Windows 11 与 Server 2019 / 2022 无验证记录。

## 校验

```
文件：RegeditSearch.exe
大小：2,911,232 字节
SHA256：EB0DCA6D5D2284480D78CC76B441D2A9C6D4D132FC6ED23815B975CB2F4BF7CD
```

---

# English

## Supported systems

- **Windows 10 (64-bit)**
- **Windows 11 (64-bit)**
- Windows Server 2019 and newer share the same kernel and should work; not verified separately

## Not supported

- **Windows 7 / 8 / 8.1**: cannot run. Go 1.21 dropped those targets and this project is built with Go 1.27; the UI also calls `SetProcessDpiAwarenessContext` and `GetDpiForWindow`, which only exist from Windows 10 on. Not a packaging or runtime issue, and a manifest cannot fix it.
- **Windows Server 2008 R2 / 2012 / 2012 R2**: same reasons.
- **32-bit (x86) Windows**: this release ships an x64 binary only.
- **ARM64**: no separate build.

## Fixed in 1.0.1

1. **`.LOG1` / `.LOG2` check before loading an offline hive.** Leftover log files mean the hive was not unmounted cleanly; the original system replays them on its next load and may roll back edits made here. A dialog now explains this before loading, with "No" as the default button.
2. **New "Actual store" CSV column.** `HKCR` is a merged view, so one ProgID / CLSID can sit in `HKLM\SOFTWARE\Classes`, its `Wow6432Node` and `HKCU\Software\Classes` at the same time. The column reports which of those stores the row really exists in (`HKLM` / `HKLM (32)` / `HKCU`, joined with `+`). For a value row it checks that this exact value is there, not merely its parent key.
3. **The new column is appended last.** The first six columns (type / path / name / data type / data / last write) keep the v1.0 order, so scripts that read by column index keep working.
4. **Documentation.** Five caveats and a requirements section were added, with supported and unsupported systems spelled out.

## Known issues and limitations

1. **No code signature.** SmartScreen warns about an unknown publisher on first run; click "More info → Run anyway". Checksum at the end.
2. **Backups restore keys and values, not permissions.** The backup is a `reg export` file, which carries no owner and no ACL. If deletion took ownership of a key, importing the file back leaves the modified permissions in place. Do not take ownership of system keys, and do not delete them.
3. **No one-click restore.** Backups are one `.reg` per target; restoring means importing them by hand or writing your own loop.
4. **No path allow / deny list.** The tool does not determine whether a key belongs to the product itself. Searching a company or product name also returns reference records such as `RecentDocs`, `MUICache`, `SharedDLLs` and file-open history, and deleting them affects Explorer history and the uninstall list. Search first, export the CSV, filter by path, then decide the deletion scope.
5. **`HKCR` deletion clears all three stores at once**; there is no "delete only the user store" option. Use the "Actual store" column and edit by hand if that granularity is required.
6. **The "Actual store" column reflects the moment of export.** Later changes are not reflected, and an empty cell means none of the three stores held the entry at that moment, which usually means it was already deleted, though it may also have been changed by another process.
7. **Exporting many `HKCR` rows is slower.** Value rows need the value names enumerated per store; one key is enumerated once (cached), but hundreds of thousands of rows still take noticeably longer.
8. **The CSV header follows the UI language.** An English UI writes `Type, Path, Name, ...`; scripts should not hard-code the Chinese header.
9. **A dirty hive produces a warning only; the load is not blocked.** After confirming, a hive with unreplayed logs can still be loaded, at the user's own risk. The most common cause of a failed load remains a file held open by another process.
10. **Ticking both registry views scans the 64-bit view only** (32-bit entries are still reached through `WOW6432Node`), and ticking both `HKLM` and `HKCU` skips `HKCR`. Both decisions are shown in the status bar so no entry is counted or deleted twice.
11. **Deletion has no recycle bin.** Registry deletion takes effect immediately; a mistake can only be undone from a backup or a system restore point.
12. **Tested on Windows 10 build 19044 only.** Windows 11 and Server 2019 / 2022 have no verification record.

## Checksum

```
File:   RegeditSearch.exe
Size:   2,911,232 bytes
SHA256: EB0DCA6D5D2284480D78CC76B441D2A9C6D4D132FC6ED23815B975CB2F4BF7CD
```