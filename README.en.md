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

- **Windows 10 1809 (build 17763) or newer, Windows Server 2019 or newer, 64-bit only.**
- Testing was done on Windows 10 IoT Enterprise LTSC (build 19044) only; Windows 11 and Server 2019 / 2022 share the same kernel and should work by API requirements, but have not been tested.
- Windows 7 / 8 / 8.1 and Server 2008 R2 / 2012 / 2012 R2 will not run it, and not out of laziness: Go 1.21 dropped support for those systems for good, and this project is built with Go 1.27; the UI also calls `SetProcessDpiAwarenessContext` and `GetDpiForWindow`, which only exist from Windows 10 on.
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

This part is for people who actually delete something. All five points are places where a real cleanup goes wrong.

1. **`HKCR` is a merged view, not a place on disk.** The same ProgID / CLSID can live in `HKLM\SOFTWARE\Classes`, `HKLM\SOFTWARE\Classes\Wow6432Node` and `HKCU\Software\Classes` at the same time. Deletion clears all three; the CSV export has an extra "Actual store" column at the end telling you which of them (`HKLM` / `HKLM (32)` / `HKCU`, joined with `+`) the row really exists in. It is last on purpose: the first six columns keep the v1.0 order, so scripts that read them by index still work. For a value row it checks that this exact value is there, not just its parent key. An empty cell means none of the three held it at export time — usually already deleted, sometimes just changed by another process. If a delete is reported as failed, one of those three spots usually still holds it.
2. **Do not search by product or company name alone.** Searching `Contoso` also hits reference records such as `RecentDocs`, `MUICache`, `SharedDLLs` and file-open history. Those are not the product, and deleting them only breaks Explorer history and the uninstall list. Search, export the CSV, filter by path, then decide. The tool has no idea what a key means.
3. **A backup restores values, not permissions.** The optional backup is a `reg export` file: keys and values only, no owner and no ACL. If deletion took ownership of a key, importing the `.reg` back leaves the modified permissions in place. Avoid taking ownership of system keys, and avoid deleting them.
4. **Make sure an offline hive was shut down cleanly.** If `.LOG1` / `.LOG2` files sit next to the hive, the original system did not unmount it properly, and the program warns you before loading. That system replays those logs the next time it loads the hive, so edits made here may be rolled back or leave it inconsistent. Copy the hive first, or shut the original system down properly and work on it afterwards.
5. **The two views never double count.** Ticking both 64-bit and 32-bit scans the 64-bit view only (32-bit entries are still reached through `WOW6432Node`), and ticking both `HKLM` and `HKCU` skips `HKCR`. Both decisions are reported in the status bar, so one entry cannot show up twice or be deleted twice.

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