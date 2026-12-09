# RegeditSearch

[简体中文](README.md) | English

A registry search and delete tool for Windows. Written in Go with a hand-drawn Win32 interface, shipped as a single .exe with no .NET or VC++ runtime dependency.

> This project is not affiliated with Microsoft. It is not an official Microsoft tool and not a replacement for Regedit.

Regedit's built-in Find jumps to one match at a time, makes you press Find Next to go on, cannot filter by value data and cannot export what it found. RegeditSearch turns the same job into a table: one scan lists every matching key and value, double-click jumps to the exact spot, ticking a few rows deletes them in bulk, and deletion can be backed up to `.reg` first.

**Highlights**

- Three match modes: contains, wildcard (`*` `?`), regular expression
- Three search targets, freely combined: key names, value names, value data
- Covers all four roots `HKLM` / `HKCU` / `HKCR` / `HKU`, in 64-bit or 32-bit view
- Adjustable result cap, 20000 by default and 200000 at most; hitting the cap stops the scan and tells you
- Export results to CSV or `.reg`
- Bulk deletion runs in the background with progress and a stop button; every target is re-checked afterwards, and anything that survived is reported as a failure instead of quietly disappearing from the list
- Optional backup before deletion, one `.reg` per target, so a mistake can be imported back
- Can take ownership of a key's ACL when permissions get in the way
- Loads offline hives, so you can analyse the registry of another disk or image
- UI in 8 languages: 简体中文, 繁體中文, English, 日本語, 한국어, Français, Русский, Deutsch
- Single exe, about 2.9 MB, no .NET or VC++ runtime required

## Screenshots

| Chinese UI | English UI |
| --- | --- |
| ![Chinese UI](docs/screenshots/ui-zh.png) | ![English UI](docs/screenshots/ui-en.png) |

## Requirements

- **Supports Windows 10 and Windows 11, 64-bit only.** Windows Server 2019 and newer share the same kernel and have not been verified separately.
- **Windows 7 / 8 / 8.1 and Server 2008 R2 / 2012 / 2012 R2 are not supported**: Go 1.21 dropped those targets and this project is built with Go 1.27; the UI also calls `SetProcessDpiAwarenessContext` and `GetDpiForWindow`, which only exist from Windows 10 on. No 32-bit or ARM64 build either.
- Deleting anything under `HKLM` needs administrator rights; the program asks for elevation on startup.

## Build

Requires Go 1.27 or newer. From the project root:

```
go build -ldflags "-H windowsgui -s -w" -o RegeditSearch.exe .
```

A few things worth knowing:

- **No need to list the files.** The directory is one package, so `go build .` compiles every `.go` file except `*_test.go`. The entry point is `func main()` in `app_main.go`; file names play no part in it.
- **`-H windowsgui` is required**, otherwise the binary opens an extra console window.
- **Do not move or delete `rsrc.syso`**, it carries the icon, version info and manifest, and Go only links `.syso` files sitting next to the sources.
- For a quick run use `go run .` (this one opens a console window; debugging only).

## Usage

Launch `RegeditSearch.exe`. Deleting keys under `HKEY_LOCAL_MACHINE` needs administrator rights.

Command line search (handy for scripts):

```
RegeditSearch.exe -q=Contoso -max=500
```

Other flags: `--hive=<file>` loads an offline hive at startup; `--diag=<file>` writes an environment report; `--acl-selftest` runs the privilege-takeover self check (all three are for troubleshooting and do not affect normal use).

## Caveats

The five points below are where bulk cleanup most often goes wrong. Confirm them before deleting.

1. **`HKCR` is a merged view, not a separate storage location.** The same ProgID / CLSID can exist in `HKLM\SOFTWARE\Classes`, its `Wow6432Node` subtree and `HKCU\Software\Classes` at the same time. Deletion clears all three; the final CSV column, "Actual store", records which of them (`HKLM` / `HKLM (32)` / `HKCU`, joined with `+`) the row currently exists in. For a value row it checks that the value itself exists, not only its parent key. The column is appended last, so the first six columns keep the v1.0 order and scripts that read by index need no change. An empty cell means none of the three held the entry at export time, which usually means it was already deleted, though it may also have been changed by another process. A delete still reported as failed after re-checking generally means one of the three locations remains.
2. **Do not search by product or company name alone.** Searching `Contoso` also returns reference records such as `RecentDocs`, `MUICache`, `SharedDLLs` and file-open history. These are not the product itself, and deleting them affects Explorer history and the uninstall list. Search first, export the CSV, filter by path, then decide the scope. The tool does not interpret what a key means.
3. **A backup restores values, not permissions.** The optional backup is a `reg export` file containing keys and values only, without the owner or ACL. If deletion took ownership of a key, importing the backup leaves the modified permissions in place. Taking ownership of system keys, and deleting them, are both discouraged.
4. **Confirm an offline hive was shut down properly.** If `.LOG1` / `.LOG2` files sit next to the hive, the original system did not unmount that hive cleanly, and the program shows a warning before loading it. That system replays the logs on its next load, so edits made here may be rolled back or leave the hive inconsistent. Copy the hive first, or operate on it after the original system has been shut down properly.
5. **The 32-bit and 64-bit views are never double counted.** When both views are ticked, only the 64-bit view is scanned and 32-bit-only entries remain reachable through `WOW6432Node`; when both `HKLM` and `HKCU` are ticked, `HKCR` is skipped. Both decisions appear in the status bar, so one entry never appears twice or gets deleted twice.

## Tests

```
go test .
```

The tests create, modify and delete real registry keys, so **they must run elevated**, and a full run takes about 3 minutes. Test files are named `*_test.go`, only take part in `go test`, and are never compiled into the released exe.

## Layout

| File | Purpose |
| --- | --- |
| `app_main.go` | Entry point, window, message loop, search/delete/export flows |
| `app_reg.go` | Registry layer: enumeration, value reads, deletion, privilege takeover, offline hives |
| `app_ui.go` | Win32 control wrappers: list view, popup menus, file dialogs |
| `i18n_core.go` | Translation logic and the main 8-language dictionaries |
| `i18n_dict_a.go` / `_b` / `_c` / `_d` / `_e` / `_f` / `_en` | Additional dictionary entries per language |
| `i18n_title.go` | Localized window title |
| `rsrc.syso` | Icon and version resources (build input, do not edit) |
| `assets/` | Icon source files and manifest, needed only to regenerate `rsrc.syso` |
| `*_test.go` | Unit and end-to-end tests |

## About the Chinese strings in the source

All UI text goes through `T()` / `Tf()`, keyed by its Simplified Chinese original. The Chinese left in the source falls into three groups, none of them untranslated leftovers:

- Literal values of `Result.Kind` and `Result.Hit` (`键`, `值`, `值名` …): internal identifiers that are also passed to `T()` as dictionary keys, so the UI shows the translated text.
- Security software labels in `guardRules` (e.g. 360 安全卫士): translated on display, English process names are kept as-is.
- Diagnostic output from `runDiag()` and friends: only written to a log file when a developer is troubleshooting.

Adding a raw Chinese literal for UI text is caught immediately by `TestI18nLiteralScan`, `TestI18nCoverage` and `TestI18nChineseLiteralsHaveEnglish`; `TestI18nNoChineseLeftInLatin` keeps the English, Korean, French, Russian and German sets free of Chinese characters.

## License

MIT, see `LICENSE`.