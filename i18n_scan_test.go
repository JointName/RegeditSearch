package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestI18nLiteralScan scans the source for every literal the user can see
// and checks that the English dictionary has a matching entry.
// Only msgBox, setTxt, Tf and errf are covered; literals wrapped in T() are handled by TestI18nCoverage.
func TestI18nLiteralScan(t *testing.T) {
	targets := map[string]bool{
		"msgBox": true, "setTxt": true, "Tf": true, "errf": true, "mk": true,
		"pickFile": true, "pickSaveFile": true, "popupMenu": true,
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	missing := map[string][]string{} // missing text -> where it appears
	fset := token.NewFileSet()
	for _, fn := range files {
		if strings.HasSuffix(fn, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, fn, nil, 0)
		if err != nil {
			t.Fatalf("%s 解析失败：%v", fn, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := ""
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				name = fn.Name
			case *ast.SelectorExpr:
				name = fn.Sel.Name
			}
			if !targets[name] {
				return true
			}
			for _, arg := range call.Args {
				for _, lit := range literalsOf(arg) {
					if !hasCJK(lit) {
						continue
					}
					if _, ok := dicts["en"][lit]; ok {
						continue
					}
					pos := fset.Position(call.Pos()).String()
					missing[lit] = append(missing[lit], pos)
				}
			}
			return true
		})
	}
	if len(missing) == 0 {
		return
	}
	keys := make([]string, 0, len(missing))
	for k := range missing {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	fmt.Fprintf(&b, "以下 %d 条界面文案在英文词典里没有条目（切到英文会显示中文）：\n", len(keys))
	for _, k := range keys {
		show := k
		if len([]rune(show)) > 60 {
			show = string([]rune(show)[:60]) + "…"
		}
		fmt.Fprintf(&b, "  - %q  @ %s\n", show, strings.Join(missing[k], ", "))
	}
	t.Error(b.String())
}

// literalsOf extracts literals from an expression: direct literals plus every part of a concatenation
func literalsOf(e ast.Expr) []string {
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind == token.STRING {
			s, err := strconv.Unquote(v.Value)
			if err != nil {
				return nil
			}
			return []string{s}
		}
	case *ast.BinaryExpr:
		if v.Op == token.ADD {
			return append(literalsOf(v.X), literalsOf(v.Y)...)
		}
	case *ast.ParenExpr:
		return literalsOf(v.X)
	}
	return nil
}

func hasCJK(s string) bool {
	for _, r := range s {
		if r >= 0x4E00 && r <= 0x9FFF {
			return true
		}
	}
	return false
}

var _ = os.Args
