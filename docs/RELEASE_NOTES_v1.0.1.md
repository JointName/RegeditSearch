# RegeditSearch v1.0.1

小版本更新，修的是 v1.0 发布后收到的反馈，没有新增功能。

---

## 支持的系统

| 系统 | 状态 |
| --- | --- |
| Windows 10（x64，1809 及以上） | 已实测（Windows 10 IoT 企业版 LTSC，build 19044） |
| Windows 11（x64） | 同内核，预期可用，**未实测** |
| Windows Server 2019 / 2022（x64） | 同内核，预期可用，**未实测** |
| Windows 10 1607–1803（x64） | 用到的 DPI 接口（`GetDpiForWindow` 1607+、`SetProcessDpiAwarenessContext` 1703+）都在，理论可用，**未实测** |

推荐最低要求：**Windows 10 1809（10.0.17763）/ Server 2019，64 位**。低于它没测过，别在生产机上赌。

## 不支持的系统

- **Windows 7 / 8 / 8.1**：无法运行。Go 1.21 起编译器不再生成这些系统的可执行文件，本项目用 Go 1.27 编译；界面还用到 `SetProcessDpiAwarenessContext`、`GetDpiForWindow` 这类 Windows 10 才有的 DPI 接口。不是打包或运行库的问题，加 manifest 也解决不了。
- **Windows Server 2008 R2 / 2012 / 2012 R2**：同上。
- **32 位（x86）Windows**：本版本只提供 x64 二进制。
- **ARM64**：没有单独提供，可以试 x64 模拟层运行，未测试。

## 本次修复

1. **加载离线 hive 前检查 `.LOG1` / `.LOG2`**：hive 旁边还有日志文件，说明原系统没正常卸载它。原系统下次加载会回放这些日志，在这里做的修改可能被回滚。现在加载前会弹窗说明，默认按钮是"否"。
2. **CSV 新增「实际存储」列**：`HKCR` 是合并视图，同一个 ProgID / CLSID 可能同时存在于 `HKLM\SOFTWARE\Classes`、它的 `Wow6432Node`、`HKCU\Software\Classes`。这一列标明每条命中真实存在于哪几处（`HKLM` / `HKLM (32)` / `HKCU`，多处用 `+` 并列）。命中是值时，查的是这个值本身在不在，不只是父键。
3. **新列放在最后**：前六列（类型 / 路径 / 名称 / 数据类型 / 数据 / 最后写入）顺序和 v1.0 一致，按列号取数的脚本不用改。
4. **文档**：新增「注意事项」五条和「运行环境」一节，明确写出支持与不支持的系统。

## 已知问题与限制

1. **没有代码签名。** 首次运行 SmartScreen 会提示"未知发布者"，需要点"更多信息 → 仍要运行"。校验值见文末。
2. **备份只还原键值，不还原权限。** 备份是 `reg export` 生成的 `.reg`，不含所有者与 ACL。如果删除时强制接管过权限，导回去之后权限仍是改过的状态。系统关键键建议不要接管权限、不要删。
3. **没有一键还原。** 备份是逐条 `.reg`，还原要手动导入或自己写循环。
4. **没有路径白名单 / 黑名单。** 程序判断不了某个键是不是"软件本体"。只搜软件名或公司名会连带命中 `RecentDocs`、`MUICache`、`SharedDLLs`、文件打开历史这类引用记录，删了会让资源管理器历史和卸载列表出问题。建议先搜、导出 CSV、按路径筛、再删。
5. **`HKCR` 的删除是三处一起清**，不提供"只删其中一处"。只想动用户级或只想动系统级，得照「实际存储」列手工处理。
6. **「实际存储」是导出那一刻的探测结果**，之后注册表有变化不会反映。三处都探测不到时留空——多半已经删掉了，也可能是刚被别的进程改过。
7. **导出大量 `HKCR` 结果会慢一些**：值命中要逐处枚举值名，同一个键只枚举一次（有缓存），但几十万条还是会明显变慢。
8. **`CSV` 表头跟着界面语言走。** 英文界面导出的表头是 `Type, Path, Name, ...`，脚本别硬编码中文表头。
9. **离线 hive 的 `.LOG` 只是警告，不阻止加载。** 明知是脏 hive 仍要点"是"才能继续，出问题自己担。加载失败最常见的原因还是文件被占用。
10. **64 位和 32 位视图同时勾选时只扫 64 位视图**（32 位的项通过 `WOW6432Node` 仍然扫得到），`HKLM` 与 `HKCU` 同时勾选时跳过 `HKCR`。这两条会在状态栏提示，避免同一条结果出现两次、被删两次。
11. **删除没有回收站。** 注册表删除是直接生效的，删错了只能靠备份或者系统还原点。
12. **只在 Windows 10 build 19044 上实测过**，Windows 11 与 Server 2019 / 2022 没有验证记录。

