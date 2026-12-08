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
| `i18n_dict_a.go` / `_b` / `_c` / `_d` / `_e` / `_en` | Additional dictionary entries per language |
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