## 校验

```
文件：RegeditSearch.exe
大小：2,911,744 字节
SHA256：C9A963D88BDBD61CB9CD2135C1E1BE2B9A1E8B4E66B06F74E527F8F0EE76FD1B
```

---

# English

## Supported systems

| System | Status |
| --- | --- |
| Windows 10 (x64, 1809 or newer) | Tested (Windows 10 IoT Enterprise LTSC, build 19044) |
| Windows 11 (x64) | Same kernel, expected to work, **not tested** |
| Windows Server 2019 / 2022 (x64) | Same kernel, expected to work, **not tested** |
| Windows 10 1607–1803 (x64) | Has the DPI APIs this tool calls (`GetDpiForWindow` 1607+, `SetProcessDpiAwarenessContext` 1703+), should work, **not tested** |

Recommended minimum: **Windows 10 1809 (10.0.17763) / Server 2019, 64-bit**. Nothing below that has been tested; do not bet a production machine on it.

## Not supported

- **Windows 7 / 8 / 8.1**: cannot run. Go 1.21 dropped those targets and this project is built with Go 1.27; the UI also calls `SetProcessDpiAwarenessContext` and `GetDpiForWindow`, which only exist from Windows 10 on. It is not a packaging or runtime issue, and a manifest cannot fix it.
- **Windows Server 2008 R2 / 2012 / 2012 R2**: same reasons.
- **32-bit (x86) Windows**: this release ships an x64 binary only.
- **ARM64**: no separate build; the x64 binary may run under emulation, untested.

## Fixed in 1.0.1

1. **`.LOG1` / `.LOG2` check before loading an offline hive.** Leftover log files mean the hive was not unmounted cleanly; the original system replays them on its next load and may roll back edits made here. A dialog now explains this before loading, with "No" as the default button.
2. **New "Actual store" CSV column.** `HKCR` is a merged view, so one ProgID / CLSID can sit in `HKLM\SOFTWARE\Classes`, its `Wow6432Node` and `HKCU\Software\Classes` at the same time. The column reports which of those stores the row really exists in (`HKLM` / `HKLM (32)` / `HKCU`, joined with `+`). For a value row it checks that this exact value is there, not merely its parent key.
3. **The new column is appended last.** The first six columns (type / path / name / data type / data / last write) keep the v1.0 order, so scripts that read by column index keep working.
4. **Documentation.** Five caveats and a requirements section were added, with supported and unsupported systems spelled out.

## Known issues and limitations

1. **No code signature.** SmartScreen warns about an unknown publisher on first run; click "More info → Run anyway". Checksum at the end.
2. **Backups restore keys and values, not permissions.** The backup is a `reg export` file, which carries no owner and no ACL. If deletion took ownership of a key, importing the file back leaves the modified permissions in place. Do not take ownership of system keys, and do not delete them.
3. **No one-click restore.** Backups are one `.reg` per target; restoring means importing them by hand or writing your own loop.
4. **No path allow / deny list.** The tool cannot tell whether a key belongs to the product itself. Searching a company or product name also hits reference records such as `RecentDocs`, `MUICache`, `SharedDLLs` and file-open history, and deleting those breaks Explorer history and the uninstall list. Search, export the CSV, filter by path, then delete.
5. **`HKCR` deletion clears all three stores at once**; there is no "delete only the user store" option. Use the "Actual store" column and edit by hand if you need that granularity.
6. **The "Actual store" column reflects the moment of export.** Later changes are not reflected, and an empty cell means none of the three stores held it then — usually already deleted, sometimes just changed by another process.
7. **Exporting many `HKCR` rows is slower.** Value rows need the value names enumerated per store; one key is enumerated once (cached), but hundreds of thousands of rows still take noticeably longer.
8. **The CSV header follows the UI language.** An English UI writes `Type, Path, Name, ...`; do not hard-code the Chinese header in scripts.
9. **A dirty hive only warns, it does not stop the load.** You can still click "Yes" and edit a hive that has unreplayed logs — your call, your risk. The usual reason a load fails is still a file held open by something else.
10. **Ticking both registry views scans the 64-bit view only** (32-bit entries are still reached through `WOW6432Node`), and ticking both `HKLM` and `HKCU` skips `HKCR`. Both decisions are shown in the status bar so no entry is counted or deleted twice.
11. **Deletion has no recycle bin.** Registry deletion takes effect immediately; a mistake can only be undone from a backup or a system restore point.
12. **Tested on Windows 10 build 19044 only.** Windows 11 and Server 2019 / 2022 have no verification record.

## Checksum

```
File:   RegeditSearch.exe
Size:   2,911,744 bytes
SHA256: C9A963D88BDBD61CB9CD2135C1E1BE2B9A1E8B4E66B06F74E527F8F0EE76FD1B
```